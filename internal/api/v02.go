package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/fx"
	"github.com/zLdR89/omerta/internal/notify"
)

// SetFXService attaches the ECB FX rate service for multi-currency net-worth consolidation.
func (s *Server) SetFXService(svc *fx.Service) {
	s.fxSvc = svc
}

func (s *Server) effectiveFXService() *fx.Service {
	if s.fxSvc != nil {
		return s.fxSvc
	}
	var cli *http.Client
	if s.sysInfo.DemoMode || s.sysInfo.DemoSandbox {
		cli = &http.Client{Transport: demo.NewSandboxECBTransport()}
	}
	return fx.NewService(s.store, cli)
}

// handleListFXRates returns all cached integer-scaled ECB exchange rates.
func (s *Server) handleListFXRates(w http.ResponseWriter, r *http.Request) {
	rates, err := s.store.ListFXRates(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list FX rates")
		return
	}
	if rates == nil {
		rates = []domain.FXRate{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rates": rates})
}

// handleRefreshFXRates fetches and stores the latest ECB daily reference rates (simulated in demo/sandbox mode).
func (s *Server) handleRefreshFXRates(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p == nil || p.Kind != "session" {
		writeError(w, http.StatusForbidden, "FX rate refresh requires user session")
		return
	}
	rates, err := s.effectiveFXService().RefreshECB(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	resp := map[string]any{
		"rates":   rates,
		"updated": len(rates),
	}
	if s.sysInfo.DemoMode || s.sysInfo.DemoSandbox {
		resp["simulated"] = true
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleWorkspaceDigest previews or dispatches an on-demand weekly/monthly PII-free financial digest.
func (s *Server) handleWorkspaceDigest(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p == nil || p.Kind != "session" {
		writeError(w, http.StatusForbidden, "financial digest dispatch requires user session")
		return
	}
	wsID := r.PathValue("workspaceId")
	var req struct {
		Period string `json:"period"` // "weekly" or "monthly"
		Send   bool   `json:"send"`
	}
	if r.Body != nil {
		_ = decodeJSON(r, &req)
	}
	period := strings.ToLower(strings.TrimSpace(req.Period))
	if period == "" {
		period = "weekly"
	}
	if period != "weekly" && period != "monthly" {
		writeError(w, http.StatusBadRequest, "period must be weekly or monthly")
		return
	}

	notifier := s.notifier
	if notifier == nil {
		var cli *http.Client
		if s.sysInfo.DemoSandbox {
			cli = &http.Client{Transport: demo.NewSandboxWebhookTransport()}
		}
		notifier = notify.NewService(s.store, s.vault, cli, s.logger)
	}

	now := time.Now().UTC()
	if !req.Send {
		digest, err := notifier.BuildDigest(r.Context(), wsID, period, now)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to build financial digest")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"digest": digest,
			"sent":   0,
		})
		return
	}

	digest, sent, err := notifier.SendDigest(r.Context(), p.UserID, wsID, period, now)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to send financial digest")
		return
	}
	resp := map[string]any{
		"digest": digest,
		"sent":   sent,
	}
	if s.sysInfo.DemoSandbox {
		resp["simulated"] = true
	}
	writeJSON(w, http.StatusOK, resp)
}
