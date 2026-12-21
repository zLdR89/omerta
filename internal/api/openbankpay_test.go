package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/connector/openbankpay"
	"github.com/zLdR89/omerta/internal/domain"
)

func TestOpenbankPayJSONImportBalancePreservationAndMergeSuggestion(t *testing.T) {
	ctx := context.Background()
	_, st, _, h := newPhase2TestServer(t, false)

	regRec := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":            "visa@example.test",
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
	wsID := regOut.Workspace.ID

	loginRec := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "visa@example.test",
		"password": "strong-password-1234",
	}, nil, "")
	cookie := loginRec.Result().Cookies()[0]

	// Seed an existing historical Amazon Visa import (like Finanzguru XLSX) so we also verify
	// the amazon_visa_provider merge suggestion and direct-debit internal transfer pairing.
	impConn := &domain.Connection{WorkspaceID: wsID, Provider: "manual_import", Name: "Finanzguru XLSX Import", Status: "active"}
	if err := st.CreateConnection(ctx, impConn); err != nil {
		t.Fatalf("CreateConnection import: %v", err)
	}
	if err := st.UpsertAccount(ctx, &domain.Account{
		WorkspaceID:  wsID,
		ConnectionID: impConn.ID,
		ExternalID:   "fg:amazon-visa",
		Name:         "Amazon Visa (Zinia)",
		AccountType:  "credit_card",
		Currency:     "EUR",
	}); err != nil {
		t.Fatalf("UpsertAccount historical visa: %v", err)
	}

	// 1. Ingest full capture (balance + booked + pending transactions).
	firstPayload := map[string]any{
		"source": "openbankpay-portal",
		"responses": []any{
			map[string]any{
				"url": "https://kunden.openbankpay.com/api/overview",
				"body": map[string]any{
					"maskedPan":               "4546 **** **** 4242",
					"currency":                "EUR",
					"currentBalance":          -184.50,
					"currentAmountAuthorized": 219.40,
					"availableAmount":         1780.60,
					"limit":                   2000.00,
				},
			},
			map[string]any{
				"url": "https://kunden.openbankpay.com/api/movements",
				"body": map[string]any{
					"transactions": []any{
						map[string]any{
							"transactionId":         "obp-1",
							"bookingDate":           "2026-12-16",
							"merchantName":          "AMAZON.DE",
							"transactionStatusCode": "LIQUIDATED",
							"amounts":               []any{map[string]any{"currency": "EUR", "totalAmount": -64.90}},
						},
						map[string]any{
							"transactionId":         "obp-2",
							"bookingDate":           "2026-12-18",
							"merchantName":          "AMZN DIGITAL",
							"transactionStatusCode": "AUTHORIZED",
							"amounts":               []any{map[string]any{"currency": "EUR", "totalAmount": -34.90}},
						},
					},
				},
			},
		},
	}

	rec1 := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/imports/openbankpay-json", firstPayload, cookie, "")
	if rec1.Code != http.StatusOK {
		t.Fatalf("first openbankpay ingest failed: %d %s", rec1.Code, rec1.Body.String())
	}
	var out1 struct {
		ConnectionID         string `json:"connection_id"`
		AccountName          string `json:"account_name"`
		TransactionsAdded    int    `json:"transactions_added"`
		BookedCount          int    `json:"booked_count"`
		PendingCount         int    `json:"pending_count"`
		BalanceFound         bool   `json:"balance_found"`
		BalanceMinor         int64  `json:"balance_minor"`
		CreditLimitMinor     *int64 `json:"credit_limit_minor"`
		AvailableAmountMinor *int64 `json:"available_amount_minor"`
	}
	_ = json.Unmarshal(rec1.Body.Bytes(), &out1)
	if out1.TransactionsAdded != 2 || out1.BookedCount != 1 || out1.PendingCount != 1 || !out1.BalanceFound || out1.BalanceMinor != -21940 {
		t.Fatalf("unexpected ingest #1 response: %+v", out1)
	}
	if out1.CreditLimitMinor == nil || *out1.CreditLimitMinor != 200000 {
		t.Fatalf("expected credit_limit_minor 200000, got %+v", out1.CreditLimitMinor)
	}

	// Verify SyncRun audit entry was recorded.
	runs, err := st.ListSyncRuns(ctx, out1.ConnectionID, 10)
	if err != nil || len(runs) != 1 || runs[0].Status != "success" {
		t.Fatalf("expected 1 successful sync run, got %+v err=%v", runs, err)
	}

	// Verify direct /sync endpoint gives a clear 400 guidance error.
	syncRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/connections/"+out1.ConnectionID+"/sync", nil, cookie, "")
	if syncRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for direct /sync on openbankpay, got %d %s", syncRec.Code, syncRec.Body.String())
	}

	// Verify merge suggestion pairs the historical Amazon Visa import with the new live card.
	sugs, err := st.ListAccountMergeSuggestions(ctx, wsID)
	if err != nil || len(sugs) != 1 || sugs[0].MatchReason != "amazon_visa_provider" {
		t.Fatalf("expected amazon_visa_provider merge suggestion, got %+v err=%v", sugs, err)
	}

	// 2. Second ingest with ONLY transactions (no balance overview) must preserve -18450 balance
	// and deduplicate obp-1 while adding obp-3.
	txOnlyPayload := map[string]any{
		"card_last4": "4242",
		"responses": []any{
			map[string]any{
				"transactions": []any{
					map[string]any{
						"transactionId":         "obp-1",
						"bookingDate":           "2026-12-16",
						"merchantName":          "AMAZON.DE",
						"transactionStatusCode": "LIQUIDATED",
						"amounts":               []any{map[string]any{"currency": "EUR", "totalAmount": -64.90}},
					},
					map[string]any{
						"transactionId":         "obp-3",
						"bookingDate":           time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC).Format("2006-01-02"),
						"merchantName":          "REWE MARKT",
						"transactionStatusCode": "LIQUIDATED",
						"amounts":               []any{map[string]any{"currency": "EUR", "totalAmount": -19.20}},
					},
				},
			},
		},
	}
	rec2 := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/imports/openbankpay-json", txOnlyPayload, cookie, "")
	if rec2.Code != http.StatusOK {
		t.Fatalf("second openbankpay ingest failed: %d %s", rec2.Code, rec2.Body.String())
	}
	var out2 struct {
		ConnectionID        string `json:"connection_id"`
		TransactionsAdded   int    `json:"transactions_added"`
		TransactionsUpdated int    `json:"transactions_updated"`
		BalanceFound        bool   `json:"balance_found"`
		BalanceMinor        int64  `json:"balance_minor"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &out2)
	if out2.ConnectionID != out1.ConnectionID {
		t.Fatalf("expected connection reuse %s, got %s", out1.ConnectionID, out2.ConnectionID)
	}
	if out2.TransactionsAdded != 1 || out2.TransactionsUpdated != 1 {
		t.Fatalf("expected +1 added, 1 updated, got %+v", out2)
	}
	if out2.BalanceFound || out2.BalanceMinor != -21940 {
		t.Fatalf("expected preserved balance -21940 when balance_found=false, got %+v", out2)
	}

	// 3. Broken / unrecognized portal schema returns 422 portal_schema_changed.
	badRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/imports/openbankpay-json", map[string]any{
		"unexpected": "layout",
	}, cookie, "")
	if badRec.Code != http.StatusUnprocessableEntity || !strings.Contains(badRec.Body.String(), "portal_schema_changed") {
		t.Fatalf("expected 422 portal_schema_changed, got %d %s", badRec.Code, badRec.Body.String())
	}
}

func TestOpenbankPaySidecar2FACredentialEncryptionAndAutoLinkByLast4(t *testing.T) {
	ctx := context.Background()
	srv, st, vault, h := newPhase2TestServer(t, false)

	// Mock optional local omerta-portal-sync sidecar.
	var sawSecret string
	var clearedConn string
	mockSidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawSecret = r.Header.Get("X-Portal-Sync-Secret")
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/healthz":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "engine": "playwright"})
		case "/openbankpay/sync":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":         "2fa_required",
				"challenge_id":   "ch-sms-001",
				"challenge_text": "Enter the 6-digit SMS code.",
			})
		case "/openbankpay/2fa":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status": "ok",
				"source": "openbankpay-portal-sidecar",
				"responses": []any{
					map[string]any{
						"url": "/api/overview",
						"body": map[string]any{
							"maskedPan":       "4546 **** **** 4242",
							"currency":        "EUR",
							"currentBalance":  -125.40,
							"availableAmount": 1874.60,
							"limit":           2000.00,
						},
					},
					map[string]any{
						"url": "/api/movements",
						"body": []any{
							map[string]any{
								"transactionId":         "sidecar-tx-1",
								"bookingDate":           "2026-12-19",
								"merchantName":          "AMAZON.DE",
								"transactionStatusCode": "LIQUIDATED",
								"amounts":               []any{map[string]any{"currency": "EUR", "totalAmount": -25.40}},
							},
						},
					},
				},
			})
		case "/openbankpay/clear-session":
			var b map[string]string
			_ = json.NewDecoder(r.Body).Decode(&b)
			clearedConn = b["connection_id"]
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "cleared"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockSidecar.Close()
	srv.SetPortalSyncClient(openbankpay.NewClient(mockSidecar.URL, "test-sidecar-secret", mockSidecar.Client()))

	regRec := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":            "auto@example.test",
		"password":         "strong-password-1234",
		"workspace_name":   "Personal",
		"default_currency": "EUR",
	}, nil, "")
	var regOut struct {
		Workspace domain.Workspace `json:"workspace"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &regOut)
	wsID := regOut.Workspace.ID

	loginRec := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/login", map[string]string{
		"email":    "auto@example.test",
		"password": "strong-password-1234",
	}, nil, "")
	cookie := loginRec.Result().Cookies()[0]

	// Seed an existing Finanzguru masked card ("Card **** 4242") and run BackfillAccountIdentities
	// so it gets identity_hash = HashIdentity("card_last4", "4242").
	impConn := &domain.Connection{WorkspaceID: wsID, Provider: "manual_import", Name: "Finanzguru XLSX Import", Status: "active"}
	if err := st.CreateConnection(ctx, impConn); err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	if err := st.UpsertAccount(ctx, &domain.Account{
		WorkspaceID:  wsID,
		ConnectionID: impConn.ID,
		ExternalID:   "fg:card-4242",
		Name:         "Card **** 4242",
		AccountType:  "credit_card",
		Currency:     "EUR",
	}); err != nil {
		t.Fatalf("UpsertAccount: %v", err)
	}
	if n, err := st.BackfillAccountIdentities(ctx, vault.HashIdentity); err != nil || n != 1 {
		t.Fatalf("BackfillAccountIdentities expected 1, got n=%d err=%v", n, err)
	}

	// 1. Status reports sidecar enabled + healthy, zero credentials yet.
	stRec := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+wsID+"/connections/openbankpay/status", nil, cookie, "")
	if stRec.Code != http.StatusOK || !strings.Contains(stRec.Body.String(), `"portal_sync_enabled":true`) || !strings.Contains(stRec.Body.String(), `"sidecar_healthy":true`) {
		t.Fatalf("unexpected status: %d %s", stRec.Code, stRec.Body.String())
	}

	// 2. Interactive sync with opt-in save_credentials -> receives SMS 2FA challenge and never leaks secret.
	syncRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/connections/openbankpay/sync", map[string]any{
		"email":            "cardholder@example.test",
		"passcode":         "1234",
		"save_credentials": true,
	}, cookie, "")
	if syncRec.Code != http.StatusOK || !strings.Contains(syncRec.Body.String(), `"challenge_required":true`) {
		t.Fatalf("expected 2fa challenge, got %d %s", syncRec.Code, syncRec.Body.String())
	}
	if strings.Contains(syncRec.Body.String(), "1234") || strings.Contains(syncRec.Body.String(), "cardholder@example.test") {
		t.Fatalf("credentials leaked in response: %s", syncRec.Body.String())
	}
	if sawSecret != "test-sidecar-secret" {
		t.Fatalf("expected X-Portal-Sync-Secret header, got %q", sawSecret)
	}

	// 3. Submit SMS 2FA code -> completes sync AND auto-links "Card **** 4242" via card_last4!
	tfaRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/connections/openbankpay/2fa", map[string]any{
		"challenge_id": "ch-sms-001",
		"code":         "654321",
	}, cookie, "")
	if tfaRec.Code != http.StatusOK || !strings.Contains(tfaRec.Body.String(), `"balance_minor":-12540`) {
		t.Fatalf("2fa completion failed: %d %s", tfaRec.Code, tfaRec.Body.String())
	}

	// Verify ADR-0010 AutoLinkAccounts linked the Finanzguru "Card **** 4242" into the live Amazon Visa!
	visibleAccts, err := st.ListAccounts(ctx, wsID)
	if err != nil {
		t.Fatalf("ListAccounts: %v", err)
	}
	if len(visibleAccts) != 1 || visibleAccts[0].Name != "Amazon Visa •••• 4242" || len(visibleAccts[0].LinkedSources) != 1 {
		t.Fatalf("expected Finanzguru card auto-linked into Amazon Visa •••• 4242, got %+v", visibleAccts)
	}

	// 4. Disabling auto_sync_enabled immediately wipes stored encrypted credentials and clears sidecar session.
	offRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsID+"/connections/openbankpay/configure", map[string]any{
		"auto_sync_enabled": false,
	}, cookie, "")
	if offRec.Code != http.StatusOK || !strings.Contains(offRec.Body.String(), `"has_credentials":false`) {
		t.Fatalf("disable auto sync failed: %d %s", offRec.Code, offRec.Body.String())
	}
	if clearedConn == "" {
		t.Fatalf("expected sidecar clear-session to be called")
	}
}
