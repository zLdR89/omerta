package enablebanking

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func generateEphemeralRSAKey(t *testing.T) (*rsa.PrivateKey, []byte) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("rsa.GenerateKey: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(priv),
	})
	return priv, pemBytes
}

func TestSignJWTVerifiableWithRS256(t *testing.T) {
	priv, pemBytes := generateEphemeralRSAKey(t)
	parsed, err := ParseRSAPrivateKey(pemBytes)
	if err != nil {
		t.Fatalf("ParseRSAPrivateKey: %v", err)
	}

	tok, err := SignJWT("app-test-123", parsed, time.Unix(1700000000, 0), time.Hour)
	if err != nil {
		t.Fatalf("SignJWT: %v", err)
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		t.Fatalf("expected 3 JWT segments, got %d", len(parts))
	}

	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatalf("decode header: %v", err)
	}
	var hdr map[string]string
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		t.Fatalf("unmarshal header: %v", err)
	}
	if hdr["alg"] != "RS256" || hdr["kid"] != "app-test-123" {
		t.Fatalf("unexpected header: %+v", hdr)
	}

	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("decode sig: %v", err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&priv.PublicKey, crypto.SHA256, digest[:], sig); err != nil {
		t.Fatalf("JWT signature verification failed: %v", err)
	}
}

func TestEnableBankingClientAndConnectorMockedHTTP(t *testing.T) {
	_, pemBytes := generateEphemeralRSAKey(t)
	validUntil := time.Now().UTC().Add(89 * 24 * time.Hour).Truncate(time.Second)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/aspsps":
			_ = json.NewEncoder(w).Encode(ASPSPListResponse{
				ASPSPs: []ASPSP{{Name: "Demo Bank DE", Country: "DE", MaximumConsentValidity: 7776000, Logo: "https://enablebanking.com/brands/DE/Demo/"}},
			})

		case r.Method == http.MethodPost && r.URL.Path == "/auth":
			var req AuthRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if !req.Access.Balances || !req.Access.Transactions {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(AuthResponse{
				URL:             "https://bank.example.test/oauth?state=" + req.State,
				AuthorizationID: "auth-001",
			})

		case r.Method == http.MethodPost && r.URL.Path == "/sessions":
			_ = json.NewEncoder(w).Encode(SessionResponse{
				SessionID: "sess-001",
				Access:    SessionAccess{ValidUntil: validUntil.Format(time.RFC3339)},
				Accounts: []SessionAccount{{
					UID:             "acct-uid-1",
					AccountID:       AccountIDRef{IBAN: "DE89370400440532013000"},
					Name:            "Synthetic Checking",
					Currency:        "EUR",
					CashAccountType: "CACC",
				}},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/sessions/sess-001":
			// Real Enable Banking GET /sessions/{id} returns `accounts` as UID strings
			// and optional richer metadata in `accounts_data`.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"session_id": "sess-001",
				"status":     "AUTHORIZED",
				"aspsp":      map[string]string{"name": "Demo Bank DE", "country": "DE"},
				"access":     map[string]string{"valid_until": validUntil.Format(time.RFC3339Nano)},
				"accounts":   []string{"acct-uid-1"},
				"accounts_data": []SessionAccount{{
					UID:             "acct-uid-1",
					AccountID:       AccountIDRef{IBAN: "DE89370400440532013000"},
					Name:            "Synthetic Checking",
					Currency:        "EUR",
					CashAccountType: "CACC",
				}},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/accounts/acct-uid-1/balances":
			_ = json.NewEncoder(w).Encode(BalancesResponse{
				Balances: []Balance{
					{BalanceAmount: Amount{Amount: "1520.45", Currency: "EUR"}, BalanceType: "CLBD", ReferenceDate: "2026-01-15"},
				},
			})

		case r.Method == http.MethodGet && r.URL.Path == "/accounts/acct-uid-1/transactions":
			if r.URL.Query().Get("continuation_key") == "" {
				_ = json.NewEncoder(w).Encode(TransactionsResponse{
					ContinuationKey: "page-2",
					Transactions: []RawTransaction{{
						EntryReference:        "ref-001",
						BookingDate:           "2026-01-10",
						ValueDate:             "2026-01-10",
						TransactionAmount:     Amount{Amount: "49.99", Currency: "EUR"},
						CreditDebitIndicator:  "DBIT",
						Creditor:              &Party{Name: "Cloud Fiber GmbH"},
						CreditorAccount:       &AccountIDRef{IBAN: "DE00000000000000000000"},
						RemittanceInformation: []string{"Fiber Internet Jan 2026"},
						Status:                "BOOK",
					}},
				})
			} else {
				_ = json.NewEncoder(w).Encode(TransactionsResponse{
					Transactions: []RawTransaction{{
						EntryReference:        "ref-002",
						BookingDate:           "2026-01-01",
						TransactionAmount:     Amount{Amount: "3200.00", Currency: "EUR"},
						CreditDebitIndicator:  "CRDT",
						Debtor:                &Party{Name: "Synthetic Employer AG"},
						RemittanceInformation: []string{"Salary January"},
						Status:                "BOOK",
					}},
				})
			}

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	ctx := context.Background()
	client, err := NewClient("app-123", pemBytes, srv.URL, srv.Client())
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	aspsps, err := client.ListASPSPs(ctx, "DE")
	if err != nil || len(aspsps) != 1 || aspsps[0].Name != "Demo Bank DE" {
		t.Fatalf("ListASPSPs: %+v err=%v", aspsps, err)
	}

	authResp, err := client.StartAuthorization(ctx, AuthRequest{
		ASPSP:       ASPSPRef{Name: "Demo Bank DE", Country: "DE"},
		State:       "st-1",
		RedirectURL: "http://127.0.0.1:8080/callback",
	})
	if err != nil || !strings.Contains(authResp.URL, "state=st-1") {
		t.Fatalf("StartAuthorization: %+v err=%v", authResp, err)
	}

	sessResp, err := client.CreateSession(ctx, "oauth-code-1")
	if err != nil || sessResp.SessionID != "sess-001" {
		t.Fatalf("CreateSession: %+v err=%v", sessResp, err)
	}

	// Test full Connector.Sync including pagination & DBIT/CRDT int64 minor-unit parsing
	conn := NewConnector(srv.Client())
	cfgBytes, _ := json.Marshal(Config{
		AppID:         "app-123",
		PrivateKeyPEM: string(pemBytes),
		BaseURL:       srv.URL,
		SessionID:     sessResp.SessionID,
	})

	syncRes, err := conn.Sync(ctx, cfgBytes, nil)
	if err != nil {
		t.Fatalf("Connector.Sync: %v", err)
	}
	if len(syncRes.Accounts) != 1 || syncRes.Accounts[0].BalanceMinor != 152045 {
		t.Fatalf("unexpected synced accounts: %+v", syncRes.Accounts)
	}
	if len(syncRes.Transactions) != 2 {
		t.Fatalf("expected 2 paginated transactions, got %d", len(syncRes.Transactions))
	}
	if syncRes.Transactions[0].AmountMinor != -4999 || syncRes.Transactions[0].CounterpartyName != "Cloud Fiber GmbH" {
		t.Fatalf("unexpected debit transaction: %+v", syncRes.Transactions[0])
	}
	if syncRes.Transactions[1].AmountMinor != 320000 || syncRes.Transactions[1].CounterpartyName != "Synthetic Employer AG" {
		t.Fatalf("unexpected credit transaction: %+v", syncRes.Transactions[1])
	}
	if syncRes.BankLogoURL != "https://enablebanking.com/brands/DE/Demo/" {
		t.Fatalf("expected the bank logo from the ASPSP list, got %q", syncRes.BankLogoURL)
	}
	if syncRes.ConsentExpiresAt == nil || !syncRes.ConsentExpiresAt.Equal(validUntil) {
		t.Fatalf("expected consent expiry %v, got %v", validUntil, syncRes.ConsentExpiresAt)
	}
}

func TestSessionResponseUnmarshalUIDStringsAndMerge(t *testing.T) {
	// Case 1: GET /sessions/{id} returning only UID strings in accounts (no accounts_data).
	raw := []byte(`{"session_id":"s1","status":"AUTHORIZED","accounts":["uid-1","uid-2"],"access":{"valid_until":"2027-03-16T20:25:17.123456+00:00"}}`)
	var resp SessionResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("Unmarshal UID-only session: %v", err)
	}
	if len(resp.Accounts) != 2 || resp.Accounts[0].UID != "uid-1" || resp.Accounts[1].UID != "uid-2" {
		t.Fatalf("unexpected parsed accounts: %+v", resp.Accounts)
	}

	// Merging with cached CreateSession metadata preserves IBAN, name, currency, and account type.
	cached := []SessionAccount{{
		UID:             "uid-1",
		AccountID:       AccountIDRef{IBAN: "DE89370400440532013000"},
		Name:            "Primary Giro",
		Currency:        "EUR",
		CashAccountType: "CACC",
	}}
	merged := mergeSessionAccounts(resp.Accounts, cached)
	if len(merged) != 2 || merged[0].Name != "Primary Giro" || merged[0].AccountID.IBAN != "DE89370400440532013000" {
		t.Fatalf("mergeSessionAccounts failed to preserve cached metadata: %+v", merged)
	}
}

func TestEnableBankingPayPalNonIBANIdentity(t *testing.T) {
	raw := []byte(`{
		"session_id": "sess-pp-1",
		"status": "AUTHORIZED",
		"accounts": [
			{
				"uid": "pp-uid-1",
				"account_id": {"other": {"identification": "Demo@Omerta.Local", "scheme_name": "EMAL"}},
				"identification_hash": "eb-hash-abc",
				"name": "PayPal EUR",
				"currency": "EUR",
				"cash_account_type": "CASH"
			},
			{
				"uid": "pp-uid-2",
				"account_id": {},
				"identification_hashes": ["eb-hash-xyz"],
				"name": "PayPal USD",
				"currency": "USD",
				"cash_account_type": "CASH"
			}
		],
		"access": {"valid_until": "2027-03-16T20:25:17Z"}
	}`)
	var resp SessionResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("Unmarshal PayPal session: %v", err)
	}
	if len(resp.Accounts) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(resp.Accounts))
	}
	if got := extractAccountIdentity(resp.Accounts[0]); got != "email:demo@omerta.local" {
		t.Fatalf("expected email identity, got %q", got)
	}
	if got := extractAccountIdentity(resp.Accounts[1]); got != "eb_hash:eb-hash-xyz" {
		t.Fatalf("expected eb_hash identity, got %q", got)
	}

	liveOnlyUIDs := []SessionAccount{{UID: "pp-uid-1"}, {UID: "pp-uid-2"}}
	merged := mergeSessionAccounts(liveOnlyUIDs, resp.Accounts)
	if got := extractAccountIdentity(merged[0]); got != "email:demo@omerta.local" {
		t.Fatalf("expected preserved email identity after merge, got %q", got)
	}
	if got := extractAccountIdentity(merged[1]); got != "eb_hash:eb-hash-xyz" {
		t.Fatalf("expected preserved eb_hash after merge, got %q", got)
	}
}
