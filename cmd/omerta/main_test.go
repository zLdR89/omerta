package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/api"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/connector/enablebanking"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

func TestEnableBankingCLITestCommand(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey: %v", err)
	}
	keyPath := filepath.Join(t.TempDir(), "ephemeral.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(priv),
	})
	if err := os.WriteFile(keyPath, pemBytes, 0o600); err != nil {
		t.Fatalf("write key file: %v", err)
	}

	validUntil := time.Now().UTC().Add(90 * 24 * time.Hour).Format(time.RFC3339)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/aspsps":
			_ = json.NewEncoder(w).Encode(enablebanking.ASPSPListResponse{
				ASPSPs: []enablebanking.ASPSP{{Name: "Demo Bank", Country: "DE"}},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/auth":
			_ = json.NewEncoder(w).Encode(enablebanking.AuthResponse{URL: "https://bank.example.test/consent"})
		case r.Method == http.MethodGet && r.URL.Path == "/sessions/sess-cli":
			_ = json.NewEncoder(w).Encode(enablebanking.SessionResponse{
				SessionID: "sess-cli",
				Access:    enablebanking.SessionAccess{ValidUntil: validUntil},
				Accounts: []enablebanking.SessionAccount{{
					UID:             "u1",
					AccountID:       enablebanking.AccountIDRef{IBAN: "DE89370400440532013000"},
					Name:            "Demo Checking",
					Currency:        "EUR",
					CashAccountType: "CACC",
				}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/accounts/u1/balances":
			_ = json.NewEncoder(w).Encode(enablebanking.BalancesResponse{
				Balances: []enablebanking.Balance{{BalanceAmount: enablebanking.Amount{Amount: "1234.56", Currency: "EUR"}, BalanceType: "CLBD"}},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/accounts/u1/transactions":
			_ = json.NewEncoder(w).Encode(enablebanking.TransactionsResponse{})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	var out bytes.Buffer
	err = runConnector([]string{
		"test", "enable-banking",
		"--app-id", "app-cli-1",
		"--key", keyPath,
		"--base-url", srv.URL,
		"--country", "DE",
		"--aspsp", "Demo Bank",
		"--redirect-url", "http://127.0.0.1:8080/callback",
		"--session-id", "sess-cli",
	}, &out)
	if err != nil {
		t.Fatalf("runConnector failed: %v", err)
	}

	got := out.String()
	if !strings.Contains(got, "found 1 ASPSPs") || !strings.Contains(got, "https://bank.example.test/consent") || !strings.Contains(got, "1234.56 EUR") {
		t.Fatalf("unexpected CLI output:\n%s", got)
	}
	// Ensure raw IBAN is NEVER printed; only masked IBAN appears.
	if strings.Contains(got, "DE89370400440532013000") || !strings.Contains(got, "DE89 **** **** **** 3000") {
		t.Fatalf("CLI output must mask IBAN:\n%s", got)
	}
}

func TestBackfillEnableBankingApps(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "backfill.db"))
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

	user := &domain.User{ID: "u-bf-1", Email: "bf@example.test", PasswordHash: "hash", Role: "admin"}
	if err := st.CreateUser(ctx, user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	ws := &domain.Workspace{ID: "ws-bf-1", Name: "Personal", Kind: "personal", DefaultCurrency: "EUR"}
	if err := st.CreateWorkspace(ctx, ws, user.ID); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey: %v", err)
	}
	pemStr := string(pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(priv),
	}))
	rawCfg, _ := json.Marshal(enablebanking.Config{
		AppID:         "recovered-app-id-1",
		PrivateKeyPEM: pemStr,
		SessionID:     "sess-1",
	})
	encCfg, err := vault.EncryptString(string(rawCfg), connector.ConnectionAAD(ws.ID, "conn-eb-1"))
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}
	if err := st.CreateConnection(ctx, &domain.Connection{
		ID:              "conn-eb-1",
		WorkspaceID:     ws.ID,
		Provider:        enablebanking.ProviderName,
		Name:            "Legacy C24",
		Status:          "active",
		EncryptedConfig: encCfg,
	}); err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}

	n, err := backfillEnableBankingApps(ctx, st, vault)
	if err != nil {
		t.Fatalf("backfillEnableBankingApps #1: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 recovered app, got %d", n)
	}

	apps, err := st.ListEnableBankingApps(ctx, ws.ID)
	if err != nil || len(apps) != 1 {
		t.Fatalf("ListEnableBankingApps: %+v err=%v", apps, err)
	}
	if apps[0].AppID != "recovered-app-id-1" {
		t.Fatalf("unexpected app_id: %q", apps[0].AppID)
	}
	decPEM, err := vault.DecryptString(apps[0].EncryptedPrivateKey, api.EnableBankingAppAAD(apps[0].WorkspaceID, apps[0].ID))
	if err != nil || !strings.Contains(decPEM, "RSA PRIVATE KEY") {
		t.Fatalf("failed to decrypt recovered private key: err=%v", err)
	}

	// Second call must be a no-op (idempotent).
	n2, err := backfillEnableBankingApps(ctx, st, vault)
	if err != nil || n2 != 0 {
		t.Fatalf("expected idempotent 0 on second backfill, got n=%d err=%v", n2, err)
	}
}
