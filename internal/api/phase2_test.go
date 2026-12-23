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
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/connector/enablebanking"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/mcp"
	"github.com/zLdR89/omerta/internal/store"
)

func newPhase2TestServer(t *testing.T, disableReg bool) (*Server, *store.Store, *crypto.Vault, http.Handler) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "phase2.db"))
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
	authSvc.SetDisableRegistration(disableReg)
	reg := connector.NewRegistry()
	syncSvc := connector.NewSyncService(st, vault, reg, nil)
	mcpSrv := mcp.NewServer(st, authSvc, "test")

	srv := NewServer(st, vault, authSvc, syncSvc, nil, mcpSrv, nil)
	srv.SetSystemInfo(SystemInfo{Version: "test-p2"})
	return srv, st, vault, srv.Handler()
}

func TestRegistrationLockAndAuthStatus(t *testing.T) {
	_, _, _, h := newPhase2TestServer(t, true)

	// Before any user exists: uninitialized, registration enabled for initial admin bootstrap.
	stRec := doJSONReq(t, h, http.MethodGet, "/api/v1/auth/status", nil, nil, "")
	if stRec.Code != http.StatusOK {
		t.Fatalf("auth status 1: %d %s", stRec.Code, stRec.Body.String())
	}
	var st1 struct {
		Initialized         bool `json:"initialized"`
		RegistrationEnabled bool `json:"registration_enabled"`
	}
	_ = json.Unmarshal(stRec.Body.Bytes(), &st1)
	if st1.Initialized || !st1.RegistrationEnabled {
		t.Fatalf("expected uninitialized+enabled before first user, got %+v", st1)
	}

	// First user registration succeeds.
	r1 := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    "admin@example.test",
		"password": "strong-password-1234",
	}, nil, "")
	if r1.Code != http.StatusCreated {
		t.Fatalf("first register failed: %d %s", r1.Code, r1.Body.String())
	}

	// After first user exists with OMERTA_DISABLE_REGISTRATION=true: locked & zero user info leaked.
	stRec2 := doJSONReq(t, h, http.MethodGet, "/api/v1/auth/status", nil, nil, "")
	if strings.Contains(stRec2.Body.String(), "admin@example.test") {
		t.Fatalf("auth status leaked user email: %s", stRec2.Body.String())
	}
	var st2 struct {
		Initialized         bool `json:"initialized"`
		RegistrationEnabled bool `json:"registration_enabled"`
	}
	_ = json.Unmarshal(stRec2.Body.Bytes(), &st2)
	if !st2.Initialized || st2.RegistrationEnabled {
		t.Fatalf("expected initialized+locked after first user, got %+v", st2)
	}

	// Second registration attempt MUST return 403 Forbidden.
	r2 := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    "attacker@example.test",
		"password": "strong-password-5678",
	}, nil, "")
	if r2.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden when registration locked, got %d %s", r2.Code, r2.Body.String())
	}
}

func TestPhase2WorkspacesPersonsMergeAndMoveWithAADReencryption(t *testing.T) {
	ctx := context.Background()
	_, st, vault, h := newPhase2TestServer(t, false)

	// Register & login user.
	regRec := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":            "owner@example.test",
		"password":         "strong-password-1234",
		"workspace_name":   "Personal",
		"default_currency": "EUR",
	}, nil, "")
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", regRec.Code, regRec.Body.String())
	}
	var regOut struct {
		Workspace domain.Workspace `json:"workspace"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &regOut)
	wsPersonal := regOut.Workspace.ID

	loginRec := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "owner@example.test",
		"password": "strong-password-1234",
	}, nil, "")
	cookie := loginRec.Result().Cookies()[0]

	// Create Business workspace with kind="business".
	bizRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces", map[string]string{
		"name":             "Freelance Studio",
		"kind":             "business",
		"default_currency": "EUR",
	}, cookie, "")
	if bizRec.Code != http.StatusCreated {
		t.Fatalf("create business workspace: %d %s", bizRec.Code, bizRec.Body.String())
	}
	var wsBiz domain.Workspace
	_ = json.Unmarshal(bizRec.Body.Bytes(), &wsBiz)
	if wsBiz.Kind != "business" {
		t.Fatalf("expected kind=business, got %+v", wsBiz)
	}

	// Update workspace kind to household.
	updRec := doJSONReq(t, h, http.MethodPut, "/api/v1/workspaces/"+wsPersonal, map[string]string{
		"name": "Family Vault",
		"kind": "household",
	}, cookie, "")
	if updRec.Code != http.StatusOK {
		t.Fatalf("update workspace: %d %s", updRec.Code, updRec.Body.String())
	}
	var updatedWS domain.Workspace
	_ = json.Unmarshal(updRec.Body.Bytes(), &updatedWS)
	if updatedWS.Kind != "household" || updatedWS.Name != "Family Vault" {
		t.Fatalf("unexpected updated workspace: %+v", updatedWS)
	}

	// Create Person in workspace.
	pRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsPersonal+"/persons", map[string]any{
		"name":      "Alex",
		"color":     "#51dba4",
		"is_shared": false,
	}, cookie, "")
	if pRec.Code != http.StatusCreated {
		t.Fatalf("create person: %d %s", pRec.Code, pRec.Body.String())
	}
	var person domain.Person
	_ = json.Unmarshal(pRec.Body.Bytes(), &person)

	// Create a live encrypted connection & an imported connection sharing the same IBAN hash.
	liveConnRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsPersonal+"/connections", map[string]any{
		"provider": "enable_banking",
		"name":     "Live Checking Bank",
		"status":   "active",
		"config":   map[string]string{"session_id": "secret-session-123"},
	}, cookie, "")
	if liveConnRec.Code != http.StatusCreated {
		t.Fatalf("create live conn: %d %s", liveConnRec.Code, liveConnRec.Body.String())
	}
	var liveConn domain.Connection
	_ = json.Unmarshal(liveConnRec.Body.Bytes(), &liveConn)

	impConn := &domain.Connection{
		WorkspaceID: wsPersonal,
		Provider:    "manual_import",
		Name:        "Finanzguru XLSX Import",
		Status:      "active",
	}
	_ = st.CreateConnection(ctx, impConn)

	ibanHash := vault.HashIBAN("DE89370400440532013000")
	now := time.Now().UTC()
	liveAcct := &domain.Account{
		WorkspaceID:  wsPersonal,
		ConnectionID: liveConn.ID,
		ExternalID:   "eb-uid-1",
		Name:         "Live Giro",
		IBANMasked:   "DE89 **** **** **** 3000",
		IBANHash:     ibanHash,
		AccountType:  "checking",
		Currency:     "EUR",
		BalanceMinor: 500000,
	}
	impAcct := &domain.Account{
		WorkspaceID:  wsPersonal,
		ConnectionID: impConn.ID,
		ExternalID:   "fg-uid-1",
		Name:         "Imported Giro",
		IBANMasked:   "DE89 **** **** **** 3000",
		IBANHash:     ibanHash,
		AccountType:  "checking",
		Currency:     "EUR",
		BalanceMinor: 120000,
	}
	_ = st.UpsertAccount(ctx, liveAcct)
	_ = st.UpsertAccount(ctx, impAcct)

	// Assign person to live account via PATCH /accounts/{id}.
	patchAcct := doJSONReq(t, h, http.MethodPatch, "/api/v1/workspaces/"+wsPersonal+"/accounts/"+liveAcct.ID, map[string]string{
		"person_id": person.ID,
	}, cookie, "")
	if patchAcct.Code != http.StatusOK {
		t.Fatalf("patch account person_id: %d %s", patchAcct.Code, patchAcct.Body.String())
	}

	// Nickname and hidden flag via PATCH, manual order via POST /accounts/order.
	nickRec := doJSONReq(t, h, http.MethodPatch, "/api/v1/workspaces/"+wsPersonal+"/accounts/"+impAcct.ID, map[string]any{
		"nickname": "Old giro", "hidden": true,
	}, cookie, "")
	var nicked domain.Account
	_ = json.Unmarshal(nickRec.Body.Bytes(), &nicked)
	if nickRec.Code != http.StatusOK || nicked.Nickname != "Old giro" || !nicked.Hidden {
		t.Fatalf("patch nickname/hidden: %d %s", nickRec.Code, nickRec.Body.String())
	}
	orderRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsPersonal+"/accounts/order", map[string]any{
		"account_ids": []string{impAcct.ID, liveAcct.ID},
	}, cookie, "")
	var ordered struct {
		Accounts []domain.Account `json:"accounts"`
	}
	_ = json.Unmarshal(orderRec.Body.Bytes(), &ordered)
	if orderRec.Code != http.StatusOK || len(ordered.Accounts) != 2 || ordered.Accounts[0].ID != impAcct.ID {
		t.Fatalf("reorder accounts: %d %s", orderRec.Code, orderRec.Body.String())
	}
	// Stored bank logos are linked from accounts and served only to signed-in users.
	if _, err := st.BackfillBankNames(ctx); err != nil {
		t.Fatalf("backfill bank names: %v", err)
	}
	if err := st.PutBankLogo(ctx, "livechecking", "image/png", []byte("\x89PNG"), "https://enablebanking.com/x"); err != nil {
		t.Fatalf("put logo: %v", err)
	}
	listRec := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+wsPersonal+"/accounts", nil, cookie, "")
	if !strings.Contains(listRec.Body.String(), `"bank_logo":"/api/v1/bank-logos/livechecking"`) {
		t.Fatalf("account list lacks bank_logo: %s", listRec.Body.String())
	}
	logoRec := doJSONReq(t, h, http.MethodGet, "/api/v1/bank-logos/livechecking", nil, cookie, "")
	if logoRec.Code != http.StatusOK || logoRec.Header().Get("Content-Type") != "image/png" ||
		!strings.Contains(logoRec.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("logo: %d %v", logoRec.Code, logoRec.Header())
	}
	if anon := doJSONReq(t, h, http.MethodGet, "/api/v1/bank-logos/livechecking", nil, nil, ""); anon.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous logo: want 401, got %d", anon.Code)
	}
	if missing := doJSONReq(t, h, http.MethodGet, "/api/v1/bank-logos/unknown", nil, cookie, ""); missing.Code != http.StatusNotFound {
		t.Fatalf("missing logo: want 404, got %d", missing.Code)
	}

	if bad := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsPersonal+"/accounts/order", map[string]any{
		"account_ids": []string{"00000000-0000-0000-0000-000000000000"},
	}, cookie, ""); bad.Code != http.StatusBadRequest {
		t.Fatalf("reorder unknown account: want 400, got %d", bad.Code)
	}

	// Add overlapping + unique historical transactions.
	_, _ = st.UpsertTransaction(ctx, &domain.Transaction{
		WorkspaceID:      wsPersonal,
		AccountID:        liveAcct.ID,
		DedupHash:        "live-tx-1",
		BookingDate:      now.AddDate(0, 0, -5),
		AmountMinor:      -2500,
		Currency:         "EUR",
		CounterpartyName: "Bakery Nord",
		Status:           "booked",
	})
	_, _ = st.UpsertTransaction(ctx, &domain.Transaction{
		WorkspaceID:      wsPersonal,
		AccountID:        impAcct.ID,
		DedupHash:        "imp-tx-overlap",
		BookingDate:      now.AddDate(0, 0, -5),
		AmountMinor:      -2500,
		Currency:         "EUR",
		CounterpartyName: "Bakery Nord GmbH",
		Status:           "booked",
	})
	_, _ = st.UpsertTransaction(ctx, &domain.Transaction{
		WorkspaceID:      wsPersonal,
		AccountID:        impAcct.ID,
		DedupHash:        "imp-tx-older",
		BookingDate:      now.AddDate(0, -2, 0),
		AmountMinor:      -9900,
		Currency:         "EUR",
		CounterpartyName: "Historic Telecom",
		Status:           "booked",
	})

	// Merge suggestions should detect the IBAN hash match.
	suggRec := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+wsPersonal+"/accounts/merge-suggestions", nil, cookie, "")
	if suggRec.Code != http.StatusOK {
		t.Fatalf("merge suggestions: %d %s", suggRec.Code, suggRec.Body.String())
	}
	var suggOut struct {
		Suggestions []domain.AccountMergeSuggestion `json:"suggestions"`
	}
	_ = json.Unmarshal(suggRec.Body.Bytes(), &suggOut)
	if len(suggOut.Suggestions) != 1 || suggOut.Suggestions[0].SourceAccount.ID != impAcct.ID || suggOut.Suggestions[0].TargetAccount.ID != liveAcct.ID {
		t.Fatalf("unexpected merge suggestions: %+v", suggOut.Suggestions)
	}

	// Execute merge via API.
	mergeRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsPersonal+"/accounts/merge", map[string]any{
		"source_account_id": impAcct.ID,
		"target_account_id": liveAcct.ID,
		"dry_run":           false,
	}, cookie, "")
	if mergeRec.Code != http.StatusOK {
		t.Fatalf("merge accounts: %d %s", mergeRec.Code, mergeRec.Body.String())
	}
	var mergeOut domain.AccountMergeResult
	_ = json.Unmarshal(mergeRec.Body.Bytes(), &mergeOut)
	if mergeOut.TransactionsMoved != 1 || mergeOut.TransactionsDeduplicated != 1 || mergeOut.SourceDeleted {
		t.Fatalf("unexpected merge result: %+v", mergeOut)
	}

	// Verify transactions filter by person_id + total count + analytics cashflow.
	txRec := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+wsPersonal+"/transactions?person_id="+person.ID, nil, cookie, "")
	if txRec.Code != http.StatusOK {
		t.Fatalf("list transactions by person: %d %s", txRec.Code, txRec.Body.String())
	}
	var txOut struct {
		Transactions []domain.Transaction `json:"transactions"`
		Total        int                  `json:"total"`
	}
	_ = json.Unmarshal(txRec.Body.Bytes(), &txOut)
	if txOut.Total != 2 || len(txOut.Transactions) != 2 {
		t.Fatalf("expected 2 merged transactions for person, got total=%d len=%d", txOut.Total, len(txOut.Transactions))
	}

	cfRec := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+wsPersonal+"/analytics/cashflow?months=6", nil, cookie, "")
	if cfRec.Code != http.StatusOK {
		t.Fatalf("cashflow analytics: %d %s", cfRec.Code, cfRec.Body.String())
	}

	// Move live connection from Personal -> Business workspace and verify AES-256-GCM AAD re-encryption!
	moveRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsPersonal+"/connections/"+liveConn.ID+"/move", map[string]string{
		"target_workspace_id": wsBiz.ID,
	}, cookie, "")
	if moveRec.Code != http.StatusOK {
		t.Fatalf("move connection: %d %s", moveRec.Code, moveRec.Body.String())
	}
	movedConn, err := st.GetConnection(ctx, wsBiz.ID, liveConn.ID)
	if err != nil {
		t.Fatalf("GetConnection after move: %v", err)
	}
	// Old AAD MUST fail decryption.
	if _, err := vault.DecryptString(movedConn.EncryptedConfig, connector.ConnectionAAD(wsPersonal, liveConn.ID)); err == nil {
		t.Fatalf("expected decryption with old workspace AAD to fail after move")
	}
	// New AAD MUST decrypt cleanly to original secret.
	plain, err := vault.DecryptString(movedConn.EncryptedConfig, connector.ConnectionAAD(wsBiz.ID, liveConn.ID))
	if err != nil || !strings.Contains(plain, "secret-session-123") {
		t.Fatalf("expected decryption with new workspace AAD to succeed, got plain=%q err=%v", plain, err)
	}
}

func TestEnableBankingKeyGeneratorReusableAppsAndASPSPs(t *testing.T) {
	ctx := context.Background()
	mockEB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/aspsps":
			_ = json.NewEncoder(w).Encode(enablebanking.ASPSPListResponse{
				ASPSPs: []enablebanking.ASPSP{
					{Name: "ING", Country: "DE", MaximumConsentValidity: 7776000},
					{Name: "C24 Bank", Country: "DE", MaximumConsentValidity: 15552000},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/auth":
			_ = json.NewEncoder(w).Encode(enablebanking.AuthResponse{
				URL: "https://bank.example.test/consent",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockEB.Close()

	srv, st, vault, h := newPhase2TestServer(t, false)
	srv.SetEnableBankingClientOptions(mockEB.URL, mockEB.Client())

	regRec := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":    "eb@example.test",
		"password": "strong-password-1234",
	}, nil, "")
	var regOut struct {
		Workspace domain.Workspace `json:"workspace"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &regOut)
	wsID := regOut.Workspace.ID

	loginRec := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "eb@example.test",
		"password": "strong-password-1234",
	}, nil, "")
	cookie := loginRec.Result().Cookies()[0]

	// 1. Generate 4096-bit RSA keypair + self-signed X.509 PEM certificate.
	genRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/connections/enable-banking/generate-key", map[string]string{
		"name": "My EU Personal App",
	}, cookie, "")
	if genRec.Code != http.StatusCreated {
		t.Fatalf("generate-key failed: %d %s", genRec.Code, genRec.Body.String())
	}
	// Security invariant: private key MUST NEVER appear in response.
	if strings.Contains(genRec.Body.String(), "PRIVATE KEY") {
		t.Fatalf("generate-key leaked private key in response!")
	}
	var genOut struct {
		ID             string `json:"id"`
		CertificatePEM string `json:"certificate_pem"`
		CallbackURL    string `json:"callback_url"`
		HasPrivateKey  bool   `json:"has_private_key"`
	}
	_ = json.Unmarshal(genRec.Body.Bytes(), &genOut)
	if genOut.ID == "" || !genOut.HasPrivateKey || !strings.Contains(genOut.CertificatePEM, "-----BEGIN CERTIFICATE-----") {
		t.Fatalf("unexpected generate-key output: %+v", genOut)
	}
	if !strings.HasSuffix(genOut.CallbackURL, "/api/v1/connections/enable-banking/callback") {
		t.Fatalf("unexpected callback_url: %q", genOut.CallbackURL)
	}

	// Verify certificate is a valid 4096-bit RSA self-signed X.509 certificate valid ~365 days.
	block, _ := pem.Decode([]byte(genOut.CertificatePEM))
	if block == nil {
		t.Fatalf("certificate_pem is not valid PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("ParseCertificate: %v", err)
	}
	pubRSA, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok || pubRSA.N.BitLen() != 4096 {
		t.Fatalf("expected 4096-bit RSA key in certificate, got ok=%v bits=%d", ok, pubRSA.N.BitLen())
	}
	days := cert.NotAfter.Sub(cert.NotBefore).Hours() / 24
	if days < 364 || days > 366 {
		t.Fatalf("expected ~365 day cert validity, got %.1f days", days)
	}

	// Verify private key stored encrypted at rest with workspace AAD.
	storedApp, err := st.GetEnableBankingApp(ctx, wsID, genOut.ID)
	if err != nil {
		t.Fatalf("GetEnableBankingApp: %v", err)
	}
	if strings.Contains(storedApp.EncryptedPrivateKey, "PRIVATE KEY") {
		t.Fatalf("private key was stored unencrypted")
	}
	plainPriv, err := vault.DecryptString(storedApp.EncryptedPrivateKey, EnableBankingAppAAD(wsID, storedApp.ID))
	if err != nil || !strings.Contains(plainPriv, "BEGIN PRIVATE KEY") {
		t.Fatalf("failed decrypting stored private key: %v", err)
	}

	// 2. Save Enable Banking Application ID onto the generated app credential.
	updApp := doJSONReq(t, h, http.MethodPut, "/api/v1/workspaces/"+wsID+"/connections/enable-banking/apps/"+genOut.ID, map[string]string{
		"app_id": "eb-prod-app-uuid-001",
	}, cookie, "")
	if updApp.Code != http.StatusOK {
		t.Fatalf("update app_id failed: %d %s", updApp.Code, updApp.Body.String())
	}

	// 3. Query searchable live ASPSP list using stored app_ref.
	aspspRec := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+wsID+"/connections/enable-banking/aspsps?country=DE&app_ref="+genOut.ID, nil, cookie, "")
	if aspspRec.Code != http.StatusOK {
		t.Fatalf("list ASPSPs failed: %d %s", aspspRec.Code, aspspRec.Body.String())
	}
	var aspspOut struct {
		ASPSPs []enablebanking.ASPSP `json:"aspsps"`
	}
	_ = json.Unmarshal(aspspRec.Body.Bytes(), &aspspOut)
	if len(aspspOut.ASPSPs) != 2 || aspspOut.ASPSPs[0].Name != "C24 Bank" {
		t.Fatalf("expected sorted ASPSPs [C24 Bank, ING], got %+v", aspspOut.ASPSPs)
	}

	// 4. Authorize a bank using only app_ref (no private_key_pem upload needed!).
	authzRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/connections/enable-banking/authorize", map[string]string{
		"app_ref":    genOut.ID,
		"aspsp_name": "C24 Bank",
		"country":    "DE",
		"psu_type":   "personal",
	}, cookie, "")
	if authzRec.Code != http.StatusCreated {
		t.Fatalf("authorize with app_ref failed: %d %s", authzRec.Code, authzRec.Body.String())
	}
	var authzOut struct {
		ConnectionID string `json:"connection_id"`
	}
	_ = json.Unmarshal(authzRec.Body.Bytes(), &authzOut)

	// 5. Renew consent on existing connection via renew_connection_id (reuses connection ID).
	renewRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/connections/enable-banking/authorize", map[string]string{
		"renew_connection_id": authzOut.ConnectionID,
		"aspsp_name":          "C24 Bank",
		"country":             "DE",
	}, cookie, "")
	if renewRec.Code != http.StatusCreated {
		t.Fatalf("renew authorize failed: %d %s", renewRec.Code, renewRec.Body.String())
	}
	var renewOut struct {
		ConnectionID string `json:"connection_id"`
	}
	_ = json.Unmarshal(renewRec.Body.Bytes(), &renewOut)
	if renewOut.ConnectionID != authzOut.ConnectionID {
		t.Fatalf("expected renew to reuse connection ID %s, got %s", authzOut.ConnectionID, renewOut.ConnectionID)
	}
}

func TestEmbeddedSPARoutingAndAPIIsolation(t *testing.T) {
	srv, _, _, h := newPhase2TestServer(t, false)
	srv.SetFrontendFS(fstest.MapFS{
		"index.html":           &fstest.MapFile{Data: []byte("<!doctype html><html><body>OMERTA_SPA</body></html>")},
		"manifest.webmanifest": &fstest.MapFile{Data: []byte(`{"name":"Omerta"}`)},
		"assets/app-123.js":    &fstest.MapFile{Data: []byte("console.log('ok');")},
	})

	// Root serves SPA index.html.
	rRoot := doJSONReq(t, h, http.MethodGet, "/", nil, nil, "")
	if rRoot.Code != http.StatusOK || !strings.Contains(rRoot.Body.String(), "OMERTA_SPA") {
		t.Fatalf("GET / failed: %d %s", rRoot.Code, rRoot.Body.String())
	}

	// Client-side SPA deep route falls back to index.html.
	rDeep := doJSONReq(t, h, http.MethodGet, "/settings/connections", nil, nil, "")
	if rDeep.Code != http.StatusOK || !strings.Contains(rDeep.Body.String(), "OMERTA_SPA") {
		t.Fatalf("GET /settings/connections failed: %d %s", rDeep.Code, rDeep.Body.String())
	}

	// Static hashed asset gets immutable cache header.
	rAsset := doJSONReq(t, h, http.MethodGet, "/assets/app-123.js", nil, nil, "")
	if rAsset.Code != http.StatusOK || !strings.Contains(rAsset.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("GET /assets/app-123.js failed: %d cc=%q", rAsset.Code, rAsset.Header().Get("Cache-Control"))
	}

	// Missing API route MUST return 404 JSON, NEVER SPA index.html.
	rMissingAPI := doJSONReq(t, h, http.MethodGet, "/api/v1/does-not-exist", nil, nil, "")
	if rMissingAPI.Code != http.StatusNotFound || strings.Contains(rMissingAPI.Body.String(), "OMERTA_SPA") {
		t.Fatalf("GET /api/v1/does-not-exist leaked SPA: %d %s", rMissingAPI.Code, rMissingAPI.Body.String())
	}

	// Health probes remain untouched JSON.
	rReady := doJSONReq(t, h, http.MethodGet, "/readyz", nil, nil, "")
	if rReady.Code != http.StatusOK || !strings.Contains(rReady.Body.String(), `"ready"`) {
		t.Fatalf("GET /readyz failed: %d %s", rReady.Code, rReady.Body.String())
	}
}

func TestPersonShortNameCrossWorkspaceEBAppAndDismissedContract(t *testing.T) {
	ctx := context.Background()
	srv, st, _, h := newPhase2TestServer(t, false)

	mockEB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && r.URL.Path == "/auth" {
			_ = json.NewEncoder(w).Encode(enablebanking.AuthResponse{
				URL:             "https://bank.example.test/consent-cross-ws",
				AuthorizationID: "auth-cross-1",
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer mockEB.Close()
	srv.SetEnableBankingClientOptions(mockEB.URL, mockEB.Client())

	regRec := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":            "ux@example.test",
		"password":         "strong-password-1234",
		"workspace_name":   "Personal",
		"default_currency": "EUR",
	}, nil, "")
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", regRec.Code, regRec.Body.String())
	}
	var regOut struct {
		Workspace domain.Workspace `json:"workspace"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &regOut)
	ws1 := regOut.Workspace.ID

	loginRec := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "ux@example.test",
		"password": "strong-password-1234",
	}, nil, "")
	cookie := loginRec.Result().Cookies()[0]

	// Create second workspace owned by same user.
	ws2Rec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces", map[string]string{
		"name":             "Studio",
		"kind":             "business",
		"default_currency": "EUR",
	}, cookie, "")
	if ws2Rec.Code != http.StatusCreated {
		t.Fatalf("create ws2: %d %s", ws2Rec.Code, ws2Rec.Body.String())
	}
	var ws2 domain.Workspace
	_ = json.Unmarshal(ws2Rec.Body.Bytes(), &ws2)

	// 1. Person short_name create, update & length validation.
	pCreate := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+ws1+"/persons", map[string]any{
		"name":       "Hans Otto",
		"short_name": "HO",
		"color":      "#10b981",
	}, cookie, "")
	if pCreate.Code != http.StatusCreated {
		t.Fatalf("create person: %d %s", pCreate.Code, pCreate.Body.String())
	}
	var p domain.Person
	_ = json.Unmarshal(pCreate.Body.Bytes(), &p)
	if p.ShortName != "HO" {
		t.Fatalf("expected short_name HO, got %q", p.ShortName)
	}

	pBad := doJSONReq(t, h, http.MethodPut, "/api/v1/workspaces/"+ws1+"/persons/"+p.ID, map[string]any{
		"name":       "Hans Otto",
		"short_name": "TooLongBadge",
	}, cookie, "")
	if pBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for >8 char short_name, got %d %s", pBad.Code, pBad.Body.String())
	}

	pUpd := doJSONReq(t, h, http.MethodPut, "/api/v1/workspaces/"+ws1+"/persons/"+p.ID, map[string]any{
		"name":       "Sam-Lee",
		"short_name": "Sam",
	}, cookie, "")
	if pUpd.Code != http.StatusOK {
		t.Fatalf("update person: %d %s", pUpd.Code, pUpd.Body.String())
	}
	var pAfter domain.Person
	_ = json.Unmarshal(pUpd.Body.Bytes(), &pAfter)
	if pAfter.Name != "Sam-Lee" || pAfter.ShortName != "Sam" {
		t.Fatalf("unexpected updated person: %+v", pAfter)
	}

	// 2. Enable Banking app generated in ws1 is reusable from ws2!
	genRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+ws1+"/connections/enable-banking/generate-key", map[string]string{
		"name": "Shared EB App",
	}, cookie, "")
	if genRec.Code != http.StatusCreated {
		t.Fatalf("generate eb app: %d %s", genRec.Code, genRec.Body.String())
	}
	var genApp struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(genRec.Body.Bytes(), &genApp)

	if rec := doJSONReq(t, h, http.MethodPut, "/api/v1/workspaces/"+ws1+"/connections/enable-banking/apps/"+genApp.ID, map[string]string{
		"app_id": "shared-eb-app-uuid",
	}, cookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("update eb app_id: %d %s", rec.Code, rec.Body.String())
	}

	// Listing apps in ws2 returns the app owned in ws1.
	listWS2 := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+ws2.ID+"/connections/enable-banking/apps", nil, cookie, "")
	if listWS2.Code != http.StatusOK || !strings.Contains(listWS2.Body.String(), genApp.ID) {
		t.Fatalf("expected ws2 app listing to include ws1 app %s, got %d %s", genApp.ID, listWS2.Code, listWS2.Body.String())
	}

	// Authorizing a bank in ws2 using ws1's app_ref succeeds.
	authzWS2 := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+ws2.ID+"/connections/enable-banking/authorize", map[string]string{
		"app_ref":    genApp.ID,
		"aspsp_name": "Demo Business Bank",
		"country":    "DE",
		"psu_type":   "business",
	}, cookie, "")
	if authzWS2.Code != http.StatusCreated {
		t.Fatalf("cross-workspace authorize with app_ref failed: %d %s", authzWS2.Code, authzWS2.Body.String())
	}

	// 3. Status-only contract update to "dismissed" preserves fields and removes from forecast.
	due := time.Now().UTC().AddDate(0, 0, 5)
	c := &domain.Contract{
		ID:              "c-dismiss-1",
		WorkspaceID:     ws1,
		Name:            "False Positive Shop",
		ProviderName:    "False Positive Shop",
		AmountMinor:     4999,
		Currency:        "EUR",
		Interval:        "monthly",
		IntervalDays:    30,
		NextDueDate:     &due,
		Status:          "active",
		DetectionSource: "heuristic",
	}
	if err := st.CreateContract(ctx, c); err != nil {
		t.Fatalf("CreateContract: %v", err)
	}

	fcBefore := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+ws1+"/analytics/forecast?horizon_days=30", nil, cookie, "")
	if fcBefore.Code != http.StatusOK || !strings.Contains(fcBefore.Body.String(), "False Positive Shop") {
		t.Fatalf("expected contract in forecast before dismiss: %d %s", fcBefore.Code, fcBefore.Body.String())
	}

	dismissRec := doJSONReq(t, h, http.MethodPut, "/api/v1/workspaces/"+ws1+"/contracts/"+c.ID, map[string]string{
		"status": "dismissed",
	}, cookie, "")
	if dismissRec.Code != http.StatusOK {
		t.Fatalf("dismiss contract failed: %d %s", dismissRec.Code, dismissRec.Body.String())
	}
	var dismissed domain.Contract
	_ = json.Unmarshal(dismissRec.Body.Bytes(), &dismissed)
	if dismissed.Status != "dismissed" || dismissed.Name != "False Positive Shop" || dismissed.AmountMinor != 4999 {
		t.Fatalf("status-only update corrupted contract: %+v", dismissed)
	}

	fcAfter := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+ws1+"/analytics/forecast?horizon_days=30", nil, cookie, "")
	if fcAfter.Code != http.StatusOK || strings.Contains(fcAfter.Body.String(), "False Positive Shop") {
		t.Fatalf("dismissed contract must not appear in forecast: %d %s", fcAfter.Code, fcAfter.Body.String())
	}
}

func TestAppWebVersionUnderM(t *testing.T) {
	web := fstest.MapFS{
		"index.html":      &fstest.MapFile{Data: []byte("OMERTA_SPA")},
		"m/index.html":    &fstest.MapFile{Data: []byte("OMERTA_APP")},
		"m/main.dart.js":  &fstest.MapFile{Data: []byte("app();")},
		"assets/app-1.js": &fstest.MapFile{Data: []byte("web();")},
	}
	srv, _, _, h := newPhase2TestServer(t, false)
	srv.SetFrontendFS(web)

	if r := doJSONReq(t, h, http.MethodGet, "/m", nil, nil, ""); r.Code != http.StatusPermanentRedirect || r.Header().Get("Location") != "/m/" {
		t.Fatalf("GET /m = %d %q, want a redirect to /m/", r.Code, r.Header().Get("Location"))
	}
	for _, p := range []string{"/m/", "/m/transactions"} {
		r := doJSONReq(t, h, http.MethodGet, p, nil, nil, "")
		if r.Code != http.StatusOK || r.Body.String() != "OMERTA_APP" {
			t.Fatalf("GET %s = %d %q, want the app", p, r.Code, r.Body.String())
		}
		csp := r.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "script-src 'self' 'wasm-unsafe-eval';") || strings.Contains(csp, "'unsafe-eval'") || strings.Contains(csp, "http") {
			t.Fatalf("GET %s CSP = %q", p, csp)
		}
	}
	// WebAssembly stays a privilege of the app.
	if r := doJSONReq(t, h, http.MethodGet, "/", nil, nil, ""); r.Body.String() != "OMERTA_SPA" || strings.Contains(r.Header().Get("Content-Security-Policy"), "wasm") {
		t.Fatalf("GET / = %q with CSP %q", r.Body.String(), r.Header().Get("Content-Security-Policy"))
	}
	// A new release is seen at once, an unchanged file is not sent twice.
	first := doJSONReq(t, h, http.MethodGet, "/m/main.dart.js", nil, nil, "")
	tag := first.Header().Get("ETag")
	if first.Header().Get("Cache-Control") != "no-cache" || tag == "" {
		t.Fatalf("main.dart.js cache-control %q etag %q", first.Header().Get("Cache-Control"), tag)
	}
	req := httptest.NewRequest(http.MethodGet, "/m/main.dart.js", nil)
	req.Header.Set("If-None-Match", tag)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("revalidation = %d, want 304", rec.Code)
	}
	if r := doJSONReq(t, h, http.MethodGet, "/m/missing.js", nil, nil, ""); r.Code != http.StatusNotFound {
		t.Fatalf("missing file = %d, want 404", r.Code)
	}
	if r := doJSONReq(t, h, http.MethodGet, "/api/v1/auth/status", nil, nil, ""); !strings.Contains(r.Body.String(), `"mobile_web":true`) {
		t.Fatalf("auth status does not offer the app: %s", r.Body.String())
	}

	// A build without the app says so instead of showing the web UI there.
	delete(web, "m/index.html")
	if r := doJSONReq(t, h, http.MethodGet, "/m/", nil, nil, ""); r.Code != http.StatusNotFound {
		t.Fatalf("GET /m/ without the app = %d, want 404", r.Code)
	}
}
