package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/zLdR89/omerta/internal/ai"
	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/connector/importer"
	"github.com/zLdR89/omerta/internal/connector/openbankpay"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/fx"
	"github.com/zLdR89/omerta/internal/intel"
	"github.com/zLdR89/omerta/internal/mail"
	"github.com/zLdR89/omerta/internal/mcp"
	"github.com/zLdR89/omerta/internal/notify"
	"github.com/zLdR89/omerta/internal/privacy"
	"github.com/zLdR89/omerta/internal/store"
)

const maxNoteLength = 500

// Server wires all REST API endpoints, auth middleware, and the read-only MCP endpoint.
type Server struct {
	store           *store.Store
	vault           *crypto.Vault
	authSvc         *auth.Service
	syncSvc         *connector.SyncService
	ai              atomic.Pointer[aiState] // never nil
	aiEnv           *aiState                // applies while no settings are saved
	aiWrite         sync.Mutex
	mcpSrv          *mcp.Server
	notifier        *notify.Service
	fxSvc           *fx.Service
	logger          *slog.Logger
	mux             *http.ServeMux
	ebBaseURL       string
	ebHTTPClient    *http.Client
	ebRSAKeyBits    int
	fintsHTTPClient *http.Client
	portalSync      *openbankpay.Client
	frontendFS      fs.FS
	mobileWebETags  sync.Map // path -> ETag, see mobileWebETag
	sysInfo         SystemInfo
	authLimiter     *authRateLimiter
	inviteLimiter   *authRateLimiter
	resetLimiter    *authRateLimiter
	askLimiter      *authRateLimiter
	aiRuns          sync.Map // workspace id -> automatic run in progress
	mailer          mail.Sender
	publicURL       string
	oidc            *auth.OIDC
	oidcName        string
	oidcURL         string
	trustedProxies  []netip.Prefix
	routePatterns   []string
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
		store:         st,
		vault:         vault,
		authSvc:       authSvc,
		syncSvc:       syncSvc,
		mcpSrv:        mcpSrv,
		logger:        logger,
		mux:           http.NewServeMux(),
		authLimiter:   newAuthRateLimiter(defaultAuthRateLimit, defaultAuthRateWindow),
		inviteLimiter: newAuthRateLimiter(inviteAttemptLimit, defaultAuthRateWindow),
		resetLimiter:  newAuthRateLimiter(resetMailLimit, resetMailWindow),
		askLimiter:    newAuthRateLimiter(askLimit, defaultAuthRateWindow),
	}
	s.aiEnv = &aiState{cfg: ai.Config{Provider: ai.ProviderCompatible, PIIMode: privacy.ModeDisabled}, source: aiSourceNone}
	if aiCli != nil {
		s.aiEnv = &aiState{client: aiCli, cfg: aiCli.Config(), source: aiSourceEnv}
	}
	s.ai.Store(s.aiEnv)
	s.routes()
	return s
}

// SetEnableBankingClientOptions configures an optional Enable Banking API base URL
// and HTTP client (primarily for sandbox or mocked HTTP tests).
func (s *Server) SetEnableBankingClientOptions(baseURL string, httpClient *http.Client) {
	s.ebBaseURL = strings.TrimSpace(baseURL)
	s.ebHTTPClient = httpClient
}

// SetPortalSyncClient wires the optional local omerta-portal-sync sidecar client.
func (s *Server) SetPortalSyncClient(client *openbankpay.Client) {
	s.portalSync = client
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
	s.handle("GET /healthz", s.handleHealthz)
	s.handle("GET /readyz", s.handleReadyz)
	s.handle("GET /api/v1/auth/status", s.handleAuthStatus)

	// Local auth bootstrap endpoints (rate-limited against brute-force / Argon2id CPU exhaustion).
	s.handle("POST /api/v1/auth/register", s.rateLimitAuth(s.handleRegister))
	s.handle("POST /api/v1/auth/login", s.rateLimitAuth(s.handleLogin))
	s.handle("POST /api/v1/auth/demo-login", s.rateLimitAuth(s.handleDemoLogin))
	s.handle("GET /api/v1/auth/oidc/login", s.rateLimitAuth(s.handleOIDCLogin))
	s.handle("GET /api/v1/auth/oidc/callback", s.rateLimitAuth(s.handleOIDCCallback))
	s.handle("GET /api/v1/auth/me/oidc", s.requireAuth(s.handleOIDCStatus))
	s.handle("POST /api/v1/auth/me/oidc", s.requireAuth(s.handleOIDCConnect))
	s.handle("DELETE /api/v1/auth/me/oidc", s.requireAuth(s.handleOIDCDisconnect))
	s.handle("POST /api/v1/auth/logout", s.requireAuth(s.handleLogout))
	s.handle("GET /api/v1/auth/me", s.requireAuth(s.handleMe))
	s.handle("PATCH /api/v1/auth/me", s.requireAuth(s.handleUpdateMe))
	s.handle("POST /api/v1/auth/me/password", s.requireAuth(s.handleChangePassword))
	s.handle("GET /api/v1/auth/me/preferences", s.requireAuth(s.handleGetPreferences))
	s.handle("PUT /api/v1/auth/me/preferences", s.requireAuth(s.handlePutPreferences))
	s.handle("GET /api/v1/system/status", s.requireAuth(s.handleSystemStatus))

	// Invites: the secret travels only in request bodies (ADR-0012). Public, rate limited per
	// IP and per invite.
	s.handle("POST /api/v1/invites/lookup", s.rateLimitAuth(s.handleLookupInvite))
	s.handle("POST /api/v1/invites/accept", s.rateLimitAuth(s.handleAcceptInvite))
	s.handle("POST /api/v1/invites/pair", s.rateLimitAuth(s.handlePairInvite))
	s.handle("POST /api/v1/auth/password-reset", s.rateLimitAuth(s.handleRequestPasswordReset))
	s.handle("POST /api/v1/auth/password-reset/redeem", s.rateLimitAuth(s.handleRedeemPasswordReset))

	// Instance admin: users and server invites (no access to anyone's financial data)
	s.handle("GET /api/v1/admin/users", s.requireAdmin(userAny, s.handleListUsers))
	s.handle("PATCH /api/v1/admin/users/{userId}", s.requireAdmin(userCritical, s.handleUpdateUser))
	s.handle("DELETE /api/v1/admin/users/{userId}", s.requireAdmin(userCritical, s.handleDeleteUser))
	s.handle("POST /api/v1/admin/users/{userId}/reset-link", s.requireAdmin(userCritical, s.handleCreateResetLink))
	s.handle("POST /api/v1/admin/mail/test", s.requireAdmin(userAdmin, s.handleTestMail))
	s.handle("GET /api/v1/admin/ai", s.requireAdmin(userAny, s.handleGetAISettings))
	s.handle("PUT /api/v1/admin/ai", s.requireAdmin(userCritical, s.handlePutAISettings))
	s.handle("DELETE /api/v1/admin/ai", s.requireAdmin(userCritical, s.handleDeleteAISettings))
	s.handle("POST /api/v1/admin/ai/test", s.requireAdmin(userAdmin, s.handleTestAISettings))
	s.handle("POST /api/v1/admin/ai/models", s.requireAdmin(userAdmin, s.handleListAIModels))
	s.handle("GET /api/v1/admin/invites", s.requireAdmin(userAny, s.handleListServerInvites))
	s.handle("POST /api/v1/admin/invites", s.requireAdmin(userCritical, s.handleCreateServerInvite))
	s.handle("DELETE /api/v1/admin/invites/{inviteId}", s.requireAdmin(userAdmin, s.revokeInvite))

	// Mobile device pairing, per-device tokens, biometric admin elevation & audit log (ADR-0009)
	s.handle("POST /api/v1/devices/pair", s.rateLimitAuth(s.handleRedeemPairing))
	s.handle("POST /api/v1/devices/pairings", s.requireAuth(s.handleCreatePairing))
	s.handle("GET /api/v1/devices/pairings/{pairingId}", s.requireAuth(s.handleGetPairing))
	s.handle("GET /api/v1/devices", s.requireAuth(s.handleListDevices))
	s.handle("PATCH /api/v1/devices/{deviceId}", s.requireAuth(s.handleRenameDevice))
	s.handle("DELETE /api/v1/devices/{deviceId}", s.requireAuth(s.handleRevokeDevice))
	s.handle("PUT /api/v1/devices/current/key", s.rateLimitAuth(s.requireAuth(s.handleRegisterDeviceKey)))
	s.handle("POST /api/v1/devices/current/elevation/challenge", s.requireAuth(s.handleElevationChallenge))
	s.handle("POST /api/v1/devices/current/elevation", s.requireAuth(s.handleCompleteElevation))
	s.handle("DELETE /api/v1/devices/current/elevation", s.requireAuth(s.handleDropElevation))
	s.handle("GET /api/v1/audit-events", s.requireAuth(s.handleListAuditEvents))

	// Workspaces & Global User Views (cross-workspace)
	s.handle("GET /api/v1/workspaces", s.requireAuth(s.handleListWorkspaces))
	s.handle("POST /api/v1/workspaces", s.requireAuth(s.handleCreateWorkspace))
	s.handle("PUT /api/v1/workspaces/{workspaceId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleUpdateWorkspace))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleDeleteWorkspace))
	s.handle("GET /api/v1/workspaces/{workspaceId}/members", s.requireWorkspaceScope(auth.ScopeReadAccounts, s.handleListMembers))
	s.handle("PATCH /api/v1/workspaces/{workspaceId}/members/{userId}", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleUpdateMember))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}/members/{userId}", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleRemoveMember))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}/members/me", s.requireAuth(s.handleLeaveWorkspace))
	s.handle("GET /api/v1/workspaces/{workspaceId}/shares", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleListShares))
	s.handle("PATCH /api/v1/workspaces/{workspaceId}/shares/{shareId}", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleUpdateShare))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}/shares/{shareId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleDeleteShare))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}/shares/me", s.requireAuth(s.handleLeaveShare))
	s.handle("GET /api/v1/workspaces/{workspaceId}/invites", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleListInvites))
	s.handle("POST /api/v1/workspaces/{workspaceId}/invites", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleCreateInvite))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}/invites/{inviteId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleRevokeInvite))
	s.handle("GET /api/v1/workspaces/{workspaceId}/audit-events", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleListWorkspaceAudit))
	s.handle("GET /api/v1/accounts", s.requireAuth(s.handleListAllAccounts))
	s.handle("GET /api/v1/tokens", s.requireAuth(s.handleListGlobalTokens))
	s.handle("POST /api/v1/tokens", s.requireAuth(s.handleCreateGlobalToken))
	s.handle("DELETE /api/v1/tokens/{tokenId}", s.requireAuth(s.handleRevokeGlobalToken))
	s.handle("GET /api/v1/notifications/channels", s.requireAuth(s.handleListNotificationChannels))
	s.handle("POST /api/v1/notifications/channels", s.requireAuth(s.handleCreateNotificationChannel))
	s.handle("PUT /api/v1/notifications/channels/{channelId}", s.requireAuth(s.handleUpdateNotificationChannel))
	s.handle("DELETE /api/v1/notifications/channels/{channelId}", s.requireAuth(s.handleDeleteNotificationChannel))
	s.handle("POST /api/v1/notifications/channels/{channelId}/test", s.requireAuth(s.handleTestNotificationChannel))
	s.handle("GET /api/v1/notifications/channels/{channelId}/deliveries", s.requireAuth(s.handleListNotificationDeliveries))
	s.handle("GET /api/v1/connectors/fints/banks", s.requireAuth(s.handleFinTSBankDirectory))
	s.handle("GET /api/v1/bank-logos/{key}", s.requireAuth(s.handleBankLogo))
	s.handle("GET /api/v1/merchant-logos/{key}", s.requireAuth(s.handleMerchantLogo))
	s.handle("GET /api/v1/fx/rates", s.requireAuth(s.handleListFXRates))
	s.handle("POST /api/v1/fx/refresh", s.requireAuth(s.handleRefreshFXRates))

	// Persons (workspace-scoped owner/household attribution)
	s.handle("GET /api/v1/workspaces/{workspaceId}/persons", s.requireWorkspaceOrShare(auth.ScopeReadAccounts, s.handleListPersons))
	s.handle("POST /api/v1/workspaces/{workspaceId}/persons", s.requireWorkspaceScope(auth.ScopeWriteWorkspace, s.handleCreatePerson))
	s.handle("PUT /api/v1/workspaces/{workspaceId}/persons/{personId}", s.requireWorkspaceScope(auth.ScopeWriteWorkspace, s.handleUpdatePerson))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}/persons/{personId}", s.requireWorkspaceScope(auth.ScopeWriteWorkspace, s.handleDeletePerson))

	// Accounts, Merge & Cross-Workspace Move
	s.handle("GET /api/v1/workspaces/{workspaceId}/accounts", s.requireWorkspaceOrShare(auth.ScopeReadAccounts, s.handleListAccounts))
	s.handle("GET /api/v1/workspaces/{workspaceId}/accounts/merge-suggestions", s.requireWorkspaceScope(auth.ScopeReadAccounts, s.handleAccountMergeSuggestions))
	s.handle("POST /api/v1/workspaces/{workspaceId}/accounts/order", s.requireWorkspaceScope(auth.ScopeWriteWorkspace, s.handleReorderAccounts))
	s.handle("POST /api/v1/workspaces/{workspaceId}/accounts/merge", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleMergeAccounts))
	s.handle("PATCH /api/v1/workspaces/{workspaceId}/accounts/{accountId}", s.requireWorkspaceScope(auth.ScopeWriteWorkspace, s.handlePatchAccount))
	s.handle("POST /api/v1/workspaces/{workspaceId}/accounts/{accountId}/move", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleMoveAccount))
	s.handle("POST /api/v1/workspaces/{workspaceId}/accounts/{accountId}/move/preview", s.requireWorkspaceScope(auth.ScopeAdmin, s.handlePreviewMoveAccount))
	s.handle("POST /api/v1/workspaces/{workspaceId}/accounts/{accountId}/unlink", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleUnlinkAccount))

	// Transactions
	s.handle("GET /api/v1/workspaces/{workspaceId}/transactions", s.requireWorkspaceOrShare(auth.ScopeReadTransactions, s.handleListTransactions))
	s.handle("PATCH /api/v1/workspaces/{workspaceId}/transactions/{transactionId}", s.requireWorkspaceOrShare(auth.ScopeWriteTransactions, s.handlePatchTransaction))
	s.handle("POST /api/v1/workspaces/{workspaceId}/transactions/{transactionId}/duplicate", s.requireWorkspaceScope(auth.ScopeWriteTransactions, s.handleTransactionDuplicate))

	// Categories
	s.handle("GET /api/v1/workspaces/{workspaceId}/categories", s.requireWorkspaceOrShare(auth.ScopeReadTransactions, s.handleListCategories))
	s.handle("POST /api/v1/workspaces/{workspaceId}/categories", s.requireWorkspaceScope(auth.ScopeWriteTransactions, s.handleCreateCategory))

	// Rules
	s.handle("GET /api/v1/workspaces/{workspaceId}/rules", s.requireWorkspaceScope(auth.ScopeReadRules, s.handleListRules))
	s.handle("POST /api/v1/workspaces/{workspaceId}/rules", s.requireWorkspaceScope(auth.ScopeWriteRules, s.handleCreateRule))
	s.handle("PUT /api/v1/workspaces/{workspaceId}/rules/{ruleId}", s.requireWorkspaceScope(auth.ScopeWriteRules, s.handleUpdateRule))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}/rules/{ruleId}", s.requireWorkspaceScope(auth.ScopeWriteRules, s.handleDeleteRule))
	s.handle("POST /api/v1/workspaces/{workspaceId}/rules/apply", s.requireWorkspaceScope(auth.ScopeWriteRules, s.handleApplyRules))

	// Contracts
	s.handle("GET /api/v1/workspaces/{workspaceId}/contracts", s.requireWorkspaceOrShare(auth.ScopeReadContracts, s.handleListContracts))
	s.handle("POST /api/v1/workspaces/{workspaceId}/contracts", s.requireWorkspaceScope(auth.ScopeWriteWorkspace, s.handleCreateContract))
	s.handle("PUT /api/v1/workspaces/{workspaceId}/contracts/{contractId}", s.requireWorkspaceScope(auth.ScopeWriteWorkspace, s.handleUpdateContract))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}/contracts/{contractId}", s.requireWorkspaceScope(auth.ScopeWriteWorkspace, s.handleDeleteContract))
	s.handle("POST /api/v1/workspaces/{workspaceId}/contracts/detect", s.requireWorkspaceScope(auth.ScopeWriteWorkspace, s.handleDetectContracts))
	s.handle("POST /api/v1/workspaces/{workspaceId}/contracts/from-transactions", s.requireWorkspaceScope(auth.ScopeWriteWorkspace, s.handleContractFromTransactions))

	// Analytics & Net Worth
	s.handle("GET /api/v1/workspaces/{workspaceId}/analytics/spending", s.requireWorkspaceOrShare(auth.ScopeReadAnalytics, s.handleSpendingSummary))
	s.handle("GET /api/v1/workspaces/{workspaceId}/analytics/forecast", s.requireWorkspaceOrShare(auth.ScopeReadAnalytics, s.handleCashflowForecast))
	s.handle("GET /api/v1/workspaces/{workspaceId}/analytics/price-increases", s.requireWorkspaceOrShare(auth.ScopeReadAnalytics, s.handlePriceIncreases))
	s.handle("GET /api/v1/workspaces/{workspaceId}/analytics/cashflow", s.requireWorkspaceOrShare(auth.ScopeReadAnalytics, s.handleCashflowAnalytics))
	s.handle("GET /api/v1/workspaces/{workspaceId}/analytics/net-worth", s.requireWorkspaceOrShare(auth.ScopeReadAnalytics, s.handleNetWorth))

	// Combined views across workspaces and shares: signed-in people only, read only
	s.handle("GET /api/v1/views", s.viewUser(s.handleListViews))
	s.handle("POST /api/v1/views", s.viewUser(s.handleCreateView))
	s.handle("PUT /api/v1/views/{viewId}", s.viewUser(s.handleUpdateView))
	s.handle("DELETE /api/v1/views/{viewId}", s.viewUser(s.handleDeleteView))
	s.handle("GET /api/v1/views/{viewId}/summary", s.viewUser(s.handleViewSummary))
	s.handle("GET /api/v1/views/{viewId}/accounts", s.viewUser(s.handleViewAccounts))
	s.handle("GET /api/v1/views/{viewId}/transactions", s.viewUser(s.handleViewTransactions))
	s.handle("GET /api/v1/views/{viewId}/contracts", s.viewUser(s.handleViewContracts))
	s.handle("GET /api/v1/views/{viewId}/forecast", s.viewUser(s.handleViewForecast))
	s.handle("GET /api/v1/views/{viewId}/transfers", s.viewUser(s.handleViewTransfers))
	s.handle("PUT /api/v1/views/{viewId}/transfers", s.viewUser(s.handleDecideViewTransfer))

	// Budgets
	s.handle("GET /api/v1/workspaces/{workspaceId}/budgets", s.requireWorkspaceScope(auth.ScopeReadAnalytics, s.handleListBudgets))
	s.handle("GET /api/v1/workspaces/{workspaceId}/budgets/status", s.requireWorkspaceScope(auth.ScopeReadAnalytics, s.handleBudgetStatus))
	s.handle("POST /api/v1/workspaces/{workspaceId}/budgets", s.requireWorkspaceScope(auth.ScopeWriteBudgets, s.handleCreateBudget))
	s.handle("PUT /api/v1/workspaces/{workspaceId}/budgets/{budgetId}", s.requireWorkspaceScope(auth.ScopeWriteBudgets, s.handleUpdateBudget))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}/budgets/{budgetId}", s.requireWorkspaceScope(auth.ScopeWriteBudgets, s.handleDeleteBudget))

	// Investments / Portfolio (Depot)
	s.handle("GET /api/v1/workspaces/{workspaceId}/securities", s.requireWorkspaceScope(auth.ScopeReadAccounts, s.handleListSecurities))
	s.handle("POST /api/v1/workspaces/{workspaceId}/securities", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleUpsertSecurity))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}/securities/{securityId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleDeleteSecurity))
	s.handle("GET /api/v1/workspaces/{workspaceId}/holdings", s.requireWorkspaceScope(auth.ScopeReadAccounts, s.handleListHoldings))
	s.handle("POST /api/v1/workspaces/{workspaceId}/holdings", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleCreateHolding))
	s.handle("PUT /api/v1/workspaces/{workspaceId}/holdings/{holdingId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleUpdateHolding))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}/holdings/{holdingId}", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleDeleteHolding))

	// Connections, Enable Banking Wizard, FinTS Read-Only & Sync (secrets encrypted at rest, never returned)
	s.handle("GET /api/v1/workspaces/{workspaceId}/connections", s.requireWorkspaceScope(auth.ScopeReadConnections, s.handleListConnections))
	s.handle("POST /api/v1/workspaces/{workspaceId}/connections", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleCreateConnection))
	s.handle("POST /api/v1/workspaces/{workspaceId}/connections/fints", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleCreateFinTSConnection))
	s.handle("POST /api/v1/workspaces/{workspaceId}/connections/fints/{connectionId}/sync", s.requireWorkspaceScope(auth.ScopeSyncTrigger, s.handleFinTSSync))
	s.handle("POST /api/v1/workspaces/{workspaceId}/connections/fints/{connectionId}/tan-submit", s.requireWorkspaceScope(auth.ScopeSyncTrigger, s.handleFinTSTANSubmit))
	s.handle("POST /api/v1/workspaces/{workspaceId}/connections/enable-banking/generate-key", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleEnableBankingGenerateKey))
	s.handle("GET /api/v1/workspaces/{workspaceId}/connections/enable-banking/apps", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleListEnableBankingApps))
	s.handle("POST /api/v1/workspaces/{workspaceId}/connections/enable-banking/apps", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleCreateEnableBankingApp))
	s.handle("PUT /api/v1/workspaces/{workspaceId}/connections/enable-banking/apps/{appRef}", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleUpdateEnableBankingApp))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}/connections/enable-banking/apps/{appRef}", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleDeleteEnableBankingApp))
	s.handle("GET /api/v1/workspaces/{workspaceId}/connections/enable-banking/aspsps", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleEnableBankingListASPSPs))
	s.handle("POST /api/v1/workspaces/{workspaceId}/connections/enable-banking/authorize", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleEnableBankingAuthorize))
	s.handle("GET /api/v1/connections/enable-banking/callback", s.handleEnableBankingCallback)
	s.handle("POST /api/v1/workspaces/{workspaceId}/connections/enable-banking/complete", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleEnableBankingComplete))
	s.handle("POST /api/v1/workspaces/{workspaceId}/connections/{connectionId}/move", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleMoveConnection))
	s.handle("POST /api/v1/workspaces/{workspaceId}/connections/{connectionId}/move/preview", s.requireWorkspaceScope(auth.ScopeAdmin, s.handlePreviewMoveConnection))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}/connections/{connectionId}", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleDeleteConnection))
	s.handle("POST /api/v1/workspaces/{workspaceId}/connections/{connectionId}/sync", s.requireWorkspaceScope(auth.ScopeSyncTrigger, s.handleTriggerSync))
	s.handle("GET /api/v1/workspaces/{workspaceId}/connections/{connectionId}/sync-runs", s.requireWorkspaceScope(auth.ScopeReadConnections, s.handleListSyncRuns))

	// File Imports (CSV, Finanzguru .xlsx & Portfolio CSV)
	s.handle("POST /api/v1/workspaces/{workspaceId}/imports/csv", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleImportCSV))
	s.handle("POST /api/v1/workspaces/{workspaceId}/imports/finanzguru-xlsx", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleImportFinanzguruXLSX))
	s.handle("POST /api/v1/workspaces/{workspaceId}/imports/portfolio-csv", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleImportPortfolioCSV))
	s.handle("POST /api/v1/workspaces/{workspaceId}/imports/openbankpay-json", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleImportOpenbankPayJSON))
	s.handle("GET /api/v1/workspaces/{workspaceId}/connections/openbankpay/status", s.requireWorkspaceScope(auth.ScopeSyncTrigger, s.handleOpenbankPayStatus))
	s.handle("POST /api/v1/workspaces/{workspaceId}/connections/openbankpay/configure", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleConfigureOpenbankPay))
	s.handle("POST /api/v1/workspaces/{workspaceId}/connections/openbankpay/sync", s.requireWorkspaceScope(auth.ScopeSyncTrigger, s.handleSyncOpenbankPay))
	s.handle("POST /api/v1/workspaces/{workspaceId}/connections/openbankpay/2fa", s.requireWorkspaceScope(auth.ScopeSyncTrigger, s.handleSubmitOpenbankPay2FA))

	// Zero Lock-In Data Exports & Backup Restore
	s.handle("GET /api/v1/workspaces/{workspaceId}/export/transactions.csv", s.requireWorkspaceScope(auth.ScopeReadTransactions, s.ownerOnly(s.handleExportTransactionsCSV)))
	s.handle("GET /api/v1/workspaces/{workspaceId}/export/backup.json", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleExportWorkspaceBackupJSON))
	s.handle("POST /api/v1/workspaces/{workspaceId}/import/backup.json", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleImportWorkspaceBackupJSON))
	s.handle("POST /api/v1/workspaces/{workspaceId}/notifications/digest", s.requireWorkspaceScope(auth.ScopeReadAnalytics, s.handleWorkspaceDigest))

	// Scoped API / MCP Token Management (admin only)
	s.handle("GET /api/v1/workspaces/{workspaceId}/tokens", s.requireWorkspaceScope(auth.ScopeAdmin, s.handleListTokens))
	s.handle("POST /api/v1/workspaces/{workspaceId}/tokens", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleCreateToken))
	s.handle("DELETE /api/v1/workspaces/{workspaceId}/tokens/{tokenId}", s.requireWorkspaceScope(auth.ScopeAdminCritical, s.handleRevokeToken))

	// Optional AI categorization suggestion (strictly PII-gated)
	s.handle("POST /api/v1/workspaces/{workspaceId}/transactions/{transactionId}/suggest-category", s.requireWorkspaceScope(auth.ScopeWriteTransactions, s.handleSuggestCategory))
	s.handle("GET /api/v1/workspaces/{workspaceId}/merchants/uncategorized", s.requireWorkspaceScope(auth.ScopeReadTransactions, s.handleListOpenMerchants))
	s.handle("POST /api/v1/workspaces/{workspaceId}/merchants/suggest-categories", s.requireWorkspaceScope(auth.ScopeWriteTransactions, s.handleSuggestMerchantCategories))
	s.handle("POST /api/v1/workspaces/{workspaceId}/ask", s.requireWorkspaceScope(auth.ScopeReadTransactions, s.handleAsk))
	s.handle("POST /api/v1/workspaces/{workspaceId}/transactions/suggest-categories", s.requireWorkspaceScope(auth.ScopeWriteTransactions, s.handleSuggestCategoriesBatch))

	// Built-in Read-Only MCP Server
	if s.mcpSrv != nil {
		s.mux.Handle("/mcp", s.mcpSrv)
	}

	// Embedded Web UI / PWA (SPA fallback; never intercepts /api/*, /mcp, /healthz, /readyz)
	s.mux.HandleFunc("/", s.handleSPA) // not an API route
}

// handle registers an API route and records its pattern for the OpenAPI <-> routes contract test.
func (s *Server) handle(pattern string, h http.HandlerFunc) {
	s.routePatterns = append(s.routePatterns, pattern)
	s.mux.HandleFunc(pattern, h)
}

// RoutePatterns returns all registered "METHOD /path" API route patterns.
func (s *Server) RoutePatterns() []string {
	return append([]string(nil), s.routePatterns...)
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
	return s.requireWorkspace(scope, false, next)
}

// ownerOnly narrows a read route to owners while keeping its token scope: exports take data
// out of Omerta, but existing read-only tokens of an owner may still fetch them.
func (s *Server) ownerOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.PrincipalFromContext(r.Context())
		m, err := s.store.GetWorkspaceMembership(r.Context(), r.PathValue("workspaceId"), p.UserID)
		if err != nil || m.Role != domain.RoleOwner {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		next(w, r)
	}
}

// requireWorkspaceOrShare also lets the recipient of an account share in. It is the
// allowlist of ADR-0012: every other workspace route refuses shares. The request context
// then carries an account scope which the store applies to each query, and every route
// using this needs a case in TestShareLeaks.
func (s *Server) requireWorkspaceOrShare(scope string, next http.HandlerFunc) http.HandlerFunc {
	return s.requireWorkspace(scope, true, next)
}

func (s *Server) requireWorkspace(scope string, shareable bool, next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		p, _ := auth.PrincipalFromContext(r.Context())
		wsID := r.PathValue("workspaceId")
		if err := s.authSvc.AuthorizeWorkspace(r.Context(), p, wsID, scope); err != nil {
			if errors.Is(err, auth.ErrElevationRequired) {
				writeError(w, http.StatusForbidden, elevationRequiredMsg)
				return
			}
			if shareable {
				if sc := s.shareScope(r.Context(), p, wsID, scope); sc != nil {
					next(w, r.WithContext(store.WithAccountScope(r.Context(), sc)))
					return
				}
			}
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
		if auth.IsAdminScope(scope) || scope == auth.ScopeWriteWorkspace {
			s.auditAdminAction(r, p, wsID)
		}
		next(w, r)
	})
}

// shareScope returns what an account share lets the user see of a workspace, or nil.
// Members never get here with a share: their role decides alone. API/MCP tokens never use
// shares, and a share without editable accounts cannot write.
func (s *Server) shareScope(ctx context.Context, p *auth.Principal, wsID, scope string) *store.AccountScope {
	if !p.IsUser() {
		return nil
	}
	if _, err := s.store.GetWorkspaceMembership(ctx, wsID, p.UserID); err == nil {
		return nil
	}
	sc, err := s.store.ShareScope(ctx, wsID, p.UserID)
	if err != nil || (!auth.IsReadScope(scope) && len(sc.Edit) == 0) {
		return nil
	}
	return sc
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
		DisplayName     string `json:"display_name"`
		WorkspaceName   string `json:"workspace_name"`
		DefaultCurrency string `json:"default_currency"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	u, ws, err := s.authSvc.RegisterAccount(r.Context(), auth.NewAccount{
		Email: req.Email, Password: req.Password, DisplayName: req.DisplayName,
		WorkspaceName: req.WorkspaceName, DefaultCurrency: req.DefaultCurrency,
	})
	if err != nil {
		s.writeAuthError(w, err, "failed to register")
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
		s.writeAuthError(w, err, "failed to sign in")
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
		"kind":           p.Kind,
		"user_id":        p.UserID,
		"email":          p.Email,
		"role":           p.UserRole,
		"display_name":   p.DisplayName,
		"workspace_id":   p.WorkspaceID,
		"scopes":         p.Scopes,
		"pii_mode":       p.PIIMode,
		"device_id":      p.DeviceID,
		"elevated_until": p.ElevatedUntil,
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
	shared := []domain.SharedEntry{}
	if p.IsUser() {
		if shared, err = s.store.ListSharedEntries(r.Context(), p.UserID); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to list shared accounts")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspaces": list, "shared": shared})
}

func (s *Server) handleCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	p, _ := auth.PrincipalFromContext(r.Context())
	if !s.allowUserPrincipal(w, r, p, userAdmin) {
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
	ws.Role = domain.RoleOwner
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
		Flow:                    q.Get("flow"),
		IncludeDuplicates:       q.Get("duplicates") == "include",
		OnlyDuplicates:          q.Get("duplicates") == "only",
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
		Note               *string `json:"note"`
		IsInternalTransfer *bool   `json:"is_internal_transfer"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Note != nil && utf8.RuneCountInString(*req.Note) > maxNoteLength {
		writeError(w, http.StatusBadRequest, "note must be at most 500 characters")
		return
	}
	if sc := store.AccountScopeFrom(r.Context()); sc != nil {
		// An editing share covers category, note and the transfer flag, nothing else.
		if req.ContractID != nil || req.PersonID != nil || req.CounterpartyName != nil {
			writeError(w, http.StatusForbidden, "shared accounts only allow changing category, note and transfer flag")
			return
		}
		acct, err := s.store.PrimaryAccountOfTransaction(r.Context(), wsID, txID)
		if err != nil {
			writeError(w, http.StatusNotFound, "transaction not found")
			return
		}
		if !sc.Edit[acct] {
			writeError(w, http.StatusForbidden, "forbidden")
			return
		}
	}
	if req.CategoryID != nil && strings.TrimSpace(*req.CategoryID) != "" {
		if ok, err := s.store.CategoryInWorkspace(r.Context(), wsID, strings.TrimSpace(*req.CategoryID)); err != nil || !ok {
			writeError(w, http.StatusBadRequest, "category_id does not belong to workspace")
			return
		}
	}
	if req.ContractID != nil && strings.TrimSpace(*req.ContractID) != "" {
		if _, err := s.store.GetContract(r.Context(), wsID, strings.TrimSpace(*req.ContractID)); err != nil {
			writeError(w, http.StatusBadRequest, "contract_id does not belong to workspace")
			return
		}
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
		Note:               req.Note,
		IsInternalTransfer: req.IsInternalTransfer,
	}); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "transaction not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update transaction")
		return
	}
	// The choice also counts for other bookings of the merchant. Not from an account share: its
	// recipient must not change bookings of accounts they cannot see.
	if req.CategoryID != nil && store.AccountScopeFrom(r.Context()) == nil {
		if _, err := intel.ApplyMerchantMemory(r.Context(), s.store, wsID); err != nil {
			s.logger.Warn("apply merchant categories", "error", err)
		}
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
	if !s.checkRefs(w, r, r.PathValue("workspaceId"), workspaceRefs{category: req.ParentID}) {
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
	if !s.checkRuleRefs(w, r, r.PathValue("workspaceId"), req.MatchConditions, req.Actions) {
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
	if !s.checkRuleRefs(w, r, r.PathValue("workspaceId"), req.MatchConditions, req.Actions) {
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
	updated, err := intel.Categorize(r.Context(), s.store, r.PathValue("workspaceId"))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to apply rules")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"transactions_updated": updated})
}

// contractsOfPerson lists the workspace's contracts, for one person when personID is set.
func (s *Server) contractsOfPerson(ctx context.Context, wsID, personID string) ([]domain.Contract, error) {
	contracts, err := s.store.ListContracts(ctx, wsID)
	if err != nil || personID == "" {
		return contracts, err
	}
	accounts, err := s.store.ListAccountsWithLinked(ctx, wsID)
	if err != nil {
		return nil, err
	}
	txs, err := s.store.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: wsID, Unlimited: true})
	if err != nil {
		return nil, err
	}
	return intel.ContractsOfPerson(contracts, accounts, txs, personID), nil
}

func (s *Server) handleListContracts(w http.ResponseWriter, r *http.Request) {
	personID := strings.TrimSpace(r.URL.Query().Get("person_id"))
	list, err := s.contractsOfPerson(r.Context(), r.PathValue("workspaceId"), personID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list contracts")
		return
	}
	if list == nil {
		list = []domain.Contract{}
	}
	now := time.Now().UTC()
	for i := range list {
		list[i].Lapsed = intel.ContractLapsed(list[i], now)
	}
	writeJSON(w, http.StatusOK, map[string]any{"contracts": list})
}

func (s *Server) handleCreateContract(w http.ResponseWriter, r *http.Request) {
	var c domain.Contract
	if err := decodeJSON(r, &c); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	c.ID, c.CreatedAt = "", time.Time{} // both are the server's to choose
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
	if !s.checkRefs(w, r, c.WorkspaceID, workspaceRefs{category: c.CategoryID, person: c.PersonID}) {
		return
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
	if prev, err := s.store.GetContract(r.Context(), c.WorkspaceID, c.ID); err == nil {
		if strings.TrimSpace(c.Name) == "" {
			// Status-only update (e.g. dismissing or pausing from a forecast row): preserve existing fields.
			status := c.Status
			c = *prev
			if strings.TrimSpace(status) != "" {
				c.Status = strings.TrimSpace(status)
			}
		} else if c.Kind == "" {
			// Older clients send the contract without its kind; keep what is stored.
			c.Kind = prev.Kind
		}
	}
	if !s.checkRefs(w, r, c.WorkspaceID, workspaceRefs{category: c.CategoryID, person: c.PersonID}) {
		return
	}
	if err := s.store.UpdateContract(r.Context(), &c); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "contract not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to update contract")
		return
	}
	c.Lapsed = intel.ContractLapsed(c, time.Now().UTC())
	writeJSON(w, http.StatusOK, c)
}

// handleContractFromTransactions creates a contract from bookings the user picked
// (interval from their gaps) and links those bookings to it.
func (s *Server) handleContractFromTransactions(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("workspaceId")
	var req struct {
		TransactionIDs []string `json:"transaction_ids"`
		Name           string   `json:"name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.TransactionIDs) == 0 || len(req.TransactionIDs) > 200 {
		writeError(w, http.StatusBadRequest, "transaction_ids must list 1 to 200 transactions")
		return
	}
	txs := make([]domain.Transaction, 0, len(req.TransactionIDs))
	seen := map[string]bool{}
	for _, id := range req.TransactionIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		tx, err := s.store.GetTransaction(r.Context(), wsID, id)
		if err != nil {
			writeError(w, http.StatusBadRequest, "transaction not found in workspace")
			return
		}
		txs = append(txs, *tx)
	}
	c, err := intel.InferContract(wsID, txs)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if n := strings.TrimSpace(req.Name); n != "" {
		if len([]rune(n)) > 80 {
			n = string([]rune(n)[:80])
		}
		c.Name = n
	}
	if err := s.store.CreateContract(r.Context(), &c); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create contract")
		return
	}
	for _, tx := range txs {
		cid := c.ID
		if err := s.store.UpdateTransactionPatch(r.Context(), wsID, tx.ID, store.TransactionPatch{ContractID: &cid}); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to link transactions")
			return
		}
	}
	c.Lapsed = intel.ContractLapsed(c, time.Now().UTC())
	writeJSON(w, http.StatusCreated, map[string]any{"contract": c, "transactions_linked": len(txs)})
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
	contractKey := func(c domain.Contract) string {
		kind := c.Kind
		if kind == "" {
			kind = domain.ContractKindExpense
		}
		return strings.ToLower(c.ProviderName) + "|" + c.Currency + "|" + kind
	}
	existingByKey := make(map[string]domain.Contract, len(existing))
	for _, c := range existing {
		existingByKey[contractKey(c)] = c
	}

	detected, alerts := intel.DetectRecurringContracts(wsID, txs)
	saved := make([]domain.Contract, 0, len(detected))
	refreshed := 0
	for i := range detected {
		prev, ok := existingByKey[contractKey(detected[i])]
		if !ok {
			if err := s.store.CreateContract(r.Context(), &detected[i]); err == nil {
				saved = append(saved, detected[i])
			}
			continue
		}
		if prev.Status == "dismissed" {
			continue
		}
		// Keep known contracts current: the next due date moves with new bookings;
		// amount and interval follow the bookings unless the user set them.
		changed := false
		if detected[i].NextDueDate != nil && (prev.NextDueDate == nil || detected[i].NextDueDate.After(*prev.NextDueDate)) {
			prev.NextDueDate = detected[i].NextDueDate
			changed = true
		}
		if prev.DetectionSource == "heuristic" {
			if prev.AmountMinor != detected[i].AmountMinor {
				old := prev.AmountMinor
				prev.PreviousAmountMinor = &old
				prev.AmountMinor = detected[i].AmountMinor
				changed = true
			}
			if prev.Interval != detected[i].Interval || prev.IntervalDays != detected[i].IntervalDays {
				prev.Interval, prev.IntervalDays = detected[i].Interval, detected[i].IntervalDays
				changed = true
			}
			if prev.ConfidenceScore != detected[i].ConfidenceScore {
				prev.ConfidenceScore = detected[i].ConfidenceScore
				changed = true
			}
		}
		if changed {
			if err := s.store.UpdateContract(r.Context(), &prev); err == nil {
				refreshed++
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
		"refreshed":           refreshed,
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
	contracts, err := s.contractsOfPerson(r.Context(), wsID, personID)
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
	contracts, err := s.contractsOfPerson(r.Context(), wsID, personID)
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
	if conn, err := s.store.GetConnection(r.Context(), wsID, connID); err == nil && conn.Provider == openbankPayProviderName && s.portalSync == nil {
		writeError(w, http.StatusBadRequest, "Openbank Pay connections sync interactively via the portal capture flow (or enable OMERTA_PORTAL_SYNC_URL)")
		return
	}
	if !s.allowManualSync(w, r, connID) {
		return
	}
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

// allowManualSync holds a manual sync back once the connection's daily bank budget is used
// up, however many members start one. The demo has no bank behind it.
func (s *Server) allowManualSync(w http.ResponseWriter, r *http.Request, connID string) bool {
	if s.sysInfo.DemoMode {
		return true
	}
	runs, err := s.store.ListSyncRuns(r.Context(), connID, 20)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to check the sync budget")
		return false
	}
	now := time.Now().UTC()
	ok, next := connector.ManualSyncAllowed(runs, now)
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(next.Sub(now).Seconds()))))
		writeError(w, http.StatusTooManyRequests, "this bank connection was synced as often as the bank allows per day; next sync possible at "+next.Format(time.RFC3339))
	}
	return ok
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

	conn, err := s.importConnection(r.Context(), wsID, "CSV Import")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create import connection")
		return
	}
	added, updated, err := s.syncSvc.IngestResult(r.Context(), wsID, conn.ID, res)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = intel.Categorize(r.Context(), s.store, wsID)
	s.SuggestAfterSync(wsID)
	writeJSON(w, http.StatusOK, map[string]any{
		"connection_id":        conn.ID,
		"transactions_added":   added,
		"transactions_updated": updated,
	})
}

// importConnection returns the workspace's import source of that name, creating it on the
// first import. Every later import of the same kind lands in the same source, so its
// accounts are found again instead of being created twice.
func (s *Server) importConnection(ctx context.Context, wsID, name string) (*domain.Connection, error) {
	if conn, err := s.findImportConnection(ctx, wsID, name); conn != nil || err != nil {
		return conn, err
	}
	conn := &domain.Connection{WorkspaceID: wsID, Provider: "manual_import", Name: name, Status: "active"}
	if err := s.store.CreateConnection(ctx, conn); err != nil {
		return nil, err
	}
	return conn, nil
}

func (s *Server) findImportConnection(ctx context.Context, wsID, name string) (*domain.Connection, error) {
	conns, err := s.store.ListConnections(ctx, wsID)
	if err != nil {
		return nil, err
	}
	for i := range conns {
		if conns[i].Provider == "manual_import" && conns[i].Name == name {
			return &conns[i], nil
		}
	}
	return nil, nil
}

const finanzguruImport = "Finanzguru XLSX Import"

// finanzguruImportedElsewhere returns the workspace of the caller whose Finanzguru import already
// holds accounts of the file, or nil. Accounts this workspace imported before are fine, wherever
// they are now.
func (s *Server) finanzguruImportedElsewhere(ctx context.Context, wsID string, own *domain.Connection, res *connector.SyncResult) (*domain.Workspace, error) {
	if own != nil {
		if id, err := s.syncSvc.ImportOwner(ctx, res, []string{own.ID}); err != nil || id != "" {
			return nil, err
		}
	}
	p, _ := auth.PrincipalFromContext(ctx)
	if p == nil {
		return nil, nil
	}
	list, err := s.store.ListWorkspacesForUser(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].ID == wsID {
			continue
		}
		conn, err := s.findImportConnection(ctx, list[i].ID, finanzguruImport)
		if err != nil {
			return nil, err
		}
		if conn == nil {
			continue
		}
		if id, err := s.syncSvc.ImportOwner(ctx, res, []string{conn.ID}); err != nil {
			return nil, err
		} else if id != "" {
			return &list[i], nil
		}
	}
	return nil, nil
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

	known, err := s.findImportConnection(r.Context(), wsID, finanzguruImport)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load import source")
		return
	}
	elsewhere, err := s.finanzguruImportedElsewhere(r.Context(), wsID, known, parsed.SyncResult)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to compare with earlier imports")
		return
	}
	if elsewhere != nil {
		writeError(w, http.StatusConflict, fmt.Sprintf("accounts of this file were already imported in workspace %q: import it there, otherwise all bookings would exist twice", elsewhere.Name))
		return
	}
	if r.URL.Query().Get("dry_run") == "true" {
		connID := ""
		if known != nil {
			connID = known.ID
		}
		preview, err := s.syncSvc.PreviewImport(r.Context(), wsID, connID, parsed.SyncResult)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to preview the import")
			return
		}
		writeJSON(w, http.StatusOK, preview)
		return
	}

	conn, err := s.importConnection(r.Context(), wsID, finanzguruImport)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create import connection")
		return
	}
	added, updated, err := s.syncSvc.IngestResult(r.Context(), wsID, conn.ID, parsed.SyncResult)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, _ = intel.Categorize(r.Context(), s.store, wsID)
	s.SuggestAfterSync(wsID)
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
	aiNow, ok := s.aiFor(w, r, aiCategories)
	if !ok {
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
	people, ok := s.peopleFor(w, r)
	if !ok {
		return
	}
	sugg, err := aiNow.client.SuggestCategory(r.Context(), *txItem, cats, people)
	if err != nil {
		s.writeAIFailure(w, err)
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
