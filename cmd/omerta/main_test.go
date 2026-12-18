package main

import (
	"bytes"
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

	"github.com/zLdR89/omerta/internal/connector/enablebanking"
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
