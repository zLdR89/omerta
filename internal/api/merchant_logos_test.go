package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/domain"
)

// Bookings of known merchants link a logo the server serves to signed-in clients only.
func TestMerchantLogosOnBookings(t *testing.T) {
	srv, st := newTestAPIServer(t)
	h := srv.Handler()
	ctx := context.Background()
	summary, err := demo.Seed(ctx, st, srv.vault, demo.SeedOptions{DBDSN: ":memory:"})
	if err != nil {
		t.Fatalf("demo.Seed: %v", err)
	}
	loginRec := doCookieReq(h, http.MethodPost, "/api/v1/auth/login", nil, `{"email":"`+demo.DemoEmail+`","password":"`+demo.DemoPassword+`"}`)
	var cookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == "omerta_session" {
			cookie = c
		}
	}
	rec := doCookieReq(h, http.MethodGet, "/api/v1/workspaces/"+summary.PersonalWorkspaceID+"/transactions?limit=200", cookie, "")
	var out struct {
		Transactions []domain.Transaction `json:"transactions"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		t.Fatalf("list: %d", rec.Code)
	}
	logo := ""
	for _, tx := range out.Transactions {
		if strings.HasPrefix(strings.ToUpper(tx.CounterpartyName), "EDEKA") {
			logo = tx.MerchantLogo
		}
	}
	if logo != "/api/v1/merchant-logos/edeka.svg" {
		t.Fatalf("EDEKA booking logo = %q", logo)
	}
	img := doCookieReq(h, http.MethodGet, logo, cookie, "")
	if img.Code != http.StatusOK || img.Header().Get("Content-Type") != "image/svg+xml" || !strings.HasPrefix(img.Body.String(), "<svg") {
		t.Fatalf("logo: %d %q", img.Code, img.Header().Get("Content-Type"))
	}
	if !strings.Contains(img.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatal("svg logo served without sandbox CSP")
	}
	for path, want := range map[string]int{
		"/api/v1/merchant-logos/amazon":      http.StatusNotFound, // website icon not stored
		"/api/v1/merchant-logos/unknown.svg": http.StatusNotFound,
		"/api/v1/merchant-logos/amazon.svg":  http.StatusNotFound, // no embedded mark
	} {
		if got := doCookieReq(h, http.MethodGet, path, cookie, "").Code; got != want {
			t.Errorf("%s = %d, want %d", path, got, want)
		}
	}
	if got := doCookieReq(h, http.MethodGet, logo, nil, "").Code; got != http.StatusUnauthorized {
		t.Fatalf("anonymous logo request = %d", got)
	}
}

// The quick filters page on the server: flow=income/expenses and uncategorized bookings.
func TestTransactionQuickFilters(t *testing.T) {
	srv, st := newTestAPIServer(t)
	h := srv.Handler()
	summary, err := demo.Seed(context.Background(), st, srv.vault, demo.SeedOptions{DBDSN: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	loginRec := doCookieReq(h, http.MethodPost, "/api/v1/auth/login", nil, `{"email":"`+demo.DemoEmail+`","password":"`+demo.DemoPassword+`"}`)
	var cookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == "omerta_session" {
			cookie = c
		}
	}
	list := func(query string) []domain.Transaction {
		rec := doCookieReq(h, http.MethodGet, "/api/v1/workspaces/"+summary.PersonalWorkspaceID+"/transactions?limit=500&"+query, cookie, "")
		var out struct {
			Transactions []domain.Transaction `json:"transactions"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("%s: %d", query, rec.Code)
		}
		return out.Transactions
	}
	in, out, unc := list("flow=income"), list("flow=expenses"), list("category_id=uncategorized")
	if len(in) == 0 || len(out) == 0 || len(unc) == 0 {
		t.Fatalf("empty quick filter: income %d expenses %d uncategorized %d", len(in), len(out), len(unc))
	}
	for _, tx := range in {
		if tx.AmountMinor <= 0 {
			t.Fatalf("income filter returned %d", tx.AmountMinor)
		}
	}
	for _, tx := range out {
		if tx.AmountMinor >= 0 {
			t.Fatalf("expenses filter returned %d", tx.AmountMinor)
		}
	}
	for _, tx := range unc {
		if tx.CategoryID != nil {
			t.Fatal("uncategorized filter returned a categorised booking")
		}
	}
}
