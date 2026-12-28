package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/intel"
)

// maxMerchantSuggestions keeps one request short with a slow local model; clients ask again.
const maxMerchantSuggestions = 10

func (s *Server) handleListOpenMerchants(w http.ResponseWriter, r *http.Request) {
	list, unnamed, err := intel.OpenMerchants(r.Context(), s.store, r.PathValue("workspaceId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load merchants")
		return
	}
	type item struct {
		intel.OpenMerchant
		AIWithheld          bool   `json:"ai_withheld"`
		SuggestedCategoryID string `json:"suggested_category_id,omitempty"` // from an automatic run
	}
	aiNow := s.ai.Load()
	suggested := map[string]string{}
	if on, _ := s.aiSwitch(r.Context(), r.PathValue("workspaceId"), aiCategories); aiNow.enabled() && on != domain.AIOff {
		if suggested, err = s.store.ListAISuggestions(r.Context(), r.PathValue("workspaceId")); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to load suggestions")
			return
		}
	}
	people, ok := s.peopleFor(w, r)
	if !ok {
		return
	}
	out := make([]item, 0, len(list))
	for _, m := range list {
		out = append(out, item{m, aiNow.enabled() && aiNow.client.Withholds(m.Name, people), suggested[m.Key]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"merchants": out, "unnamed_bookings": unnamed})
}

// handleSuggestMerchantCategories asks the AI for the categories of open merchants. Only the
// name and the direction of the money leave Omerta, and nothing is stored: a person confirms.
func (s *Server) handleSuggestMerchantCategories(w http.ResponseWriter, r *http.Request) {
	aiNow, ok := s.aiFor(w, r, aiCategories)
	if !ok {
		return
	}
	var req struct {
		Keys []string `json:"keys"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.Keys) == 0 || len(req.Keys) > maxMerchantSuggestions {
		writeError(w, http.StatusBadRequest, "keys must name 1 to 10 merchants")
		return
	}
	wsID := r.PathValue("workspaceId")
	list, _, err := intel.OpenMerchants(r.Context(), s.store, wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load merchants")
		return
	}
	cats, err := s.store.ListCategories(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load categories")
		return
	}
	open := make(map[string]intel.OpenMerchant, len(list))
	for _, m := range list {
		open[m.Key] = m
	}
	people, ok := s.peopleFor(w, r)
	if !ok {
		return
	}
	type suggestion struct {
		Key          string `json:"key"`
		CategoryID   string `json:"category_id"`
		CategoryName string `json:"category_name"`
	}
	out := []suggestion{}
	// Answer with what is there before the server's write timeout.
	ctx, cancel := context.WithTimeout(r.Context(), 100*time.Second)
	defer cancel()
	var lastErr error
	for _, key := range req.Keys {
		m, ok := open[key]
		if !ok || aiNow.client.Withholds(m.Name, people) {
			continue
		}
		sugg, err := aiNow.client.SuggestMerchantCategory(ctx, m.Name, m.MoneyIn, cats, people)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				break
			}
			continue
		}
		for _, c := range cats {
			if sugg.CategoryName != "" && strings.EqualFold(c.Name, sugg.CategoryName) {
				out = append(out, suggestion{key, c.ID, c.Name})
				break
			}
		}
	}
	if len(out) == 0 && lastErr != nil {
		s.writeAIFailure(w, lastErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggestions": out})
}
