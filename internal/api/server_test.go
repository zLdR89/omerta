package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/mcp"
	"github.com/zLdR89/omerta/internal/store"
)

func newTestAPIServer(t *testing.T) (*Server, *store.Store) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "api.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	key := make([]byte, 32)
	_, _ = rand.Read(key)
	vault, err := crypto.NewVault(key)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	authSvc := auth.NewService(st, false, time.Hour)
	reg := connector.NewRegistry()
	syncSvc := connector.NewSyncService(st, vault, reg, nil)
	mcpSrv := mcp.NewServer(st, authSvc, "test")

	return NewServer(st, vault, authSvc, syncSvc, nil, mcpSrv, nil), st
}

func doJSONReq(t *testing.T, h http.Handler, method, path string, body any, cookie *http.Cookie, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestEndToEndRESTAndMCPSecurityInvariants(t *testing.T) {
	srv, _ := newTestAPIServer(t)
	h := srv.Handler()

	// 1. Health endpoints accessible without auth.
	if rec := doJSONReq(t, h, http.MethodGet, "/healthz", nil, nil, ""); rec.Code != http.StatusOK {
		t.Fatalf("/healthz returned %d", rec.Code)
	}
	if rec := doJSONReq(t, h, http.MethodGet, "/readyz", nil, nil, ""); rec.Code != http.StatusOK {
		t.Fatalf("/readyz returned %d", rec.Code)
	}
	// Protected endpoint without auth must return 401.
	if rec := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces", nil, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on /api/v1/workspaces, got %d", rec.Code)
	}

	// 2. Register & Login (HttpOnly cookie).
	regRec := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":            "owner@example.test",
		"password":         "strong-test-password-123",
		"workspace_name":   "Personal",
		"default_currency": "EUR",
	}, nil, "")
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register failed: %d %s", regRec.Code, regRec.Body.String())
	}
	var regResp struct {
		Workspace struct {
			ID string `json:"id"`
		} `json:"workspace"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &regResp)
	wsID := regResp.Workspace.ID

	loginRec := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "owner@example.test",
		"password": "strong-test-password-123",
	}, nil, "")
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login failed: %d %s", loginRec.Code, loginRec.Body.String())
	}
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 || !cookies[0].HttpOnly {
		t.Fatalf("expected HttpOnly session cookie, got %+v", cookies)
	}
	sessionCookie := cookies[0]

	// 3. Create connection with secret config -> must encrypt and NEVER return secret!
	connRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/connections", map[string]any{
		"provider": "enable_banking",
		"name":     "Synthetic Bank",
		"config":   map[string]string{"app_id": "app-1", "private_key_pem": "super-secret-key-material"},
	}, sessionCookie, "")
	if connRec.Code != http.StatusCreated {
		t.Fatalf("create connection failed: %d %s", connRec.Code, connRec.Body.String())
	}
	if strings.Contains(connRec.Body.String(), "super-secret-key-material") || strings.Contains(connRec.Body.String(), "encrypted_config") {
		t.Fatalf("connection response leaked secret material: %s", connRec.Body.String())
	}

	// 4. Import synthetic CSV with recurring subscription + price hike.
	csvPayload := strings.Join([]string{
		"Buchungstag;Begünstigter;Verwendungszweck;Betrag;Währung",
		"05.10.2025;Cloud Fiber GmbH;Internet Oct;-39,99;EUR",
		"05.11.2025;Cloud Fiber GmbH;Internet Nov;-39,99;EUR",
		"05.12.2025;Cloud Fiber GmbH;Internet Dec;-44,99;EUR",
		"01.12.2025;Demo Employer AG;Salary;3200,00;EUR",
	}, "\n")
	impRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/imports/csv", map[string]string{
		"csv":          csvPayload,
		"account_name": "Main Giro",
		"account_iban": "DE89370400440532013000",
		"currency":     "EUR",
	}, sessionCookie, "")
	if impRec.Code != http.StatusOK {
		t.Fatalf("CSV import failed: %d %s", impRec.Code, impRec.Body.String())
	}

	// 5. Run contract detection -> must find Cloud Fiber GmbH + price hike.
	detRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/contracts/detect", nil, sessionCookie, "")
	if detRec.Code != http.StatusOK || !strings.Contains(detRec.Body.String(), "Cloud Fiber GmbH") {
		t.Fatalf("contract detect failed: %d %s", detRec.Code, detRec.Body.String())
	}

	// 6. Mint a read-only MCP token.
	tokRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/tokens", map[string]any{
		"name":     "AI Advisor Read-Only",
		"scopes":   []string{auth.ScopeReadAll},
		"pii_mode": "strict",
	}, sessionCookie, "")
	if tokRec.Code != http.StatusCreated {
		t.Fatalf("create token failed: %d %s", tokRec.Code, tokRec.Body.String())
	}
	var tokResp struct {
		RawToken string `json:"raw_token"`
	}
	_ = json.Unmarshal(tokRec.Body.Bytes(), &tokResp)
	if !strings.HasPrefix(tokResp.RawToken, "omrt_") {
		t.Fatalf("expected omrt_ token prefix, got %q", tokResp.RawToken)
	}

	// 7. Read-only MCP token CAN read accounts/analytics & call /mcp, but MUST get 403 on admin endpoints!
	if rec := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+wsID+"/accounts", nil, nil, tokResp.RawToken); rec.Code != http.StatusOK {
		t.Fatalf("read-only token should read accounts, got %d", rec.Code)
	}
	if rec := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+wsID+"/tokens", nil, nil, tokResp.RawToken); rec.Code != http.StatusForbidden {
		t.Fatalf("read-only token MUST be forbidden from /tokens, got %d", rec.Code)
	}
	if rec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/connections", map[string]string{"provider": "enable_banking", "name": "x"}, nil, tokResp.RawToken); rec.Code != http.StatusForbidden {
		t.Fatalf("read-only token MUST be forbidden from POST /connections, got %d", rec.Code)
	}

	// 8. MCP JSON-RPC endpoint works with read-only token and returns price hike alert.
	mcpRec := doJSONReq(t, h, http.MethodPost, "/mcp", map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params":  map[string]any{"name": "detect_price_increases", "arguments": map[string]any{}},
	}, nil, tokResp.RawToken)
	if mcpRec.Code != http.StatusOK || !strings.Contains(mcpRec.Body.String(), "Cloud Fiber GmbH") {
		t.Fatalf("MCP detect_price_increases failed: %d %s", mcpRec.Code, mcpRec.Body.String())
	}
}
