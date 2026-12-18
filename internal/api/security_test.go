package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
)

func registerAndLogin(t *testing.T, h http.Handler, email, password, wsName string) (wsID string, cookie *http.Cookie) {
	t.Helper()
	regBody, _ := json.Marshal(map[string]string{
		"email":            email,
		"password":         password,
		"workspace_name":   wsName,
		"default_currency": "EUR",
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewReader(regBody))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register %s failed (%d): %s", email, rec.Code, rec.Body.String())
	}
	var regResp struct {
		Workspace struct {
			ID string `json:"id"`
		} `json:"workspace"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &regResp); err != nil {
		t.Fatalf("decode register: %v", err)
	}

	loginBody, _ := json.Marshal(map[string]string{"email": email, "password": password})
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody))
	req2.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("login %s failed (%d): %s", email, rec2.Code, rec2.Body.String())
	}
	for _, c := range rec2.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			return regResp.Workspace.ID, c
		}
	}
	t.Fatalf("no session cookie returned for %s", email)
	return "", nil
}

func doCookieReq(h http.Handler, method, path string, cookie *http.Cookie, body string) *httptest.ResponseRecorder {
	var rdr *strings.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	} else {
		rdr = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, rdr)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestSecurityIDORCrossUserIsolation(t *testing.T) {
	srv, _ := newTestAPIServer(t)
	h := srv.Handler()

	wsA, cookieA := registerAndLogin(t, h, "alice-sec@example.test", "StrongPassA123!", "Alice Vault")
	wsB, cookieB := registerAndLogin(t, h, "bob-sec@example.test", "StrongPassB123!", "Bob Vault")

	// Alice creates a person, notification channel, and connection.
	pRec := doCookieReq(h, http.MethodPost, "/api/v1/workspaces/"+wsA+"/persons", cookieA, `{"name":"Alice Person"}`)
	if pRec.Code != http.StatusCreated {
		t.Fatalf("create person A: %d %s", pRec.Code, pRec.Body.String())
	}
	var personA struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(pRec.Body.Bytes(), &personA)

	chARec := doCookieReq(h, http.MethodPost, "/api/v1/notifications/channels", cookieA, `{
		"name":"Alice Alerts",
		"preset":"custom",
		"workspace_id":"`+wsA+`",
		"config":{"url":"http://10.20.30.50:8123/hook"}
	}`)
	if chARec.Code != http.StatusCreated {
		t.Fatalf("create channel A: %d %s", chARec.Code, chARec.Body.String())
	}
	var chA struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(chARec.Body.Bytes(), &chA)

	// Bob creates his own notification channel.
	chBRec := doCookieReq(h, http.MethodPost, "/api/v1/notifications/channels", cookieB, `{
		"name":"Bob Alerts",
		"preset":"custom",
		"config":{"url":"http://10.20.30.51:8123/hook"}
	}`)
	if chBRec.Code != http.StatusCreated {
		t.Fatalf("create channel B: %d %s", chBRec.Code, chBRec.Body.String())
	}
	var chB struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(chBRec.Body.Bytes(), &chB)

	// 1. Bob cannot read or mutate Alice's workspace resources.
	forbiddenReads := []string{
		"/api/v1/workspaces/" + wsA + "/accounts",
		"/api/v1/workspaces/" + wsA + "/transactions",
		"/api/v1/workspaces/" + wsA + "/contracts",
		"/api/v1/workspaces/" + wsA + "/budgets",
		"/api/v1/workspaces/" + wsA + "/holdings",
		"/api/v1/workspaces/" + wsA + "/connections",
		"/api/v1/workspaces/" + wsA + "/tokens",
		"/api/v1/workspaces/" + wsA + "/persons",
	}
	for _, ep := range forbiddenReads {
		rec := doCookieReq(h, http.MethodGet, ep, cookieB, "")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("IDOR breach: Bob GET %s returned %d, want 403", ep, rec.Code)
		}
	}

	// 2. Bob cannot read, modify, test, or delete Alice's notification channel.
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPut, "/api/v1/notifications/channels/" + chA.ID, `{"name":"Hijacked"}`},
		{http.MethodDelete, "/api/v1/notifications/channels/" + chA.ID, ""},
		{http.MethodPost, "/api/v1/notifications/channels/" + chA.ID + "/test", ""},
		{http.MethodGet, "/api/v1/notifications/channels/" + chA.ID + "/deliveries", ""},
	} {
		rec := doCookieReq(h, tc.method, tc.path, cookieB, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("IDOR breach: Bob %s %s returned %d, want 404", tc.method, tc.path, rec.Code)
		}
	}

	// 3. Bob cannot re-bind his own notification channel to Alice's workspace_id.
	rebindRec := doCookieReq(h, http.MethodPut, "/api/v1/notifications/channels/"+chB.ID, cookieB, `{"workspace_id":"`+wsA+`"}`)
	if rebindRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when Bob binds channel to Alice's workspace, got %d: %s", rebindRec.Code, rebindRec.Body.String())
	}

	// 4. Bob cannot attach Alice's person_id to a budget, contract, or holding in Bob's workspace.
	catRec := doCookieReq(h, http.MethodGet, "/api/v1/workspaces/"+wsB+"/categories", cookieB, "")
	var catResp struct {
		Categories []struct {
			ID string `json:"id"`
		} `json:"categories"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &catResp)

	budRec := doCookieReq(h, http.MethodPost, "/api/v1/workspaces/"+wsB+"/budgets", cookieB, `{
		"category_id":"`+catResp.Categories[0].ID+`",
		"person_id":"`+personA.ID+`",
		"limit_minor":50000,
		"currency":"EUR"
	}`)
	if budRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for cross-workspace person_id in budget, got %d", budRec.Code)
	}

	conRec := doCookieReq(h, http.MethodPost, "/api/v1/workspaces/"+wsB+"/contracts", cookieB, `{
		"name":"Cross Person Contract",
		"provider_name":"Test Co",
		"person_id":"`+personA.ID+`",
		"amount_minor":1000,
		"currency":"EUR"
	}`)
	if conRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for cross-workspace person_id in contract, got %d", conRec.Code)
	}

	holdRec := doCookieReq(h, http.MethodPost, "/api/v1/workspaces/"+wsB+"/holdings", cookieB, `{
		"isin":"IE00B4L5Y983",
		"security_name":"World ETF",
		"person_id":"`+personA.ID+`",
		"quantity_micros":1000000,
		"avg_cost_minor":5000,
		"last_price_minor":6000,
		"currency":"EUR"
	}`)
	if holdRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for cross-workspace person_id in holding, got %d", holdRec.Code)
	}
}

func TestSecurityReadOnlyTokenPrivilegeEscalation(t *testing.T) {
	srv, _ := newTestAPIServer(t)
	h := srv.Handler()

	wsID, cookie := registerAndLogin(t, h, "owner-ro@example.test", "StrongPassRO123!", "Personal")

	// Mint strictly read-only MCP/API token.
	tokRec := doCookieReq(h, http.MethodPost, "/api/v1/tokens", cookie, `{
		"name":"Read-Only Agent",
		"workspace_id":"`+wsID+`",
		"scopes":["read:accounts","read:transactions","read:contracts","read:analytics","read:rules"],
		"pii_mode":"strict"
	}`)
	if tokRec.Code != http.StatusCreated {
		t.Fatalf("create token: %d %s", tokRec.Code, tokRec.Body.String())
	}
	var tokResp struct {
		RawToken string `json:"raw_token"`
	}
	_ = json.Unmarshal(tokRec.Body.Bytes(), &tokResp)

	doBearer := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tokResp.RawToken)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Read routes must succeed.
	if rec := doBearer(http.MethodGet, "/api/v1/workspaces/"+wsID+"/accounts", ""); rec.Code != http.StatusOK {
		t.Fatalf("read-only token GET accounts = %d, want 200", rec.Code)
	}

	// Every admin/write/secret route must return 403 Forbidden.
	denied := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/v1/workspaces", `{"name":"Hack","kind":"personal","default_currency":"EUR"}`},
		{http.MethodGet, "/api/v1/tokens", ""},
		{http.MethodPost, "/api/v1/tokens", `{"name":"Escalated","scopes":["admin"]}`},
		{http.MethodGet, "/api/v1/notifications/channels", ""},
		{http.MethodPost, "/api/v1/notifications/channels", `{"name":"Hack","preset":"custom","config":{"url":"http://127.0.0.1:8099"}}`},
		{http.MethodGet, "/api/v1/workspaces/" + wsID + "/connections", ""},
		{http.MethodPost, "/api/v1/workspaces/" + wsID + "/connections", `{"provider":"manual_import","name":"Hack"}`},
		{http.MethodGet, "/api/v1/workspaces/" + wsID + "/connections/enable-banking/apps", ""},
		{http.MethodPost, "/api/v1/workspaces/" + wsID + "/rules", `{"name":"Hack"}`},
		{http.MethodPost, "/api/v1/workspaces/" + wsID + "/budgets", `{"category_id":"x","limit_minor":100}`},
		{http.MethodPost, "/api/v1/workspaces/" + wsID + "/holdings", `{"isin":"IE00B4L5Y983","security_name":"X","quantity_micros":1000000}`},
		{http.MethodPost, "/api/v1/workspaces/" + wsID + "/accounts/merge", `{"source_account_id":"a","target_account_id":"b"}`},
	}
	for _, tc := range denied {
		rec := doBearer(tc.method, tc.path, tc.body)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("privilege escalation: read-only token %s %s returned %d, want 403", tc.method, tc.path, rec.Code)
		}
	}
}

func TestSecuritySecretNonDisclosure(t *testing.T) {
	srv, _ := newTestAPIServer(t)
	h := srv.Handler()

	wsID, cookie := registerAndLogin(t, h, "secrets@example.test", "UltraSecretPassword123!", "Vault")

	// Create connection with secret config.
	cRec := doCookieReq(h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/connections", cookie, `{
		"provider":"enable_banking",
		"name":"Secret Bank",
		"config":{"private_key":"TOP_SECRET_BANK_KEY_XYZ"}
	}`)
	if cRec.Code != http.StatusCreated {
		t.Fatalf("create connection: %d %s", cRec.Code, cRec.Body.String())
	}

	// Create notification channel with secret token.
	nRec := doCookieReq(h, http.MethodPost, "/api/v1/notifications/channels", cookie, `{
		"name":"Secret HA",
		"preset":"home_assistant",
		"config":{"url":"http://10.20.30.99:8123","service":"notify.phone","token":"HA_LONG_LIVED_SECRET_TOKEN_XYZ"}
	}`)
	if nRec.Code != http.StatusCreated {
		t.Fatalf("create notif channel: %d %s", nRec.Code, nRec.Body.String())
	}

	endpoints := []string{
		"/api/v1/auth/me",
		"/api/v1/workspaces/" + wsID + "/connections",
		"/api/v1/notifications/channels",
		"/api/v1/tokens",
	}
	forbiddenSubstrings := []string{
		"UltraSecretPassword123!",
		"TOP_SECRET_BANK_KEY_XYZ",
		"HA_LONG_LIVED_SECRET_TOKEN_XYZ",
		"password_hash",
		"encrypted_config",
		"encrypted_private_key",
		"token_hash",
		`"v1:`,
	}
	for _, ep := range endpoints {
		rec := doCookieReq(h, http.MethodGet, ep, cookie, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s failed: %d", ep, rec.Code)
		}
		body := rec.Body.String()
		for _, bad := range forbiddenSubstrings {
			if strings.Contains(body, bad) {
				t.Fatalf("secret leak in GET %s: found %q in response", ep, bad)
			}
		}
	}
}

func TestSecurityAuthRateLimiting(t *testing.T) {
	srv, _ := newTestAPIServer(t)
	srv.SetAuthRateLimit(3, time.Minute)
	h := srv.Handler()

	sendLogin := func(remoteAddr string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"email":"nobody@example.test","password":"wrong"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	for i := 1; i <= 3; i++ {
		rec := sendLogin("198.51.100.10:12345")
		if rec.Code == http.StatusTooManyRequests {
			t.Fatalf("attempt %d unexpectedly rate-limited", i)
		}
	}

	// 4th attempt from same IP must return 429 Too Many Requests + Retry-After.
	blocked := sendLogin("198.51.100.10:54321")
	if blocked.Code != http.StatusTooManyRequests {
		t.Fatalf("4th attempt status = %d, want 429", blocked.Code)
	}
	if blocked.Header().Get("Retry-After") == "" {
		t.Fatalf("expected Retry-After header on 429 response")
	}

	// Different IP is unaffected.
	other := sendLogin("198.51.100.20:11111")
	if other.Code == http.StatusTooManyRequests {
		t.Fatalf("different IP should not be rate-limited, got 429")
	}
}

func TestSecurityCSRFOriginGuard(t *testing.T) {
	srv, _ := newTestAPIServer(t)
	h := srv.Handler()

	wsID, cookie := registerAndLogin(t, h, "csrf@example.test", "StrongPassCSRF1!", "Personal")

	// Cross-origin POST with session cookie must be rejected with 403.
	reqEvil := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces", strings.NewReader(`{"name":"Evil","kind":"personal","default_currency":"EUR"}`))
	reqEvil.Host = "omerta.local:8080"
	reqEvil.Header.Set("Content-Type", "application/json")
	reqEvil.Header.Set("Origin", "https://attacker.example")
	reqEvil.AddCookie(cookie)
	recEvil := httptest.NewRecorder()
	h.ServeHTTP(recEvil, reqEvil)
	if recEvil.Code != http.StatusForbidden {
		t.Fatalf("cross-origin cookie POST status = %d, want 403", recEvil.Code)
	}

	// Origin: null must be rejected with 403.
	reqNull := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces", strings.NewReader(`{"name":"Null","kind":"personal","default_currency":"EUR"}`))
	reqNull.Host = "omerta.local:8080"
	reqNull.Header.Set("Content-Type", "application/json")
	reqNull.Header.Set("Origin", "null")
	reqNull.AddCookie(cookie)
	recNull := httptest.NewRecorder()
	h.ServeHTTP(recNull, reqNull)
	if recNull.Code != http.StatusForbidden {
		t.Fatalf("null-origin cookie POST status = %d, want 403", recNull.Code)
	}

	// Sec-Fetch-Site: cross-site must be rejected with 403.
	reqSFS := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces", strings.NewReader(`{"name":"SFS","kind":"personal","default_currency":"EUR"}`))
	reqSFS.Host = "omerta.local:8080"
	reqSFS.Header.Set("Content-Type", "application/json")
	reqSFS.Header.Set("Sec-Fetch-Site", "cross-site")
	reqSFS.AddCookie(cookie)
	recSFS := httptest.NewRecorder()
	h.ServeHTTP(recSFS, reqSFS)
	if recSFS.Code != http.StatusForbidden {
		t.Fatalf("Sec-Fetch-Site cross-site POST status = %d, want 403", recSFS.Code)
	}

	// Same-origin POST must succeed.
	reqSame := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces", strings.NewReader(`{"name":"Legit","kind":"business","default_currency":"EUR"}`))
	reqSame.Host = "omerta.local:8080"
	reqSame.Header.Set("Content-Type", "application/json")
	reqSame.Header.Set("Origin", "http://omerta.local:8080")
	reqSame.Header.Set("Sec-Fetch-Site", "same-origin")
	reqSame.AddCookie(cookie)
	recSame := httptest.NewRecorder()
	h.ServeHTTP(recSame, reqSame)
	if recSame.Code != http.StatusCreated {
		t.Fatalf("same-origin cookie POST status = %d, want 201 (%s)", recSame.Code, recSame.Body.String())
	}

	// Reverse-proxy X-Forwarded-Host match must succeed.
	reqFwd := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+wsID+"/categories", strings.NewReader(`{"name":"ProxyCat"}`))
	reqFwd.Host = "127.0.0.1:8080"
	reqFwd.Header.Set("X-Forwarded-Host", "finance.example.com")
	reqFwd.Header.Set("Origin", "https://finance.example.com")
	reqFwd.Header.Set("Content-Type", "application/json")
	reqFwd.AddCookie(cookie)
	recFwd := httptest.NewRecorder()
	h.ServeHTTP(recFwd, reqFwd)
	if recFwd.Code != http.StatusCreated {
		t.Fatalf("reverse-proxy matching Origin POST status = %d, want 201 (%s)", recFwd.Code, recFwd.Body.String())
	}
}

func TestSecurityHeadersStrictCSPAndTraversal(t *testing.T) {
	srv, _ := newTestAPIServer(t)
	srv.SetFrontendFS(fstest.MapFS{
		"index.html":    {Data: []byte(`<!doctype html><script src="/theme-init.js"></script>`)},
		"theme-init.js": {Data: []byte(`console.log("ok")`)},
	})
	h := srv.Handler()

	// 1. API headers
	apiRec := httptest.NewRecorder()
	h.ServeHTTP(apiRec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/status", nil))
	if apiRec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff header")
	}
	if apiRec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing X-Frame-Options: DENY")
	}
	if apiRec.Header().Get("Permissions-Policy") == "" {
		t.Fatalf("missing Permissions-Policy header")
	}
	if apiRec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing Cache-Control: no-store on API")
	}
	if apiRec.Header().Get("Content-Security-Policy") != "default-src 'none'; frame-ancestors 'none'" {
		t.Fatalf("unexpected API CSP: %q", apiRec.Header().Get("Content-Security-Policy"))
	}

	// 2. Frontend SPA CSP must NOT allow unsafe-inline scripts.
	spaRec := httptest.NewRecorder()
	h.ServeHTTP(spaRec, httptest.NewRequest(http.MethodGet, "/", nil))
	csp := spaRec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "script-src 'self';") {
		t.Fatalf("expected strict script-src 'self' without unsafe-inline, got: %q", csp)
	}

	// 3. Path traversal attempts must never read outside FS.
	for _, p := range []string{"/../etc/passwd", "/assets/../../etc/passwd", "/%2e%2e/etc/passwd"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if strings.Contains(rec.Body.String(), "root:") {
			t.Fatalf("path traversal leaked host file for %s", p)
		}
	}
}

func TestSecurityWebhookCloudMetadataSSRFBlocked(t *testing.T) {
	srv, _ := newTestAPIServer(t)
	h := srv.Handler()
	_, cookie := registerAndLogin(t, h, "ssrf@example.test", "StrongPassSSRF1!", "Personal")

	blockedURLs := []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://169.254.170.2/v2/credentials",
		"http://metadata.google.internal/computeMetadata/v1/",
		"http://[fd00:ec2::254]/latest/meta-data/",
		"http://0.0.0.0:8080/hook",
		"file:///etc/passwd",
	}
	for _, u := range blockedURLs {
		rec := doCookieReq(h, http.MethodPost, "/api/v1/notifications/channels", cookie, `{
			"name":"SSRF Test",
			"preset":"custom",
			"config":{"url":"`+u+`"}
		}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 rejecting blocked SSRF URL %s, got %d: %s", u, rec.Code, rec.Body.String())
		}
	}

	// Homelab LAN targets must still be accepted cleanly.
	lanRec := doCookieReq(h, http.MethodPost, "/api/v1/notifications/channels", cookie, `{
		"name":"Homelab HA",
		"preset":"home_assistant",
		"config":{"url":"http://10.20.30.50:8123","service":"notify.mobile"}
	}`)
	if lanRec.Code != http.StatusCreated {
		t.Fatalf("expected homelab LAN webhook URL to be accepted, got %d: %s", lanRec.Code, lanRec.Body.String())
	}
}
