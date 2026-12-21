package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/domain"
)

func TestExportTransactionsCSVAndFormulaNeutralization(t *testing.T) {
	srv, st := newTestAPIServer(t)
	h := srv.Handler()
	ctx := context.Background()

	wsID, cookie := registerAndLogin(t, h, "export-csv@example.test", "StrongPassCSV123!", "Personal Space")
	conn := &domain.Connection{WorkspaceID: wsID, Provider: "manual_import", Name: "CSV", Status: "active"}
	if err := st.CreateConnection(ctx, conn); err != nil {
		t.Fatalf("create conn: %v", err)
	}
	acct := &domain.Account{
		WorkspaceID:  wsID,
		ConnectionID: conn.ID,
		ExternalID:   "ext-1",
		Name:         "Main Checking",
		AccountType:  "checking",
		Currency:     "EUR",
		BalanceMinor: 123456,
	}
	if err := st.UpsertAccount(ctx, acct); err != nil {
		t.Fatalf("upsert acct: %v", err)
	}

	// Include a malicious formula-injection counterparty and remittance string.
	_, err := st.UpsertTransaction(ctx, &domain.Transaction{
		WorkspaceID:      wsID,
		AccountID:        acct.ID,
		DedupHash:        "exp-tx-1",
		BookingDate:      time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC),
		AmountMinor:      -4299,
		Currency:         "EUR",
		CounterpartyName: "=CMD|' /C calc'!A0",
		RemittanceInfo:   "+SUM(A1:A5)",
		Status:           "booked",
	})
	if err != nil {
		t.Fatalf("upsert tx: %v", err)
	}

	rec := doCookieReq(h, http.MethodGet, "/api/v1/workspaces/"+wsID+"/export/transactions.csv", cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET transactions.csv status = %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("unexpected content-type: %s", rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Header().Get("Content-Disposition"), "omerta-personal-space-transactions-") {
		t.Fatalf("unexpected content-disposition: %s", rec.Header().Get("Content-Disposition"))
	}

	raw := bytes.TrimPrefix(rec.Body.Bytes(), []byte{0xEF, 0xBB, 0xBF})
	rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf("parse exported csv failed: len=%d err=%v", len(rows), err)
	}
	row := rows[1]
	if row[3] != "-42.99" || row[4] != "-4299" || row[5] != "EUR" {
		t.Fatalf("unexpected exact amount formatting: amount=%q minor=%q cur=%q", row[3], row[4], row[5])
	}
	if !strings.HasPrefix(row[6], "'=") || !strings.HasPrefix(row[8], "'+") {
		t.Fatalf("expected CSV formula neutralization on text cells, got counterparty=%q remittance=%q", row[6], row[8])
	}
}

func TestExportWorkspaceBackupJSONSecretFreeAndAuthScoped(t *testing.T) {
	srv, st := newTestAPIServer(t)
	h := srv.Handler()
	ctx := context.Background()

	// Seed full deterministic demo dataset to verify ADR-0001 parity & completeness.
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

	// 1. Admin session backup JSON succeeds and includes all domain collections with ZERO secrets.
	rec := doCookieReq(h, http.MethodGet, "/api/v1/workspaces/"+summary.PersonalWorkspaceID+"/export/backup.json", demoCookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET backup.json status = %d: %s", rec.Code, rec.Body.String())
	}
	bodyStr := rec.Body.String()
	for _, secretMarker := range []string{"encrypted_config", "password_hash", "token_hash", "iban_hash", "identity_hash", `"v1:`, "demo-ha-webhook-token"} {
		if strings.Contains(bodyStr, secretMarker) {
			t.Fatalf("secret or internal hash leaked in workspace JSON backup: %q", secretMarker)
		}
	}

	var parsed struct {
		ExportVersion string                 `json:"export_version"`
		Workspace     domain.Workspace       `json:"workspace"`
		Persons       []domain.Person        `json:"persons"`
		Categories    []domain.Category      `json:"categories"`
		Accounts      []domain.Account       `json:"accounts"`
		Transactions  []domain.Transaction   `json:"transactions"`
		Contracts     []domain.Contract      `json:"contracts"`
		Budgets       []domain.Budget        `json:"budgets"`
		Securities    []domain.Security      `json:"securities"`
		Holdings      []domain.HoldingDetail `json:"holdings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("decode backup json: %v", err)
	}
	if parsed.ExportVersion != "1.0" || parsed.Workspace.Name != "Personal" {
		t.Fatalf("unexpected backup header: %+v", parsed.Workspace)
	}
	if len(parsed.Persons) != 3 || len(parsed.Accounts) != 4 || len(parsed.Contracts) != 13 || len(parsed.Budgets) != 5 || len(parsed.Holdings) != 5 || len(parsed.Transactions) < 250 {
		t.Fatalf("incomplete backup counts: persons=%d accts=%d contracts=%d budgets=%d holdings=%d txs=%d",
			len(parsed.Persons), len(parsed.Accounts), len(parsed.Contracts), len(parsed.Budgets), len(parsed.Holdings), len(parsed.Transactions))
	}

	// 2. Read-only MCP token can export CSV (read:transactions) but MUST be blocked (403) from JSON backup.
	csvReq := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+summary.PersonalWorkspaceID+"/export/transactions.csv", nil)
	csvReq.Header.Set("Authorization", "Bearer "+demo.DemoMCPToken())
	csvRec := httptest.NewRecorder()
	h.ServeHTTP(csvRec, csvReq)
	if csvRec.Code != http.StatusOK {
		t.Fatalf("read-only token GET transactions.csv status = %d, want 200", csvRec.Code)
	}

	jsonReq := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+summary.PersonalWorkspaceID+"/export/backup.json", nil)
	jsonReq.Header.Set("Authorization", "Bearer "+demo.DemoMCPToken())
	jsonRec := httptest.NewRecorder()
	h.ServeHTTP(jsonRec, jsonReq)
	if jsonRec.Code != http.StatusForbidden {
		t.Fatalf("read-only token GET backup.json status = %d, want 403", jsonRec.Code)
	}

	// 3. Cross-user IDOR on export endpoints must return 403.
	_, otherCookie := registerAndLogin(t, h, "outsider-exp@example.test", "StrongPassOut123!", "Other")
	idorCSV := doCookieReq(h, http.MethodGet, "/api/v1/workspaces/"+summary.PersonalWorkspaceID+"/export/transactions.csv", otherCookie, "")
	if idorCSV.Code != http.StatusForbidden {
		t.Fatalf("IDOR CSV export returned %d, want 403", idorCSV.Code)
	}
	idorJSON := doCookieReq(h, http.MethodGet, "/api/v1/workspaces/"+summary.PersonalWorkspaceID+"/export/backup.json", otherCookie, "")
	if idorJSON.Code != http.StatusForbidden {
		t.Fatalf("IDOR JSON backup returned %d, want 403", idorJSON.Code)
	}
}
