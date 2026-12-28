package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/fx"
	"github.com/zLdR89/omerta/internal/intel"
)

type viewClient struct {
	t      *testing.T
	h      http.Handler
	cookie *http.Cookie
}

func (c viewClient) raw(method, path string, body any) (int, string) {
	c.t.Helper()
	rec := doJSONReq(c.t, c.h, method, "/api/v1/views"+path, body, c.cookie, "")
	return rec.Code, rec.Body.String()
}

func (c viewClient) get(path string, out any) {
	c.t.Helper()
	code, body := c.raw(http.MethodGet, path, nil)
	if code != http.StatusOK {
		c.t.Fatalf("GET %s: %d %s", path, code, body)
	}
	if err := json.Unmarshal([]byte(body), out); err != nil {
		c.t.Fatal(err)
	}
}

func (c viewClient) create(body map[string]any) domain.CombinedView {
	c.t.Helper()
	code, raw := c.raw(http.MethodPost, "", body)
	var v domain.CombinedView
	if err := json.Unmarshal([]byte(raw), &v); err != nil || code != http.StatusCreated {
		c.t.Fatalf("create view: %d %s", code, raw)
	}
	return v
}

type summaryBody struct {
	View      domain.CombinedView           `json:"view"`
	NetWorth  fx.ConsolidatedNetWorth       `json:"net_worth"`
	BySource  []viewSourceTotal             `json:"by_source"`
	Monthly   []intel.MonthlyCashflowBucket `json:"monthly"`
	Transfers viewTransferCounts            `json:"transfers"`
}

type pageBody struct {
	Transactions []viewTransaction `json:"transactions"`
	Total        int               `json:"total"`
}

func (c viewClient) summary(id string) summaryBody {
	var out summaryBody
	c.get("/"+id+"/summary?months=24", &out)
	return out
}

func (c viewClient) all(id, query string) []viewTransaction {
	c.t.Helper()
	var out []viewTransaction
	for {
		var p pageBody
		c.get("/"+id+"/transactions?limit=500&offset="+itoa(len(out))+query, &p)
		out = append(out, p.Transactions...)
		if len(p.Transactions) == 0 {
			if len(out) != p.Total {
				c.t.Fatalf("total %d, but %d bookings listed", p.Total, len(out))
			}
			return out
		}
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// flows adds up income and spending over all months.
func flows(s summaryBody) (in, out int64) {
	for _, m := range s.Monthly {
		in += m.InflowMinor
		out += m.OutflowMinor
	}
	return in, out
}

func TestViewAddsUpItsSources(t *testing.T) {
	ctx := context.Background()
	h, st, svc, sum := demoServer(t, false)
	c := viewClient{t, h, sessionFor(t, svc, sum.UserID)}
	list, err := st.ListWorkspacesForUser(ctx, sum.UserID)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{demo.DemoSamWorkspaceID()}
	for _, w := range list {
		ids = append(ids, w.ID)
	}
	if len(ids) < 3 {
		t.Fatalf("demo needs several sources: %v", ids)
	}

	var wantTotal, wantIn, wantOut int64
	bookings := 0
	for _, id := range ids {
		one := c.create(map[string]any{"name": id[:8], "source_ids": []string{id}, "target_currency": "EUR"})
		s := c.summary(one.ID)
		in, out := flows(s)
		wantTotal, wantIn, wantOut = wantTotal+s.NetWorth.TotalNetWorthMinor, wantIn+in, wantOut+out
		bookings += len(c.all(one.ID, ""))

		// A view of one source shows what the source itself shows.
		rec := doJSONReq(t, h, "GET", "/api/v1/workspaces/"+id+"/analytics/net-worth?target_currency=EUR", nil, c.cookie, "")
		var nw struct {
			Consolidated fx.ConsolidatedNetWorth `json:"consolidated"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &nw); err != nil || nw.Consolidated.TotalNetWorthMinor != s.NetWorth.TotalNetWorthMinor {
			t.Errorf("source %s: view %d, workspace %d", id, s.NetWorth.TotalNetWorthMinor, nw.Consolidated.TotalNetWorthMinor)
		}
	}
	v := c.create(map[string]any{"source_ids": append(ids, ids[0]), "target_currency": "eur", "start": true})
	if len(v.Sources) != len(ids) || v.TargetCurrency != "EUR" || !v.Start {
		t.Fatalf("view: %+v", v)
	}
	s := c.summary(v.ID)
	in, out := flows(s)
	// What matching took out, from the bookings: a view is its sources minus those.
	var nettedIn, nettedOut int64
	rates, _ := st.ListFXRates(ctx)
	from := time.Now().UTC().AddDate(0, -23, 0).Format("2006-01") + "-01"
	for _, x := range c.all(v.ID, "&from="+from) {
		if x.Partner == nil || x.Transaction.IsInternalTransfer {
			continue
		}
		amount, _ := fx.ConvertMinor(x.Transaction.AmountMinor, x.Transaction.Currency, "EUR", rates)
		if amount > 0 {
			nettedIn += amount
		} else {
			nettedOut -= amount
		}
	}
	if s.NetWorth.TotalNetWorthMinor != wantTotal || in != wantIn-nettedIn || out != wantOut-nettedOut {
		t.Errorf("view: total %d in %d out %d; sources: %d %d %d, transfers %d %d", s.NetWorth.TotalNetWorthMinor, in, out, wantTotal, wantIn, wantOut, nettedIn, nettedOut)
	}
	var perSource int64
	for _, b := range s.BySource {
		perSource += b.TotalMinor
	}
	if perSource != wantTotal {
		t.Errorf("by_source adds up to %d, want %d", perSource, wantTotal)
	}
	txs := c.all(v.ID, "")
	if len(txs) != bookings {
		t.Errorf("%d bookings, sources have %d", len(txs), bookings)
	}
	if !slices.IsSortedFunc(txs, func(a, b viewTransaction) int { return b.Transaction.BookingDate.Compare(a.Transaction.BookingDate) }) {
		t.Error("bookings are not newest first across sources")
	}

	// Categories merge by name; filters use the merged one.
	sources := map[string]bool{}
	key := ""
	for _, x := range txs {
		if x.Category != nil && x.Category.Key == "groceries" {
			sources[x.SourceID] = true
			key = x.Category.Key
		}
	}
	filtered := c.all(v.ID, "&category="+key)
	if key == "" || len(filtered) == 0 || slices.ContainsFunc(filtered, func(x viewTransaction) bool { return x.Category == nil || x.Category.Key != key }) {
		t.Errorf("filter by merged category %q: %d bookings from %v", key, len(filtered), sources)
	}
	for _, x := range c.all(v.ID, "&source_id="+ids[1]+"&exclude_transfers=true") {
		if x.SourceID != ids[1] || x.Transfer {
			t.Fatalf("filter by source without transfers: %+v", x)
		}
	}
	// The other currency converts, it does not add raw amounts.
	chf := c.create(map[string]any{"source_ids": ids, "target_currency": "CHF"})
	if got := c.summary(chf.ID).NetWorth; got.TargetCurrency != "CHF" || got.TotalNetWorthMinor == wantTotal {
		t.Errorf("CHF view: %+v", got)
	}
	var contracts struct {
		Contracts []viewContract `json:"contracts"`
		Expenses  int64          `json:"monthly_expenses_minor"`
	}
	c.get("/"+v.ID+"/contracts", &contracts)
	if len(contracts.Contracts) == 0 || contracts.Expenses <= 0 {
		t.Errorf("contracts: %d, %d per month", len(contracts.Contracts), contracts.Expenses)
	}
}

func TestViewNeverWidensAShare(t *testing.T) {
	f := newShareFixture(t)
	c := viewClient{t, f.h, f.cookie}
	v := c.create(map[string]any{"source_ids": []string{f.ws}})
	for _, path := range []string{"", "/" + v.ID + "/summary?months=60", "/" + v.ID + "/accounts", "/" + v.ID + "/transactions?limit=500",
		"/" + v.ID + "/transactions?search=secret", "/" + v.ID + "/transactions?account_id=" + f.secretAcct, "/" + v.ID + "/transactions?exclude_transfers=true", "/" + v.ID + "/contracts", "/" + v.ID + "/transfers"} {
		code, body := c.raw(http.MethodGet, path, nil)
		if code != http.StatusOK {
			t.Errorf("%s: %d %s", path, code, body)
		}
		for _, n := range f.needles {
			if strings.Contains(body, n) {
				t.Errorf("%s leaks %q", path, n)
			}
		}
	}
	both := c.create(map[string]any{"source_ids": []string{f.ws, f.own}})
	for _, path := range []string{"/summary", "/transactions?limit=500", "/transfers", "/contracts"} {
		_, body := c.raw(http.MethodGet, "/"+both.ID+path, nil)
		for _, n := range f.needles {
			if strings.Contains(body, n) {
				t.Errorf("%s with a second source leaks %q", path, n)
			}
		}
	}
	if code, _ := c.raw(http.MethodPut, "/"+both.ID+"/transfers", map[string]string{"from_id": f.secretTx, "to_id": f.sharedTx, "decision": "confirmed"}); code != http.StatusBadRequest {
		t.Errorf("decision about a booking outside the share: %d", code)
	}
	if !slices.ContainsFunc(c.all(v.ID, ""), func(x viewTransaction) bool { return x.Transaction.ID == f.sharedTx }) {
		t.Error("the shared account's booking is missing")
	}
}

func TestLostAccessLeavesTheViewAtOnce(t *testing.T) {
	ctx := context.Background()
	h, st, svc, sum := demoServer(t, false)
	other := newUser(t, st, "Other")
	home := &domain.Workspace{Name: "Home of others", DefaultCurrency: "EUR"}
	if err := st.CreateWorkspace(ctx, home, other.ID); err != nil {
		t.Fatal(err)
	}
	conn := &domain.Connection{WorkspaceID: home.ID, Provider: "manual_import", Name: "Bank", Status: "active"}
	if err := st.CreateConnection(ctx, conn); err != nil {
		t.Fatal(err)
	}
	if err := st.UpsertAccount(ctx, &domain.Account{WorkspaceID: home.ID, ConnectionID: conn.ID, ExternalID: "h", Name: "Joint", Currency: "EUR", BalanceMinor: 123456}); err != nil {
		t.Fatal(err)
	}
	c := viewClient{t, h, sessionFor(t, svc, sum.UserID)}
	refused := func(ids ...string) {
		t.Helper()
		if code, body := c.raw(http.MethodPost, "", map[string]any{"source_ids": ids}); code != http.StatusBadRequest || strings.Contains(body, home.Name) {
			t.Errorf("sources %v: %d %s", ids, code, body)
		}
	}
	refused(home.ID)
	refused("00000000-0000-4000-8000-000000000000")
	refused()

	if err := st.AddWorkspaceMember(ctx, &domain.WorkspaceMember{WorkspaceID: home.ID, UserID: sum.UserID, Role: domain.RoleViewer}); err != nil {
		t.Fatal(err)
	}
	sam := demo.DemoSamWorkspaceID()
	v := c.create(map[string]any{"name": "Us", "source_ids": []string{sum.PersonalWorkspaceID, home.ID, sam}})
	before := c.summary(v.ID)
	if len(before.View.Sources) != 3 {
		t.Fatalf("sources: %+v", before.View.Sources)
	}

	if err := st.RemoveMember(ctx, home.ID, sum.UserID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteShare(ctx, sam, sum.UserID); err != nil {
		t.Fatal(err)
	}
	after := c.summary(v.ID)
	if len(after.View.Sources) != 1 || len(after.BySource) != 1 || after.NetWorth.TotalNetWorthMinor != after.BySource[0].TotalMinor || after.NetWorth.TotalNetWorthMinor == before.NetWorth.TotalNetWorthMinor {
		t.Errorf("after losing access: %+v", after)
	}
	for _, path := range []string{"", "/" + v.ID + "/summary", "/" + v.ID + "/accounts", "/" + v.ID + "/transactions?limit=500", "/" + v.ID + "/contracts"} {
		if _, body := c.raw(http.MethodGet, path, nil); strings.Contains(body, home.ID) || strings.Contains(body, home.Name) || strings.Contains(body, sam) {
			t.Errorf("%s still shows a lost source", path)
		}
	}

	// Views are private, and API tokens have none.
	foreign := viewClient{t, h, sessionFor(t, svc, other.ID)}
	for _, x := range [][2]string{{"GET", "/summary"}, {"GET", "/accounts"}, {"GET", "/transactions"}, {"GET", "/contracts"}, {"GET", "/transfers"}, {"PUT", ""}, {"DELETE", ""}} {
		var body any
		if x[0] == "PUT" {
			body = map[string]any{"source_ids": []string{home.ID}}
		}
		if code, _ := foreign.raw(x[0], "/"+v.ID+x[1], body); code != http.StatusNotFound {
			t.Errorf("%s %s of someone else's view: %d", x[0], x[1], code)
		}
	}
	_, raw, err := svc.CreateAPITokenMulti(ctx, sum.UserID, sum.PersonalWorkspaceID, nil, true, "x", []string{auth.ScopeAdmin}, "full", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", "/" + v.ID + "/summary"} {
		if rec := doJSONReq(t, h, http.MethodGet, "/api/v1/views"+path, nil, nil, raw); rec.Code != http.StatusForbidden {
			t.Errorf("token on /views%s: %d", path, rec.Code)
		}
	}

	if code, _ := c.raw(http.MethodPut, "/"+v.ID, map[string]any{"name": "Renamed", "source_ids": []string{sum.PersonalWorkspaceID}}); code != http.StatusOK {
		t.Errorf("update: %d", code)
	}
	if code, _ := c.raw(http.MethodDelete, "/"+v.ID, nil); code != http.StatusOK {
		t.Errorf("delete: %d", code)
	}
}

type transfersBody struct {
	Matched     []viewTransfer `json:"matched"`
	Suggestions []viewTransfer `json:"suggestions"`
	Rejected    []viewTransfer `json:"rejected"`
}

// Transfers across workspaces are netted per view, sure ones at once, others when confirmed,
// and leave the workspaces alone.
func TestViewTransfers(t *testing.T) {
	ctx := context.Background()
	h, st, svc, _ := demoServer(t, false)
	alex, sam := newUser(t, st, "Alexandra"), newUser(t, st, "Samuel")
	c, other := viewClient{t, h, sessionFor(t, svc, alex.ID)}, viewClient{t, h, sessionFor(t, svc, sam.ID)}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	book := func(ws, name string) func(amount int64, daysAgo int, who string, contract *string) string {
		conn := &domain.Connection{WorkspaceID: ws, Provider: "manual_import", Name: "Bank", Status: "active"}
		must(st.CreateConnection(ctx, conn))
		a := &domain.Account{WorkspaceID: ws, ConnectionID: conn.ID, ExternalID: name, Name: name, Currency: "EUR"}
		must(st.UpsertAccount(ctx, a))
		n := 0
		return func(amount int64, daysAgo int, who string, contract *string) string {
			n++
			x := &domain.Transaction{WorkspaceID: ws, AccountID: a.ID, DedupHash: name + itoa(n), BookingDate: time.Now().UTC().AddDate(0, 0, -daysAgo), AmountMinor: amount, Currency: "EUR", CounterpartyName: who, Status: "booked", ContractID: contract}
			_, err := st.UpsertTransaction(ctx, x)
			must(err)
			return x.ID
		}
	}
	own, home := &domain.Workspace{Name: "Own", DefaultCurrency: "EUR"}, &domain.Workspace{Name: "Home", DefaultCurrency: "EUR"}
	must(st.CreateWorkspace(ctx, own, alex.ID))
	must(st.CreateWorkspace(ctx, home, alex.ID))
	must(st.AddWorkspaceMember(ctx, &domain.WorkspaceMember{WorkspaceID: home.ID, UserID: sam.ID, Role: domain.RoleEditor}))
	order := &domain.Contract{WorkspaceID: own.ID, Name: "Household money", ProviderName: "Samuel", AmountMinor: 80000, Currency: "EUR", Interval: "monthly", IntervalDays: 30, Status: "active", DetectionSource: "manual"}
	must(st.CreateContract(ctx, order))
	inOwn, inHome := book(own.ID, "giro"), book(home.ID, "joint")
	sureOut, sureIn := inOwn(-80000, 2, "Samuel and Alexandra", &order.ID), inHome(80000, 1, "Alexandra", nil)
	maybeOut, maybeIn := inOwn(-1999, 2, "Shop", nil), inHome(1999, 2, "Refund", nil)
	inOwn(300000, 3, "Employer", nil)
	inHome(-5000, 3, "Groceries", nil)

	v := c.create(map[string]any{"source_ids": []string{own.ID, home.ID}})
	path := "/" + v.ID + "/transfers"
	expect := func(when string, wantIn, wantOut int64, matched, suggested, rejected int) {
		t.Helper()
		s := c.summary(v.ID)
		in, out := flows(s)
		var tr transfersBody
		c.get(path, &tr)
		if in != wantIn || out != wantOut || len(tr.Matched) != matched || len(tr.Suggestions) != suggested || len(tr.Rejected) != rejected || s.Transfers.Matched != matched || s.Transfers.Suggested != suggested {
			t.Errorf("%s: in %d out %d matched %d suggested %d rejected %d (summary %+v), want %d %d %d %d %d", when, in, out, len(tr.Matched), len(tr.Suggestions), len(tr.Rejected), s.Transfers, wantIn, wantOut, matched, suggested, rejected)
		}
	}
	decide := func(from, to, decision string, want int) {
		t.Helper()
		if code, body := c.raw(http.MethodPut, path, map[string]string{"from_id": from, "to_id": to, "decision": decision}); code != want {
			t.Errorf("%s: %d %s, want %d", decision, code, body, want)
		}
	}
	expect("equal amounts without a second sign keep counting", 301999, 6999, 1, 1, 0)
	decide(maybeOut, maybeIn, "confirmed", http.StatusOK)
	expect("confirmed", 300000, 5000, 2, 0, 0)
	decide(maybeOut, maybeIn, "rejected", http.StatusOK)
	expect("rejected", 301999, 6999, 1, 0, 1)
	decide(maybeOut, maybeIn, "auto", http.StatusOK)
	decide(sureOut, sureIn, "rejected", http.StatusOK)
	expect("a sure match can be undone", 381999, 86999, 0, 1, 1)
	decide(sureOut, sureIn, "auto", http.StatusOK)

	decide(maybeOut, sureIn, "confirmed", http.StatusBadRequest)
	decide(maybeIn, maybeOut, "confirmed", http.StatusBadRequest)
	decide(maybeOut, maybeIn, "maybe", http.StatusBadRequest)
	decide(maybeOut, demo.DemoSamWorkspaceID(), "confirmed", http.StatusBadRequest)

	for _, x := range c.all(v.ID, "") {
		matched := x.Transaction.ID == sureOut || x.Transaction.ID == sureIn
		if x.Transfer != matched || (x.Partner != nil) != matched || x.Transaction.IsInternalTransfer {
			t.Errorf("booking %s: transfer %v partner %+v", x.Transaction.CounterpartyName, x.Transfer, x.Partner)
		}
	}
	if n := len(c.all(v.ID, "&exclude_transfers=true")); n != 4 {
		t.Errorf("%d bookings without transfers, want 4", n)
	}
	if got := c.all(v.ID, "&source_id="+own.ID+"&exclude_transfers=true"); len(got) != 2 {
		t.Errorf("one source of the view keeps the view's transfers: %d", len(got))
	}
	var contracts struct {
		Contracts []viewContract `json:"contracts"`
		Expenses  int64          `json:"monthly_expenses_minor"`
	}
	c.get("/"+v.ID+"/contracts", &contracts)
	if len(contracts.Contracts) != 1 || !contracts.Contracts[0].Transfer || contracts.Expenses != 0 {
		t.Errorf("standing order between sources: %+v", contracts)
	}

	// Nothing is written to the workspaces, and a view of one workspace has no transfers.
	single := c.create(map[string]any{"source_ids": []string{own.ID}})
	if in, out := flows(c.summary(single.ID)); in != 300000 || out != 81999 {
		t.Errorf("single workspace changed: in %d out %d", in, out)
	}
	if x, err := st.GetTransaction(ctx, own.ID, sureOut); err != nil || x.IsInternalTransfer {
		t.Errorf("the view wrote to a booking: %+v %v", x, err)
	}

	// Decisions are personal.
	decide(maybeOut, maybeIn, "confirmed", http.StatusOK)
	must(st.AddWorkspaceMember(ctx, &domain.WorkspaceMember{WorkspaceID: own.ID, UserID: sam.ID, Role: domain.RoleViewer}))
	sv := other.create(map[string]any{"source_ids": []string{own.ID, home.ID}})
	if s := other.summary(sv.ID); s.Transfers.Matched != 1 || s.Transfers.Suggested != 1 {
		t.Errorf("someone else's decision applies: %+v", s.Transfers)
	}

	// Losing one side turns the transfer back into spending at once.
	must(st.AddWorkspaceMember(ctx, &domain.WorkspaceMember{WorkspaceID: home.ID, UserID: sam.ID, Role: domain.RoleOwner}))
	must(st.RemoveMember(ctx, home.ID, alex.ID))
	if in, out := flows(c.summary(v.ID)); in != 300000 || out != 81999 {
		t.Errorf("after losing Home: in %d out %d", in, out)
	}
	decide(sureOut, sureIn, "confirmed", http.StatusBadRequest)
}

// The demo's own view shows both outcomes: transfers it is sure about and one it asks for.
type viewForecastBody struct {
	Forecast intel.CurrencyForecast `json:"forecast"`
	Missing  []string               `json:"missing_currencies"`
}

func TestViewForecast(t *testing.T) {
	ctx := context.Background()
	h, st, svc, sum := demoServer(t, false)
	c := viewClient{t, h, sessionFor(t, svc, sum.UserID)}
	forecast := func(sources ...string) viewForecastBody {
		var out viewForecastBody
		c.get("/"+c.create(map[string]any{"source_ids": sources, "target_currency": "EUR"}).ID+"/forecast?horizon_days=60", &out)
		return out
	}
	own, sam := forecast(sum.PersonalWorkspaceID), forecast(demo.DemoSamWorkspaceID())
	both := forecast(sum.PersonalWorkspaceID, demo.DemoSamWorkspaceID())
	if own.Forecast.UpcomingFixedMinor == 0 || own.Forecast.HorizonDays != 60 || own.Forecast.Currency != "EUR" {
		t.Fatalf("%+v", own.Forecast)
	}
	if got, want := both.Forecast.CurrentBalanceMinor, own.Forecast.CurrentBalanceMinor+sam.Forecast.CurrentBalanceMinor; got != want {
		t.Errorf("balance %d, want %d", got, want)
	}
	if both.Forecast.FreeToSpendMinor != both.Forecast.CurrentBalanceMinor-both.Forecast.UpcomingFixedMinor {
		t.Errorf("%+v", both.Forecast)
	}

	// A contract in a currency without a rate is named, not added as if it were euros.
	due := time.Now().UTC().AddDate(0, 0, 5)
	if err := st.CreateContract(ctx, &domain.Contract{
		WorkspaceID: sum.PersonalWorkspaceID, ProviderName: "Rail Pass", AmountMinor: 9900, Currency: "XAF",
		Interval: "monthly", IntervalDays: 30, NextDueDate: &due, Status: "active", Kind: "expense",
	}); err != nil {
		t.Fatal(err)
	}
	if again := forecast(sum.PersonalWorkspaceID); again.Forecast.UpcomingFixedMinor != own.Forecast.UpcomingFixedMinor || !slices.Contains(again.Missing, "XAF") {
		t.Errorf("unknown currency: %+v", again)
	}

	other := viewClient{t, h, nil}
	if code, _ := other.raw(http.MethodGet, "/"+demo.DemoCombinedViewID()+"/forecast", nil); code != http.StatusUnauthorized {
		t.Errorf("without a session: %d", code)
	}
}

func TestDemoCombinedView(t *testing.T) {
	h, _, svc, sum := demoServer(t, false)
	c := viewClient{t, h, sessionFor(t, svc, sum.UserID)}
	var tr transfersBody
	c.get("/"+demo.DemoCombinedViewID()+"/transfers", &tr)
	if len(tr.Matched) != 6 || len(tr.Suggestions) != 1 || len(tr.Rejected) != 0 {
		t.Fatalf("demo transfers: %d matched, %d suggested, %d rejected", len(tr.Matched), len(tr.Suggestions), len(tr.Rejected))
	}
	for _, p := range tr.Matched {
		if p.From.SourceID != sum.PersonalWorkspaceID || p.To.SourceID != demo.DemoSamWorkspaceID() || p.Reason != intel.ReasonName {
			t.Errorf("unexpected pair: %+v", p)
		}
	}
}
