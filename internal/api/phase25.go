package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/connector/fints"
	"github.com/zLdR89/omerta/internal/connector/importer"
	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/fx"
	"github.com/zLdR89/omerta/internal/intel"
	"github.com/zLdR89/omerta/internal/notify"
	"github.com/zLdR89/omerta/internal/privacy"
	"github.com/zLdR89/omerta/internal/store"
)

// SetNotifier attaches the proactive webhook notification service.
func (s *Server) SetNotifier(n *notify.Service) {
	s.notifier = n
}

// SetFinTSHTTPClient configures an optional HTTP client for FinTS 3.0 dialogs (used in tests).
func (s *Server) SetFinTSHTTPClient(cli *http.Client) {
	s.fintsHTTPClient = cli
}

// ---------------- Global Accounts & Multi-Workspace Tokens ----------------

func (s *Server) handleListAllAccounts(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "global account overview requires user session")
		return
	}
	accts, err := s.store.ListAllAccountsForUser(r.Context(), p.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list user accounts")
		return
	}
	if accts == nil {
		accts = []domain.Account{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": accts})
}

func (s *Server) handleListGlobalTokens(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "global token listing requires user session")
		return
	}
	list, err := s.store.ListAPITokensForUser(r.Context(), p.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list tokens")
		return
	}
	if list == nil {
		list = []domain.APIToken{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": list})
}

func (s *Server) handleCreateGlobalToken(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "global token creation requires user session")
		return
	}
	var req struct {
		Name          string     `json:"name"`
		WorkspaceID   string     `json:"workspace_id"`
		WorkspaceIDs  []string   `json:"workspace_ids"`
		AllWorkspaces bool       `json:"all_workspaces"`
		Scopes        []string   `json:"scopes"`
		PIIMode       string     `json:"pii_mode"`
		ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	primaryWS := strings.TrimSpace(req.WorkspaceID)
	if primaryWS == "" && len(req.WorkspaceIDs) > 0 {
		primaryWS = strings.TrimSpace(req.WorkspaceIDs[0])
	}
	if primaryWS == "" {
		wsList, err := s.store.ListWorkspacesForUser(r.Context(), p.UserID)
		if err != nil || len(wsList) == 0 {
			writeError(w, http.StatusBadRequest, "no accessible workspace available")
			return
		}
		primaryWS = wsList[0].ID
	}
	// Verify admin access on primary workspace and every requested workspace_id.
	if err := s.authSvc.AuthorizeWorkspace(r.Context(), p, primaryWS, auth.ScopeAdmin); err != nil {
		writeError(w, http.StatusForbidden, "admin access required on primary workspace")
		return
	}
	for _, wid := range req.WorkspaceIDs {
		wid = strings.TrimSpace(wid)
		if wid == "" {
			continue
		}
		if err := s.authSvc.AuthorizeWorkspace(r.Context(), p, wid, auth.ScopeAdmin); err != nil {
			writeError(w, http.StatusForbidden, "admin access required on all selected workspaces")
			return
		}
	}

	tok, raw, err := s.authSvc.CreateAPITokenMulti(
		r.Context(), p.UserID, primaryWS, req.WorkspaceIDs, req.AllWorkspaces,
		req.Name, req.Scopes, req.PIIMode, req.ExpiresAt,
	)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":     tok,
		"raw_token": raw,
	})
}

func (s *Server) handleRevokeGlobalToken(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "token revocation requires user session")
		return
	}
	if err := s.store.RevokeAPITokenForUser(r.Context(), p.UserID, r.PathValue("tokenId")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "token not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to revoke token")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------- Notification Channels (Webhooks: HA, ntfy, Matrix, Custom) ----------------

func (s *Server) handleListNotificationChannels(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "notification management requires user session")
		return
	}
	list, err := s.store.ListNotificationChannelsForUser(r.Context(), p.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list notification channels")
		return
	}
	if list == nil {
		list = []domain.NotificationChannel{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"channels": list})
}

func (s *Server) handleCreateNotificationChannel(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "notification management requires user session")
		return
	}
	if s.vault == nil {
		writeError(w, http.StatusInternalServerError, "secret vault not configured")
		return
	}
	var req struct {
		Name        string               `json:"name"`
		Preset      string               `json:"preset"`
		WorkspaceID *string              `json:"workspace_id"`
		Config      notify.ChannelConfig `json:"config"`
		Events      []string             `json:"events"`
		Enabled     *bool                `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "channel name is required")
		return
	}
	preset, err := notify.ValidatePreset(req.Preset)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := notify.ValidateChannelConfig(preset, req.Config); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.WorkspaceID != nil && strings.TrimSpace(*req.WorkspaceID) != "" {
		if err := s.authSvc.AuthorizeWorkspace(r.Context(), p, strings.TrimSpace(*req.WorkspaceID), auth.ScopeAdmin); err != nil {
			writeError(w, http.StatusForbidden, "forbidden workspace_id")
			return
		}
	}

	chID := uuid.NewString()
	cfgBytes, _ := json.Marshal(req.Config)
	encCfg, err := s.vault.EncryptString(string(cfgBytes), notify.ChannelAAD(p.UserID, chID))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encrypt notification channel config")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	events := req.Events
	if len(events) == 0 {
		events = []string{
			notify.EventConsentExpiring,
			notify.EventPriceIncrease,
			notify.EventCancellationDeadline,
			notify.EventBudgetExceeded,
		}
	}
	ch := &domain.NotificationChannel{
		ID:              chID,
		UserID:          p.UserID,
		WorkspaceID:     req.WorkspaceID,
		Name:            strings.TrimSpace(req.Name),
		Preset:          preset,
		EncryptedConfig: encCfg,
		HasConfig:       true,
		Events:          events,
		Enabled:         enabled,
	}
	if err := s.store.CreateNotificationChannel(r.Context(), ch); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create notification channel")
		return
	}
	writeJSON(w, http.StatusCreated, ch)
}

func (s *Server) handleUpdateNotificationChannel(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "notification management requires user session")
		return
	}
	chID := r.PathValue("channelId")
	existing, err := s.store.GetNotificationChannel(r.Context(), p.UserID, chID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "notification channel not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load notification channel")
		return
	}
	var req struct {
		Name        *string               `json:"name"`
		Preset      *string               `json:"preset"`
		WorkspaceID *string               `json:"workspace_id"`
		Config      *notify.ChannelConfig `json:"config"`
		Events      []string              `json:"events"`
		Enabled     *bool                 `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		existing.Name = strings.TrimSpace(*req.Name)
	}
	if req.Preset != nil {
		preset, err := notify.ValidatePreset(*req.Preset)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		existing.Preset = preset
	}
	if req.WorkspaceID != nil {
		if strings.TrimSpace(*req.WorkspaceID) == "" {
			existing.WorkspaceID = nil
		} else {
			v := strings.TrimSpace(*req.WorkspaceID)
			if err := s.authSvc.AuthorizeWorkspace(r.Context(), p, v, auth.ScopeAdmin); err != nil {
				writeError(w, http.StatusForbidden, "forbidden workspace_id")
				return
			}
			existing.WorkspaceID = &v
		}
	}
	if req.Config != nil {
		if err := notify.ValidateChannelConfig(existing.Preset, *req.Config); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		cfgBytes, _ := json.Marshal(req.Config)
		enc, err := s.vault.EncryptString(string(cfgBytes), notify.ChannelAAD(p.UserID, existing.ID))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to encrypt notification config")
			return
		}
		existing.EncryptedConfig = enc
	}
	if req.Events != nil {
		existing.Events = req.Events
	}
	if req.Enabled != nil {
		existing.Enabled = *req.Enabled
	}
	if err := s.store.UpdateNotificationChannel(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update notification channel")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteNotificationChannel(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "notification management requires user session")
		return
	}
	if err := s.store.DeleteNotificationChannel(r.Context(), p.UserID, r.PathValue("channelId")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "notification channel not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete notification channel")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTestNotificationChannel(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "notification test requires user session")
		return
	}
	ch, err := s.store.GetNotificationChannel(r.Context(), p.UserID, r.PathValue("channelId"))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "notification channel not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load channel")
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
	if err := notifier.SendTest(r.Context(), ch); err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	resp := map[string]any{"status": "sent"}
	if s.sysInfo.DemoSandbox {
		resp["simulated"] = true
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleListNotificationDeliveries(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "notification history requires user session")
		return
	}
	chID := r.PathValue("channelId")
	if _, err := s.store.GetNotificationChannel(r.Context(), p.UserID, chID); err != nil {
		writeError(w, http.StatusNotFound, "notification channel not found")
		return
	}
	list, err := s.store.ListNotificationDeliveries(r.Context(), chID, 30)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list deliveries")
		return
	}
	if list == nil {
		list = []domain.NotificationDelivery{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"deliveries": list})
}

// ---------------- Budgets ----------------

func (s *Server) handleListBudgets(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	list, err := s.store.ListBudgets(r.Context(), wsID, strings.TrimSpace(r.URL.Query().Get("person_id")))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list budgets")
		return
	}
	if list == nil {
		list = []domain.Budget{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"budgets": list})
}

func (s *Server) handleCreateBudget(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	var req struct {
		CategoryID        string  `json:"category_id"`
		PersonID          *string `json:"person_id"`
		Period            string  `json:"period"`
		LimitMinor        int64   `json:"limit_minor"`
		Currency          string  `json:"currency"`
		AlertThresholdPct int     `json:"alert_threshold_pct"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.CategoryID) == "" || req.LimitMinor <= 0 {
		writeError(w, http.StatusBadRequest, "category_id and positive limit_minor are required")
		return
	}
	period := strings.ToLower(strings.TrimSpace(req.Period))
	if period == "" {
		period = "monthly"
	}
	if period != "monthly" && period != "yearly" {
		writeError(w, http.StatusBadRequest, "period must be monthly or yearly")
		return
	}
	cur := "EUR"
	if strings.TrimSpace(req.Currency) != "" {
		var err error
		cur, err = domain.NormalizeCurrency(req.Currency)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if req.PersonID != nil && strings.TrimSpace(*req.PersonID) != "" {
		if _, err := s.store.GetPerson(r.Context(), wsID, strings.TrimSpace(*req.PersonID)); err != nil {
			writeError(w, http.StatusBadRequest, "person_id does not belong to workspace")
			return
		}
	}
	b := &domain.Budget{
		WorkspaceID:       wsID,
		CategoryID:        strings.TrimSpace(req.CategoryID),
		PersonID:          req.PersonID,
		Period:            period,
		LimitMinor:        req.LimitMinor,
		Currency:          cur,
		AlertThresholdPct: req.AlertThresholdPct,
	}
	if err := s.store.CreateBudget(r.Context(), b); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create budget")
		return
	}
	writeJSON(w, http.StatusCreated, b)
}

func (s *Server) handleUpdateBudget(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	budgetID := r.PathValue("budgetId")
	existing, err := s.store.GetBudget(r.Context(), wsID, budgetID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "budget not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load budget")
		return
	}
	var req struct {
		CategoryID        *string `json:"category_id"`
		PersonID          *string `json:"person_id"`
		Period            *string `json:"period"`
		LimitMinor        *int64  `json:"limit_minor"`
		Currency          *string `json:"currency"`
		AlertThresholdPct *int    `json:"alert_threshold_pct"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.CategoryID != nil && strings.TrimSpace(*req.CategoryID) != "" {
		existing.CategoryID = strings.TrimSpace(*req.CategoryID)
	}
	if req.PersonID != nil {
		if strings.TrimSpace(*req.PersonID) == "" {
			existing.PersonID = nil
		} else {
			v := strings.TrimSpace(*req.PersonID)
			if _, err := s.store.GetPerson(r.Context(), wsID, v); err != nil {
				writeError(w, http.StatusBadRequest, "person_id does not belong to workspace")
				return
			}
			existing.PersonID = &v
		}
	}
	if req.Period != nil && (*req.Period == "monthly" || *req.Period == "yearly") {
		existing.Period = *req.Period
	}
	if req.LimitMinor != nil && *req.LimitMinor > 0 {
		existing.LimitMinor = *req.LimitMinor
	}
	if req.Currency != nil && strings.TrimSpace(*req.Currency) != "" {
		if cur, err := domain.NormalizeCurrency(*req.Currency); err == nil {
			existing.Currency = cur
		}
	}
	if req.AlertThresholdPct != nil && *req.AlertThresholdPct > 0 {
		existing.AlertThresholdPct = *req.AlertThresholdPct
	}
	if err := s.store.UpdateBudget(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update budget")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteBudget(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteBudget(r.Context(), r.PathValue("workspaceId"), r.PathValue("budgetId")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "budget not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete budget")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleBudgetStatus(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	personID := strings.TrimSpace(r.URL.Query().Get("person_id"))
	ref := time.Now().UTC()
	if m := strings.TrimSpace(r.URL.Query().Get("month")); m != "" {
		if t, err := time.Parse("2006-01", m); err == nil {
			ref = t.UTC()
		}
	}
	budgets, err := s.store.ListBudgets(r.Context(), wsID, personID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load budgets")
		return
	}
	cats, _ := s.store.ListCategories(r.Context(), wsID)
	accts, _ := s.store.ListAccounts(r.Context(), wsID)
	txs, err := s.store.ListTransactions(r.Context(), domain.TransactionFilter{
		WorkspaceID:             wsID,
		PersonID:                personID,
		ExcludeInternalTransfer: true,
		Unlimited:               true,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load transactions")
		return
	}
	statuses := intel.ComputeBudgetStatuses(budgets, cats, accts, txs, ref)
	if statuses == nil {
		statuses = []intel.BudgetStatus{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"statuses": statuses})
}

// ---------------- AI Batch Category Suggestions (Human-in-the-Loop) ----------------

func (s *Server) handleSuggestCategoriesBatch(w http.ResponseWriter, r *http.Request) {
	if s.aiCli == nil || s.aiCli.Mode() == privacy.ModeDisabled {
		writeError(w, http.StatusServiceUnavailable, privacy.ErrAIDisabled.Error())
		return
	}
	wsID := r.PathValue("workspaceId")
	var req struct {
		Limit int `json:"limit"`
	}
	if r.Body != nil {
		_ = decodeJSON(r, &req)
	}
	if req.Limit <= 0 || req.Limit > 50 {
		req.Limit = 20
	}
	txs, err := s.store.ListTransactions(r.Context(), domain.TransactionFilter{
		WorkspaceID:             wsID,
		CategoryID:              "uncategorized",
		ExcludeInternalTransfer: true,
		Limit:                   req.Limit,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load uncategorized transactions")
		return
	}
	cats, _ := s.store.ListCategories(r.Context(), wsID)
	catIDByName := make(map[string]string, len(cats))
	for _, c := range cats {
		catIDByName[strings.ToLower(strings.TrimSpace(c.Name))] = c.ID
	}

	type batchItem struct {
		TransactionID    string `json:"transaction_id"`
		CounterpartyName string `json:"counterparty_name"`
		AmountMinor      int64  `json:"amount_minor"`
		Currency         string `json:"currency"`
		CategoryID       string `json:"category_id,omitempty"`
		CategoryName     string `json:"category_name"`
		Confidence       int    `json:"confidence"`
		Reason           string `json:"reason,omitempty"`
	}
	out := make([]batchItem, 0, len(txs))
	for _, tx := range txs {
		sugg, err := s.aiCli.SuggestCategory(r.Context(), tx, cats)
		if err != nil {
			continue
		}
		out = append(out, batchItem{
			TransactionID:    tx.ID,
			CounterpartyName: tx.CounterpartyName,
			AmountMinor:      tx.AmountMinor,
			Currency:         tx.Currency,
			CategoryID:       catIDByName[strings.ToLower(strings.TrimSpace(sugg.CategoryName))],
			CategoryName:     sugg.CategoryName,
			Confidence:       sugg.Confidence,
			Reason:           sugg.Reason,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggestions": out})
}

// ---------------- Securities, Investment Holdings & Total Net Worth ----------------

func (s *Server) handleListSecurities(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListSecurities(r.Context(), r.PathValue("workspaceId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list securities")
		return
	}
	if list == nil {
		list = []domain.Security{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"securities": list})
}

func (s *Server) handleUpsertSecurity(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	var req struct {
		ISIN           string `json:"isin"`
		Ticker         string `json:"ticker"`
		Name           string `json:"name"`
		AssetClass     string `json:"asset_class"`
		Currency       string `json:"currency"`
		LastPriceMinor int64  `json:"last_price_minor"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.ISIN) == "" || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "isin and name are required")
		return
	}
	cur := "EUR"
	if strings.TrimSpace(req.Currency) != "" {
		var err error
		cur, err = domain.NormalizeCurrency(req.Currency)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	sec := &domain.Security{
		WorkspaceID:    wsID,
		ISIN:           req.ISIN,
		Ticker:         req.Ticker,
		Name:           req.Name,
		AssetClass:     req.AssetClass,
		Currency:       cur,
		LastPriceMinor: req.LastPriceMinor,
	}
	if err := s.store.UpsertSecurity(r.Context(), sec); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save security")
		return
	}
	writeJSON(w, http.StatusCreated, sec)
}

func (s *Server) handleDeleteSecurity(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteSecurity(r.Context(), r.PathValue("workspaceId"), r.PathValue("securityId")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "security not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete security")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListHoldings(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	list, err := s.store.ListHoldingDetails(r.Context(), wsID, strings.TrimSpace(r.URL.Query().Get("person_id")))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list holdings")
		return
	}
	if list == nil {
		list = []domain.HoldingDetail{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"holdings": list})
}

func (s *Server) handleCreateHolding(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	var req struct {
		SecurityID       string  `json:"security_id"`
		ISIN             string  `json:"isin"`
		Ticker           string  `json:"ticker"`
		SecurityName     string  `json:"security_name"`
		AssetClass       string  `json:"asset_class"`
		LastPriceMinor   int64   `json:"last_price_minor"`
		AccountID        *string `json:"account_id"`
		PersonID         *string `json:"person_id"`
		QuantityMicros   int64   `json:"quantity_micros"`
		AvgCostMinor     int64   `json:"avg_cost_minor"`
		MarketValueMinor int64   `json:"market_value_minor"`
		Currency         string  `json:"currency"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cur := "EUR"
	if strings.TrimSpace(req.Currency) != "" {
		var err error
		cur, err = domain.NormalizeCurrency(req.Currency)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	secID := strings.TrimSpace(req.SecurityID)
	if secID == "" {
		if strings.TrimSpace(req.ISIN) == "" || strings.TrimSpace(req.SecurityName) == "" {
			writeError(w, http.StatusBadRequest, "either security_id or (isin + security_name) is required")
			return
		}
		sec := &domain.Security{
			WorkspaceID:    wsID,
			ISIN:           req.ISIN,
			Ticker:         req.Ticker,
			Name:           req.SecurityName,
			AssetClass:     req.AssetClass,
			Currency:       cur,
			LastPriceMinor: req.LastPriceMinor,
		}
		if err := s.store.UpsertSecurity(r.Context(), sec); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create security")
			return
		}
		secID = sec.ID
	}
	if req.QuantityMicros <= 0 {
		writeError(w, http.StatusBadRequest, "quantity_micros must be positive")
		return
	}
	mv := req.MarketValueMinor
	if mv == 0 && req.LastPriceMinor > 0 {
		mv = domain.MultiplyMicrosByMinor(req.QuantityMicros, req.LastPriceMinor)
	}
	if req.PersonID != nil && strings.TrimSpace(*req.PersonID) != "" {
		if _, err := s.store.GetPerson(r.Context(), wsID, strings.TrimSpace(*req.PersonID)); err != nil {
			writeError(w, http.StatusBadRequest, "person_id does not belong to workspace")
			return
		}
	}
	h := &domain.Holding{
		WorkspaceID:      wsID,
		AccountID:        req.AccountID,
		PersonID:         req.PersonID,
		SecurityID:       secID,
		QuantityMicros:   req.QuantityMicros,
		AvgCostMinor:     req.AvgCostMinor,
		MarketValueMinor: mv,
		Currency:         cur,
		Source:           "manual",
	}
	if err := s.store.UpsertHoldingBySecurity(r.Context(), h); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save holding")
		return
	}
	writeJSON(w, http.StatusCreated, h)
}

func (s *Server) handleUpdateHolding(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	holdingID := r.PathValue("holdingId")
	var req struct {
		SecurityID       string  `json:"security_id"`
		AccountID        *string `json:"account_id"`
		PersonID         *string `json:"person_id"`
		QuantityMicros   int64   `json:"quantity_micros"`
		AvgCostMinor     int64   `json:"avg_cost_minor"`
		MarketValueMinor int64   `json:"market_value_minor"`
		Currency         string  `json:"currency"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.PersonID != nil && strings.TrimSpace(*req.PersonID) != "" {
		if _, err := s.store.GetPerson(r.Context(), wsID, strings.TrimSpace(*req.PersonID)); err != nil {
			writeError(w, http.StatusBadRequest, "person_id does not belong to workspace")
			return
		}
	}
	h := &domain.Holding{
		ID:               holdingID,
		WorkspaceID:      wsID,
		AccountID:        req.AccountID,
		PersonID:         req.PersonID,
		SecurityID:       req.SecurityID,
		QuantityMicros:   req.QuantityMicros,
		AvgCostMinor:     req.AvgCostMinor,
		MarketValueMinor: req.MarketValueMinor,
		Currency:         req.Currency,
		Source:           "manual",
	}
	if err := s.store.UpdateHolding(r.Context(), h); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "holding not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update holding")
		return
	}
	writeJSON(w, http.StatusOK, h)
}

func (s *Server) handleDeleteHolding(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteHolding(r.Context(), r.PathValue("workspaceId"), r.PathValue("holdingId")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "holding not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete holding")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleImportPortfolioCSV(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 15<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read portfolio CSV")
		return
	}
	csvBytes := rawBody
	defaultCur := r.URL.Query().Get("currency")
	var personID *string
	if p := strings.TrimSpace(r.URL.Query().Get("person_id")); p != "" {
		personID = &p
	}
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var payload struct {
			CSV      string  `json:"csv"`
			Currency string  `json:"currency"`
			PersonID *string `json:"person_id"`
		}
		if err := json.Unmarshal(rawBody, &payload); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON portfolio CSV request")
			return
		}
		csvBytes = []byte(payload.CSV)
		if payload.Currency != "" {
			defaultCur = payload.Currency
		}
		if payload.PersonID != nil {
			personID = payload.PersonID
		}
	}

	rows, err := importer.ParsePortfolioCSV(bytes.NewReader(csvBytes), defaultCur)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	imported := 0
	for _, row := range rows {
		sec := &domain.Security{
			WorkspaceID:    wsID,
			ISIN:           row.ISIN,
			Ticker:         row.Ticker,
			Name:           row.Name,
			AssetClass:     row.AssetClass,
			Currency:       row.Currency,
			LastPriceMinor: row.LastPriceMinor,
		}
		if err := s.store.UpsertSecurity(r.Context(), sec); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to persist imported security")
			return
		}
		h := &domain.Holding{
			WorkspaceID:      wsID,
			PersonID:         personID,
			SecurityID:       sec.ID,
			QuantityMicros:   row.QuantityMicros,
			AvgCostMinor:     row.AvgCostMinor,
			MarketValueMinor: row.MarketValueMinor,
			Currency:         row.Currency,
			Source:           "trade_republic_csv",
		}
		if err := s.store.UpsertHoldingBySecurity(r.Context(), h); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to persist imported holding")
			return
		}
		imported++
	}
	writeJSON(w, http.StatusOK, map[string]any{"positions_imported": imported})
}

func (s *Server) handleNetWorth(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	personID := strings.TrimSpace(r.URL.Query().Get("person_id"))
	accts, err := s.store.ListAccountsFiltered(r.Context(), wsID, personID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load accounts")
		return
	}
	holdings, err := s.store.ListHoldingDetails(r.Context(), wsID, personID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load holdings")
		return
	}
	nw := intel.ComputeNetWorth(accts, holdings)
	if nw == nil {
		nw = []intel.CurrencyNetWorth{}
	}
	resp := map[string]any{"net_worth": nw}
	if targetCur := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("target_currency"))); targetCur != "" {
		normCur, err := domain.NormalizeCurrency(targetCur)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		rates, _ := s.store.ListFXRates(r.Context())
		resp["consolidated"] = fx.ConsolidateNetWorth(nw, normCur, rates)
	}
	writeJSON(w, http.StatusOK, resp)
}

// ---------------- FinTS 3.0 / HBCI Read-Only Endpoints ----------------

func (s *Server) handleFinTSBankDirectory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	writeJSON(w, http.StatusOK, map[string]any{
		"banks": fints.SearchDirectory(q),
	})
}

func (s *Server) handleCreateFinTSConnection(w http.ResponseWriter, r *http.Request) {
	if s.vault == nil {
		writeError(w, http.StatusInternalServerError, "secret vault not configured")
		return
	}
	wsID := r.PathValue("workspaceId")
	var req struct {
		Name        string `json:"name"`
		BLZ         string `json:"blz"`
		FinTSURL    string `json:"fints_url"`
		UserID      string `json:"user_id"`
		CustomerID  string `json:"customer_id"`
		ProductID   string `json:"product_id"`
		TANMedium   string `json:"tan_medium"`
		AccountIBAN string `json:"account_iban"`
		AccountName string `json:"account_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg := fints.Config{
		BLZ:         strings.TrimSpace(req.BLZ),
		FinTSURL:    strings.TrimSpace(req.FinTSURL),
		UserID:      strings.TrimSpace(req.UserID),
		CustomerID:  strings.TrimSpace(req.CustomerID),
		ProductID:   strings.TrimSpace(req.ProductID),
		TANMedium:   strings.TrimSpace(req.TANMedium),
		AccountIBAN: strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(req.AccountIBAN)), " ", ""),
		AccountName: strings.TrimSpace(req.AccountName),
	}
	if err := fints.ValidateConfig(cfg); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "FinTS " + cfg.BLZ
	}

	conn := &domain.Connection{
		WorkspaceID: wsID,
		Provider:    fints.ProviderName,
		Name:        name,
		Status:      "active",
	}
	if err := s.store.CreateConnection(r.Context(), conn); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create FinTS connection")
		return
	}
	cfgBytes, _ := json.Marshal(cfg)
	enc, err := s.vault.EncryptString(string(cfgBytes), connector.ConnectionAAD(wsID, conn.ID))
	if err != nil {
		_ = s.store.DeleteConnection(r.Context(), wsID, conn.ID)
		writeError(w, http.StatusInternalServerError, "failed to encrypt FinTS config")
		return
	}
	conn.EncryptedConfig = enc
	conn.HasConfig = true
	if err := s.store.UpdateConnection(r.Context(), conn); err != nil {
		_ = s.store.DeleteConnection(r.Context(), wsID, conn.ID)
		writeError(w, http.StatusInternalServerError, "failed to save FinTS config")
		return
	}
	writeJSON(w, http.StatusCreated, conn)
}

func (s *Server) handleFinTSSync(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	connID := r.PathValue("connectionId")
	var req struct {
		PIN string `json:"pin"` // Ephemeral only — NEVER persisted or logged!
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.PIN) == "" {
		writeError(w, http.StatusBadRequest, "ephemeral banking PIN is required for on-demand FinTS sync")
		return
	}

	conn, cfg, err := s.loadFinTSConfig(r, wsID, connID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	if s.sysInfo.DemoMode || s.sysInfo.DemoSandbox {
		outcome := &fints.SyncOutcome{
			ChallengeRequired: false,
			Result:            demo.SimulatedFinTSResult("ing-extra-konto", cfg.AccountName),
		}
		s.finishFinTSOutcome(w, r, wsID, conn, outcome)
		return
	}

	cli := fints.NewClient(s.fintsHTTPClient)
	outcome, err := cli.FetchReadOnly(r.Context(), cfg, req.PIN, conn.LastSyncAt)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.finishFinTSOutcome(w, r, wsID, conn, outcome)
}

func (s *Server) handleFinTSTANSubmit(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	connID := r.PathValue("connectionId")
	var req struct {
		PIN      string `json:"pin"`
		DialogID string `json:"dialog_id"`
		OrderRef string `json:"order_ref"`
		TAN      string `json:"tan"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	conn, cfg, err := s.loadFinTSConfig(r, wsID, connID)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	if s.sysInfo.DemoMode || s.sysInfo.DemoSandbox {
		outcome := &fints.SyncOutcome{
			ChallengeRequired: false,
			Result:            demo.SimulatedFinTSResult("ing-extra-konto", cfg.AccountName),
		}
		s.finishFinTSOutcome(w, r, wsID, conn, outcome)
		return
	}

	cli := fints.NewClient(s.fintsHTTPClient)
	outcome, err := cli.SubmitTAN(r.Context(), cfg, req.PIN, req.DialogID, req.OrderRef, req.TAN)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.finishFinTSOutcome(w, r, wsID, conn, outcome)
}

func (s *Server) loadFinTSConfig(r *http.Request, wsID, connID string) (*domain.Connection, fints.Config, error) {
	conn, err := s.store.GetConnection(r.Context(), wsID, connID)
	if err != nil {
		return nil, fints.Config{}, errors.New("FinTS connection not found")
	}
	if conn.Provider != fints.ProviderName {
		return nil, fints.Config{}, errors.New("connection is not a FinTS connection")
	}
	if s.vault == nil || conn.EncryptedConfig == "" {
		return nil, fints.Config{}, errors.New("FinTS connection config unavailable")
	}
	plain, err := s.vault.DecryptString(conn.EncryptedConfig, connector.ConnectionAAD(wsID, conn.ID))
	if err != nil {
		return nil, fints.Config{}, errors.New("failed to decrypt FinTS config")
	}
	var cfg fints.Config
	if err := json.Unmarshal([]byte(plain), &cfg); err != nil {
		return nil, fints.Config{}, errors.New("invalid stored FinTS config")
	}
	return conn, cfg, nil
}

func (s *Server) finishFinTSOutcome(w http.ResponseWriter, r *http.Request, wsID string, conn *domain.Connection, outcome *fints.SyncOutcome) {
	if outcome.ChallengeRequired {
		writeJSON(w, http.StatusAccepted, outcome)
		return
	}
	run := &domain.SyncRun{
		ConnectionID: conn.ID,
		StartedAt:    time.Now().UTC(),
		Status:       "running",
	}
	_ = s.store.CreateSyncRun(r.Context(), run)
	added, updated, err := s.syncSvc.IngestResult(r.Context(), wsID, conn.ID, outcome.Result)
	if err != nil {
		run.Status = "error"
		run.ErrorMessage = err.Error()
		_ = s.store.FinishSyncRun(r.Context(), run)
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	now := time.Now().UTC()
	conn.LastSyncAt = &now
	conn.Status = "active"
	_ = s.store.UpdateConnection(r.Context(), conn)
	run.Status = "success"
	run.TransactionsAdded = added
	run.TransactionsUpdated = updated
	run.FinishedAt = &now
	_ = s.store.FinishSyncRun(r.Context(), run)
	_, _ = intel.ApplyRulesToWorkspace(r.Context(), s.store, wsID)
	if s.notifier != nil {
		_, _ = s.notifier.EvaluateWorkspace(r.Context(), wsID, now)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"challenge_required":   false,
		"transactions_added":   added,
		"transactions_updated": updated,
		"sync_run":             run,
	})
}
