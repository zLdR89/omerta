package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

const (
	SessionCookieName = "omerta_session"
	tokenPrefix       = "omrt_"
)

var (
	ErrUnauthorized         = errors.New("unauthorized")
	ErrForbidden            = errors.New("forbidden")
	ErrInvalidCreds         = errors.New("invalid email or password")
	ErrEmailExists          = errors.New("email already registered")
	ErrRegistrationDisabled = errors.New("registration is disabled")
	ErrTokenRevoked         = errors.New("token has been revoked")
	ErrTokenExpired         = errors.New("token has expired")
	ErrSessionExpired       = errors.New("session has expired")
	// ErrElevationRequired is returned when a paired device calls an admin route without an active elevation.
	ErrElevationRequired = errors.New("elevation_required")
)

// Principal represents an authenticated caller (either cookie session or scoped API token).
type Principal struct {
	Kind          string // "session" or "token"
	UserID        string
	Email         string
	UserRole      string
	WorkspaceID   string     // primary workspace for API tokens
	WorkspaceIDs  []string   // optional multi-workspace allowlist for API tokens
	AllWorkspaces bool       // optional access to all user-owned workspaces for API tokens
	TokenID       string     // non-empty for API tokens
	Scopes        []string   // populated for API tokens and devices
	PIIMode       string     // "strict", "balanced", "full"
	DeviceID      string     // non-empty for paired mobile devices
	ElevatedUntil *time.Time // admin elevation window of a device
}

// IsUser reports whether the principal acts as the user directly (browser session or paired
// device) rather than as a delegated API/MCP token.
func (p *Principal) IsUser() bool {
	return p != nil && (p.Kind == "session" || p.Kind == "device")
}

// Elevated reports whether a device principal holds an unexpired admin elevation.
func (p *Principal) Elevated(now time.Time) bool {
	return p != nil && p.Kind == "device" && p.ElevatedUntil != nil && now.Before(*p.ElevatedUntil)
}

type principalCtxKey struct{}

// WithPrincipal attaches a Principal to a request context.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalCtxKey{}, p)
}

// PrincipalFromContext extracts the authenticated Principal from context.
func PrincipalFromContext(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(principalCtxKey{}).(*Principal)
	return p, ok && p != nil
}

// Service handles local user authentication, sessions, workspace RBAC, and scoped API/MCP tokens.
type Service struct {
	store               *store.Store
	cookieSecure        bool
	sessionTTL          time.Duration
	disableRegistration bool
}

// SetDisableRegistration locks public registration once at least one user exists.
func (s *Service) SetDisableRegistration(disabled bool) {
	s.disableRegistration = disabled
}

// RegistrationStatus returns whether the instance is initialized (has >=1 user) and whether registration is currently allowed.
func (s *Service) RegistrationStatus(ctx context.Context) (initialized bool, registrationEnabled bool, err error) {
	userCount, err := s.store.CountUsers(ctx)
	if err != nil {
		return false, false, err
	}
	initialized = userCount > 0
	registrationEnabled = !s.disableRegistration || !initialized
	return initialized, registrationEnabled, nil
}

// NewService constructs an Auth service.
func NewService(st *store.Store, cookieSecure bool, sessionTTL time.Duration) *Service {
	if sessionTTL <= 0 {
		sessionTTL = 7 * 24 * time.Hour
	}
	return &Service{
		store:        st,
		cookieSecure: cookieSecure,
		sessionTTL:   sessionTTL,
	}
}

// Register creates a local user (Argon2id hashed password) and an initial personal workspace.
func (s *Service) Register(ctx context.Context, email, password, workspaceName, defaultCurrency string) (*domain.User, *domain.Workspace, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return nil, nil, errors.New("valid email is required")
	}

	userCount, err := s.store.CountUsers(ctx)
	if err != nil {
		return nil, nil, err
	}
	if s.disableRegistration && userCount > 0 {
		return nil, nil, ErrRegistrationDisabled
	}

	if _, err := s.store.GetUserByEmail(ctx, email); err == nil {
		return nil, nil, ErrEmailExists
	}

	hash, err := HashPassword(password)
	if err != nil {
		return nil, nil, err
	}
	role := "user"
	if userCount == 0 {
		role = "admin"
	}

	u := &domain.User{
		Email:        email,
		PasswordHash: hash,
		Role:         role,
	}
	if err := s.store.CreateUser(ctx, u); err != nil {
		return nil, nil, fmt.Errorf("create user: %w", err)
	}

	if strings.TrimSpace(workspaceName) == "" {
		workspaceName = "Personal"
	}
	if strings.TrimSpace(defaultCurrency) == "" {
		defaultCurrency = "EUR"
	}
	cur, err := domain.NormalizeCurrency(defaultCurrency)
	if err != nil {
		return nil, nil, err
	}

	ws := &domain.Workspace{
		Name:            strings.TrimSpace(workspaceName),
		Kind:            "personal",
		DefaultCurrency: cur,
	}
	if err := s.store.CreateWorkspace(ctx, ws, u.ID); err != nil {
		return nil, nil, fmt.Errorf("create default workspace: %w", err)
	}
	_ = s.store.SeedDefaultCategories(ctx, ws.ID)
	return u, ws, nil
}

// Login validates credentials and creates an HttpOnly session cookie.
func (s *Service) Login(ctx context.Context, email, password string) (*domain.User, *http.Cookie, error) {
	u, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return nil, nil, ErrInvalidCreds
		}
		return nil, nil, err
	}
	ok, err := VerifyPassword(password, u.PasswordHash)
	if err != nil || !ok {
		return nil, nil, ErrInvalidCreds
	}

	rawToken, err := generateRandomToken(32)
	if err != nil {
		return nil, nil, err
	}
	expiresAt := time.Now().UTC().Add(s.sessionTTL)
	sess := &domain.Session{
		UserID:    u.ID,
		TokenHash: HashToken(rawToken),
		ExpiresAt: expiresAt,
	}
	if err := s.store.CreateSession(ctx, sess); err != nil {
		return nil, nil, fmt.Errorf("create session: %w", err)
	}

	// #nosec G124 -- Secure flag is operator-controlled via OMERTA_COOKIE_SECURE; HttpOnly and SameSite=Lax are always enforced.
	cookie := &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(s.sessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	}
	return u, cookie, nil
}

// Logout invalidates a session token and returns an expired clearing cookie.
func (s *Service) Logout(ctx context.Context, rawSessionToken string) (*http.Cookie, error) {
	if rawSessionToken != "" {
		if err := s.store.DeleteSessionByHash(ctx, HashToken(rawSessionToken)); err != nil {
			return nil, err
		}
	}
	// #nosec G124 -- Secure flag is operator-controlled via OMERTA_COOKIE_SECURE; HttpOnly and SameSite=Lax are always enforced.
	return &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	}, nil
}

// AuthenticateRequest resolves either a Bearer API token or an HttpOnly session cookie.
func (s *Service) AuthenticateRequest(ctx context.Context, r *http.Request) (*Principal, error) {
	if authz := strings.TrimSpace(r.Header.Get("Authorization")); authz != "" {
		parts := strings.SplitN(authz, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			return nil, ErrUnauthorized
		}
		return s.AuthenticateBearerToken(ctx, strings.TrimSpace(parts[1]))
	}

	cookie, err := r.Cookie(SessionCookieName)
	if err == nil && strings.TrimSpace(cookie.Value) != "" {
		return s.AuthenticateSession(ctx, strings.TrimSpace(cookie.Value))
	}

	return nil, ErrUnauthorized
}

// AuthenticateSession validates a raw session cookie value.
func (s *Service) AuthenticateSession(ctx context.Context, rawToken string) (*Principal, error) {
	sess, err := s.store.GetSessionByHash(ctx, HashToken(rawToken))
	if err != nil {
		return nil, ErrUnauthorized
	}
	if time.Now().UTC().After(sess.ExpiresAt) {
		_ = s.store.DeleteSessionByHash(ctx, sess.TokenHash)
		return nil, ErrSessionExpired
	}
	u, err := s.store.GetUserByID(ctx, sess.UserID)
	if err != nil {
		return nil, ErrUnauthorized
	}
	return &Principal{
		Kind:     "session",
		UserID:   u.ID,
		Email:    u.Email,
		UserRole: u.Role,
		PIIMode:  "full",
	}, nil
}

// CreateAPIToken mints a new workspace-scoped API/MCP token and returns the raw secret once.
func (s *Service) CreateAPIToken(
	ctx context.Context,
	userID, workspaceID, name string,
	scopes []string,
	piiMode string,
	expiresAt *time.Time,
) (*domain.APIToken, string, error) {
	return s.CreateAPITokenMulti(ctx, userID, workspaceID, nil, false, name, scopes, piiMode, expiresAt)
}

// CreateAPITokenMulti mints a scoped API/MCP token pinned to workspaceID or optionally scoped
// across workspaceIDs / all_workspaces owned by userID.
func (s *Service) CreateAPITokenMulti(
	ctx context.Context,
	userID, workspaceID string,
	workspaceIDs []string,
	allWorkspaces bool,
	name string,
	scopes []string,
	piiMode string,
	expiresAt *time.Time,
) (*domain.APIToken, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, "", errors.New("token name is required")
	}
	validScopes, err := ValidateScopes(scopes)
	if err != nil {
		return nil, "", err
	}
	validPII, err := ValidatePIIMode(piiMode)
	if err != nil {
		return nil, "", err
	}

	// Clean & deduplicate optional multi-workspace allowlist.
	cleanWSIDs := make([]string, 0, len(workspaceIDs))
	seenWS := make(map[string]bool, len(workspaceIDs))
	for _, wid := range workspaceIDs {
		wid = strings.TrimSpace(wid)
		if wid != "" && !seenWS[wid] {
			seenWS[wid] = true
			cleanWSIDs = append(cleanWSIDs, wid)
		}
	}

	randPart, err := generateRandomToken(32)
	if err != nil {
		return nil, "", err
	}
	raw := tokenPrefix + randPart
	prefix := raw
	if len(prefix) > 12 {
		prefix = prefix[:12]
	}

	tok := &domain.APIToken{
		UserID:        userID,
		WorkspaceID:   workspaceID,
		WorkspaceIDs:  cleanWSIDs,
		AllWorkspaces: allWorkspaces,
		Name:          name,
		TokenHash:     HashToken(raw),
		TokenPrefix:   prefix,
		Scopes:        validScopes,
		PIIMode:       validPII,
		ExpiresAt:     expiresAt,
	}
	if err := s.store.CreateAPIToken(ctx, tok); err != nil {
		return nil, "", err
	}
	return tok, raw, nil
}

// AuthenticateBearerToken validates a raw bearer token and checks revocation & expiration.
func (s *Service) AuthenticateBearerToken(ctx context.Context, rawToken string) (*Principal, error) {
	if strings.HasPrefix(rawToken, deviceTokenPrefix) {
		return s.authenticateDeviceToken(ctx, rawToken)
	}
	tok, err := s.store.GetAPITokenByHash(ctx, HashToken(rawToken))
	if err != nil {
		return nil, ErrUnauthorized
	}
	if tok.RevokedAt != nil {
		return nil, ErrTokenRevoked
	}
	if tok.ExpiresAt != nil && time.Now().UTC().After(*tok.ExpiresAt) {
		return nil, ErrTokenExpired
	}
	_ = s.store.TouchAPIToken(ctx, tok.ID, time.Now().UTC())

	return &Principal{
		Kind:          "token",
		UserID:        tok.UserID,
		WorkspaceID:   tok.WorkspaceID,
		WorkspaceIDs:  tok.WorkspaceIDs,
		AllWorkspaces: tok.AllWorkspaces,
		TokenID:       tok.ID,
		Scopes:        tok.Scopes,
		PIIMode:       tok.PIIMode,
	}, nil
}

// ListAccessibleWorkspaces returns all workspaces the principal is authorized to see.
func (s *Service) ListAccessibleWorkspaces(ctx context.Context, p *Principal) ([]domain.Workspace, error) {
	if p == nil {
		return nil, ErrUnauthorized
	}
	allUserWS, err := s.store.ListWorkspacesForUser(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	if p.Kind != "token" || p.AllWorkspaces {
		return allUserWS, nil
	}
	allowed := map[string]bool{}
	if p.WorkspaceID != "" {
		allowed[p.WorkspaceID] = true
	}
	for _, id := range p.WorkspaceIDs {
		allowed[id] = true
	}
	out := make([]domain.Workspace, 0, len(allowed))
	for _, ws := range allUserWS {
		if allowed[ws.ID] {
			out = append(out, ws)
		}
	}
	return out, nil
}

// AuthorizeWorkspace enforces workspace isolation, membership role, and token scope.
func (s *Service) AuthorizeWorkspace(ctx context.Context, p *Principal, workspaceID, requiredScope string) error {
	if p == nil || workspaceID == "" {
		return ErrUnauthorized
	}

	if p.Kind == "token" {
		if !HasScope(p.Scopes, requiredScope) {
			return ErrForbidden
		}
		if p.WorkspaceID == workspaceID {
			return nil
		}
		allowed := p.AllWorkspaces
		if !allowed {
			for _, wid := range p.WorkspaceIDs {
				if wid == workspaceID {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			return ErrForbidden
		}
		// Ensure owning user still holds membership in the target workspace.
		if _, err := s.store.GetWorkspaceMembership(ctx, workspaceID, p.UserID); err != nil {
			return ErrForbidden
		}
		return nil
	}

	if p.Kind == "device" {
		// A paired device acts with its user's role like a browser session (the app itself
		// is locked behind biometrics). Critical actions need a fresh elevation on top.
		if requiredScope == ScopeAdminCritical && !p.Elevated(time.Now().UTC()) {
			return ErrElevationRequired
		}
	} else if p.Kind != "session" {
		return ErrForbidden
	}

	// Session and device principals: enforce workspace membership and role.
	member, err := s.store.GetWorkspaceMembership(ctx, workspaceID, p.UserID)
	if err != nil {
		return ErrForbidden
	}

	switch member.Role {
	case "owner":
		return nil
	case "editor":
		if IsAdminScope(requiredScope) {
			return ErrForbidden
		}
		return nil
	case "viewer":
		if IsReadScope(requiredScope) {
			return nil
		}
		return ErrForbidden
	default:
		return ErrForbidden
	}
}

// HashToken produces a deterministic SHA-256 hex digest of a raw token.
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func generateRandomToken(byteLen int) (string, error) {
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("crypto/rand: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
