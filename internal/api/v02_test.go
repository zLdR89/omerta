package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/fx"
	"github.com/zLdR89/omerta/internal/notify"
)

func TestBackupExportAndRestoreRoundTripIdempotent(t *testing.T) {
	srv, st := newTestAPIServer(t)
	h := srv.Handler()
	ctx := context.Background()

	summary, err := demo.Seed(ctx, st, srv.vault, demo.SeedOptions{DBDSN: ":memory:"})
	if err != nil {
		t.Fatalf("demo.Seed: %v", err)
	}

	// Login as demo user.
	loginRec := doCookieReq(h, http.MethodPost, "/api/v1/auth/login", nil, `{"email":"`+demo.DemoEmail+`","password":"`+demo.DemoPassword+`"}`)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("demo login failed: %d", loginRec.Code)
	}
	var demoCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == "omerta_session" {
			demoCookie = c
		}
	}

	// 1. Export full Personal workspace backup JSON.
	expRec := doCookieReq(h, http.MethodGet, "/api/v1/workspaces/"+summary.PersonalWorkspaceID+"/export/backup.json", demoCookie, "")
	if expRec.Code != http.StatusOK {
		t.Fatalf("export backup failed: %d %s", expRec.Code, expRec.Body.String())
	}
	backupJSON := expRec.Body.String()

	// 2. Create a fresh target workspace.
	wsRec := doCookieReq(h, http.MethodPost, "/api/v1/workspaces", demoCookie, `{"name":"Restored Vault","kind":"personal","default_currency":"EUR"}`)
	if wsRec.Code != http.StatusCreated {
		t.Fatalf("create target workspace failed: %d %s", wsRec.Code, wsRec.Body.String())
	}
	var targetWS domain.Workspace
	_ = json.Unmarshal(wsRec.Body.Bytes(), &targetWS)

	// 3. Dry-run restore should preview counts without mutating target workspace.
	dryRec := doCookieReq(h, http.MethodPost, "/api/v1/workspaces/"+targetWS.ID+"/import/backup.json?dry_run=true", demoCookie, backupJSON)
	if dryRec.Code != http.StatusOK {
		t.Fatalf("dry-run restore failed: %d %s", dryRec.Code, dryRec.Body.String())
	}
	var dryRes RestoreResult
	_ = json.Unmarshal(dryRec.Body.Bytes(), &dryRes)
	if !dryRes.DryRun || dryRes.AccountsRestored != 4 || dryRes.ContractsRestored != 13 || dryRes.BudgetsRestored != 5 || dryRes.HoldingsRestored != 5 || dryRes.TransactionsAdded < 250 {
		t.Fatalf("unexpected dry-run restore result: %+v", dryRes)
	}
	acctsBefore, _ := st.ListAccounts(ctx, targetWS.ID)
	if len(acctsBefore) != 0 {
		t.Fatalf("dry-run mutated target workspace: got %d accounts", len(acctsBefore))
	}

	// 4. Real restore into target workspace.
	resRec := doCookieReq(h, http.MethodPost, "/api/v1/workspaces/"+targetWS.ID+"/import/backup.json", demoCookie, backupJSON)
	if resRec.Code != http.StatusOK {
		t.Fatalf("real restore failed: %d %s", resRec.Code, resRec.Body.String())
	}
	var res1 RestoreResult
	_ = json.Unmarshal(resRec.Body.Bytes(), &res1)
	if res1.DryRun || res1.AccountsRestored != 4 || res1.ContractsRestored != 13 || res1.BudgetsRestored != 5 || res1.HoldingsRestored != 5 || res1.TransactionsAdded < 250 {
		t.Fatalf("unexpected restore result: %+v", res1)
	}

	// Verify restored data in target workspace.
	restoredAccts, _ := st.ListAccounts(ctx, targetWS.ID)
	restoredBudgets, _ := st.ListBudgets(ctx, targetWS.ID, "")
	restoredHoldings, _ := st.ListHoldingDetails(ctx, targetWS.ID, "")
	if len(restoredAccts) != 4 || len(restoredBudgets) != 5 || len(restoredHoldings) != 5 {
		t.Fatalf("restored counts mismatch: accts=%d budgets=%d holdings=%d", len(restoredAccts), len(restoredBudgets), len(restoredHoldings))
	}

	// 5. Re-running restore must be 100% idempotent (0 duplicates added).
	res2Rec := doCookieReq(h, http.MethodPost, "/api/v1/workspaces/"+targetWS.ID+"/import/backup.json", demoCookie, backupJSON)
	if res2Rec.Code != http.StatusOK {
		t.Fatalf("second restore failed: %d", res2Rec.Code)
	}
	var res2 RestoreResult
	_ = json.Unmarshal(res2Rec.Body.Bytes(), &res2)
	if res2.AccountsRestored != 0 || res2.TransactionsAdded != 0 || res2.ContractsRestored != 0 || res2.BudgetsRestored != 0 {
		t.Fatalf("expected idempotent 2nd restore (0 newly created), got %+v", res2)
	}

	// 6. Read-only MCP token must be rejected (403).
	reqRO := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+targetWS.ID+"/import/backup.json", bytes.NewBufferString(backupJSON))
	reqRO.Header.Set("Authorization", "Bearer "+demo.DemoMCPToken())
	reqRO.Header.Set("Content-Type", "application/json")
	recRO := httptest.NewRecorder()
	h.ServeHTTP(recRO, reqRO)
	if recRO.Code != http.StatusForbidden {
		t.Fatalf("read-only token backup restore returned %d, want 403", recRO.Code)
	}
}

func TestFinancialDigestPreviewSendAndFXConsolidatedNetWorth(t *testing.T) {
	srv, st := newTestAPIServer(t)
	srv.SetNotifier(notify.NewService(st, srv.vault, &http.Client{Transport: demo.NewSandboxWebhookTransport()}, nil))
	srv.SetFXService(fx.NewService(st, &http.Client{Transport: demo.NewSandboxECBTransport()}))
	srv.SetSystemInfo(SystemInfo{Version: "test", DemoMode: true, DemoSandbox: true})
	h := srv.Handler()
	ctx := context.Background()

	summary, err := demo.Seed(ctx, st, srv.vault, demo.SeedOptions{DBDSN: ":memory:"})
	if err != nil {
		t.Fatalf("demo.Seed: %v", err)
	}

	loginRec := doCookieReq(h, http.MethodPost, "/api/v1/auth/demo-login", nil, "")
	if loginRec.Code != http.StatusOK {
		t.Fatalf("demo-login failed: %d", loginRec.Code)
	}
	var cookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == "omerta_session" {
			cookie = c
		}
	}

	// 1. Weekly Digest Preview (PII-free)
	prevRec := doCookieReq(h, http.MethodPost, "/api/v1/workspaces/"+summary.PersonalWorkspaceID+"/notifications/digest", cookie, `{"period":"weekly","send":false}`)
	if prevRec.Code != http.StatusOK {
		t.Fatalf("digest preview failed: %d %s", prevRec.Code, prevRec.Body.String())
	}
	var prevResp struct {
		Digest struct {
			Period  string `json:"period"`
			Title   string `json:"title"`
			Message string `json:"message"`
		} `json:"digest"`
		Sent int `json:"sent"`
	}
	_ = json.Unmarshal(prevRec.Body.Bytes(), &prevResp)
	if prevResp.Sent != 0 || prevResp.Digest.Period != "weekly" || !strings.Contains(prevResp.Digest.Title, "Weekly Digest") {
		t.Fatalf("unexpected digest preview: %+v", prevResp)
	}
	if strings.Contains(prevResp.Digest.Message, "DE89") {
		t.Fatalf("digest message must remain strictly PII-free (no IBANs)")
	}

	// 2. Monthly Digest Send via sandbox webhook transport
	sendRec := doCookieReq(h, http.MethodPost, "/api/v1/workspaces/"+summary.PersonalWorkspaceID+"/notifications/digest", cookie, `{"period":"monthly","send":true}`)
	if sendRec.Code != http.StatusOK {
		t.Fatalf("digest send failed: %d %s", sendRec.Code, sendRec.Body.String())
	}
	var sendResp struct {
		Sent      int  `json:"sent"`
		Simulated bool `json:"simulated"`
	}
	_ = json.Unmarshal(sendRec.Body.Bytes(), &sendResp)
	if sendResp.Sent != 2 || !sendResp.Simulated {
		t.Fatalf("expected 2 simulated digest deliveries (HA + ntfy), got %+v", sendResp)
	}

	// 3. Automatic Monday weekly digest evaluation & deduplication
	monday := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	nSent1, err := srv.notifier.EvaluateWorkspace(ctx, summary.PersonalWorkspaceID, monday)
	if err != nil || nSent1 == 0 {
		t.Fatalf("Monday EvaluateWorkspace: sent=%d err=%v", nSent1, err)
	}
	nSent2, err := srv.notifier.EvaluateWorkspace(ctx, summary.PersonalWorkspaceID, monday)
	if err != nil || nSent2 != 0 {
		t.Fatalf("expected deduplicated 2nd EvaluateWorkspace on same Monday to send 0, got %d (err=%v)", nSent2, err)
	}

	// 4. FX Rates List & Sandbox ECB Refresh
	fxRec := doCookieReq(h, http.MethodGet, "/api/v1/fx/rates", cookie, "")
	if fxRec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/fx/rates failed: %d", fxRec.Code)
	}
	refRec := doCookieReq(h, http.MethodPost, "/api/v1/fx/refresh", cookie, "")
	if refRec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/fx/refresh failed: %d %s", refRec.Code, refRec.Body.String())
	}
	var refResp struct {
		Updated   int  `json:"updated"`
		Simulated bool `json:"simulated"`
	}
	_ = json.Unmarshal(refRec.Body.Bytes(), &refResp)
	if refResp.Updated < 5 || !refResp.Simulated {
		t.Fatalf("unexpected FX refresh response: %+v", refResp)
	}

	// 5. Multi-Currency Consolidated Net Worth on Nordic Studio UG (EUR + USD -> EUR)
	nwRec := doCookieReq(h, http.MethodGet, "/api/v1/workspaces/"+summary.BusinessWorkspaceID+"/analytics/net-worth?target_currency=EUR", cookie, "")
	if nwRec.Code != http.StatusOK {
		t.Fatalf("GET consolidated net-worth failed: %d %s", nwRec.Code, nwRec.Body.String())
	}
	var nwResp struct {
		NetWorth     []map[string]any        `json:"net_worth"`
		Consolidated fx.ConsolidatedNetWorth `json:"consolidated"`
	}
	_ = json.Unmarshal(nwRec.Body.Bytes(), &nwResp)
	if len(nwResp.NetWorth) != 2 {
		t.Fatalf("expected 2 currencies (EUR + USD) in Nordic Studio UG, got %d", len(nwResp.NetWorth))
	}
	// EUR accounts = 3428000 + 1940000 = 5368000; USD = 1285000 / 1.085 ≈ 1184332 EUR -> total > 6500000
	if nwResp.Consolidated.TargetCurrency != "EUR" || nwResp.Consolidated.TotalNetWorthMinor <= 6500000 || len(nwResp.Consolidated.RatesUsed) == 0 {
		t.Fatalf("unexpected consolidated business net worth: %+v", nwResp.Consolidated)
	}
}
