package api

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/connector/enablebanking"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/mcp"
	"github.com/zLdR89/omerta/internal/store"
)

func generateTestRSAKeyPEM(t *testing.T) string {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey: %v", err)
	}
	return string(pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(priv),
	}))
}

func TestEnableBankingOAuthAuthorizeAndCallbackFlow(t *testing.T) {
	ctx := context.Background()
	pemStr := generateTestRSAKeyPEM(t)
	validUntil := time.Now().UTC().Add(89 * 24 * time.Hour).Truncate(time.Second)

	// Synthetic mocked Enable Banking server.
	var sawAuthReq enablebanking.AuthRequest
	var sawCode string
	mockEB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/auth":
			if err := json.NewDecoder(r.Body).Decode(&sawAuthReq); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if !sawAuthReq.Access.Balances || !sawAuthReq.Access.Transactions {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(enablebanking.AuthResponse{
				URL:             "https://bank.example.test/ais-consent?state=" + url.QueryEscape(sawAuthReq.State),
				AuthorizationID: "auth-cb-001",
			})

		case r.Method == http.MethodPost && r.URL.Path == "/sessions":
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			sawCode = body["code"]
			_ = json.NewEncoder(w).Encode(enablebanking.SessionResponse{
				SessionID: "sess-cb-001",
				Access:    enablebanking.SessionAccess{ValidUntil: validUntil.Format(time.RFC3339)},
				Accounts: []enablebanking.SessionAccount{{
					UID:             "acct-cb-uid-1",
					AccountID:       enablebanking.AccountIDRef{IBAN: "DE89370400440532013000"},
					Name:            "Synthetic Checking",
					Currency:        "EUR",
					CashAccountType: "CACC",
				}},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/sessions/sess-cb-001":
			_ = json.NewEncoder(w).Encode(enablebanking.SessionResponse{
				SessionID: "sess-cb-001",
				Access:    enablebanking.SessionAccess{ValidUntil: validUntil.Format(time.RFC3339)},
				Accounts: []enablebanking.SessionAccount{{
					UID:             "acct-cb-uid-1",
					AccountID:       enablebanking.AccountIDRef{IBAN: "DE89370400440532013000"},
					Name:            "Synthetic Checking",
					Currency:        "EUR",
					CashAccountType: "CACC",
				}},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/accounts/acct-cb-uid-1/balances":
			_ = json.NewEncoder(w).Encode(enablebanking.BalancesResponse{
				Balances: []enablebanking.Balance{
					{BalanceAmount: enablebanking.Amount{Amount: "1520.45", Currency: "EUR"}, BalanceType: "CLBD", ReferenceDate: "2026-01-15"},
				},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/accounts/acct-cb-uid-1/transactions":
			_ = json.NewEncoder(w).Encode(enablebanking.TransactionsResponse{
				Transactions: []enablebanking.RawTransaction{{
					EntryReference:        "ref-cb-001",
					BookingDate:           "2026-01-12",
					TransactionAmount:     enablebanking.Amount{Amount: "49.99", Currency: "EUR"},
					CreditDebitIndicator:  "DBIT",
					Creditor:              &enablebanking.Party{Name: "Cloud Fiber GmbH"},
					CreditorAccount:       &enablebanking.AccountIDRef{IBAN: "DE00000000000000000000"},
					RemittanceInformation: []string{"Fiber Internet Jan 2026"},
					Status:                "BOOK",
				}},
			})

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockEB.Close()

	// Build API server wired with Enable Banking connector and mocked upstream client.
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "oauth.db"))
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
	reg.Register(enablebanking.NewConnector(mockEB.Client()))
	syncSvc := connector.NewSyncService(st, vault, reg, nil)
	mcpSrv := mcp.NewServer(st, authSvc, "test")

	srv := NewServer(st, vault, authSvc, syncSvc, nil, mcpSrv, nil)
	srv.SetEnableBankingClientOptions(mockEB.URL, mockEB.Client())
	h := srv.Handler()

	// Register & login owner user.
	regRec := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":            "owner@example.test",
		"password":         "strong-test-password-123",
		"workspace_name":   "Personal",
		"default_currency": "EUR",
	}, nil, "")
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register owner failed: %d %s", regRec.Code, regRec.Body.String())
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
		t.Fatalf("login owner failed: %d", loginRec.Code)
	}
	ownerCookie := loginRec.Result().Cookies()[0]

	// Register & login a second unrelated user (must not hijack another workspace's callback).
	_ = doJSONReq(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    "other@example.test",
		"password": "strong-test-password-456",
	}, nil, "")
	otherLogin := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "other@example.test",
		"password": "strong-test-password-456",
	}, nil, "")
	otherCookie := otherLogin.Result().Cookies()[0]

	// Mint a read-only token and verify it is blocked from authorize.
	tokRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/tokens", map[string]any{
		"name":     "Read-Only MCP",
		"scopes":   []string{auth.ScopeReadAll},
		"pii_mode": "strict",
	}, ownerCookie, "")
	var tokResp struct {
		RawToken string `json:"raw_token"`
	}
	_ = json.Unmarshal(tokRec.Body.Bytes(), &tokResp)

	if rec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/connections/enable-banking/authorize", map[string]string{
		"name":            "Demo Bank",
		"app_id":          "eb-app-001",
		"private_key_pem": pemStr,
		"aspsp_name":      "Demo Bank DE",
		"country":         "DE",
		"psu_type":        "personal",
		"redirect_url":    "https://omerta.example.test/api/v1/connections/enable-banking/callback",
	}, nil, tokResp.RawToken); rec.Code != http.StatusForbidden {
		t.Fatalf("read-only token MUST be forbidden from authorize, got %d", rec.Code)
	}

	// 1. Initiate OAuth authorization as workspace owner.
	authzRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/connections/enable-banking/authorize", map[string]string{
		"name":            "Demo Bank",
		"app_id":          "eb-app-001",
		"private_key_pem": pemStr,
		"aspsp_name":      "Demo Bank DE",
		"country":         "DE",
		"psu_type":        "personal",
		"redirect_url":    "https://omerta.example.test/api/v1/connections/enable-banking/callback",
	}, ownerCookie, "")
	if authzRec.Code != http.StatusCreated {
		t.Fatalf("authorize failed: %d %s", authzRec.Code, authzRec.Body.String())
	}
	if strings.Contains(authzRec.Body.String(), "PRIVATE KEY") || strings.Contains(authzRec.Body.String(), "encrypted_config") {
		t.Fatalf("authorize response leaked key material: %s", authzRec.Body.String())
	}

	var authzResp struct {
		ConnectionID     string `json:"connection_id"`
		AuthorizationURL string `json:"authorization_url"`
		State            string `json:"state"`
	}
	if err := json.Unmarshal(authzRec.Body.Bytes(), &authzResp); err != nil {
		t.Fatalf("unmarshal authorize response: %v", err)
	}
	if authzResp.ConnectionID == "" || authzResp.State == "" || !strings.Contains(authzResp.AuthorizationURL, "bank.example.test") {
		t.Fatalf("unexpected authorize response: %+v", authzResp)
	}
	if !sawAuthReq.Access.Balances || !sawAuthReq.Access.Transactions || sawAuthReq.State != authzResp.State {
		t.Fatalf("unexpected upstream /auth request: %+v", sawAuthReq)
	}

	// Verify connection is persisted as pending with encrypted config (not plaintext PEM).
	pendingConn, err := st.GetConnection(ctx, wsID, authzResp.ConnectionID)
	if err != nil {
		t.Fatalf("GetConnection pending: %v", err)
	}
	if pendingConn.Status != "pending" || !pendingConn.HasConfig {
		t.Fatalf("expected pending connection with config, got %+v", pendingConn)
	}
	if strings.Contains(pendingConn.EncryptedConfig, "PRIVATE KEY") || strings.Contains(pendingConn.EncryptedConfig, "eb-app-001") {
		t.Fatalf("connection config was not encrypted at rest")
	}

	callbackPath := "/api/v1/connections/enable-banking/callback?code=oauth-code-1&state=" + url.QueryEscape(authzResp.State)

	// 2. Callback WITHOUT session cookie must fail (401 login-CSRF protection) and NOT consume state.
	unauthRec := doJSONReq(t, h, http.MethodGet, callbackPath, nil, nil, "")
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on callback without session cookie, got %d", unauthRec.Code)
	}

	// Callback with bearer token (no session cookie) must also fail (401) and NOT consume state.
	bearerRec := doJSONReq(t, h, http.MethodGet, callbackPath, nil, nil, tokResp.RawToken)
	if bearerRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on callback with bearer token instead of cookie, got %d", bearerRec.Code)
	}

	// Callback with another user's session cookie must fail (403) and NOT consume state.
	otherRec := doJSONReq(t, h, http.MethodGet, callbackPath, nil, otherCookie, "")
	if otherRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on callback for non-member user, got %d", otherRec.Code)
	}

	// 3. Callback WITH owner's session cookie must succeed, redirect to Web UI with clean HTML fallback, persist encrypted session, and trigger initial sync.
	cbRec := doJSONReq(t, h, http.MethodGet, callbackPath, nil, ownerCookie, "")
	if cbRec.Code != http.StatusSeeOther {
		t.Fatalf("callback failed: expected 303 See Other, got %d %s", cbRec.Code, cbRec.Body.String())
	}
	wantLocation := "/settings/connections?linked=1&connection=" + url.QueryEscape(authzResp.ConnectionID)
	if gotLoc := cbRec.Header().Get("Location"); gotLoc != wantLocation {
		t.Fatalf("unexpected callback redirect Location: got %q, want %q", gotLoc, wantLocation)
	}
	if !strings.HasPrefix(cbRec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("expected text/html fallback response, got %q", cbRec.Header().Get("Content-Type"))
	}
	htmlBody := cbRec.Body.String()
	if !strings.Contains(htmlBody, "Demo Bank") || !strings.Contains(htmlBody, "Read-Only AIS") {
		t.Fatalf("unexpected callback HTML confirmation: %s", htmlBody)
	}
	// Security invariant: HTML page must NEVER display raw IBANs, keys, session IDs, app IDs, or OAuth codes.
	for _, forbidden := range []string{"DE89370400440532013000", "PRIVATE KEY", "sess-cb-001", "eb-app-001", "oauth-code-1"} {
		if strings.Contains(htmlBody, forbidden) {
			t.Fatalf("callback HTML leaked sensitive value %q: %s", forbidden, htmlBody)
		}
	}
	if sawCode != "oauth-code-1" {
		t.Fatalf("expected upstream CreateSession to receive code=oauth-code-1, got %q", sawCode)
	}

	// Verify connection transitioned to active with encrypted session_id + accounts and consent expiry.
	activeConn, err := st.GetConnection(ctx, wsID, authzResp.ConnectionID)
	if err != nil {
		t.Fatalf("GetConnection active: %v", err)
	}
	if activeConn.Status != "active" || activeConn.ConsentExpiresAt == nil || !activeConn.ConsentExpiresAt.Equal(validUntil) {
		t.Fatalf("expected active connection with consent expiry %v, got status=%s exp=%v", validUntil, activeConn.Status, activeConn.ConsentExpiresAt)
	}
	plainCfg, err := vault.DecryptString(activeConn.EncryptedConfig, connector.ConnectionAAD(wsID, activeConn.ID))
	if err != nil {
		t.Fatalf("DecryptString updated connection config: %v", err)
	}
	var storedCfg enablebanking.Config
	if err := json.Unmarshal([]byte(plainCfg), &storedCfg); err != nil {
		t.Fatalf("unmarshal stored config: %v", err)
	}
	if storedCfg.SessionID != "sess-cb-001" || len(storedCfg.Accounts) != 1 {
		t.Fatalf("unexpected decrypted connection config: session_id=%q accounts=%d", storedCfg.SessionID, len(storedCfg.Accounts))
	}

	// Verify initial sync populated account (masked IBAN + int64 minor balance) and transaction.
	accts, err := st.ListAccounts(ctx, wsID)
	if err != nil || len(accts) != 1 {
		t.Fatalf("expected 1 synced account, got %+v err=%v", accts, err)
	}
	if accts[0].BalanceMinor != 152045 || accts[0].IBANMasked != "DE89 **** **** **** 3000" {
		t.Fatalf("unexpected synced account: %+v", accts[0])
	}
	txs, err := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: wsID})
	if err != nil || len(txs) != 1 || txs[0].AmountMinor != -4999 {
		t.Fatalf("expected 1 synced transaction (-4999 EUR), got %+v err=%v", txs, err)
	}

	// 4. Replayed state MUST be rejected (single-use enforcement).
	replayRec := doJSONReq(t, h, http.MethodGet, callbackPath, nil, ownerCookie, "")
	if replayRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on replayed OAuth state, got %d", replayRec.Code)
	}

	// 5. Expired state MUST be rejected and purged.
	if err := st.CreateOAuthState(ctx, &domain.OAuthState{
		State:        "expired-state-token",
		WorkspaceID:  wsID,
		ConnectionID: authzResp.ConnectionID,
		ExpiresAt:    time.Now().UTC().Add(-2 * time.Minute),
	}); err != nil {
		t.Fatalf("CreateOAuthState expired: %v", err)
	}
	expRec := doJSONReq(t, h, http.MethodGet, "/api/v1/connections/enable-banking/callback?code=c1&state=expired-state-token", nil, ownerCookie, "")
	if expRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on expired OAuth state, got %d", expRec.Code)
	}
	if _, err := st.GetOAuthState(ctx, "expired-state-token"); err != store.ErrNotFound {
		t.Fatalf("expected expired OAuth state to be deleted, got %v", err)
	}

	// 6. Upstream OAuth error param must return 400 with escaped HTML (no XSS).
	errRec := doJSONReq(t, h, http.MethodGet, "/api/v1/connections/enable-banking/callback?error=%3Cscript%3Ealert(1)%3C/script%3E", nil, ownerCookie, "")
	if errRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on OAuth error callback, got %d", errRec.Code)
	}
	if strings.Contains(errRec.Body.String(), "<script>") {
		t.Fatalf("callback HTML did not escape error parameter: %s", errRec.Body.String())
	}

	// 7. Device-initiated consent (ADR-0009): the callback hands state+code back to the app via the
	// omerta:// deep link without consuming it, and only the initiating device can complete it.
	devKey, devPub := newDeviceKey(t)
	pairOffer := decodeBody[pairingResp](t, doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pairings", nil, ownerCookie, "").Body.Bytes())
	devPair := decodeBody[pairResp](t, doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pair", map[string]string{"secret": pairOffer.Secret, "name": "Phone", "public_key": devPub}, nil, "").Body.Bytes())
	otherOffer := decodeBody[pairingResp](t, doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pairings", nil, ownerCookie, "").Body.Bytes())
	otherDev := decodeBody[pairResp](t, doJSONReq(t, h, http.MethodPost, "/api/v1/devices/pair", map[string]string{"secret": otherOffer.Secret, "name": "Tablet"}, nil, "").Body.Bytes())
	ch := decodeBody[struct {
		Challenge string `json:"challenge"`
		Message   string `json:"message"`
	}](t, doJSONReq(t, h, http.MethodPost, "/api/v1/devices/current/elevation/challenge", nil, nil, devPair.Token).Body.Bytes())
	if rec := doJSONReq(t, h, http.MethodPost, "/api/v1/devices/current/elevation", map[string]string{"challenge": ch.Challenge, "signature": signElevation(t, devKey, ch.Message)}, nil, devPair.Token); rec.Code != http.StatusOK {
		t.Fatalf("elevate: %d %s", rec.Code, rec.Body.String())
	}
	devAuthz := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/connections/enable-banking/authorize", map[string]string{
		"name": "Phone Bank", "app_id": "eb-app-001", "private_key_pem": pemStr, "aspsp_name": "Demo Bank DE",
		"country": "DE", "psu_type": "personal", "redirect_url": "https://omerta.example.test/api/v1/connections/enable-banking/callback",
	}, nil, devPair.Token)
	if devAuthz.Code != http.StatusCreated {
		t.Fatalf("device authorize: %d %s", devAuthz.Code, devAuthz.Body.String())
	}
	var devAuthzResp struct {
		ConnectionID string `json:"connection_id"`
		State        string `json:"state"`
	}
	_ = json.Unmarshal(devAuthz.Body.Bytes(), &devAuthzResp)
	devCb := doJSONReq(t, h, http.MethodGet, "/api/v1/connections/enable-banking/callback?code=oauth-code-2&state="+url.QueryEscape(devAuthzResp.State), nil, nil, "")
	if devCb.Code != http.StatusSeeOther || !strings.HasPrefix(devCb.Header().Get("Location"), "omerta://enable-banking/callback?") || !strings.Contains(devCb.Header().Get("Location"), "code=oauth-code-2") {
		t.Fatalf("device callback must deep-link into the app: %d %q", devCb.Code, devCb.Header().Get("Location"))
	}
	completePath := "/api/v1/workspaces/" + wsID + "/connections/enable-banking/complete"
	completeBody := map[string]string{"state": devAuthzResp.State, "code": "oauth-code-2"}
	if rec := doJSONReq(t, h, http.MethodPost, completePath, completeBody, ownerCookie, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("browser session must not use the device completion endpoint: %d", rec.Code)
	}
	if rec := doJSONReq(t, h, http.MethodPost, completePath, completeBody, nil, otherDev.Token); rec.Code != http.StatusBadRequest {
		t.Fatalf("another device must not complete the consent: %d", rec.Code)
	}
	done := doJSONReq(t, h, http.MethodPost, completePath, completeBody, nil, devPair.Token)
	if done.Code != http.StatusOK || !strings.Contains(done.Body.String(), `"status":"active"`) || sawCode != "oauth-code-2" {
		t.Fatalf("device completion failed: %d %s (code %q)", done.Code, done.Body.String(), sawCode)
	}
	if rec := doJSONReq(t, h, http.MethodPost, completePath, completeBody, nil, devPair.Token); rec.Code != http.StatusBadRequest {
		t.Fatalf("device completion replay must fail: %d", rec.Code)
	}
}
