package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/intel"
	"github.com/zLdR89/omerta/internal/notify"
)

func TestPhase25MultiWorkspaceMCPBudgetsPortfolioNotificationsAndFinTS(t *testing.T) {
	ctx := context.Background()
	srv, st, vault, h := newPhase2TestServer(t, false)

	// Mock Webhook receiver for Notifications
	webhookHits := 0
	mockHook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		webhookHits++
		w.WriteHeader(http.StatusOK)
	}))
	defer mockHook.Close()
	srv.SetNotifier(notify.NewService(st, vault, mockHook.Client(), nil))

	// Mock FinTS 3.0 read-only bank gateway (step 1: SCA challenge, step 2: MT940 statement)
	fintsStep := 0
	mockFinTS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fintsStep++
		var reply string
		if fintsStep == 1 {
			reply = "HNHBK:1:3+000000000100+300+dlg-p25+1'HIRMG:2:2+3955::App approval required'HITAN:3:6+S++ref-p25+Approve in app'HNHBS:4:1+1'"
		} else {
			mt := ":20:START\n:25:DE89370400440532013000\n:60F:C260101EUR500,00\n:61:2601100110D20,00N005NONREF\n:86:166?20Coffee Shop?32Cafe Nord\n:62F:C260110EUR480,00\n-"
			reply = "HNHBK:1:3+000000000200+300+dlg-p25+2'HIKAZ:2:6+@100@" + mt + "'HNHBS:3:1+2'"
		}
		_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString([]byte(reply))))
	}))
	defer mockFinTS.Close()
	srv.SetFinTSHTTPClient(mockFinTS.Client())

	// Register & login user
	regRec := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/register", map[string]string{
		"email":            "p25@example.test",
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
		"email":    "p25@example.test",
		"password": "strong-password-1234",
	}, nil, "")
	cookie := loginRec.Result().Cookies()[0]

	// Create second Business workspace
	bizRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces", map[string]string{
		"name":             "Business",
		"kind":             "business",
		"default_currency": "EUR",
	}, cookie, "")
	var wsBiz domain.Workspace
	_ = json.Unmarshal(bizRec.Body.Bytes(), &wsBiz)

	// 1. FinTS Read-Only connection + interactive ephemeral PIN sync + TAN submit
	fintsConnRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsPersonal+"/connections/fints", map[string]string{
		"name":         "ING FinTS",
		"blz":          "50010517",
		"fints_url":    mockFinTS.URL,
		"user_id":      "1234567890",
		"account_iban": "DE89370400440532013000",
		"account_name": "ING Giro",
	}, cookie, "")
	if fintsConnRec.Code != http.StatusCreated {
		t.Fatalf("create fints conn: %d %s", fintsConnRec.Code, fintsConnRec.Body.String())
	}
	var fintsConn domain.Connection
	_ = json.Unmarshal(fintsConnRec.Body.Bytes(), &fintsConn)

	sync1 := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsPersonal+"/connections/fints/"+fintsConn.ID+"/sync", map[string]string{
		"pin": "ephemeral-pin-999",
	}, cookie, "")
	if sync1.Code != http.StatusAccepted {
		t.Fatalf("expected 202 SCA challenge, got %d %s", sync1.Code, sync1.Body.String())
	}
	var chal struct {
		ChallengeRequired bool   `json:"challenge_required"`
		DialogID          string `json:"dialog_id"`
		OrderRef          string `json:"order_ref"`
	}
	_ = json.Unmarshal(sync1.Body.Bytes(), &chal)
	if !chal.ChallengeRequired || chal.DialogID != "dlg-p25" {
		t.Fatalf("unexpected SCA challenge: %+v", chal)
	}
	// Verify PIN was NEVER persisted in encrypted_config!
	storedFinTS, _ := st.GetConnection(ctx, wsPersonal, fintsConn.ID)
	if strings.Contains(storedFinTS.EncryptedConfig, "ephemeral-pin-999") {
		t.Fatalf("FinTS PIN leaked into stored connection!")
	}

	sync2 := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsPersonal+"/connections/fints/"+fintsConn.ID+"/tan-submit", map[string]string{
		"pin":       "ephemeral-pin-999",
		"dialog_id": chal.DialogID,
		"order_ref": chal.OrderRef,
		"tan":       "654321",
	}, cookie, "")
	if sync2.Code != http.StatusOK {
		t.Fatalf("fints tan-submit failed: %d %s", sync2.Code, sync2.Body.String())
	}

	// Verify global GET /api/v1/accounts sees the synced account across workspaces
	allAcctsRec := doJSONReq(t, h, http.MethodGet, "/api/v1/accounts", nil, cookie, "")
	if allAcctsRec.Code != http.StatusOK || !strings.Contains(allAcctsRec.Body.String(), "ING Giro") {
		t.Fatalf("GET /api/v1/accounts failed: %d %s", allAcctsRec.Code, allAcctsRec.Body.String())
	}

	// 2. Budgets CRUD & Status
	cats, _ := st.ListCategories(ctx, wsPersonal)
	budRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsPersonal+"/budgets", map[string]any{
		"category_id":         cats[0].ID,
		"period":              "monthly",
		"limit_minor":         10000,
		"currency":            "EUR",
		"alert_threshold_pct": 80,
	}, cookie, "")
	if budRec.Code != http.StatusCreated {
		t.Fatalf("create budget: %d %s", budRec.Code, budRec.Body.String())
	}
	budStRec := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+wsPersonal+"/budgets/status", nil, cookie, "")
	if budStRec.Code != http.StatusOK {
		t.Fatalf("budget status: %d %s", budStRec.Code, budStRec.Body.String())
	}

	// 3. Portfolio CSV import & Net Worth (Cash 480.00 + Depot 1250.00 = 1730.00 EUR)
	csvBody := "ISIN;Wertpapier;Stück;Buy-In;Kurs;Wert;Währung\nIE00B4L5Y983;World ETF;12,5;80,00;100,00;1250,00;EUR\n"
	impRec := doJSONReq(t, h, http.MethodPost, "/api/v1/workspaces/"+wsPersonal+"/imports/portfolio-csv", map[string]string{
		"csv":      csvBody,
		"currency": "EUR",
	}, cookie, "")
	if impRec.Code != http.StatusOK {
		t.Fatalf("import portfolio csv: %d %s", impRec.Code, impRec.Body.String())
	}

	nwRec := doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+wsPersonal+"/analytics/net-worth", nil, cookie, "")
	if nwRec.Code != http.StatusOK {
		t.Fatalf("net-worth: %d %s", nwRec.Code, nwRec.Body.String())
	}
	var nwOut struct {
		NetWorth []intel.CurrencyNetWorth `json:"net_worth"`
	}
	_ = json.Unmarshal(nwRec.Body.Bytes(), &nwOut)
	if len(nwOut.NetWorth) != 1 || nwOut.NetWorth[0].CashBalanceMinor != 48000 || nwOut.NetWorth[0].PortfolioMarketMinor != 125000 || nwOut.NetWorth[0].TotalNetWorthMinor != 173000 {
		t.Fatalf("unexpected net worth: %+v", nwOut.NetWorth)
	}

	// 4. Notification Channel (ntfy preset) + encrypted config + Test delivery
	chRec := doJSONReq(t, h, http.MethodPost, "/api/v1/notifications/channels", map[string]any{
		"name":   "Homelab ntfy",
		"preset": "ntfy",
		"config": map[string]string{
			"url":   mockHook.URL,
			"topic": "omerta-test",
			"token": "secret-ntfy-tok",
		},
		"events": []string{"consent_expiring", "price_increase"},
	}, cookie, "")
	if chRec.Code != http.StatusCreated {
		t.Fatalf("create notification channel: %d %s", chRec.Code, chRec.Body.String())
	}
	if strings.Contains(chRec.Body.String(), "secret-ntfy-tok") {
		t.Fatalf("notification channel response leaked secret token!")
	}
	var ch domain.NotificationChannel
	_ = json.Unmarshal(chRec.Body.Bytes(), &ch)

	testChRec := doJSONReq(t, h, http.MethodPost, "/api/v1/notifications/channels/"+ch.ID+"/test", nil, cookie, "")
	if testChRec.Code != http.StatusOK || webhookHits != 1 {
		t.Fatalf("test notification failed: code=%d hits=%d body=%s", testChRec.Code, webhookHits, testChRec.Body.String())
	}

	// 5. Multi-Workspace Read-Only MCP Token (all_workspaces: true) -> list_workspaces, budget_status, portfolio_summary
	tokRec := doJSONReq(t, h, http.MethodPost, "/api/v1/tokens", map[string]any{
		"name":           "Global Read-Only MCP",
		"workspace_id":   wsPersonal,
		"all_workspaces": true,
		"scopes":         []string{auth.ScopeReadAccounts, auth.ScopeReadAnalytics, auth.ScopeReadTransactions},
		"pii_mode":       "strict",
	}, cookie, "")
	if tokRec.Code != http.StatusCreated {
		t.Fatalf("create global multi-ws token: %d %s", tokRec.Code, tokRec.Body.String())
	}
	var tokOut struct {
		RawToken string `json:"raw_token"`
	}
	_ = json.Unmarshal(tokRec.Body.Bytes(), &tokOut)

	// Call MCP list_workspaces & portfolio_summary & cross-workspace list_accounts(business)
	for _, call := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"list_workspaces", map[string]any{}, "Business"},
		{"budget_status", map[string]any{"workspace_id": wsPersonal}, "budgets"},
		{"portfolio_summary", map[string]any{"workspace_id": wsPersonal}, "173000"},
		{"list_accounts", map[string]any{"workspace_id": wsBiz.ID}, "accounts"},
	} {
		rpcBody, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      call.name,
				"arguments": call.args,
			},
		})
		req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(rpcBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+tokOut.RawToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), call.want) {
			t.Fatalf("MCP tool %s failed: code=%d body=%s", call.name, rec.Code, rec.Body.String())
		}
	}

	// Verify unused time import check isn't triggered by asserting a timestamp check.
	_ = time.Now()
}
