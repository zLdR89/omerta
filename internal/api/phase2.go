package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/intel"
	"github.com/zLdR89/omerta/internal/privacy"
	"github.com/zLdR89/omerta/internal/store"
)

// SystemInfo holds non-sensitive runtime metadata exposed to authenticated UI clients.
type SystemInfo struct {
	Version       string
	AIPII         string
	AIModel       string
	DemoMode      bool
	DemoSandbox   bool
	DemoHideBadge bool
}

// SetSystemInfo configures non-sensitive runtime info surfaced via /api/v1/system/status.
func (s *Server) SetSystemInfo(info SystemInfo) {
	s.sysInfo = info
}

func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	initialized, regEnabled, err := s.authSvc.RegistrationStatus(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read auth status")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{
		"initialized":          initialized,
		"registration_enabled": regEnabled,
		"demo_mode":            s.sysInfo.DemoMode,
		"demo_sandbox":         s.sysInfo.DemoSandbox,
		"demo_hide_badge":      s.sysInfo.DemoHideBadge,
	})
}

func (s *Server) handleDemoLogin(w http.ResponseWriter, r *http.Request) {
	if !s.sysInfo.DemoMode {
		writeError(w, http.StatusForbidden, "demo mode is not enabled")
		return
	}
	u, cookie, err := s.authSvc.Login(r.Context(), demo.DemoEmail, demo.DemoPassword)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "demo account is not initialized")
		return
	}
	http.SetCookie(w, cookie)
	writeJSON(w, http.StatusOK, map[string]any{
		"user":      u,
		"demo_mode": true,
	})
}

func (s *Server) handleSystemStatus(w http.ResponseWriter, r *http.Request) {
	_, regEnabled, _ := s.authSvc.RegistrationStatus(r.Context())
	aiEnabled := s.aiCli != nil && s.aiCli.Mode() != privacy.ModeDisabled
	piiMode := s.sysInfo.AIPII
	if piiMode == "" {
		if s.aiCli != nil {
			piiMode = string(s.aiCli.Mode())
		} else {
			piiMode = string(privacy.ModeDisabled)
		}
	}
	ver := s.sysInfo.Version
	if ver == "" {
		ver = "dev"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":              ver,
		"db_driver":            s.store.Driver(),
		"ai_enabled":           aiEnabled,
		"ai_pii_mode":          piiMode,
		"ai_model":             s.sysInfo.AIModel,
		"registration_enabled": regEnabled,
		"demo_mode":            s.sysInfo.DemoMode,
		"demo_sandbox":         s.sysInfo.DemoSandbox,
		"demo_hide_badge":      s.sysInfo.DemoHideBadge,
	})
}

// ---------------- Workspaces CRUD ----------------

func (s *Server) handleUpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "workspace management requires user session")
		return
	}
	wsID := r.PathValue("workspaceId")
	existing, err := s.store.GetWorkspace(r.Context(), wsID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "workspace not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load workspace")
		return
	}

	var req struct {
		Name            *string `json:"name"`
		Kind            *string `json:"kind"`
		DefaultCurrency *string `json:"default_currency"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name != nil {
		n := strings.TrimSpace(*req.Name)
		if n == "" {
			writeError(w, http.StatusBadRequest, "workspace name cannot be empty")
			return
		}
		existing.Name = n
	}
	if req.Kind != nil {
		kind, err := domain.NormalizeWorkspaceKind(*req.Kind)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		existing.Kind = kind
	}
	if req.DefaultCurrency != nil && strings.TrimSpace(*req.DefaultCurrency) != "" {
		cur, err := domain.NormalizeCurrency(*req.DefaultCurrency)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		existing.DefaultCurrency = cur
	}

	if err := s.store.UpdateWorkspace(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update workspace")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "workspace deletion requires user session")
		return
	}
	wsID := r.PathValue("workspaceId")
	list, err := s.store.ListWorkspacesForUser(r.Context(), p.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to inspect workspaces")
		return
	}
	if len(list) <= 1 {
		writeError(w, http.StatusBadRequest, "cannot delete the last remaining workspace")
		return
	}
	if err := s.store.DeleteWorkspace(r.Context(), wsID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "workspace not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete workspace")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------- Persons CRUD ----------------

func (s *Server) handleListPersons(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListPersons(r.Context(), r.PathValue("workspaceId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list persons")
		return
	}
	if list == nil {
		list = []domain.Person{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"persons": list})
}

func (s *Server) handleCreatePerson(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string `json:"name"`
		Color    string `json:"color"`
		IsShared bool   `json:"is_shared"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "person name is required")
		return
	}
	p := &domain.Person{
		WorkspaceID: r.PathValue("workspaceId"),
		Name:        strings.TrimSpace(req.Name),
		Color:       strings.TrimSpace(req.Color),
		IsShared:    req.IsShared,
	}
	if err := s.store.CreatePerson(r.Context(), p); err != nil {
		writeError(w, http.StatusConflict, "failed to create person (name may already exist)")
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleUpdatePerson(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	personID := r.PathValue("personId")
	existing, err := s.store.GetPerson(r.Context(), wsID, personID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "person not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to load person")
		return
	}
	var req struct {
		Name     *string `json:"name"`
		Color    *string `json:"color"`
		IsShared *bool   `json:"is_shared"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			writeError(w, http.StatusBadRequest, "person name cannot be empty")
			return
		}
		existing.Name = strings.TrimSpace(*req.Name)
	}
	if req.Color != nil {
		existing.Color = strings.TrimSpace(*req.Color)
	}
	if req.IsShared != nil {
		existing.IsShared = *req.IsShared
	}
	if err := s.store.UpdatePerson(r.Context(), existing); err != nil {
		writeError(w, http.StatusConflict, "failed to update person")
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeletePerson(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeletePerson(r.Context(), r.PathValue("workspaceId"), r.PathValue("personId")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "person not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete person")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------- Account Metadata, Merge & Move ----------------

func (s *Server) handlePatchAccount(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	acctID := r.PathValue("accountId")
	var req struct {
		Name        *string `json:"name"`
		AccountType *string `json:"account_type"`
		PersonID    *string `json:"person_id"`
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
	if err := s.store.UpdateAccountMetadata(r.Context(), wsID, acctID, req.Name, req.AccountType, req.PersonID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update account")
		return
	}
	updated, err := s.store.GetAccount(r.Context(), wsID, acctID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reload account")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleAccountMergeSuggestions(w http.ResponseWriter, r *http.Request) {
	suggestions, err := s.store.ListAccountMergeSuggestions(r.Context(), r.PathValue("workspaceId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to compute merge suggestions")
		return
	}
	if suggestions == nil {
		suggestions = []domain.AccountMergeSuggestion{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggestions": suggestions})
}

func (s *Server) handleMergeAccounts(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	var req struct {
		SourceAccountID string `json:"source_account_id"`
		TargetAccountID string `json:"target_account_id"`
		DryRun          bool   `json:"dry_run"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := s.store.MergeAccounts(r.Context(), wsID, strings.TrimSpace(req.SourceAccountID), strings.TrimSpace(req.TargetAccountID), req.DryRun, s.reencryptFunc())
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMoveConnection(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "moving connections requires user session")
		return
	}
	srcWS := r.PathValue("workspaceId")
	connID := r.PathValue("connectionId")
	var req struct {
		TargetWorkspaceID string `json:"target_workspace_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	dstWS := strings.TrimSpace(req.TargetWorkspaceID)
	if dstWS == "" || dstWS == srcWS {
		writeError(w, http.StatusBadRequest, "a different target_workspace_id is required")
		return
	}
	if err := s.authSvc.AuthorizeWorkspace(r.Context(), p, dstWS, auth.ScopeAdmin); err != nil {
		writeError(w, http.StatusForbidden, "admin access to target workspace is required")
		return
	}
	if err := s.store.MoveConnectionToWorkspace(r.Context(), srcWS, connID, dstWS, s.reencryptFunc()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	moved, err := s.store.GetConnection(r.Context(), dstWS, connID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load moved connection")
		return
	}
	writeJSON(w, http.StatusOK, moved)
}

func (s *Server) handleMoveAccount(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "moving accounts requires user session")
		return
	}
	srcWS := r.PathValue("workspaceId")
	acctID := r.PathValue("accountId")
	var req struct {
		TargetWorkspaceID string `json:"target_workspace_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	dstWS := strings.TrimSpace(req.TargetWorkspaceID)
	if dstWS == "" || dstWS == srcWS {
		writeError(w, http.StatusBadRequest, "a different target_workspace_id is required")
		return
	}
	if err := s.authSvc.AuthorizeWorkspace(r.Context(), p, dstWS, auth.ScopeAdmin); err != nil {
		writeError(w, http.StatusForbidden, "admin access to target workspace is required")
		return
	}
	if err := s.store.MoveAccountToWorkspace(r.Context(), srcWS, acctID, dstWS, s.reencryptFunc()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	moved, err := s.store.GetAccount(r.Context(), dstWS, acctID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load moved account")
		return
	}
	writeJSON(w, http.StatusOK, moved)
}

func (s *Server) reencryptFunc() store.ReencryptFunc {
	if s.vault == nil {
		return nil
	}
	return func(ciphertext, oldAAD, newAAD string) (string, error) {
		plain, err := s.vault.DecryptString(ciphertext, oldAAD)
		if err != nil {
			return "", err
		}
		return s.vault.EncryptString(plain, newAAD)
	}
}

// ---------------- Monthly Cashflow & Person Analytics ----------------

func (s *Server) handleCashflowAnalytics(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	q := r.URL.Query()
	months := 12
	if v, err := strconv.Atoi(q.Get("months")); err == nil && v > 0 && v <= 60 {
		months = v
	}

	now := time.Now().UTC()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -(months - 1), 0)
	filter := domain.TransactionFilter{
		WorkspaceID:             wsID,
		PersonID:                strings.TrimSpace(q.Get("person_id")),
		FromDate:                &from,
		ExcludeInternalTransfer: true,
		Unlimited:               true,
	}
	if v := q.Get("from"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			filter.FromDate = &t
		}
	}
	if v := q.Get("to"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			end := t.Add(24*time.Hour - time.Nanosecond)
			filter.ToDate = &end
		}
	}

	txs, err := s.store.ListTransactions(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to compute cashflow analytics")
		return
	}
	accts, err := s.store.ListAccountsFiltered(r.Context(), wsID, filter.PersonID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load accounts")
		return
	}
	persons, _ := s.store.ListPersons(r.Context(), wsID)

	monthly := intel.ComputeMonthlyCashflow(txs)
	byPerson := intel.ComputePersonBreakdown(accts, txs, persons)
	writeJSON(w, http.StatusOK, map[string]any{
		"monthly":   monthly,
		"by_person": byPerson,
	})
}
