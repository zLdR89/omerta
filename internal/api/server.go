package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/ai"
	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/connector/importer"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/fx"
	"github.com/zLdR89/omerta/internal/intel"
	"github.com/zLdR89/omerta/internal/mcp"
	"github.com/zLdR89/omerta/internal/notify"
	"github.com/zLdR89/omerta/internal/privacy"
	"github.com/zLdR89/omerta/internal/store"
)

// Server wires all REST API endpoints, auth middleware, and the read-only MCP endpoint.
type Server struct {
	store           *store.Store
	vault           *crypto.Vault
	authSvc         *auth.Service
	syncSvc         *connector.SyncService
	aiCli           *ai.Client
	mcpSrv          *mcp.Server
	notifier        *notify.Service
	fxSvc           *fx.Service
	logger          *slog.Logger
	mux             *http.ServeMux
	ebBaseURL       string
	ebHTTPClient    *http.Client
	ebRSAKeyBits    int
	fintsHTTPClient *http.Client
	frontendFS      fs.FS
	sysInfo         SystemInfo
	authLimiter     *authRateLimiter
	trustedProxies  []netip.Prefix
}

// NewServer creates an initialized HTTP API + MCP server.
func NewServer(
	st *store.Store,
	vault *crypto.Vault,
	authSvc *auth.Service,
	syncSvc *connector.SyncService,
	aiCli *ai.Client,
	mcpSrv *mcp.Server,
	logger *slog.Logger,
) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{
		store:       st,
		vault:       vault,
		authSvc:     authSvc,
		syncSvc:     syncSvc,
		aiCli:       aiCli,
		mcpSrv:      mcpSrv,
		logger:      logger,
		mux:         http.NewServeMux(),
		authLimiter: newAuthRateLimiter(defaultAuthRateLimit, defaultAuthRateWindow),
	}
	s.routes()
	return s
}

// SetEnableBankingClientOptions configures an optional Enable Banking API base URL
// and HTTP client (primarily for sandbox or mocked HTTP tests).
func (s *Server) SetEnableBankingClientOptions(baseURL string, httpClient *http.Client) {
	s.ebBaseURL = strings.TrimSpace(baseURL)
	s.ebHTTPClient = httpClient
}

// Handler returns the root HTTP handler wrapped with security headers and CSRF origin checks.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		isAPI := strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/mcp")
		if isAPI || r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			w.Header().Set("Cache-Control", "no-store")
			if r.URL.Path != "/api/v1/connections/enable-banking/callback" {
				w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			}
		}
		if isAPI {
			if err := validateCSRFOrigin(r); err != nil {
				writeError(w, http.StatusForbidden, err.Error())
				return
			}
		}
		s.mux.ServeHTTP(w, r)
	})
}

func (s *Server) routes() {
	// Unauthenticated health probes & non-sensitive auth status only (per SECURITY.md / AGENTS.md).
	s.mux.HandleFunc("GET /healthz", s.handleHealthz)
	s.mux.HandleFunc("GET /readyz", s.handleReadyz)
	s.mux.HandleFunc("GET /api/v1/auth/status", s.handleAuthStatus)

	// Local auth bootstrap endpoints (rate-limited against brute-force / Argon2id CPU exhaustion).
	s.mux.HandleFunc("POST /api/v1/auth/register", s.rateLimitAuth(s.handleRegister))
	s.mux.HandleFunc("POST /api/v1/auth/login", s.rateLimitAuth(s.handleLogin))
	s.mux.HandleFunc("POST /api/v1/auth/demo-login", s.rateLimitAuth(s.handleDemoLogin))
	s.mux.HandleFunc("POST /api/v1/auth/logout", s.requireAuth(s.handleLogout))
	s.mux.HandleFunc("GET /api/v1/auth/me", s.requireAuth(s.handleMe))
	s.mux.HandleFunc("GET /api/v1/system/status", s.requireAuth(s.handleSystemStatus))

	// Workspaces & Global User Views (cross-workspace)
	s.mux.HandleFunc("GET /api/v1/workspaces", s.requireAuth(s.handleListWorkspaces))
	s.mux.HandleFunc("POST /api/v1/workspaces", s.requireAuth(s.handleCreateWorkspace))
	s.mux.HandleFunc("PUT /api/v1/workspaces/{workspaceId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleUpdateWorkspace))
	s.mux.HandleFunc("DELETE /api/v1/workspaces/{workspaceId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleDeleteWorkspace))
	s.mux.HandleFunc("GET /api/v1/accounts", s.requireAuth(s.handleListAllAccounts))
	s.mux.HandleFunc("GET /api/v1/tokens", s.requireAuth(s.handleListGlobalTokens))
	s.mux.HandleFunc("POST /api/v1/tokens", s.requireAuth(s.handleCreateGlobalToken))
	s.mux.HandleFunc("DELETE /api/v1/tokens/{tokenId}", s.requireAuth(s.handleRevokeGlobalToken))
	s.mux.HandleFunc("GET /api/v1/notifications/channels", s.requireAuth(s.handleListNotificationChannels))
	s.mux.HandleFunc("POST /api/v1/notifications/channels", s.requireAuth(s.handleCreateNotificationChannel))
	s.mux.HandleFunc("PUT /api/v1/notifications/channels/{channelId}", s.requireAuth(s.handleUpdateNotificationChannel))
	s.mux.HandleFunc("DELETE /api/v1/notifications/channels/{channelId}", s.requireAuth(s.handleDeleteNotificationChannel))
	s.mux.HandleFunc("POST /api/v1/notifications/channels/{channelId}/test", s.requireAuth(s.handleTestNotificationChannel))
	s.mux.HandleFunc("GET /api/v1/notifications/channels/{channelId}/deliveries", s.requireAuth(s.handleListNotificationDeliveries))
	s.mux.HandleFunc("GET /api/v1/connectors/fints/banks", s.requireAuth(s.handleFinTSBankDirectory))
	s.mux.HandleFunc("GET /api/v1/fx/rates", s.requireAuth(s.handleListFXRates))
	s.mux.HandleFunc("POST /api/v1/fx/refresh", s.requireAuth(s.handleRefreshFXRates))

	// Persons (workspace-scoped owner/household attribution)
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/persons", s.requireWorkspaceScope(auth.ScopeReadAccounts, s.handleListPersons))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/persons", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleCreatePerson))
	s.mux.HandleFunc("PUT /api/v1/workspaces/{workspaceId}/persons/{personId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleUpdatePerson))
	s.mux.HandleFunc("DELETE /api/v1/workspaces/{workspaceId}/persons/{personId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleDeletePerson))

	// Accounts, Merge & Cross-Workspace Move
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/accounts", s.requireWorkspaceScope(auth.ScopeReadAccounts, s.handleListAccounts))
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/accounts/merge-suggestions", s.requireWorkspaceScope(auth.ScopeReadAccounts, s.handleAccountMergeSuggestions))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/accounts/merge", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleMergeAccounts))
	s.mux.HandleFunc("PATCH /api/v1/workspaces/{workspaceId}/accounts/{accountId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handlePatchAccount))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/accounts/{accountId}/move", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleMoveAccount))

	// Transactions
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/transactions", s.requireWorkspaceScope(auth.ScopeReadTransactions, s.handleListTransactions))
	s.mux.HandleFunc("PATCH /api/v1/workspaces/{workspaceId}/transactions/{transactionId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handlePatchTransaction))

	// Categories
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/categories", s.requireWorkspaceScope(auth.ScopeReadTransactions, s.handleListCategories))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/categories", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleCreateCategory))

	// Rules
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/rules", s.requireWorkspaceScope(auth.ScopeReadRules, s.handleListRules))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/rules", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleCreateRule))
	s.mux.HandleFunc("PUT /api/v1/workspaces/{workspaceId}/rules/{ruleId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleUpdateRule))
	s.mux.HandleFunc("DELETE /api/v1/workspaces/{workspaceId}/rules/{ruleId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleDeleteRule))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/rules/apply", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleApplyRules))

	// Contracts
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/contracts", s.requireWorkspaceScope(auth.ScopeReadContracts, s.handleListContracts))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/contracts", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleCreateContract))
	s.mux.HandleFunc("PUT /api/v1/workspaces/{workspaceId}/contracts/{contractId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleUpdateContract))
	s.mux.HandleFunc("DELETE /api/v1/workspaces/{workspaceId}/contracts/{contractId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleDeleteContract))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/contracts/detect", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleDetectContracts))

	// Analytics & Net Worth
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/analytics/spending", s.requireWorkspaceScope(auth.ScopeReadAnalytics, s.handleSpendingSummary))
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/analytics/forecast", s.requireWorkspaceScope(auth.ScopeReadAnalytics, s.handleCashflowForecast))
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/analytics/price-increases", s.requireWorkspaceScope(auth.ScopeReadAnalytics, s.handlePriceIncreases))
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/analytics/cashflow", s.requireWorkspaceScope(auth.ScopeReadAnalytics, s.handleCashflowAnalytics))
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/analytics/net-worth", s.requireWorkspaceScope(auth.ScopeReadAnalytics, s.handleNetWorth))

	// Budgets
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/budgets", s.requireWorkspaceScope(auth.ScopeReadAnalytics, s.handleListBudgets))
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/budgets/status", s.requireWorkspaceScope(auth.ScopeReadAnalytics, s.handleBudgetStatus))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/budgets", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleCreateBudget))
	s.mux.HandleFunc("PUT /api/v1/workspaces/{workspaceId}/budgets/{budgetId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleUpdateBudget))
	s.mux.HandleFunc("DELETE /api/v1/workspaces/{workspaceId}/budgets/{budgetId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleDeleteBudget))

	// Investments / Portfolio (Depot)
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/securities", s.requireWorkspaceScope(auth.ScopeReadAccounts, s.handleListSecurities))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/securities", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleUpsertSecurity))
	s.mux.HandleFunc("DELETE /api/v1/workspaces/{workspaceId}/securities/{securityId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleDeleteSecurity))
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/holdings", s.requireWorkspaceScope(auth.ScopeReadAccounts, s.handleListHoldings))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/holdings", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleCreateHolding))
	s.mux.HandleFunc("PUT /api/v1/workspaces/{workspaceId}/holdings/{holdingId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleUpdateHolding))
	s.mux.HandleFunc("DELETE /api/v1/workspaces/{workspaceId}/holdings/{holdingId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleDeleteHolding))

	// Connections, Enable Banking Wizard, FinTS Read-Only & Sync (secrets encrypted at rest, never returned)
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/connections", s.requireWorkspaceScope(auth.ScopeReadConnections, s.handleListConnections))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/connections", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleCreateConnection))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/connections/fints", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleCreateFinTSConnection))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/connections/fints/{connectionId}/sync", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleFinTSSync))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/connections/fints/{connectionId}/tan-submit", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleFinTSTANSubmit))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/connections/enable-banking/generate-key", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleEnableBankingGenerateKey))
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/connections/enable-banking/apps", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleListEnableBankingApps))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/connections/enable-banking/apps", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleCreateEnableBankingApp))
	s.mux.HandleFunc("PUT /api/v1/workspaces/{workspaceId}/connections/enable-banking/apps/{appRef}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleUpdateEnableBankingApp))
	s.mux.HandleFunc("DELETE /api/v1/workspaces/{workspaceId}/connections/enable-banking/apps/{appRef}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleDeleteEnableBankingApp))
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/connections/enable-banking/aspsps", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleEnableBankingListASPSPs))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/connections/enable-banking/authorize", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleEnableBankingAuthorize))
	s.mux.HandleFunc("GET /api/v1/connections/enable-banking/callback", s.handleEnableBankingCallback)
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/connections/{connectionId}/move", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleMoveConnection))
	s.mux.HandleFunc("DELETE /api/v1/workspaces/{workspaceId}/connections/{connectionId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleDeleteConnection))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/connections/{connectionId}/sync", s.requireWorkspaceScope(auth.ScopeSyncTrigger, s.handleTriggerSync))
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/connections/{connectionId}/sync-runs", s.requireWorkspaceScope(auth.ScopeReadConnections, s.handleListSyncRuns))

	// File Imports (CSV, Finanzguru .xlsx & Portfolio CSV)
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/imports/csv", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleImportCSV))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/imports/finanzguru-xlsx", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleImportFinanzguruXLSX))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/imports/portfolio-csv", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleImportPortfolioCSV))

	// Zero Lock-In Data Exports & Backup Restore
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/export/transactions.csv", s.requireWorkspaceScope(auth.ScopeReadTransactions, s.handleExportTransactionsCSV))
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/export/backup.json", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleExportWorkspaceBackupJSON))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/import/backup.json", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleImportWorkspaceBackupJSON))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/notifications/digest", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleWorkspaceDigest))

	// Scoped API / MCP Token Management (admin only)
	s.mux.HandleFunc("GET /api/v1/workspaces/{workspaceId}/tokens", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleListTokens))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/tokens", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleCreateToken))
	s.mux.HandleFunc("DELETE /api/v1/workspaces/{workspaceId}/tokens/{tokenId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleRevokeToken))

	// Optional AI categorization suggestion (strictly PII-gated)
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/transactions/{transactionId}/suggest-category", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleSuggestCategory))
	s.mux.HandleFunc("POST /api/v1/workspaces/{workspaceId}/transactions/suggest-categories", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleSuggestCategoriesBatch))

	// Built-in Read-Only MCP Server
	if s.mcpSrv != nil {
		s.mux.Handle("/mcp", s.mcpSrv)
	}

	// Embedded Web UI / PWA (SPA fallback; never intercepts /api/*, /mcp, /healthz, /readyz)
	s.mux.HandleFunc("/", s.handleSPA)
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := s.authSvc.AuthenticateRequest(r.Context(), r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
	}
}

func (s *Server) requireWorkspaceScope(scope string, next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.PrincipalFromContext(r.Context())
		wsID := r.PathValue("workspaceId")
		if err := s.authSvc.AuthorizeWorkspace(r.Context(), p, wsID, scope); err != nil {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		next(w, r)
	})
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready", "driver": s.store.Driver()})
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email           string `json:"email"`
		Password        string `json:"password"`
		WorkspaceName   string `json:"workspace_name"`
		DefaultCurrency string `json:"default_currency"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	u, ws, err := s.authSvc.Register(r.Context(), req.Email, req.Password, req.WorkspaceName, req.DefaultCurrency)
	if err != nil {
		status := http.StatusBadRequest
		switch {
		case errors.Is(err, auth.ErrRegistrationDisabled):
			status = http.StatusForbidden
		case errors.Is(err, auth.ErrEmailExists):
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": u, "workspace": ws})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	u, cookie, err := s.authSvc.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	http.SetCookie(w, cookie)
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	raw := ""
	if c, err := r.Cookie(auth.SessionCookieName); err == nil {
		raw = c.Value
	}
	cleared, _ := s.authSvc.Logout(r.Context(), raw)
	http.SetCookie(w, cleared)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"kind":         p.Kind,
		"user_id":      p.UserID,
		"email":        p.Email,
		"role":         p.UserRole,
		"workspace_id": p.WorkspaceID,
		"scopes":       p.Scopes,
		"pii_mode":     p.PIIMode,
	})
}

func (s *Server) handleListWorkspaces(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	list, err := s.authSvc.ListAccessibleWorkspaces(r.Context(), p)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list workspaces")
		return
	}
	if list == nil {
		list = []domain.Workspace{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspaces": list})
}

func (s *Server) handleCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if p.Kind != "session" {
		writeError(w, http.StatusForbidden, "workspace creation requires user session")
		return
	}
	var req struct {
		Name            string `json:"name"`
		Kind            string `json:"kind"`
		DefaultCurrency string `json:"default_currency"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "workspace name is required")
		return
	}
	kind, err := domain.NormalizeWorkspaceKind(req.Kind)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cur := "EUR"
	if strings.TrimSpace(req.DefaultCurrency) != "" {
		cur, err = domain.NormalizeCurrency(req.DefaultCurrency)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	ws := &domain.Workspace{Name: strings.TrimSpace(req.Name), Kind: kind, DefaultCurrency: cur}
	if err := s.store.CreateWorkspace(r.Context(), ws, p.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create workspace")
		return
	}
	_ = s.store.SeedDefaultCategories(r.Context(), ws.ID)
	writeJSON(w, http.StatusCreated, ws)
}

func (s *Server) handleListAccounts(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	personID := strings.TrimSpace(r.URL.Query().Get("person_id"))
	accts, err := s.store.ListAccountsFiltered(r.Context(), wsID, personID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list accounts")
		return
	}
	if accts == nil {
		accts = []domain.Account{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": accts})
}

func (s *Server) handleListTransactions(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	q := r.URL.Query()
	filter := domain.TransactionFilter{
		WorkspaceID:             wsID,
		AccountID:               q.Get("account_id"),
		CategoryID:              q.Get("category_id"),
		ContractID:              q.Get("contract_id"),
		PersonID:                strings.TrimSpace(q.Get("person_id")),
		Search:                  q.Get("search"),
		Status:                  q.Get("status"),
		ExcludeInternalTransfer: q.Get("exclude_transfers") == "true",
		Limit:                   200,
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
	if v, err := strconv.Atoi(q.Get("limit")); err == nil && v > 0 {
		if v > 1000 {
			v = 1000
		}
		filter.Limit = v
	}
	if v, err := strconv.Atoi(q.Get("offset")); err == nil && v >= 0 {
		filter.Offset = v
	}

	total, err := s.store.CountTransactions(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to count transactions")
		return
	}
	txs, err := s.store.ListTransactions(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list transactions")
		return
	}
	if txs == nil {
		txs = []domain.Transaction{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"transactions": txs,
		"total":        total,
		"limit":        filter.Limit,
		"offset":       filter.Offset,
	})
}

func (s *Server) handlePatchTransaction(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	txID := r.PathValue("transactionId")
	var req struct {
		CategoryID         *string `json:"category_id"`
		ContractID         *string `json:"contract_id"`
		PersonID           *string `json:"person_id"`
		CounterpartyName   *string `json:"counterparty_name"`
		IsInternalTransfer *bool   `json:"is_internal_transfer"`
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
	if err := s.store.UpdateTransactionPatch(r.Context(), wsID, txID, store.TransactionPatch{
		CategoryID:         req.CategoryID,
		ContractID:         req.ContractID,
		PersonID:           req.PersonID,
		CounterpartyName:   req.CounterpartyName,
		IsInternalTransfer: req.IsInternalTransfer,
	}); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "transaction not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update transaction")
		return
	}
	updated, err := s.store.GetTransaction(r.Context(), wsID, txID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to reload transaction")
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleListCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := s.store.ListCategories(r.Context(), r.PathValue("workspaceId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list categories")
		return
	}
	if cats == nil {
		cats = []domain.Category{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": cats})
}

func (s *Server) handleCreateCategory(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name     string  `json:"name"`
		ParentID *string `json:"parent_id"`
		Icon     string  `json:"icon"`
		Color    string  `json:"color"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "category name is required")
		return
	}
	cat := &domain.Category{
		WorkspaceID: r.PathValue("workspaceId"),
		ParentID:    req.ParentID,
		Name:        strings.TrimSpace(req.Name),
		Icon:        req.Icon,
		Color:       req.Color,
	}
	if err := s.store.CreateCategory(r.Context(), cat); err != nil {
		writeError(w, http.StatusConflict, "failed to create category")
		return
	}
	writeJSON(w, http.StatusCreated, cat)
}

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	rules, err := s.store.ListRules(r.Context(), r.PathValue("workspaceId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list rules")
		return
	}
	if rules == nil {
		rules = []domain.Rule{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name            string          `json:"name"`
		Priority        int             `json:"priority"`
		Enabled         *bool           `json:"enabled"`
		MatchConditions json.RawMessage `json:"match_conditions"`
		Actions         json.RawMessage `json:"actions"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "rule name is required")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	rule := &domain.Rule{
		WorkspaceID:     r.PathValue("workspaceId"),
		Name:            strings.TrimSpace(req.Name),
		Priority:        req.Priority,
		Enabled:         enabled,
		MatchConditions: req.MatchConditions,
		Actions:         req.Actions,
	}
	if err := s.store.CreateRule(r.Context(), rule); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create rule")
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name            string          `json:"name"`
		Priority        int             `json:"priority"`
		Enabled         bool            `json:"enabled"`
		MatchConditions json.RawMessage `json:"match_conditions"`
		Actions         json.RawMessage `json:"actions"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rule := &domain.Rule{
		ID:              r.PathValue("ruleId"),
		WorkspaceID:     r.PathValue("workspaceId"),
		Name:            strings.TrimSpace(req.Name),
		Priority:        req.Priority,
		Enabled:         req.Enabled,
		MatchConditions: req.MatchConditions,
		Actions:         req.Actions,
	}
	if err := s.store.UpdateRule(r.Context(), rule); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "rule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update rule")
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteRule(r.Context(), r.PathValue("workspaceId"), r.PathValue("ruleId")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "rule not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete rule")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleApplyRules(w http.ResponseWriter, r *http.Request) {
	updated, err := intel.ApplyRulesToWorkspace(r.Context(), s.store, r.PathValue("workspaceId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to apply rules")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transactions_updated": updated})
}

func (s *Server) handleListContracts(w http.ResponseWriter, r *http.Request) {
	personID := strings.TrimSpace(r.URL.Query().Get("person_id"))
	list, err := s.store.ListContractsFiltered(r.Context(), r.PathValue("workspaceId"), personID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list contracts")
		return
	}
	if list == nil {
		list = []domain.Contract{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"contracts": list})
}

func (s *Server) handleCreateContract(w http.ResponseWriter, r *http.Request) {
	var c domain.Contract
	if err := decodeJSON(r, &c); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	c.WorkspaceID = r.PathValue("workspaceId")
	if strings.TrimSpace(c.Name) == "" || strings.TrimSpace(c.ProviderName) == "" {
		writeError(w, http.StatusBadRequest, "name and provider_name are required")
		return
	}
	if c.Currency != "" {
		cur, err := domain.NormalizeCurrency(c.Currency)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		c.Currency = cur
	}
	if c.PersonID != nil && strings.TrimSpace(*c.PersonID) != "" {
		if _, err := s.store.GetPerson(r.Context(), c.WorkspaceID, strings.TrimSpace(*c.PersonID)); err != nil {
			writeError(w, http.StatusBadRequest, "person_id does not belong to workspace")
			return
		}
	}
	if err := s.store.CreateContract(r.Context(), &c); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create contract")
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleUpdateContract(w http.ResponseWriter, r *http.Request) {
	var c domain.Contract
	if err := decodeJSON(r, &c); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	c.ID = r.PathValue("contractId")
	c.WorkspaceID = r.PathValue("workspaceId")
	if c.PersonID != nil && strings.TrimSpace(*c.PersonID) != "" {
		if _, err := s.store.GetPerson(r.Context(), c.WorkspaceID, strings.TrimSpace(*c.PersonID)); err != nil {
			writeError(w, http.StatusBadRequest, "person_id does not belong to workspace")
			return
		}
	}
	if err := s.store.UpdateContract(r.Context(), &c); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "contract not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update contract")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleDeleteContract(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteContract(r.Context(), r.PathValue("workspaceId"), r.PathValue("contractId")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "contract not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete contract")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleDetectContracts(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	txs, err := s.store.ListTransactions(r.Context(), domain.TransactionFilter{
		WorkspaceID:             wsID,
		ExcludeInternalTransfer: true,
		Unlimited:               true,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load transactions")
		return
	}
	existing, err := s.store.ListContracts(r.Context(), wsID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load contracts")
		return
	}
	existingProviders := make(map[string]bool, len(existing))
	for _, c := range existing {
		existingProviders[strings.ToLower(c.ProviderName)+"|"+c.Currency] = true
	}

	detected, alerts := intel.DetectRecurringContracts(wsID, txs)
	saved := make([]domain.Contract, 0, len(detected))
	for i := range detected {
		key := strings.ToLower(detected[i].ProviderName) + "|" + detected[i].Currency
		if !existingProviders[key] {
			if err := s.store.CreateContract(r.Context(), &detected[i]); err == nil {
				saved = append(saved, detected[i])
			}
		}
	}
	// Link matching unlinked transactions to their detected/existing contracts for clickable history.
	allContracts, _ := s.store.ListContracts(r.Context(), wsID)
	linkedTxs := 0
	for _, tx := range txs {
		if tx.ContractID != nil && *tx.ContractID != "" {
			continue
		}
		if cid := intel.MatchContractID(tx, allContracts); cid != "" {
			if err := s.store.UpdateTransactionPatch(r.Context(), wsID, tx.ID, store.TransactionPatch{ContractID: &cid}); err == nil {
				linkedTxs++
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"detected":            detected,
		"newly_saved":         saved,
		"price_increases":     alerts,
		"transactions_linked": linkedTxs,
	})
}

func (s *Server) handleSpendingSummary(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	filter := domain.TransactionFilter{
		WorkspaceID:             wsID,
		PersonID:                strings.TrimSpace(r.URL.Query().Get("person_id")),
		ExcludeInternalTransfer: true,
		Unlimited:               true,
	}
	if v := r.URL.Query().Get("from"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			filter.FromDate = &t
		}
	}
	if v := r.URL.Query().Get("to"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			end := t.Add(24*time.Hour - time.Nanosecond)
			filter.ToDate = &end
		}
	}
	txs, err := s.store.ListTransactions(r.Context(), filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to compute spending summary")
		return
	}
	cats, _ := s.store.ListCategories(r.Context(), wsID)
	summaries := intel.ComputeSpendingSummary(txs, cats)
	if summaries == nil {
		summaries = []intel.CurrencySummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"summaries": summaries})
}

func (s *Server) handleCashflowForecast(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	personID := strings.TrimSpace(r.URL.Query().Get("person_id"))
	horizon := 30
	if v, err := strconv.Atoi(r.URL.Query().Get("horizon_days")); err == nil && v > 0 {
		horizon = v
	}
	accts, err := s.store.ListAccountsFiltered(r.Context(), wsID, personID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load accounts")
		return
	}
	contracts, err := s.store.ListContractsFiltered(r.Context(), wsID, personID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load contracts")
		return
	}
	forecasts := intel.ComputeCashflowForecast(accts, contracts, time.Now().UTC(), horizon)
	if forecasts == nil {
		forecasts = []intel.CurrencyForecast{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"forecasts": forecasts,
	})
}

func (s *Server) handlePriceIncreases(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	personID := strings.TrimSpace(r.URL.Query().Get("person_id"))
	contracts, err := s.store.ListContractsFiltered(r.Context(), wsID, personID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load contracts")
		return
	}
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
	alerts := intel.DetectPriceIncreasesFromContracts(wsID, contracts, txs)
	if alerts == nil {
		alerts = []intel.PriceIncreaseAlert{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"alerts": alerts})
}

func (s *Server) handleListConnections(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListConnections(r.Context(), r.PathValue("workspaceId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list connections")
		return
	}
	if list == nil {
		list = []domain.Connection{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"connections": list})
}

func (s *Server) handleCreateConnection(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	var req struct {
		Provider string          `json:"provider"`
		Name     string          `json:"name"`
		Status   string          `json:"status"`
		Config   json.RawMessage `json:"config,omitempty"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Provider) == "" || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "provider and name are required")
		return
	}

	conn := &domain.Connection{
		WorkspaceID: wsID,
		Provider:    strings.TrimSpace(req.Provider),
		Name:        strings.TrimSpace(req.Name),
		Status:      req.Status,
	}
	if conn.Status == "" {
		conn.Status = "active"
	}
	if err := s.store.CreateConnection(r.Context(), conn); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create connection")
		return
	}
	if len(req.Config) > 0 {
		if s.vault == nil {
			writeError(w, http.StatusInternalServerError, "secret vault not configured")
			return
		}
		enc, err := s.vault.EncryptString(string(req.Config), connector.ConnectionAAD(wsID, conn.ID))
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to encrypt connection config")
			return
		}
		conn.EncryptedConfig = enc
		conn.HasConfig = true
		if err := s.store.UpdateConnection(r.Context(), conn); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to persist encrypted config")
			return
		}
	}
	writeJSON(w, http.StatusCreated, conn)
}

func (s *Server) handleDeleteConnection(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteConnection(r.Context(), r.PathValue("workspaceId"), r.PathValue("connectionId")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete connection")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTriggerSync(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	connID := r.PathValue("connectionId")
	run, err := s.syncSvc.SyncConnection(r.Context(), wsID, connID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "connection not found")
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{"sync_run": run, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) handleListSyncRuns(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	connID := r.PathValue("connectionId")
	if _, err := s.store.GetConnection(r.Context(), wsID, connID); err != nil {
		writeError(w, http.StatusNotFound, "connection not found")
		return
	}
	runs, err := s.store.ListSyncRuns(r.Context(), connID, 50)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list sync runs")
		return
	}
	if runs == nil {
		runs = []domain.SyncRun{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"sync_runs": runs})
}

func (s *Server) handleImportCSV(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 25<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read CSV payload")
		return
	}

	opts := importer.CSVOptions{
		AccountName:     r.URL.Query().Get("account_name"),
		AccountIBAN:     r.URL.Query().Get("account_iban"),
		DefaultCurrency: r.URL.Query().Get("currency"),
	}
	csvBytes := rawBody
	if strings.Contains(r.Header.Get("Content-Type"), "application/json") {
		var payload struct {
			CSV             string `json:"csv"`
			AccountName     string `json:"account_name"`
			AccountIBAN     string `json:"account_iban"`
			DefaultCurrency string `json:"currency"`
		}
		if err := json.Unmarshal(rawBody, &payload); err != nil {
			writeError(w, http.StatusBadRequest, "invalid JSON CSV import request")
			return
		}
		csvBytes = []byte(payload.CSV)
		opts.AccountName = payload.AccountName
		opts.AccountIBAN = payload.AccountIBAN
		opts.DefaultCurrency = payload.DefaultCurrency
	}

	res, err := importer.ParseCSV(bytes.NewReader(csvBytes), opts)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	conn := &domain.Connection{
		WorkspaceID: wsID,
		Provider:    "manual_import",
		Name:        "CSV Import",
		Status:      "active",
	}
	if err := s.store.CreateConnection(r.Context(), conn); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create import connection")
		return
	}
	added, updated, err := s.syncSvc.IngestResult(r.Context(), wsID, conn.ID, res)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = intel.ApplyRulesToWorkspace(r.Context(), s.store, wsID)
	writeJSON(w, http.StatusOK, map[string]any{
		"connection_id":        conn.ID,
		"transactions_added":   added,
		"transactions_updated": updated,
	})
}

func (s *Server) handleImportFinanzguruXLSX(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	rawBody, err := io.ReadAll(io.LimitReader(r.Body, 50<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read XLSX payload")
		return
	}
	parsed, err := importer.ParseFinanzguruXLSX(bytes.NewReader(rawBody), r.URL.Query().Get("currency"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	conn := &domain.Connection{
		WorkspaceID: wsID,
		Provider:    "manual_import",
		Name:        "Finanzguru XLSX Import",
		Status:      "active",
	}
	if err := s.store.CreateConnection(r.Context(), conn); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create import connection")
		return
	}
	added, updated, err := s.syncSvc.IngestResult(r.Context(), wsID, conn.ID, parsed.SyncResult)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = intel.ApplyRulesToWorkspace(r.Context(), s.store, wsID)
	writeJSON(w, http.StatusOK, map[string]any{
		"connection_id":        conn.ID,
		"accounts_imported":    len(parsed.SyncResult.Accounts),
		"transactions_added":   added,
		"transactions_updated": updated,
	})
}

func (s *Server) handleListTokens(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.ListAPITokens(r.Context(), r.PathValue("workspaceId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list tokens")
		return
	}
	if list == nil {
		list = []domain.APIToken{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": list})
}

func (s *Server) handleCreateToken(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	wsID := r.PathValue("workspaceId")
	var req struct {
		Name          string     `json:"name"`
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
	tok, raw, err := s.authSvc.CreateAPITokenMulti(r.Context(), p.UserID, wsID, req.WorkspaceIDs, req.AllWorkspaces, req.Name, req.Scopes, req.PIIMode, req.ExpiresAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Raw token is returned ONCE at creation time and never stored in plaintext.
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":     tok,
		"raw_token": raw,
	})
}

func (s *Server) handleRevokeToken(w http.ResponseWriter, r *http.Request) {
	if err := s.store.RevokeAPIToken(r.Context(), r.PathValue("workspaceId"), r.PathValue("tokenId")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "token not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to revoke token")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSuggestCategory(w http.ResponseWriter, r *http.Request) {
	if s.aiCli == nil || s.aiCli.Mode() == privacy.ModeDisabled {
		writeError(w, http.StatusServiceUnavailable, privacy.ErrAIDisabled.Error())
		return
	}
	wsID := r.PathValue("workspaceId")
	txID := r.PathValue("transactionId")
	txItem, err := s.store.GetTransaction(r.Context(), wsID, txID)
	if err != nil {
		writeError(w, http.StatusNotFound, "transaction not found")
		return
	}
	cats, _ := s.store.ListCategories(r.Context(), wsID)
	sugg, err := s.aiCli.SuggestCategory(r.Context(), *txItem, cats)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sugg)
}

func decodeJSON(r *http.Request, out any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return errors.New("invalid JSON request body")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
