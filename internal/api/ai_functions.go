package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/intel"
	"github.com/zLdR89/omerta/internal/privacy"
)

// AI functions a workspace switches on its own (Plan 21).
type aiFunction int

const (
	aiCategories aiFunction = iota
	aiQuestions
)

const (
	askLimit          = 20 // questions per user and minute
	maxQuestionLength = 300
	maxAutoMerchants  = 20 // per automatic run
)

func (s *Server) aiSwitch(ctx context.Context, wsID string, f aiFunction) (string, error) {
	ws, err := s.store.GetWorkspace(ctx, wsID)
	if err != nil {
		return domain.AIOff, err
	}
	if f == aiQuestions {
		return ws.AIQuestions, nil
	}
	return ws.AICategories, nil
}

// aiFor returns the provider for a function, or writes why there is none.
func (s *Server) aiFor(w http.ResponseWriter, r *http.Request, f aiFunction) (*aiState, bool) {
	aiNow := s.ai.Load()
	if !aiNow.enabled() {
		writeError(w, http.StatusServiceUnavailable, privacy.ErrAIDisabled.Error())
		return nil, false
	}
	on, err := s.aiSwitch(r.Context(), r.PathValue("workspaceId"), f)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load workspace")
		return nil, false
	}
	if on == domain.AIOff {
		writeError(w, http.StatusConflict, "this AI function is switched off in this workspace")
		return nil, false
	}
	return aiNow, true
}

// knownPeople are the names strict mode hides in free text: the workspace's persons and every
// counterparty that may be a private person. Without them nothing may be sent.
func (s *Server) knownPeople(ctx context.Context, wsID string) (*privacy.Names, error) {
	persons, err := s.store.ListPersons(ctx, wsID)
	if err != nil {
		return nil, err
	}
	counterparties, err := s.store.ListCounterpartyNames(ctx, wsID)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, p := range persons {
		names = append(names, p.Name)
	}
	for _, n := range counterparties {
		if privacy.PossiblePerson(n) {
			names = append(names, n)
		}
	}
	return privacy.NewNames(names), nil
}

func (s *Server) peopleFor(w http.ResponseWriter, r *http.Request) (*privacy.Names, bool) {
	people, err := s.knownPeople(r.Context(), r.PathValue("workspaceId"))
	if err != nil {
		s.logger.Error("load names for the privacy filter", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to prepare the privacy filter")
	}
	return people, err == nil
}

// handleAsk answers a question about the bookings. The model only translates the question into
// a query; Omerta computes the answer. preview returns what would be sent and sends nothing.
func (s *Server) handleAsk(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !p.IsUser() { // an answer covers more than a token's scopes
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	aiNow, ok := s.aiFor(w, r, aiQuestions)
	if !ok {
		return
	}
	var req struct {
		Question string `json:"question"`
		Preview  bool   `json:"preview"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Question = strings.TrimSpace(req.Question)
	if n := utf8.RuneCountInString(req.Question); n == 0 || n > maxQuestionLength {
		writeError(w, http.StatusBadRequest, "the question must have 1 to 300 characters")
		return
	}
	wsID := r.PathValue("workspaceId")
	cats, err := s.store.ListCategories(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load categories")
		return
	}
	names := make([]string, len(cats))
	for i, c := range cats {
		names[i] = c.Name
	}
	people, ok := s.peopleFor(w, r)
	if !ok {
		return
	}
	now := time.Now().UTC()
	question := aiNow.client.PrepareQuestion(req.Question, names, people, now)
	if req.Preview {
		writeJSON(w, http.StatusOK, map[string]any{"sent": question})
		return
	}
	if ok, wait := s.askLimiter.Allow(p.UserID, now); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(wait.Seconds()))))
		writeError(w, http.StatusTooManyRequests, "too many questions, please wait a moment")
		return
	}
	query, err := aiNow.client.PlanQuestion(r.Context(), question)
	if err != nil {
		s.writeAIFailure(w, err)
		return
	}
	answer, err := intel.AnswerQuery(r.Context(), s.store, wsID, query, now)
	if err != nil && !errors.Is(err, intel.ErrNoAnswer) {
		s.logger.Error("answer question", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to compute the answer")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"understood": err == nil, "answer": answer, "sent": question})
}

// writeAIFailure keeps the provider's address and message out of the answer: members are not
// admins. The admin finds them in the log and in the connection test of the settings.
func (s *Server) writeAIFailure(w http.ResponseWriter, err error) {
	s.logger.Warn("AI request failed", "error", err)
	writeError(w, http.StatusBadGateway, "the AI did not give a usable answer, please try again later")
}

// SuggestAfterSync asks the AI in the background for categories of new merchants, if the
// workspace wants that. The answers wait in the list of open merchants for a confirmation.
func (s *Server) SuggestAfterSync(wsID string) {
	if !s.ai.Load().enabled() {
		return
	}
	if on, err := s.aiSwitch(context.Background(), wsID, aiCategories); err != nil || on != domain.AIAuto {
		return
	}
	if _, running := s.aiRuns.LoadOrStore(wsID, true); running {
		return
	}
	go func() {
		defer s.aiRuns.Delete(wsID)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		if err := s.suggestNewMerchants(ctx, wsID); err != nil {
			s.logger.Warn("automatic AI suggestions stopped", "workspace_id", wsID, "error", err)
		}
	}()
}

func (s *Server) suggestNewMerchants(ctx context.Context, wsID string) error {
	list, _, err := intel.OpenMerchants(ctx, s.store, wsID)
	if err != nil {
		return err
	}
	asked, err := s.store.ListAISuggestions(ctx, wsID)
	if err != nil {
		return err
	}
	cats, err := s.store.ListCategories(ctx, wsID)
	if err != nil {
		return err
	}
	people, err := s.knownPeople(ctx, wsID)
	if err != nil {
		return err
	}
	n, failed := 0, 0
	for _, m := range list {
		// Checked each time: a run takes minutes, and somebody may switch AI off meanwhile.
		aiNow := s.ai.Load()
		if on, err := s.aiSwitch(ctx, wsID, aiCategories); err != nil || on != domain.AIAuto || !aiNow.enabled() {
			return err
		}
		if _, done := asked[m.Key]; done || aiNow.client.Withholds(m.Name, people) {
			continue
		}
		if n++; n > maxAutoMerchants {
			return nil
		}
		sugg, err := aiNow.client.SuggestMerchantCategory(ctx, m.Name, m.MoneyIn, cats, people)
		if err != nil {
			if failed++; failed == 3 || ctx.Err() != nil { // the provider is down or misconfigured
				return err
			}
			continue
		}
		failed = 0
		id := ""
		for _, c := range cats {
			if sugg.CategoryName != "" && c.Name == sugg.CategoryName {
				id = c.ID
			}
		}
		if err := s.store.SaveAISuggestion(ctx, wsID, m.Key, id); err != nil {
			return err
		}
	}
	return nil
}
