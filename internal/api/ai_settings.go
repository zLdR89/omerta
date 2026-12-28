package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/zLdR89/omerta/internal/ai"
	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/privacy"
	"github.com/zLdR89/omerta/internal/store"
)

// AI provider settings of the instance (ADR-0014): saved settings win over OMERTA_AI_*.

const (
	aiSettingsKey = "ai_settings"
	aiSettingsAAD = "instance:ai_settings"

	aiSourceNone     = "none"
	aiSourceEnv      = "environment"
	aiSourceSettings = "settings"
)

// storedAISettings is the plaintext of the encrypted instance_metadata value.
type storedAISettings struct {
	Provider         ai.Provider  `json:"provider"`
	BaseURL          string       `json:"base_url"`
	Model            string       `json:"model"`
	APIKey           string       `json:"api_key"`
	PIIMode          privacy.Mode `json:"pii_mode"`
	CategoryPrompt   string       `json:"category_prompt"`
	OutsideConfirmed bool         `json:"outside_confirmed"`
}

// aiState is the provider in use. It is replaced as a whole, never changed.
type aiState struct {
	client *ai.Client // nil: AI is off
	cfg    ai.Config
	source string
}

func (st *aiState) enabled() bool {
	return st.client != nil && st.client.Mode() != privacy.ModeDisabled
}

// LoadAISettings activates the saved provider settings, if there are any. Settings that
// cannot be read turn AI off instead of falling back to another provider.
func (s *Server) LoadAISettings(ctx context.Context) error {
	enc, err := s.store.GetMetadata(ctx, aiSettingsKey)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err == nil {
		var next *aiState
		if next, err = s.decodeAISettings(enc); err == nil {
			s.ai.Store(next)
			return nil
		}
	}
	s.ai.Store(&aiState{cfg: ai.Config{Provider: ai.ProviderCompatible, PIIMode: privacy.ModeDisabled}, source: aiSourceSettings})
	return fmt.Errorf("read AI settings: %w", err)
}

func (s *Server) decodeAISettings(enc string) (*aiState, error) {
	plain, err := s.vault.DecryptString(enc, aiSettingsAAD)
	if err != nil {
		return nil, err
	}
	var v storedAISettings
	if err := json.Unmarshal([]byte(plain), &v); err != nil {
		return nil, errors.New("invalid content")
	}
	return newAIState(ai.Config(v).OrStrict())
}

func newAIState(cfg ai.Config) (*aiState, error) {
	client, err := ai.NewClient(cfg, nil)
	if err != nil {
		return nil, err
	}
	cfg, _ = cfg.Normalize()
	return &aiState{client: client, cfg: cfg, source: aiSourceSettings}, nil
}

type aiSettingsRequest struct {
	Provider         string  `json:"provider"`
	BaseURL          string  `json:"base_url"`
	Model            string  `json:"model"`
	APIKey           *string `json:"api_key"` // omitted: keep the stored key
	PIIMode          string  `json:"pii_mode"`
	CategoryPrompt   string  `json:"category_prompt"`
	OutsideConfirmed bool    `json:"outside_confirmed"` // for this address, after a 409
}

// readAISettings turns the form into a config. The stored key is filled in only when provider
// and address are unchanged, so it can never be sent to somebody else.
func (s *Server) readAISettings(w http.ResponseWriter, r *http.Request) (ai.Config, bool) {
	var req aiSettingsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return ai.Config{}, false
	}
	mode, err := privacy.ParseMode(req.PIIMode)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return ai.Config{}, false
	}
	cfg := ai.Config{Provider: ai.Provider(req.Provider), BaseURL: req.BaseURL, Model: req.Model, PIIMode: mode, CategoryPrompt: req.CategoryPrompt, OutsideConfirmed: req.OutsideConfirmed}
	if req.APIKey != nil {
		cfg.APIKey = *req.APIKey
	} else {
		probe := cfg
		probe.PIIMode = privacy.ModeDisabled // only to normalize the address
		old := s.ai.Load().cfg
		if n, err := probe.Normalize(); err == nil && n.Provider == old.Provider && n.BaseURL == old.BaseURL {
			cfg.APIKey = old.APIKey
		}
	}
	if cfg, err = cfg.Normalize(); err == nil {
		err = cfg.CheckNetwork(r.Context())
	}
	if errors.Is(err, ai.ErrMaybeOutside) {
		writeError(w, http.StatusConflict, err.Error())
		return ai.Config{}, false
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return ai.Config{}, false
	}
	return cfg, true
}

func (s *Server) refuseAIChange(w http.ResponseWriter) bool {
	if s.sysInfo.DemoMode || s.sysInfo.DemoSandbox {
		writeError(w, http.StatusForbidden, demoDisabledMsg)
		return true
	}
	return false
}

func (s *Server) writeAISettings(w http.ResponseWriter) {
	st := s.ai.Load()
	writeJSON(w, http.StatusOK, map[string]any{
		"source":                  st.source,
		"provider":                st.cfg.Provider,
		"base_url":                st.cfg.BaseURL,
		"model":                   st.cfg.Model,
		"has_api_key":             st.cfg.APIKey != "",
		"pii_mode":                st.cfg.PIIMode,
		"category_prompt":         st.cfg.CategoryPrompt,
		"outside_confirmed":       st.cfg.OutsideConfirmed,
		"default_category_prompt": ai.DefaultCategoryPrompt,
	})
}

func (s *Server) handleGetAISettings(w http.ResponseWriter, _ *http.Request, _ *auth.Principal) {
	s.writeAISettings(w)
}

func (s *Server) handlePutAISettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.refuseAIChange(w) {
		return
	}
	s.aiWrite.Lock()
	defer s.aiWrite.Unlock()
	cfg, ok := s.readAISettings(w, r)
	if !ok {
		return
	}
	next, err := newAIState(cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	plain, err := json.Marshal(storedAISettings(next.cfg)) // #nosec G117 -- encrypted with AES-256-GCM below before it is stored
	if err == nil {
		var enc string
		if enc, err = s.vault.EncryptString(string(plain), aiSettingsAAD); err == nil {
			err = s.store.SetMetadata(r.Context(), aiSettingsKey, enc)
		}
	}
	if err != nil {
		s.logger.Error("save AI settings", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to save AI settings")
		return
	}
	s.ai.Store(next)
	detail := fmt.Sprintf("%s, %s", next.cfg.Provider, next.cfg.PIIMode)
	if next.cfg.OutsideConfirmed {
		detail += ", address outside the own network confirmed"
	}
	s.audit(r.Context(), p, "ai.settings_changed", "", detail)
	s.writeAISettings(w)
}

func (s *Server) handleDeleteAISettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	if s.refuseAIChange(w) {
		return
	}
	s.aiWrite.Lock()
	defer s.aiWrite.Unlock()
	if err := s.store.DeleteMetadata(r.Context(), aiSettingsKey); err != nil {
		s.logger.Error("remove AI settings", "error", err)
		writeError(w, http.StatusInternalServerError, "failed to remove AI settings")
		return
	}
	s.ai.Store(s.aiEnv)
	s.audit(r.Context(), p, "ai.settings_removed", "", "")
	s.writeAISettings(w)
}

func (s *Server) handleListAIModels(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	if s.refuseAIChange(w) {
		return
	}
	cfg, ok := s.readAISettings(w, r)
	if !ok {
		return
	}
	models, err := ai.ListModels(r.Context(), cfg, nil)
	if err != nil {
		writeAIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

// handleTestAISettings categorizes a made-up booking with the unsaved form.
func (s *Server) handleTestAISettings(w http.ResponseWriter, r *http.Request, _ *auth.Principal) {
	if s.refuseAIChange(w) {
		return
	}
	cfg, ok := s.readAISettings(w, r)
	if !ok {
		return
	}
	client, err := ai.NewClient(cfg, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	start := time.Now()
	sugg, err := client.SuggestCategory(r.Context(), domain.Transaction{
		ID: "test", AccountID: "test", BookingDate: start.UTC(), AmountMinor: -2350, Currency: "EUR",
		CounterpartyName: "Example Supermarket", RemittanceInfo: "Groceries", Status: "booked",
	}, []domain.Category{{Name: "Groceries"}, {Name: "Housing"}, {Name: "Transport"}}, nil)
	if err != nil {
		writeAIError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"category_name": sugg.CategoryName,
		"confidence":    sugg.Confidence,
		"duration_ms":   time.Since(start).Milliseconds(),
	})
}

func writeAIError(w http.ResponseWriter, err error) {
	if errors.Is(err, privacy.ErrAIDisabled) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeError(w, http.StatusBadGateway, err.Error())
}
