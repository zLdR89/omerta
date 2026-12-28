package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/connector/importer"
	"github.com/zLdR89/omerta/internal/connector/openbankpay"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/intel"
)

const openbankPayProviderName = openbankpay.ProviderName

// handleImportOpenbankPayJSON ingests read-only JSON responses captured from the
// Openbank Pay (Amazon Visa) customer portal into a dedicated live card connection.
func (s *Server) handleImportOpenbankPayJSON(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 25<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read Openbank Pay JSON payload")
		return
	}

	opts := importer.OpenbankPayOptions{
		AccountName:     strings.TrimSpace(r.URL.Query().Get("account_name")),
		CardLast4:       strings.TrimSpace(r.URL.Query().Get("card_last4")),
		DefaultCurrency: strings.TrimSpace(r.URL.Query().Get("currency")),
	}
	parsed, err := importer.ParseOpenbankPayJSON(bytes.NewReader(rawBody), opts)
	if err != nil {
		if errors.Is(err, importer.ErrPortalSchemaChanged) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error": err.Error(),
				"code":  "portal_schema_changed",
			})
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	conn, err := s.openbankPayConnection(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to prepare Openbank Pay connection")
		return
	}

	resp, statusCode, errMsg := s.ingestOpenbankPayResult(r.Context(), wsID, conn, parsed)
	if errMsg != "" {
		writeError(w, statusCode, errMsg)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleOpenbankPayStatus reports whether the optional portal-sync sidecar is enabled and
// whether the workspace's Openbank Pay connection has opted-in encrypted credentials stored.
// Never returns credentials or sensitive values.
func (s *Server) handleOpenbankPayStatus(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	enabled := s.portalSync != nil
	healthy := enabled && s.portalSync.Healthy(r.Context())

	resp := map[string]any{
		"portal_sync_enabled": enabled,
		"sidecar_healthy":     healthy,
		"has_credentials":     false,
		"auto_sync_enabled":   false,
	}

	if conn, err := s.findOpenbankPayConnection(r.Context(), wsID); err == nil && conn != nil {
		resp["connection_id"] = conn.ID
		resp["status"] = conn.Status
		if conn.LastSyncAt != nil {
			resp["last_sync_at"] = conn.LastSyncAt
		}
		if cfg, ok := s.decryptOpenbankPayConfig(wsID, conn); ok {
			resp["has_credentials"] = strings.TrimSpace(cfg.Email) != "" && strings.TrimSpace(cfg.Passcode) != ""
			resp["auto_sync_enabled"] = cfg.AutoSyncEnabled
			if cfg.CardLast4 != "" {
				resp["card_last4"] = cfg.CardLast4
			}
			if cfg.AccountName != "" {
				resp["account_name"] = cfg.AccountName
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleConfigureOpenbankPay enables or disables opt-in AES-256-GCM encrypted portal
// credentials for automated background Openbank Pay syncs (ADR-0011). Disabling wipes
// stored credentials immediately and clears the sidecar's browser session.
func (s *Server) handleConfigureOpenbankPay(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	var req struct {
		Email           string `json:"email"`
		Passcode        string `json:"passcode"`
		AutoSyncEnabled bool   `json:"auto_sync_enabled"`
		CardLast4       string `json:"card_last4"`
		AccountName     string `json:"account_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	conn, err := s.openbankPayConnection(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to prepare Openbank Pay connection")
		return
	}

	if !req.AutoSyncEnabled {
		conn.EncryptedConfig = ""
		if err := s.store.UpdateConnection(r.Context(), conn); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to clear portal credentials")
			return
		}
		if s.portalSync != nil {
			_ = s.portalSync.ClearSession(r.Context(), conn.ID)
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"portal_sync_enabled": s.portalSync != nil,
			"sidecar_healthy":     s.portalSync != nil && s.portalSync.Healthy(r.Context()),
			"connection_id":       conn.ID,
			"status":              conn.Status,
			"has_credentials":     false,
			"auto_sync_enabled":   false,
		})
		return
	}

	if s.vault == nil {
		writeError(w, http.StatusInternalServerError, "encryption vault not configured")
		return
	}

	prev, _ := s.decryptOpenbankPayConfig(wsID, conn)
	email := strings.TrimSpace(req.Email)
	if email == "" {
		email = prev.Email
	}
	passcode := strings.TrimSpace(req.Passcode)
	if passcode == "" {
		passcode = prev.Passcode
	}
	if email == "" || passcode == "" {
		writeError(w, http.StatusBadRequest, "email and 4-digit passcode are required to enable automated sync")
		return
	}

	cfg := openbankpay.Config{
		ConnectionID:    conn.ID,
		Email:           email,
		Passcode:        passcode,
		CardLast4:       strings.TrimSpace(req.CardLast4),
		AccountName:     strings.TrimSpace(req.AccountName),
		DefaultCurrency: "EUR",
		AutoSyncEnabled: true,
	}
	if cfg.CardLast4 == "" {
		cfg.CardLast4 = prev.CardLast4
	}
	if cfg.AccountName == "" {
		cfg.AccountName = prev.AccountName
	}

	if err := s.saveOpenbankPayConfig(r.Context(), wsID, conn, cfg); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to save encrypted portal credentials")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"portal_sync_enabled": s.portalSync != nil,
		"sidecar_healthy":     s.portalSync != nil && s.portalSync.Healthy(r.Context()),
		"connection_id":       conn.ID,
		"status":              conn.Status,
		"has_credentials":     true,
		"auto_sync_enabled":   true,
	})
}

// handleSyncOpenbankPay triggers an interactive sync via the optional local portal-sync sidecar.
// Supports ephemeral credentials, stored opted-in credentials, and SMS 2FA challenges.
func (s *Server) handleSyncOpenbankPay(w http.ResponseWriter, r *http.Request) {
	if s.portalSync == nil {
		writeError(w, http.StatusServiceUnavailable, "optional portal-sync sidecar is not enabled on this server")
		return
	}
	wsID := r.PathValue("workspaceId")
	var req struct {
		Email           string `json:"email"`
		Passcode        string `json:"passcode"`
		SaveCredentials bool   `json:"save_credentials"`
		CardLast4       string `json:"card_last4"`
		AccountName     string `json:"account_name"`
	}
	if r.Body != nil {
		_ = decodeJSON(r, &req)
	}
	p, _ := auth.PrincipalFromContext(r.Context())
	owner := s.authSvc.AuthorizeWorkspace(r.Context(), p, wsID, auth.ScopeAdmin) == nil
	if req.SaveCredentials && !owner {
		writeError(w, http.StatusForbidden, "only owners can store bank credentials")
		return
	}
	if !s.mayUseOpenbankPay(w, r, wsID) {
		return
	}

	conn, err := s.openbankPayConnection(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to prepare Openbank Pay connection")
		return
	}
	if !s.allowManualSync(w, r, conn.ID) {
		return
	}

	stored, _ := s.decryptOpenbankPayConfig(wsID, conn)
	email := strings.TrimSpace(req.Email)
	if email == "" {
		email = stored.Email
	}
	passcode := strings.TrimSpace(req.Passcode)
	if passcode == "" {
		passcode = stored.Passcode
	}
	cardLast4 := strings.TrimSpace(req.CardLast4)
	if cardLast4 == "" {
		cardLast4 = stored.CardLast4
	}
	accountName := strings.TrimSpace(req.AccountName)
	if accountName == "" {
		accountName = stored.AccountName
	}

	if req.SaveCredentials && email != "" && passcode != "" && s.vault != nil {
		cfg := openbankpay.Config{
			ConnectionID:    conn.ID,
			Email:           email,
			Passcode:        passcode,
			CardLast4:       cardLast4,
			AccountName:     accountName,
			DefaultCurrency: "EUR",
			AutoSyncEnabled: true,
		}
		if err := s.saveOpenbankPayConfig(r.Context(), wsID, conn, cfg); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to store encrypted portal credentials")
			return
		}
	}

	sidecarResp, err := s.portalSync.Sync(r.Context(), conn.ID, email, passcode, true)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.handleOpenbankPaySidecarResponse(w, r.Context(), wsID, conn, sidecarResp, importer.OpenbankPayOptions{
		AccountName: accountName,
		CardLast4:   cardLast4,
	})
}

// mayUseOpenbankPay lets editors sync an existing connection; only owners create one.
func (s *Server) mayUseOpenbankPay(w http.ResponseWriter, r *http.Request, wsID string) bool {
	p, _ := auth.PrincipalFromContext(r.Context())
	if s.authSvc.AuthorizeWorkspace(r.Context(), p, wsID, auth.ScopeAdmin) == nil {
		return true
	}
	if c, err := s.findOpenbankPayConnection(r.Context(), wsID); err != nil || c == nil {
		writeError(w, http.StatusForbidden, "only owners can set up bank connections")
		return false
	}
	return true
}

// handleSubmitOpenbankPay2FA completes a pending interactive SMS 2FA challenge.
func (s *Server) handleSubmitOpenbankPay2FA(w http.ResponseWriter, r *http.Request) {
	if s.portalSync == nil {
		writeError(w, http.StatusServiceUnavailable, "optional portal-sync sidecar is not enabled on this server")
		return
	}
	wsID := r.PathValue("workspaceId")
	var req struct {
		ChallengeID string `json:"challenge_id"`
		Code        string `json:"code"`
		CardLast4   string `json:"card_last4"`
		AccountName string `json:"account_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.ChallengeID) == "" || strings.TrimSpace(req.Code) == "" {
		writeError(w, http.StatusBadRequest, "challenge_id and code are required")
		return
	}
	if !s.mayUseOpenbankPay(w, r, wsID) {
		return
	}

	conn, err := s.openbankPayConnection(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to prepare Openbank Pay connection")
		return
	}
	stored, _ := s.decryptOpenbankPayConfig(wsID, conn)
	cardLast4 := strings.TrimSpace(req.CardLast4)
	if cardLast4 == "" {
		cardLast4 = stored.CardLast4
	}
	accountName := strings.TrimSpace(req.AccountName)
	if accountName == "" {
		accountName = stored.AccountName
	}

	sidecarResp, err := s.portalSync.Submit2FA(r.Context(), strings.TrimSpace(req.ChallengeID), strings.TrimSpace(req.Code))
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.handleOpenbankPaySidecarResponse(w, r.Context(), wsID, conn, sidecarResp, importer.OpenbankPayOptions{
		AccountName: accountName,
		CardLast4:   cardLast4,
	})
}

func (s *Server) handleOpenbankPaySidecarResponse(
	w http.ResponseWriter,
	ctx context.Context,
	wsID string,
	conn *domain.Connection,
	sidecarResp *openbankpay.SidecarResponse,
	opts importer.OpenbankPayOptions,
) {
	switch sidecarResp.Status {
	case "2fa_required":
		writeJSON(w, http.StatusOK, map[string]any{
			"challenge_required": true,
			"challenge_id":       sidecarResp.ChallengeID,
			"challenge_text":     sidecarResp.ChallengeText,
			"connection_id":      conn.ID,
		})
		return

	case "invalid_credentials":
		s.recordOpenbankPayError(ctx, conn, "error", sidecarResp.Error)
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error": sidecarResp.Error,
			"code":  "invalid_credentials",
		})
		return

	case "waf_blocked":
		s.recordOpenbankPayError(ctx, conn, "action_required", sidecarResp.Error)
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error": sidecarResp.Error,
			"code":  "waf_blocked",
		})
		return

	case "portal_schema_changed":
		s.recordOpenbankPayError(ctx, conn, "error", sidecarResp.Error)
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error": sidecarResp.Error,
			"code":  "portal_schema_changed",
		})
		return

	case "expired":
		writeError(w, http.StatusGone, sidecarResp.Error)
		return

	case "ok":
		envelope, err := json.Marshal(map[string]any{
			"source":    "openbankpay-portal-sidecar",
			"responses": sidecarResp.Responses,
		})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to encode sidecar payload")
			return
		}
		parsed, err := importer.ParseOpenbankPayJSON(bytes.NewReader(envelope), opts)
		if err != nil {
			if errors.Is(err, importer.ErrPortalSchemaChanged) {
				s.recordOpenbankPayError(ctx, conn, "error", err.Error())
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
					"error": err.Error(),
					"code":  "portal_schema_changed",
				})
				return
			}
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		resp, statusCode, errMsg := s.ingestOpenbankPayResult(ctx, wsID, conn, parsed)
		if errMsg != "" {
			writeError(w, statusCode, errMsg)
			return
		}
		resp["challenge_required"] = false
		writeJSON(w, http.StatusOK, resp)
		return

	default:
		msg := sidecarResp.Error
		if msg == "" {
			msg = "portal sync failed with status " + sidecarResp.Status
		}
		s.recordOpenbankPayError(ctx, conn, "error", msg)
		writeError(w, http.StatusBadGateway, msg)
	}
}

func (s *Server) recordOpenbankPayError(ctx context.Context, conn *domain.Connection, status, msg string) {
	now := time.Now().UTC()
	run := &domain.SyncRun{
		ConnectionID: conn.ID,
		StartedAt:    now,
		FinishedAt:   &now,
		Status:       "error",
		ErrorMessage: msg,
	}
	_ = s.store.CreateSyncRun(ctx, run)
	conn.Status = status
	_ = s.store.UpdateConnection(ctx, conn)
}

func (s *Server) ingestOpenbankPayResult(
	ctx context.Context,
	wsID string,
	conn *domain.Connection,
	parsed *importer.OpenbankPayResult,
) (map[string]any, int, string) {
	// If this connection previously created the generic fallback account ("openbankpay:amazon-visa")
	// and we now discovered the card's last 4 digits ("openbankpay:card:XXXX"), adopt it in place
	// so no duplicate account is created and ADR-0010 links historical card imports automatically.
	if len(parsed.SyncResult.Accounts) > 0 && strings.HasPrefix(parsed.SyncResult.Accounts[0].ExternalID, "openbankpay:card:") {
		_ = s.store.AdoptAccountExternalID(ctx, conn.ID, "openbankpay:amazon-visa", parsed.SyncResult.Accounts[0].ExternalID)
	}

	// If this capture only carried transactions (no card balance overview object),
	// preserve the previously confirmed card balance on the existing account.
	if !parsed.BalanceFound && len(parsed.SyncResult.Accounts) > 0 {
		if existingAccts, err := s.store.ListAccountsWithLinked(ctx, wsID); err == nil {
			wantExt := parsed.SyncResult.Accounts[0].ExternalID
			for _, a := range existingAccts {
				if a.ConnectionID == conn.ID && (a.ExternalID == wantExt || a.AccountType == "credit_card") {
					parsed.SyncResult.Accounts[0].BalanceMinor = a.BalanceMinor
					parsed.SyncResult.Accounts[0].BalanceUpdatedAt = a.BalanceUpdatedAt
					parsed.BalanceMinor = a.BalanceMinor
					break
				}
			}
		}
	}

	run := &domain.SyncRun{ConnectionID: conn.ID, Status: "running"}
	_ = s.store.CreateSyncRun(ctx, run)

	added, updated, err := s.syncSvc.IngestResult(ctx, wsID, conn.ID, parsed.SyncResult)
	now := time.Now().UTC()
	run.FinishedAt = &now
	if err != nil {
		run.Status = "error"
		run.ErrorMessage = err.Error()
		_ = s.store.FinishSyncRun(ctx, run)
		conn.Status = "error"
		_ = s.store.UpdateConnection(ctx, conn)
		return nil, http.StatusInternalServerError, err.Error()
	}

	run.Status = "success"
	run.TransactionsAdded = added
	run.TransactionsUpdated = updated
	_ = s.store.FinishSyncRun(ctx, run)

	conn.Status = "active"
	conn.LastSyncAt = &now
	_ = s.store.UpdateConnection(ctx, conn)

	_, _ = intel.Categorize(ctx, s.store, wsID)
	s.SuggestAfterSync(wsID)

	resp := map[string]any{
		"connection_id":        conn.ID,
		"account_name":         parsed.AccountName,
		"accounts_imported":    len(parsed.SyncResult.Accounts),
		"transactions_added":   added,
		"transactions_updated": updated,
		"booked_count":         parsed.BookedCount,
		"pending_count":        parsed.PendingCount,
		"balance_found":        parsed.BalanceFound,
		"balance_minor":        parsed.BalanceMinor,
		"currency":             parsed.Currency,
	}
	if parsed.CardLast4 != "" {
		resp["card_last4"] = parsed.CardLast4
	}
	if parsed.CreditLimitMinor != nil {
		resp["credit_limit_minor"] = *parsed.CreditLimitMinor
	}
	if parsed.AvailableAmountMinor != nil {
		resp["available_amount_minor"] = *parsed.AvailableAmountMinor
	}
	return resp, http.StatusOK, ""
}

func (s *Server) decryptOpenbankPayConfig(wsID string, conn *domain.Connection) (openbankpay.Config, bool) {
	if s.vault == nil || conn == nil || strings.TrimSpace(conn.EncryptedConfig) == "" {
		return openbankpay.Config{}, false
	}
	plain, err := s.vault.DecryptString(conn.EncryptedConfig, connector.ConnectionAAD(wsID, conn.ID))
	if err != nil {
		return openbankpay.Config{}, false
	}
	var cfg openbankpay.Config
	if err := json.Unmarshal([]byte(plain), &cfg); err != nil {
		return openbankpay.Config{}, false
	}
	return cfg, true
}

func (s *Server) saveOpenbankPayConfig(ctx context.Context, wsID string, conn *domain.Connection, cfg openbankpay.Config) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	enc, err := s.vault.EncryptString(string(raw), connector.ConnectionAAD(wsID, conn.ID))
	if err != nil {
		return err
	}
	conn.EncryptedConfig = enc
	conn.Status = "active"
	return s.store.UpdateConnection(ctx, conn)
}

func (s *Server) findOpenbankPayConnection(ctx context.Context, wsID string) (*domain.Connection, error) {
	conns, err := s.store.ListConnections(ctx, wsID)
	if err != nil {
		return nil, err
	}
	for i := range conns {
		if conns[i].Provider == openbankPayProviderName {
			return &conns[i], nil
		}
	}
	return nil, nil
}

func (s *Server) openbankPayConnection(ctx context.Context, wsID string) (*domain.Connection, error) {
	existing, err := s.findOpenbankPayConnection(ctx, wsID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}
	conn := &domain.Connection{
		WorkspaceID: wsID,
		Provider:    openbankPayProviderName,
		Name:        "Amazon Visa (Openbank Pay)",
		Status:      "active",
	}
	if err := s.store.CreateConnection(ctx, conn); err != nil {
		return nil, err
	}
	return conn, nil
}
