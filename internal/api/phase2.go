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
	"github.com/zLdR89/omerta/internal/store"
)

// SystemInfo holds non-sensitive runtime metadata exposed to authenticated UI clients.
type SystemInfo struct {
	Version       string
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
	mode := "open"
	if s.authSvc.InviteOnly() {
		mode = "invite"
	}
	status := map[string]any{
		"initialized":          initialized,
		"registration_enabled": regEnabled,
		"registration_mode":    mode,
		"mail_available":       s.mailAvailable(),
		"mobile_web":           s.hasMobileWeb(),
		"demo_mode":            s.sysInfo.DemoMode,
		"demo_sandbox":         s.sysInfo.DemoSandbox,
		"demo_hide_badge":      s.sysInfo.DemoHideBadge,
	}
	if info := s.oidcInfo(); info != nil {
		status["oidc"] = info
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleDemoLogin(w http.ResponseWriter, r *http.Request) {
	if !s.sysInfo.DemoMode {
		writeError(w, http.StatusForbidden, "demo mode is not enabled")
		return
	}
	// No password check: failed guesses at the public demo account must not slow visitors down.
	u, err := s.store.GetUserByEmail(r.Context(), demo.DemoEmail)
	var cookie *http.Cookie
	if err == nil {
		cookie, err = s.authSvc.StartSession(r.Context(), u.ID)
	}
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
	aiNow := s.ai.Load()
	ver := s.sysInfo.Version
	if ver == "" {
		ver = "dev"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":              ver,
		"db_driver":            s.store.Driver(),
		"ai_enabled":           aiNow.enabled(),
		"ai_pii_mode":          aiNow.cfg.PIIMode,
		"ai_model":             aiNow.cfg.Model,
		"registration_enabled": regEnabled,
		"demo_mode":            s.sysInfo.DemoMode,
		"demo_sandbox":         s.sysInfo.DemoSandbox,
		"demo_hide_badge":      s.sysInfo.DemoHideBadge,
	})
}

// ---------------- Workspaces CRUD ----------------

func (s *Server) handleUpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userAdmin) {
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
		AICategories    *string `json:"ai_categories"`
		AIQuestions     *string `json:"ai_questions"`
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
	aiBefore := [2]string{existing.AICategories, existing.AIQuestions}
	if v := req.AICategories; v != nil {
		if *v != domain.AIOff && *v != domain.AIClick && *v != domain.AIAuto {
			writeError(w, http.StatusBadRequest, "ai_categories must be off, click or auto")
			return
		}
		existing.AICategories = *v
	}
	if v := req.AIQuestions; v != nil {
		if *v != domain.AIOff && *v != domain.AIClick {
			writeError(w, http.StatusBadRequest, "ai_questions must be off or click")
			return
		}
		existing.AIQuestions = *v
	}

	if err := s.store.UpdateWorkspace(r.Context(), existing); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update workspace")
		return
	}
	if aiBefore != [2]string{existing.AICategories, existing.AIQuestions} {
		s.audit(r.Context(), p, "ai.functions_changed", wsID, "categories "+existing.AICategories+", questions "+existing.AIQuestions)
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleDeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userCritical) {
		return
	}
	wsID := r.PathValue("workspaceId")
	owned, err := s.store.CountOwnedWorkspaces(r.Context(), p.UserID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to inspect workspaces")
		return
	}
	if owned <= 1 { // everyone keeps a workspace of their own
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
		Name      string `json:"name"`
		ShortName string `json:"short_name"`
		Color     string `json:"color"`
		IsShared  bool   `json:"is_shared"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "person name is required")
		return
	}
	short := strings.TrimSpace(req.ShortName)
	if len([]rune(short)) > 8 {
		writeError(w, http.StatusBadRequest, "short_name must be at most 8 characters")
		return
	}
	p := &domain.Person{
		WorkspaceID: r.PathValue("workspaceId"),
		Name:        strings.TrimSpace(req.Name),
		ShortName:   short,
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
		Name      *string `json:"name"`
		ShortName *string `json:"short_name"`
		Color     *string `json:"color"`
		IsShared  *bool   `json:"is_shared"`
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
	if req.ShortName != nil {
		short := strings.TrimSpace(*req.ShortName)
		if len([]rune(short)) > 8 {
			writeError(w, http.StatusBadRequest, "short_name must be at most 8 characters")
			return
		}
		existing.ShortName = short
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
		Nickname    *string `json:"nickname"`
		AccountType *string `json:"account_type"`
		PersonID    *string `json:"person_id"`
		Hidden      *bool   `json:"hidden"`
		GroupName   *string `json:"group_name"`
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
	if err := s.store.UpdateAccountMetadata(r.Context(), wsID, acctID, store.AccountPatch{
		Name: req.Name, Nickname: req.Nickname, AccountType: req.AccountType, PersonID: req.PersonID, Hidden: req.Hidden,
		GroupName: req.GroupName,
	}); err != nil {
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

// handleUnlinkAccount splits a linked source off its primary (or all sources off a primary).
// The split stays: automatic linking leaves the account alone afterwards.
func (s *Server) handleUnlinkAccount(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	acctID := r.PathValue("accountId")
	if err := s.store.UnlinkAccount(r.Context(), wsID, acctID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "account not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to unlink account")
		return
	}
	accts, err := s.store.ListAccountsFiltered(r.Context(), wsID, "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list accounts")
		return
	}
	if accts == nil {
		accts = []domain.Account{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": accts})
}

// handleTransactionDuplicate records the user's decision on a possible duplicate booking.
func (s *Server) handleTransactionDuplicate(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	txID := r.PathValue("transactionId")
	var req struct {
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	t, err := s.store.SetTransactionDuplicate(r.Context(), wsID, txID, strings.TrimSpace(req.Action))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "transaction not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleReorderAccounts(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountIDs []string `json:"account_ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.AccountIDs) == 0 || len(req.AccountIDs) > 500 {
		writeError(w, http.StatusBadRequest, "account_ids must list 1 to 500 accounts")
		return
	}
	wsID := r.PathValue("workspaceId")
	if err := s.store.ReorderAccounts(r.Context(), wsID, req.AccountIDs); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusBadRequest, "account_ids contains an unknown account")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to reorder accounts")
		return
	}
	accts, err := s.store.ListAccounts(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reload accounts")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": accts})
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
	res, err := s.store.MergeAccounts(r.Context(), wsID, strings.TrimSpace(req.SourceAccountID), strings.TrimSpace(req.TargetAccountID), req.DryRun)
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

// moveRequest checks a move or its preview: a signed-in user who is admin of both workspaces.
func (s *Server) moveRequest(w http.ResponseWriter, r *http.Request) (src, dst string, ok bool) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userAdmin) {
		return "", "", false
	}
	src = r.PathValue("workspaceId")
	var req struct {
		TargetWorkspaceID string `json:"target_workspace_id"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return "", "", false
	}
	dst = strings.TrimSpace(req.TargetWorkspaceID)
	if dst == "" || dst == src {
		writeError(w, http.StatusBadRequest, "a different target_workspace_id is required")
		return "", "", false
	}
	if err := s.authSvc.AuthorizeWorkspace(r.Context(), p, dst, auth.ScopeAdmin); err != nil {
		writeError(w, http.StatusForbidden, "admin access to target workspace is required")
		return "", "", false
	}
	return src, dst, true
}

// writeMoveError answers a failed move without internal details.
func (s *Server) writeMoveError(w http.ResponseWriter, err error, what string) {
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, what+" not found")
		return
	}
	s.logger.Error("move failed", "what", what, "error", err)
	writeError(w, http.StatusInternalServerError, "failed to move "+what)
}

func (s *Server) handlePreviewMoveConnection(w http.ResponseWriter, r *http.Request) {
	src, dst, ok := s.moveRequest(w, r)
	if !ok {
		return
	}
	res, err := s.store.MoveConnectionToWorkspace(r.Context(), src, r.PathValue("connectionId"), dst, s.reencryptFunc(), true)
	if err != nil {
		s.writeMoveError(w, err, "connection")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMoveConnection(w http.ResponseWriter, r *http.Request) {
	src, dst, ok := s.moveRequest(w, r)
	if !ok {
		return
	}
	connID := r.PathValue("connectionId")
	res, err := s.store.MoveConnectionToWorkspace(r.Context(), src, connID, dst, s.reencryptFunc(), false)
	if err != nil {
		s.writeMoveError(w, err, "connection")
		return
	}
	moved, err := s.store.GetConnection(r.Context(), dst, connID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load moved connection")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		*domain.Connection
		Move *domain.MoveResult `json:"move"`
	}{moved, res})
}

func (s *Server) handlePreviewMoveAccount(w http.ResponseWriter, r *http.Request) {
	src, dst, ok := s.moveRequest(w, r)
	if !ok {
		return
	}
	res, err := s.store.MoveAccountToWorkspace(r.Context(), src, r.PathValue("accountId"), dst, s.reencryptFunc(), true)
	if err != nil {
		s.writeMoveError(w, err, "account")
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMoveAccount(w http.ResponseWriter, r *http.Request) {
	src, dst, ok := s.moveRequest(w, r)
	if !ok {
		return
	}
	acctID := r.PathValue("accountId")
	res, err := s.store.MoveAccountToWorkspace(r.Context(), src, acctID, dst, s.reencryptFunc(), false)
	if err != nil {
		s.writeMoveError(w, err, "account")
		return
	}
	moved, err := s.store.GetAccount(r.Context(), dst, acctID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load moved account")
		return
	}
	writeJSON(w, http.StatusOK, struct {
		*domain.Account
		Move *domain.MoveResult `json:"move"`
	}{moved, res})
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
	cats, _ := s.store.ListCategories(r.Context(), wsID)
	byCategory := intel.ComputeMonthlyCategorySpend(txs, cats)

	// Balances walk back from today, so they need every booking since the first
	// month on these accounts, internal transfers included.
	all, err := s.store.ListTransactions(r.Context(), domain.TransactionFilter{
		WorkspaceID: wsID,
		FromDate:    &from,
		Unlimited:   true,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to compute balance history")
		return
	}
	history := intel.ComputeBalanceHistory(accts, all, months, now)
	writeJSON(w, http.StatusOK, map[string]any{
		"monthly":         monthly,
		"by_person":       byPerson,
		"by_category":     byCategory,
		"balance_history": history,
	})
}
