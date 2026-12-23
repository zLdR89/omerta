package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector/openbankpay"
	"github.com/zLdR89/omerta/internal/domain"
)

// Ids of another workspace are refused wherever a request can store one, and a stored one
// shows nothing of the other workspace.
func TestForeignIDsAreRefused(t *testing.T) {
	ctx := context.Background()
	h, st, svc, sum := demoServer(t, false)
	u := newUser(t, st, "Tester")
	ws := &domain.Workspace{Name: "Own", DefaultCurrency: "EUR"}
	if err := st.CreateWorkspace(ctx, ws, u.ID); err != nil {
		t.Fatal(err)
	}
	own := &domain.Category{WorkspaceID: ws.ID, Name: "Own category"}
	if err := st.CreateCategory(ctx, own); err != nil {
		t.Fatal(err)
	}
	budget := &domain.Budget{WorkspaceID: ws.ID, CategoryID: own.ID, Period: "monthly", LimitMinor: 100, Currency: "EUR"}
	if err := st.CreateBudget(ctx, budget); err != nil {
		t.Fatal(err)
	}
	contract := &domain.Contract{WorkspaceID: ws.ID, Name: "Own", ProviderName: "Own"}
	if err := st.CreateContract(ctx, contract); err != nil {
		t.Fatal(err)
	}
	rule := &domain.Rule{WorkspaceID: ws.ID, Name: "Own"}
	if err := st.CreateRule(ctx, rule); err != nil {
		t.Fatal(err)
	}
	other := sum.PersonalWorkspaceID
	cats, _ := st.ListCategories(ctx, other)
	accts, _ := st.ListAccounts(ctx, other)
	persons, _ := st.ListPersons(ctx, other)
	contracts, _ := st.ListContracts(ctx, other)
	secs, _ := st.ListSecurities(ctx, other)
	if len(cats)*len(accts)*len(persons)*len(contracts)*len(secs) == 0 {
		t.Fatal("demo workspace misses records to point at")
	}
	cookie := sessionFor(t, svc, u.ID)
	base := "/api/v1/workspaces/" + ws.ID
	holding := func(extra map[string]any) map[string]any {
		out := map[string]any{"isin": "IE00B4L5Y983", "security_name": "World ETF", "quantity_micros": 1000000}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	for name, c := range map[string]struct {
		method, path string
		body         any
	}{
		"category parent":     {"POST", "/categories", map[string]any{"name": "x", "parent_id": cats[0].ID}},
		"contract category":   {"POST", "/contracts", map[string]any{"name": "x", "provider_name": "x", "category_id": cats[0].ID}},
		"contract update":     {"PUT", "/contracts/" + contract.ID, map[string]any{"name": "x", "provider_name": "x", "category_id": cats[0].ID}},
		"budget category":     {"POST", "/budgets", map[string]any{"category_id": cats[0].ID, "limit_minor": 100}},
		"budget update":       {"PUT", "/budgets/" + budget.ID, map[string]any{"category_id": cats[0].ID}},
		"holding security":    {"POST", "/holdings", holding(map[string]any{"security_id": secs[0].ID})},
		"holding account":     {"POST", "/holdings", holding(map[string]any{"account_id": accts[0].ID})},
		"holding person":      {"POST", "/holdings", holding(map[string]any{"person_id": persons[0].ID})},
		"portfolio person":    {"POST", "/imports/portfolio-csv", map[string]any{"csv": "isin,name,quantity\nIE00B4L5Y983,World ETF,1", "person_id": persons[0].ID}},
		"rule category":       {"POST", "/rules", map[string]any{"name": "x", "actions": map[string]any{"assign_category_id": cats[0].ID}}},
		"rule contract":       {"POST", "/rules", map[string]any{"name": "x", "actions": map[string]any{"assign_contract_id": contracts[0].ID}}},
		"rule account":        {"POST", "/rules", map[string]any{"name": "x", "match_conditions": map[string]any{"account_id": accts[0].ID}}},
		"rule update":         {"PUT", "/rules/" + rule.ID, map[string]any{"name": "x", "actions": map[string]any{"assign_category_id": cats[0].ID}}},
		"nonexistent account": {"POST", "/holdings", holding(map[string]any{"account_id": "nope"})},
	} {
		rec := doJSONReq(t, h, c.method, base+c.path, c.body, cookie, "")
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "does not belong to workspace") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}

	// Own ids keep working, and the server picks the id of a new contract.
	rec := doJSONReq(t, h, "POST", base+"/contracts", map[string]any{"id": contracts[0].ID, "name": "x", "provider_name": "x", "category_id": own.ID}, cookie, "")
	var made domain.Contract
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil || rec.Code != http.StatusCreated || made.ID == contracts[0].ID {
		t.Errorf("own category: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSONReq(t, h, "POST", base+"/holdings", holding(nil), cookie, ""); rec.Code != http.StatusCreated {
		t.Errorf("own holding: %d %s", rec.Code, rec.Body.String())
	}

	// A foreign security stored before the check shows nothing.
	if err := st.CreateHolding(ctx, &domain.Holding{WorkspaceID: ws.ID, SecurityID: secs[0].ID, QuantityMicros: 1}); err != nil {
		t.Fatal(err)
	}
	if rec := doJSONReq(t, h, "GET", base+"/holdings", nil, cookie, ""); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), secs[0].Name) {
		t.Errorf("holding shows a security of another workspace: %s", rec.Body.String())
	}
}

// admin:critical is never a token's (ADR-0009), not even with the admin scope.
func TestAdminTokensCannotDoCriticalActions(t *testing.T) {
	ctx := context.Background()
	h, st, svc, sum := demoServer(t, false)
	ws := sum.PersonalWorkspaceID
	_, raw, err := svc.CreateAPIToken(ctx, sum.UserID, ws, "script", []string{auth.ScopeAdmin}, "full", nil)
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + ws
	for _, c := range [][2]string{{"POST", "/tokens"}, {"GET", "/export/backup.json"}, {"POST", "/invites"}, {"POST", "/connections"}, {"DELETE", ""}} {
		var body any
		if c[0] == "POST" {
			body = map[string]any{"name": "x", "all_workspaces": true, "scopes": []string{"admin"}}
		}
		if rec := doJSONReq(t, h, c[0], base+c[1], body, nil, raw); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s with an admin token: %d", c[0], c[1], rec.Code)
		}
	}
	if _, err := st.GetWorkspace(ctx, ws); err != nil {
		t.Fatalf("workspace is gone: %v", err)
	}
	if rec := doJSONReq(t, h, "PATCH", base, map[string]any{"name": "Renamed"}, nil, raw); rec.Code == http.StatusForbidden {
		t.Errorf("plain admin routes stay open to admin tokens: %d", rec.Code)
	}
}

func TestManualMergeEndsTheTargetsShare(t *testing.T) {
	ctx := context.Background()
	f := newShareFixture(t)
	if err := f.st.LinkAccount(ctx, f.ws, f.secretAcct, f.shared); err != nil {
		t.Fatal(err)
	}
	if code, body := f.do(t, http.MethodGet, "/transactions?limit=1000", nil); code != http.StatusForbidden || strings.Contains(body, "secret") {
		t.Errorf("merging another account into a shared one must end the share: %d %s", code, body)
	}
}

func TestEditorsCannotCreateABankConnectionWithACode(t *testing.T) {
	ctx := context.Background()
	srv, st, _, h := newPhase2TestServer(t, false)
	side := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"expired"}`))
	}))
	defer side.Close()
	srv.SetPortalSyncClient(openbankpay.NewClient(side.URL, "synthetic", side.Client()))
	owner, editor := newUser(t, st, "Owner"), newUser(t, st, "Editor")
	ws := &domain.Workspace{Name: "Shared"}
	if err := st.CreateWorkspace(ctx, ws, owner.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.AddWorkspaceMember(ctx, &domain.WorkspaceMember{WorkspaceID: ws.ID, UserID: editor.ID, Role: domain.RoleEditor}); err != nil {
		t.Fatal(err)
	}
	rec := doJSONReq(t, h, "POST", "/api/v1/workspaces/"+ws.ID+"/connections/openbankpay/2fa", map[string]string{"challenge_id": "x", "code": "1"}, sessionFor(t, srv.authSvc, editor.ID), "")
	if conns, _ := st.ListConnections(ctx, ws.ID); rec.Code != http.StatusForbidden || len(conns) != 0 {
		t.Errorf("editor created a connection: %d, %d connections", rec.Code, len(conns))
	}
}

func TestRateLimitSurvivesFloodsAndIPv6Hopping(t *testing.T) {
	now := time.Now()
	l := newAuthRateLimiter(2, time.Minute)
	for range 3 {
		l.Allow("guesser", now)
	}
	for i := range 3 * maxRateLimiterTrackedHosts {
		l.Allow(time.Duration(i).String(), now)
	}
	if ok, _ := l.Allow("guesser", now); ok {
		t.Error("a flood of other addresses lifted the limit")
	}
	if len(l.buckets) > maxRateLimiterTrackedHosts {
		t.Errorf("%d tracked addresses", len(l.buckets))
	}
	s := &Server{}
	key := func(addr string) string { return s.clientIPKey(&http.Request{RemoteAddr: addr}) }
	if key("[2001:db8:1:2::1]:99") != key("[2001:db8:1:2:ffff::9]:99") || key("[2001:db8:1:2::1]:99") == key("[2001:db8:1:3::1]:99") {
		t.Error("IPv6 clients are limited per /64")
	}
	if key("192.0.2.7:99") != "192.0.2.7" {
		t.Errorf("IPv4 key %q", key("192.0.2.7:99"))
	}
}
