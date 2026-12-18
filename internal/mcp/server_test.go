package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

func setupMCPFixture(t *testing.T) (*Server, *auth.Service, *store.Store, string, string) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "mcp.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	authSvc := auth.NewService(st, false, time.Hour)
	u, ws, err := authSvc.Register(ctx, "mcp@example.test", "secure-password-1234", "Personal", "EUR")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	conn := &domain.Connection{WorkspaceID: ws.ID, Provider: "manual_import", Name: "Import", Status: "active"}
	_ = st.CreateConnection(ctx, conn)

	acct := &domain.Account{
		WorkspaceID:  ws.ID,
		ConnectionID: conn.ID,
		ExternalID:   "ext-1",
		Name:         "Checking DE89370400440532013000",
		IBANMasked:   "DE89 **** **** **** 3000",
		AccountType:  "checking",
		Currency:     "EUR",
		BalanceMinor: 250000,
	}
	_ = st.UpsertAccount(ctx, acct)

	base := time.Date(2025, 10, 5, 0, 0, 0, 0, time.UTC)
	txs := []domain.Transaction{
		{WorkspaceID: ws.ID, AccountID: acct.ID, DedupHash: "h1", BookingDate: base, AmountMinor: -1299, Currency: "EUR", CounterpartyName: "Cloud Stream GmbH", RemittanceInfo: "Plan Oct DE89370400440532013000"},
		{WorkspaceID: ws.ID, AccountID: acct.ID, DedupHash: "h2", BookingDate: base.AddDate(0, 1, 0), AmountMinor: -1299, Currency: "EUR", CounterpartyName: "Cloud Stream GmbH", RemittanceInfo: "Plan Nov"},
		{WorkspaceID: ws.ID, AccountID: acct.ID, DedupHash: "h3", BookingDate: base.AddDate(0, 2, 0), AmountMinor: -1499, Currency: "EUR", CounterpartyName: "Cloud Stream GmbH", RemittanceInfo: "Plan Dec"},
		{WorkspaceID: ws.ID, AccountID: acct.ID, DedupHash: "h4", BookingDate: base.AddDate(0, 2, 1), AmountMinor: -8000, Currency: "EUR", CounterpartyName: "Max Mustermann", RemittanceInfo: "Rent Musterstraße 12, 10115 Berlin"},
		{WorkspaceID: ws.ID, AccountID: acct.ID, DedupHash: "h5", BookingDate: base.AddDate(0, 2, 2), AmountMinor: 300000, Currency: "EUR", CounterpartyName: "Demo Employer AG", RemittanceInfo: "Salary"},
	}
	for i := range txs {
		_, _ = st.UpsertTransaction(ctx, &txs[i])
	}

	due := time.Now().UTC().AddDate(0, 0, 10)
	prev := int64(1299)
	_ = st.CreateContract(ctx, &domain.Contract{
		WorkspaceID:         ws.ID,
		Name:                "Cloud Stream GmbH",
		ProviderName:        "Cloud Stream GmbH",
		AmountMinor:         1499,
		PreviousAmountMinor: &prev,
		Currency:            "EUR",
		Interval:            "monthly",
		IntervalDays:        30,
		NextDueDate:         &due,
		ConfidenceScore:     90,
		DetectionSource:     "heuristic",
		Status:              "active",
	})

	_, rawReadAll, err := authSvc.CreateAPIToken(ctx, u.ID, ws.ID, "MCP Strict", []string{auth.ScopeReadAll}, "strict", nil)
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}

	return NewServer(st, authSvc, "test"), authSvc, st, ws.ID, rawReadAll
}

func callMCPHTTP(t *testing.T, srv *Server, token string, payload any) (*httptest.ResponseRecorder, rpcResponse) {
	t.Helper()
	b, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(b))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var out rpcResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func TestMCPAllReadOnlyToolsAndPIIRedaction(t *testing.T) {
	srv, authSvc, st, wsID, readAllTok := setupMCPFixture(t)

	// 1. Unauthenticated must fail with 401.
	rec, _ := callMCPHTTP(t, srv, "", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without auth, got %d", rec.Code)
	}

	// 2. tools/list exposes exactly the 6 read-only tools.
	rec, resp := callMCPHTTP(t, srv, readAllTok, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	if rec.Code != http.StatusOK || resp.Error != nil {
		t.Fatalf("tools/list failed: code=%d err=%+v", rec.Code, resp.Error)
	}
	rawResult, _ := json.Marshal(resp.Result)
	for _, toolName := range []string{
		"list_accounts", "query_transactions", "spending_summary",
		"list_contracts", "detect_price_increases", "cashflow_forecast",
	} {
		if !strings.Contains(string(rawResult), toolName) {
			t.Fatalf("tools/list missing %q: %s", toolName, string(rawResult))
		}
	}

	// 3. Call every tool and verify strict PII redaction.
	tools := []struct {
		name string
		args map[string]any
	}{
		{"list_accounts", map[string]any{}},
		{"query_transactions", map[string]any{"limit": 20}},
		{"spending_summary", map[string]any{}},
		{"list_contracts", map[string]any{"status": "active"}},
		{"detect_price_increases", map[string]any{}},
		{"cashflow_forecast", map[string]any{"horizon_days": 30}},
	}
	for idx, tc := range tools {
		rec, resp := callMCPHTTP(t, srv, readAllTok, map[string]any{
			"jsonrpc": "2.0",
			"id":      10 + idx,
			"method":  "tools/call",
			"params":  map[string]any{"name": tc.name, "arguments": tc.args},
		})
		if rec.Code != http.StatusOK || resp.Error != nil {
			t.Fatalf("tool %s failed: code=%d err=%+v", tc.name, rec.Code, resp.Error)
		}
		text, _ := json.Marshal(resp.Result)
		for _, forbidden := range []string{"DE89370400440532013000", "Max Mustermann", "Musterstraße"} {
			if strings.Contains(string(text), forbidden) {
				t.Fatalf("MCP tool %s leaked PII %q in strict mode: %s", tc.name, forbidden, string(text))
			}
		}
	}

	// 4. Narrow scope token (only read:accounts) must be denied on query_transactions.
	u, _ := st.GetUserByEmail(context.Background(), "mcp@example.test")
	_, narrowTok, err := authSvc.CreateAPIToken(context.Background(), u.ID, wsID, "Accounts Only", []string{auth.ScopeReadAccounts}, "strict", nil)
	if err != nil {
		t.Fatalf("CreateAPIToken narrow: %v", err)
	}
	_, denyResp := callMCPHTTP(t, srv, narrowTok, map[string]any{
		"jsonrpc": "2.0",
		"id":      99,
		"method":  "tools/call",
		"params":  map[string]any{"name": "query_transactions", "arguments": map[string]any{}},
	})
	if denyResp.Error == nil || denyResp.Error.Code != -32003 {
		t.Fatalf("expected scope denial (-32003), got %+v", denyResp)
	}

	// 5. Stdio transport smoke test.
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}` + "\n" + `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_accounts","arguments":{}}}` + "\n")
	var out bytes.Buffer
	if err := srv.ServeStdio(context.Background(), in, &out, readAllTok); err != nil {
		t.Fatalf("ServeStdio: %v", err)
	}
	if !strings.Contains(out.String(), "omerta-mcp") || !strings.Contains(out.String(), "250000") {
		t.Fatalf("unexpected stdio output: %s", out.String())
	}
}
