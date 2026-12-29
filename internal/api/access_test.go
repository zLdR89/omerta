package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/mcp"
	"github.com/zLdR89/omerta/internal/store"
)

// routeAccess is the scope table of ADR-0012: who may use which route. Every registered
// route has an entry; a new route fails TestRouteScopeTable until someone decides.
//
//	public   no sign-in
//	user     every signed-in user, acting on their own data
//	admin    the instance admin
//	viewer   members of the workspace, at least with this role (likewise editor, owner)
//
// "+share" marks the allowlist of account shares, "!" actions that need a biometric
// elevation on a paired phone (admin:critical).
var routeAccess = map[string]string{
	"GET /healthz":                                    "public",
	"GET /readyz":                                     "public",
	"GET /api/v1/auth/status":                         "public",
	"POST /api/v1/auth/register":                      "public",
	"POST /api/v1/auth/login":                         "public",
	"POST /api/v1/auth/demo-login":                    "public",
	"GET /api/v1/auth/oidc/login":                     "public",
	"GET /api/v1/auth/oidc/callback":                  "public",
	"POST /api/v1/auth/password-reset":                "public",
	"POST /api/v1/auth/password-reset/redeem":         "public",
	"POST /api/v1/devices/pair":                       "public",
	"POST /api/v1/invites/lookup":                     "public",
	"POST /api/v1/invites/accept":                     "public",
	"POST /api/v1/invites/pair":                       "public",
	"GET /api/v1/connections/enable-banking/callback": "public",

	"POST /api/v1/auth/logout":                                  "user",
	"GET /api/v1/auth/me":                                       "user",
	"PATCH /api/v1/auth/me":                                     "user",
	"POST /api/v1/auth/me/password":                             "user!",
	"GET /api/v1/auth/me/oidc":                                  "user",
	"POST /api/v1/auth/me/oidc":                                 "user!",
	"DELETE /api/v1/auth/me/oidc":                               "user!",
	"GET /api/v1/auth/me/preferences":                           "user",
	"PUT /api/v1/auth/me/preferences":                           "user",
	"GET /api/v1/system/status":                                 "user",
	"POST /api/v1/devices/pairings":                             "user!",
	"GET /api/v1/devices/pairings/{pairingId}":                  "user",
	"GET /api/v1/devices":                                       "user",
	"PATCH /api/v1/devices/{deviceId}":                          "user",
	"DELETE /api/v1/devices/{deviceId}":                         "user!",
	"PUT /api/v1/devices/current/key":                           "user",
	"POST /api/v1/devices/current/elevation/challenge":          "user",
	"POST /api/v1/devices/current/elevation":                    "user",
	"DELETE /api/v1/devices/current/elevation":                  "user",
	"GET /api/v1/audit-events":                                  "user",
	"GET /api/v1/workspaces":                                    "user",
	"POST /api/v1/workspaces":                                   "user",
	"GET /api/v1/accounts":                                      "user",
	"GET /api/v1/tokens":                                        "user",
	"POST /api/v1/tokens":                                       "user!",
	"DELETE /api/v1/tokens/{tokenId}":                           "user!",
	"GET /api/v1/notifications/channels":                        "user",
	"POST /api/v1/notifications/channels":                       "user",
	"PUT /api/v1/notifications/channels/{channelId}":            "user",
	"DELETE /api/v1/notifications/channels/{channelId}":         "user",
	"POST /api/v1/notifications/channels/{channelId}/test":      "user",
	"GET /api/v1/notifications/channels/{channelId}/deliveries": "user",
	"GET /api/v1/connectors/fints/banks":                        "user",
	"GET /api/v1/bank-logos/{key}":                              "user",
	"GET /api/v1/merchant-logos/{key}":                          "user",
	"GET /api/v1/fx/rates":                                      "user",
	"POST /api/v1/fx/refresh":                                   "user",
	"GET /api/v1/views":                                         "user",
	"POST /api/v1/views":                                        "user",
	"PUT /api/v1/views/{viewId}":                                "user",
	"DELETE /api/v1/views/{viewId}":                             "user",
	"GET /api/v1/views/{viewId}/summary":                        "user",
	"GET /api/v1/views/{viewId}/accounts":                       "user",
	"GET /api/v1/views/{viewId}/transactions":                   "user",
	"GET /api/v1/views/{viewId}/contracts":                      "user",
	"GET /api/v1/views/{viewId}/forecast":                       "user",
	"GET /api/v1/views/{viewId}/transfers":                      "user",
	"PUT /api/v1/views/{viewId}/transfers":                      "user",
	"DELETE /api/v1/workspaces/{workspaceId}/members/me":        "user!",
	"DELETE /api/v1/workspaces/{workspaceId}/shares/me":         "user",

	"GET /api/v1/admin/users":                      "admin",
	"PATCH /api/v1/admin/users/{userId}":           "admin!",
	"DELETE /api/v1/admin/users/{userId}":          "admin!",
	"POST /api/v1/admin/users/{userId}/reset-link": "admin!",
	"GET /api/v1/admin/invites":                    "admin",
	"POST /api/v1/admin/mail/test":                 "admin",
	"GET /api/v1/admin/ai":                         "admin",
	"PUT /api/v1/admin/ai":                         "admin!",
	"DELETE /api/v1/admin/ai":                      "admin!",
	"POST /api/v1/admin/ai/test":                   "admin",
	"POST /api/v1/admin/ai/models":                 "admin",
	"POST /api/v1/admin/invites":                   "admin!",
	"DELETE /api/v1/admin/invites/{inviteId}":      "admin",

	"GET {ws}/persons":                        "viewer+share",
	"GET {ws}/accounts":                       "viewer+share",
	"GET {ws}/transactions":                   "viewer+share",
	"GET {ws}/categories":                     "viewer+share",
	"GET {ws}/contracts":                      "viewer+share",
	"GET {ws}/analytics/spending":             "viewer+share",
	"GET {ws}/analytics/forecast":             "viewer+share",
	"GET {ws}/analytics/price-increases":      "viewer+share",
	"GET {ws}/analytics/cashflow":             "viewer+share",
	"GET {ws}/analytics/net-worth":            "viewer+share",
	"PATCH {ws}/transactions/{transactionId}": "editor+share",

	"GET {ws}/members":                              "viewer",
	"GET {ws}/accounts/merge-suggestions":           "viewer",
	"GET {ws}/rules":                                "viewer",
	"GET {ws}/merchants/uncategorized":              "viewer",
	"GET {ws}/budgets":                              "viewer",
	"GET {ws}/budgets/status":                       "viewer",
	"GET {ws}/securities":                           "viewer",
	"GET {ws}/holdings":                             "viewer",
	"GET {ws}/connections":                          "viewer",
	"GET {ws}/connections/{connectionId}/sync-runs": "viewer",
	"POST {ws}/notifications/digest":                "viewer",
	"POST {ws}/ask":                                 "viewer",

	"POST {ws}/persons":                                       "editor",
	"PUT {ws}/persons/{personId}":                             "editor",
	"DELETE {ws}/persons/{personId}":                          "editor",
	"POST {ws}/accounts/order":                                "editor",
	"PATCH {ws}/accounts/{accountId}":                         "editor",
	"POST {ws}/transactions/{transactionId}/duplicate":        "editor",
	"POST {ws}/transactions/{transactionId}/suggest-category": "editor",
	"POST {ws}/transactions/suggest-categories":               "editor",
	"POST {ws}/merchants/suggest-categories":                  "editor",
	"POST {ws}/categories":                                    "editor",
	"POST {ws}/rules":                                         "editor",
	"PUT {ws}/rules/{ruleId}":                                 "editor",
	"DELETE {ws}/rules/{ruleId}":                              "editor",
	"POST {ws}/rules/apply":                                   "editor",
	"POST {ws}/contracts":                                     "editor",
	"PUT {ws}/contracts/{contractId}":                         "editor",
	"DELETE {ws}/contracts/{contractId}":                      "editor",
	"POST {ws}/contracts/detect":                              "editor",
	"POST {ws}/contracts/from-transactions":                   "editor",
	"POST {ws}/budgets":                                       "editor",
	"PUT {ws}/budgets/{budgetId}":                             "editor",
	"DELETE {ws}/budgets/{budgetId}":                          "editor",
	"POST {ws}/connections/{connectionId}/sync":               "editor",
	"POST {ws}/connections/fints/{connectionId}/sync":         "editor",
	"POST {ws}/connections/fints/{connectionId}/tan-submit":   "editor",
	"GET {ws}/connections/openbankpay/status":                 "editor",
	"POST {ws}/connections/openbankpay/sync":                  "editor",
	"POST {ws}/connections/openbankpay/2fa":                   "editor",

	"PUT /api/v1/workspaces/{workspaceId}":                 "owner",
	"DELETE /api/v1/workspaces/{workspaceId}":              "owner!",
	"PATCH {ws}/members/{userId}":                          "owner!",
	"DELETE {ws}/members/{userId}":                         "owner!",
	"GET {ws}/shares":                                      "owner",
	"PATCH {ws}/shares/{shareId}":                          "owner!",
	"DELETE {ws}/shares/{shareId}":                         "owner",
	"GET {ws}/invites":                                     "owner",
	"POST {ws}/invites":                                    "owner!",
	"DELETE {ws}/invites/{inviteId}":                       "owner",
	"GET {ws}/audit-events":                                "owner",
	"POST {ws}/accounts/merge":                             "owner",
	"POST {ws}/accounts/{accountId}/move":                  "owner",
	"POST {ws}/accounts/{accountId}/move/preview":          "owner",
	"POST {ws}/accounts/{accountId}/unlink":                "owner",
	"POST {ws}/securities":                                 "owner",
	"DELETE {ws}/securities/{securityId}":                  "owner",
	"POST {ws}/holdings":                                   "owner",
	"PUT {ws}/holdings/{holdingId}":                        "owner",
	"DELETE {ws}/holdings/{holdingId}":                     "owner",
	"POST {ws}/connections":                                "owner!",
	"POST {ws}/connections/fints":                          "owner!",
	"POST {ws}/connections/enable-banking/generate-key":    "owner!",
	"GET {ws}/connections/enable-banking/apps":             "owner",
	"POST {ws}/connections/enable-banking/apps":            "owner!",
	"PUT {ws}/connections/enable-banking/apps/{appRef}":    "owner!",
	"DELETE {ws}/connections/enable-banking/apps/{appRef}": "owner!",
	"GET {ws}/connections/enable-banking/aspsps":           "owner",
	"POST {ws}/connections/enable-banking/authorize":       "owner!",
	"POST {ws}/connections/enable-banking/complete":        "owner",
	"POST {ws}/connections/{connectionId}/move":            "owner",
	"POST {ws}/connections/{connectionId}/move/preview":    "owner",
	"DELETE {ws}/connections/{connectionId}":               "owner!",
	"POST {ws}/connections/openbankpay/configure":          "owner!",
	"POST {ws}/imports/csv":                                "owner",
	"POST {ws}/imports/finanzguru-xlsx":                    "owner",
	"POST {ws}/imports/portfolio-csv":                      "owner",
	"POST {ws}/imports/openbankpay-json":                   "owner",
	"GET {ws}/export/transactions.csv":                     "owner",
	"GET {ws}/export/backup.json":                          "owner!",
	"POST {ws}/import/backup.json":                         "owner!",
	"GET {ws}/tokens":                                      "owner",
	"POST {ws}/tokens":                                     "owner!",
	"DELETE {ws}/tokens/{tokenId}":                         "owner!",
}

func accessOf(pattern string) string {
	if a, ok := routeAccess[pattern]; ok {
		return a
	}
	return routeAccess[strings.Replace(pattern, "/api/v1/workspaces/{workspaceId}/", "{ws}/", 1)]
}

// demoServer runs the API on a fresh demo dataset, optionally in demo mode.
func demoServer(t *testing.T, demoMode bool) (http.Handler, *store.Store, *auth.Service, *demo.SeedSummary) {
	t.Helper()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "access.db")
	st, err := store.Open(ctx, "sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	vault, _ := crypto.NewVault(demo.DemoMasterKey())
	sum, err := demo.Seed(ctx, st, vault, demo.SeedOptions{DBDSN: dbPath})
	if err != nil {
		t.Fatal(err)
	}
	authSvc := auth.NewService(st, false, time.Hour)
	authSvc.SetDisableRegistration(true)
	srv := NewServer(st, vault, authSvc, connector.NewSyncService(st, vault, connector.NewRegistry(), nil), nil, mcp.NewServer(st, authSvc, "test"), nil)
	srv.SetAuthRateLimit(100000, time.Minute)
	srv.SetSystemInfo(SystemInfo{DemoMode: demoMode, DemoSandbox: demoMode})
	return srv.Handler(), st, authSvc, sum
}

func sessionFor(t *testing.T, svc *auth.Service, userID string) *http.Cookie {
	t.Helper()
	c, err := svc.StartSession(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func newUser(t *testing.T, st *store.Store, name string) *domain.User {
	t.Helper()
	u := &domain.User{Email: strings.ToLower(name) + "@example.test", DisplayName: name, PasswordHash: "!"}
	if err := st.CreateUser(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	return u
}

var pathParam = regexp.MustCompile(`\{[A-Za-z]+\}`)

// TestRouteScopeTable calls every route as each kind of caller and compares who gets past
// authorization with the table above. Path ids are unknown ones, so nothing is changed.
func TestRouteScopeTable(t *testing.T) {
	srv, _ := newTestAPIServer(t)
	patterns := srv.RoutePatterns()
	sort.Strings(patterns)
	used := map[string]bool{}
	for _, p := range patterns {
		if accessOf(p) == "" {
			t.Errorf("route %q has no entry in routeAccess: decide who may use it", p)
		}
		used[p] = true
	}
	for k := range routeAccess {
		if !used[strings.Replace(k, "{ws}/", "/api/v1/workspaces/{workspaceId}/", 1)] {
			t.Errorf("routeAccess lists %q, which is no route", k)
		}
	}
	// Routes that end the caller's own access run last.
	ending := func(p string) bool {
		return p == "DELETE /api/v1/workspaces/{workspaceId}" || strings.HasSuffix(p, "/me") && strings.HasPrefix(p, "DELETE") || strings.HasSuffix(p, "/logout")
	}
	sort.SliceStable(patterns, func(i, j int) bool { return !ending(patterns[i]) && ending(patterns[j]) })

	rank := map[string]int{"viewer": 1, "editor": 2, "owner": 3}
	for _, who := range []string{"anonymous", "outsider", "share-view", "share-edit", "viewer", "editor", "owner", "admin", "token"} {
		t.Run(who, func(t *testing.T) {
			h, st, svc, sum := demoServer(t, true)
			ctx := context.Background()
			ws := sum.PersonalWorkspaceID
			accts, _ := st.ListAccounts(ctx, ws)
			var cookie *http.Cookie
			bearer := ""
			if who == "admin" { // the demo user is the instance admin, here outside their own workspace
				ws = demo.DemoSamWorkspaceID()
				if err := st.DeleteShare(ctx, ws, sum.UserID); err != nil {
					t.Fatal(err)
				}
				cookie = sessionFor(t, svc, sum.UserID)
			} else if who == "token" {
				tok, raw, err := svc.CreateAPITokenMulti(ctx, sum.UserID, ws, nil, true, "read", []string{auth.ScopeReadAll}, "strict", nil)
				if err != nil || tok == nil {
					t.Fatal(err)
				}
				bearer = raw
			} else if who != "anonymous" {
				u := newUser(t, st, "Tester")
				if err := st.CreateWorkspace(ctx, &domain.Workspace{Name: "Own"}, u.ID); err != nil {
					t.Fatal(err)
				}
				switch who {
				case "viewer", "editor", "owner":
					if err := st.AddWorkspaceMember(ctx, &domain.WorkspaceMember{WorkspaceID: ws, UserID: u.ID, Role: who}); err != nil {
						t.Fatal(err)
					}
				case "share-view", "share-edit":
					if err := st.GrantShare(ctx, accts[0].ID, u.ID, strings.TrimPrefix(who, "share-"), sum.UserID, time.Now()); err != nil {
						t.Fatal(err)
					}
				}
				cookie = sessionFor(t, svc, u.ID)
			}
			for _, p := range patterns {
				access := accessOf(p)
				role, critical := strings.CutSuffix(access, "!")
				role, shared := strings.CutSuffix(role, "+share")
				_ = critical
				var want bool
				switch {
				case role == "public":
					continue // validated by their own tests
				case who == "anonymous":
					want = false
				case role == "user":
					want = who != "token" || slices.Contains([]string{"POST /api/v1/auth/logout", "GET /api/v1/auth/me", "GET /api/v1/system/status",
						"GET /api/v1/connectors/fints/banks", "GET /api/v1/bank-logos/{key}", "GET /api/v1/merchant-logos/{key}", "GET /api/v1/fx/rates", "GET /api/v1/workspaces"}, p)
					if who == "token" && !want {
						continue // refused with their own messages, see TestTokensStayOwnerOnly
					}
				case role == "admin":
					want = who == "admin"
				case who == "token":
					want = strings.HasPrefix(p, "GET ") && (role == "viewer" || strings.HasSuffix(p, "/export/transactions.csv"))
					if strings.HasSuffix(p, "/notifications/digest") {
						continue // passes the read scope, then needs a user
					}
				case strings.HasPrefix(who, "share-"):
					want = shared && (role == "viewer" || who == "share-edit")
				default:
					want = rank[who] >= rank[role]
				}
				method, path, _ := strings.Cut(p, " ")
				path = strings.Replace(path, "{workspaceId}", ws, 1)
				path = pathParam.ReplaceAllString(path, "00000000-0000-4000-8000-000000000000")
				rec := doJSONReq(t, h, method, path, nil, cookie, bearer)
				refused := rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), `"forbidden"`)
				if refused == want {
					t.Errorf("%s as %s: allowed=%v, want %v (%d %s)", p, who, !refused, want, rec.Code, rec.Body.String())
				}
			}
		})
	}
}

// TestCriticalRoutesNeedElevation checks the "!" column with a paired phone.
func TestCriticalRoutesNeedElevation(t *testing.T) {
	srv, _ := newTestAPIServer(t)
	h, _, _, sum := demoServer(t, false)
	for _, p := range srv.RoutePatterns() {
		access := accessOf(p)
		if strings.HasPrefix(access, "public") || strings.Contains(p, "/elevation") {
			continue
		}
		method, path, _ := strings.Cut(p, " ")
		if method == http.MethodDelete && !strings.HasSuffix(access, "!") && strings.HasSuffix(p, "/me") {
			continue
		}
		path = strings.Replace(path, "{workspaceId}", sum.PersonalWorkspaceID, 1)
		path = pathParam.ReplaceAllString(path, "00000000-0000-4000-8000-000000000000")
		if strings.HasSuffix(p, "/aspsps") {
			continue // would ask the bank directory
		}
		rec := doJSONReq(t, h, method, path, nil, nil, demo.DemoDeviceToken())
		needs := rec.Code == http.StatusForbidden && strings.Contains(rec.Body.String(), elevationRequiredMsg)
		if want := strings.HasSuffix(access, "!"); needs != want {
			t.Errorf("%s: elevation required = %v, want %v (%d %s)", p, needs, want, rec.Code, rec.Body.String())
		}
	}
}

// shareFixture extends Sam's workspace so that everything that must not leak exists: a
// private account with a linked source, bookings, a contract, a category, a person, a
// budget and a rule of its own. Strings containing "secret" belong to the unshared side.
type shareFixture struct {
	h              http.Handler
	st             *store.Store
	svc            *auth.Service
	cookie         *http.Cookie
	visitor        string
	own            string // the visitor's own workspace
	ws             string
	shared         string
	sharedTx       string
	secretAcct     string
	secretTx       string
	secretCat      string
	sharedCat      string
	secretContract string
	needles        []string
}

func newShareFixture(t *testing.T) *shareFixture {
	t.Helper()
	ctx := context.Background()
	h, st, svc, sum := demoServer(t, false)
	f := &shareFixture{h: h, st: st, svc: svc, visitor: sum.UserID, own: sum.PersonalWorkspaceID, ws: demo.DemoSamWorkspaceID(), shared: demo.DemoSharedAccountID()}
	f.cookie = sessionFor(t, svc, sum.UserID)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	conns, err := st.ListConnections(ctx, f.ws)
	must(err)
	person := &domain.Person{WorkspaceID: f.ws, Name: "secret person"}
	must(st.CreatePerson(ctx, person))
	sharedPerson := &domain.Person{WorkspaceID: f.ws, Name: "Visible person"}
	must(st.CreatePerson(ctx, sharedPerson))
	cat := &domain.Category{WorkspaceID: f.ws, Name: "secret category"}
	must(st.CreateCategory(ctx, cat))
	visibleCat := &domain.Category{WorkspaceID: f.ws, Name: "Visible category"}
	must(st.CreateCategory(ctx, visibleCat))
	due := time.Now().UTC().AddDate(0, 0, 5)
	contract := &domain.Contract{WorkspaceID: f.ws, Name: "secret contract", ProviderName: "secret provider", AmountMinor: 777, Currency: "EUR", Interval: "monthly", IntervalDays: 30, Status: "active", NextDueDate: &due, CategoryID: &cat.ID, PersonID: &person.ID}
	must(st.CreateContract(ctx, contract))
	visible := &domain.Contract{WorkspaceID: f.ws, Name: "Visible contract", ProviderName: "Visible provider", AmountMinor: 999, Currency: "EUR", Interval: "monthly", IntervalDays: 30, Status: "active", NextDueDate: &due}
	must(st.CreateContract(ctx, visible))
	secret := &domain.Account{WorkspaceID: f.ws, ConnectionID: conns[0].ID, ExternalID: "secret-1", Name: "secret account", BankName: "secret bank", AccountType: "checking", Currency: "EUR", BalanceMinor: 5550001, PersonID: &person.ID}
	must(st.UpsertAccount(ctx, secret))
	source := &domain.Account{WorkspaceID: f.ws, ConnectionID: conns[0].ID, ExternalID: "secret-2", Name: "secret source", AccountType: "checking", Currency: "EUR"}
	must(st.UpsertAccount(ctx, source))
	tx := func(acct, who string, amount int64, cat, contract, person *string) string {
		x := &domain.Transaction{WorkspaceID: f.ws, AccountID: acct, DedupHash: acct + who, BookingDate: time.Now().UTC().Add(-time.Hour), AmountMinor: amount, Currency: "EUR",
			CounterpartyName: who, RemittanceInfo: who, Status: "booked", CategoryID: cat, ContractID: contract, PersonID: person}
		_, err := st.UpsertTransaction(ctx, x)
		must(err)
		return x.ID
	}
	f.secretTx = tx(secret.ID, "secret booking", -777, &cat.ID, &contract.ID, &person.ID)
	sourceTx := tx(source.ID, "secret linked booking", -888, &cat.ID, nil, nil)
	f.sharedTx = tx(f.shared, "Visible booking", -999, &visibleCat.ID, &visible.ID, &sharedPerson.ID)
	must(st.LinkAccount(ctx, f.ws, source.ID, secret.ID))
	must(st.CreateBudget(ctx, &domain.Budget{WorkspaceID: f.ws, CategoryID: cat.ID, Period: "monthly", LimitMinor: 4242, Currency: "EUR"}))
	must(st.CreateRule(ctx, &domain.Rule{WorkspaceID: f.ws, Name: "secret rule", MatchConditions: json.RawMessage(`{}`), Actions: json.RawMessage(`{}`)}))
	f.secretAcct, f.secretCat, f.secretContract, f.sharedCat = secret.ID, cat.ID, contract.ID, visibleCat.ID
	f.needles = []string{"secret", "Sam Private Giro", "Buchhandlung am Markt", "5550001", conns[0].ID, conns[0].Name, person.ID, cat.ID, contract.ID, secret.ID, source.ID, f.secretTx, sourceTx}
	return f
}

func (f *shareFixture) do(t *testing.T, method, path string, body any) (int, string) {
	t.Helper()
	rec := doJSONReq(t, f.h, method, "/api/v1/workspaces/"+f.ws+path, body, f.cookie, "")
	return rec.Code, rec.Body.String()
}

// TestShareLeaks asks every readable route of the share allowlist, with and without filters
// that point at unshared data, and searches the raw answers for anything not shared.
func TestShareLeaks(t *testing.T) {
	f := newShareFixture(t)
	// What each route must show: an empty answer would hide a broken filter.
	expect := map[string]string{
		"/persons": "Visible person", "/accounts": "Travel Fund", "/transactions": "Visible booking", "/categories": "Visible category",
		"/contracts": "Visible contract", "/analytics/spending": "Visible category", "/analytics/forecast": "Visible provider",
		"/analytics/price-increases": "alerts", "/analytics/cashflow": "Visible person", "/analytics/net-worth": "214000",
	}
	filters := []string{"", "?account_id=" + f.secretAcct, "?category_id=" + f.secretCat, "?contract_id=" + f.secretContract, "?search=secret",
		"?duplicates=include", "?duplicates=only", "?months=24", "?horizon_days=365", "?from=2000-01-01", "?target_currency=USD", "?limit=1000"}
	for route, access := range routeAccess {
		if !strings.HasPrefix(route, "GET ") || !strings.Contains(access, "+share") {
			continue
		}
		path := strings.TrimPrefix(route, "GET {ws}")
		want, ok := expect[path]
		if !ok {
			t.Errorf("%s is open to shares but has no leak case", route)
			continue
		}
		for _, q := range filters {
			code, body := f.do(t, http.MethodGet, path+q, nil)
			if code != http.StatusOK {
				t.Errorf("GET %s%s: %d %s", path, q, code, body)
			}
			if q == "" && !strings.Contains(body, want) {
				t.Errorf("GET %s does not show %q: %s", path, want, body)
			}
			for _, n := range f.needles {
				if strings.Contains(body, n) {
					t.Errorf("GET %s%s leaks %q", path, q, n)
				}
			}
		}
	}

	// Person filters follow the same rule.
	persons, _ := f.st.ListPersons(context.Background(), f.ws)
	for _, p := range persons {
		for path := range expect {
			if _, body := f.do(t, http.MethodGet, path+"?person_id="+p.ID, nil); strings.Contains(body, "secret") {
				t.Errorf("GET %s for person %s leaks: %s", path, p.Name, body)
			}
		}
	}

	// Totals cover the shared account only.
	var nw struct {
		NetWorth []struct {
			TotalMinor int64 `json:"total_net_worth_minor"`
		} `json:"net_worth"`
	}
	_, body := f.do(t, http.MethodGet, "/analytics/net-worth", nil)
	_ = json.Unmarshal([]byte(body), &nw)
	if len(nw.NetWorth) != 1 || !strings.Contains(body, ":214000") {
		t.Errorf("net worth must be the shared balance alone: %s", body)
	}
	var list struct {
		Total        int                  `json:"total"`
		Transactions []domain.Transaction `json:"transactions"`
	}
	_, body = f.do(t, http.MethodGet, "/transactions?limit=1000", nil)
	_ = json.Unmarshal([]byte(body), &list)
	if list.Total != 10 || len(list.Transactions) != 10 {
		t.Errorf("expected the 10 bookings of the shared account, got total %d, %d rows", list.Total, len(list.Transactions))
	}

	// The shared entry is listed apart from the workspaces, and nothing reaches the
	// cross-workspace account list or API tokens.
	rec := doJSONReq(t, f.h, http.MethodGet, "/api/v1/workspaces", nil, f.cookie, "")
	var ws struct {
		Workspaces []domain.Workspace   `json:"workspaces"`
		Shared     []domain.SharedEntry `json:"shared"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ws)
	if len(ws.Shared) != 1 || ws.Shared[0].ID != f.ws || ws.Shared[0].SharedBy != "Sam" || slices.ContainsFunc(ws.Workspaces, func(w domain.Workspace) bool { return w.ID == f.ws }) {
		t.Errorf("unexpected workspace listing: %s", rec.Body.String())
	}
	if rec := doJSONReq(t, f.h, http.MethodGet, "/api/v1/accounts", nil, f.cookie, ""); strings.Contains(rec.Body.String(), f.shared) {
		t.Errorf("shared accounts must not mix into the caller's own list")
	}
	_, raw, err := f.svc.CreateAPITokenMulti(context.Background(), f.visitor, ws.Workspaces[0].ID, nil, true, "all", []string{auth.ScopeReadAll}, "full", nil)
	if err != nil {
		t.Fatal(err)
	}
	if rec := doJSONReq(t, f.h, http.MethodGet, "/api/v1/workspaces/"+f.ws+"/accounts", nil, nil, raw); rec.Code != http.StatusForbidden {
		t.Errorf("API tokens must not use shares: %d", rec.Code)
	}
	mcpCall := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "list_accounts", "arguments": map[string]any{"workspace_id": f.ws}}}
	for name, req := range map[string]string{"token": raw, "device": demo.DemoDeviceToken()} {
		rec := doJSONReq(t, f.h, http.MethodPost, "/mcp", mcpCall, nil, req)
		if strings.Contains(rec.Body.String(), "Travel Fund") {
			t.Errorf("MCP with a %s must not reach shares: %s", name, rec.Body.String())
		}
	}
}

func TestShareWrites(t *testing.T) {
	f := newShareFixture(t)
	ctx := context.Background()
	patch := func(tx string, body map[string]any) int {
		code, _ := f.do(t, http.MethodPatch, "/transactions/"+tx, body)
		return code
	}
	if c := patch(f.sharedTx, map[string]any{"note": "x"}); c != http.StatusForbidden {
		t.Errorf("a view share must not write: %d", c)
	}
	if err := f.st.GrantShare(ctx, f.shared, f.visitor, domain.AccessEdit, f.visitor, time.Now()); err != nil {
		t.Fatal(err)
	}
	if c := patch(f.sharedTx, map[string]any{"note": "Paid together", "category_id": f.secretCat, "is_internal_transfer": true}); c != http.StatusOK {
		t.Fatalf("an edit share may change category, note and transfer flag: %d", c)
	}
	got, err := f.st.GetTransaction(ctx, f.ws, f.sharedTx)
	if err != nil || got.Note != "Paid together" || got.CategoryID == nil || *got.CategoryID != f.secretCat || !got.IsInternalTransfer {
		t.Fatalf("change not stored: %+v (%v)", got, err)
	}
	for _, field := range []string{"contract_id", "person_id", "counterparty_name"} {
		if c := patch(f.sharedTx, map[string]any{field: ""}); c != http.StatusForbidden {
			t.Errorf("an edit share must not change %s: %d", field, c)
		}
	}
	if c := patch(f.secretTx, map[string]any{"note": "x"}); c != http.StatusNotFound {
		t.Errorf("unshared booking must look unknown: %d", c)
	}
	own, _ := f.st.ListWorkspacesForUser(ctx, f.visitor)
	cats, _ := f.st.ListCategories(ctx, own[0].ID)
	if c := patch(f.sharedTx, map[string]any{"category_id": cats[0].ID}); c != http.StatusBadRequest {
		t.Errorf("categories come from the owner's workspace: %d", c)
	}

	// Mixed levels: the second account is view only.
	if err := f.st.GrantShare(ctx, f.secretAcct, f.visitor, domain.AccessView, f.visitor, time.Now()); err != nil {
		t.Fatal(err)
	}
	if c := patch(f.secretTx, map[string]any{"note": "x"}); c != http.StatusForbidden {
		t.Errorf("view account of a mixed share must stay read-only: %d", c)
	}

	// Ending the share works on the next request.
	if rec := doJSONReq(t, f.h, http.MethodDelete, "/api/v1/workspaces/"+f.ws+"/shares/me", nil, f.cookie, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("give up share: %d %s", rec.Code, rec.Body.String())
	}
	if code, _ := f.do(t, http.MethodGet, "/accounts", nil); code != http.StatusForbidden {
		t.Errorf("ended share still readable: %d", code)
	}
}

// TestShareFollowsTheAccount covers moving, merging and re-linking shared accounts.
func TestShareFollowsTheAccount(t *testing.T) {
	ctx := context.Background()
	t.Run("move ends it", func(t *testing.T) {
		f := newShareFixture(t)
		dst := &domain.Workspace{Name: "Other"}
		if err := f.st.CreateWorkspace(ctx, dst, demo.DemoUserID()); err != nil {
			t.Fatal(err)
		}
		if _, err := f.st.MoveAccountToWorkspace(ctx, f.ws, f.shared, dst.ID, nil, false); err != nil {
			t.Fatal(err)
		}
		if list, _ := f.st.ListSharedEntries(ctx, f.visitor); len(list) != 0 {
			t.Errorf("share survived the move: %+v", list)
		}
	})
	t.Run("manual merge never widens it", func(t *testing.T) {
		f := newShareFixture(t)
		if err := f.st.LinkAccount(ctx, f.ws, f.shared, f.secretAcct); err != nil {
			t.Fatal(err)
		}
		if code, body := f.do(t, http.MethodGet, "/transactions", nil); code != http.StatusForbidden {
			t.Errorf("merge into an unshared account must end the share: %d %s", code, body)
		}
	})
	t.Run("deleting ends it", func(t *testing.T) {
		f := newShareFixture(t)
		if _, err := f.st.DB().ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, f.shared); err != nil {
			t.Fatal(err)
		}
		if list, _ := f.st.ListSharedEntries(ctx, f.visitor); len(list) != 0 {
			t.Errorf("share survived: %+v", list)
		}
	})
	t.Run("same IBAN hands it over", func(t *testing.T) {
		f := newShareFixture(t)
		old, err := f.st.GetAccount(ctx, f.ws, f.shared)
		if err != nil {
			t.Fatal(err)
		}
		bank := &domain.Connection{WorkspaceID: f.ws, Provider: "enable_banking", Name: "DKB", Status: "active"}
		if err := f.st.CreateConnection(ctx, bank); err != nil {
			t.Fatal(err)
		}
		live := &domain.Account{WorkspaceID: f.ws, ConnectionID: bank.ID, ExternalID: "live", Name: "Travel live", IBANHash: old.IBANHash, Currency: "EUR", AccountType: "savings"}
		if err := f.st.UpsertAccount(ctx, live); err != nil {
			t.Fatal(err)
		}
		if err := f.st.RefreshLinks(ctx, f.ws); err != nil {
			t.Fatal(err)
		}
		list, _ := f.st.ListSharedEntries(ctx, f.visitor)
		if len(list) != 1 || !slices.Equal(list[0].AccountIDs, []string{live.ID}) {
			t.Fatalf("share should follow to the live account %s: %+v", live.ID, list)
		}
		if _, body := f.do(t, http.MethodGet, "/transactions?limit=1000", nil); !strings.Contains(body, "Visible booking") || strings.Contains(body, "secret") {
			t.Errorf("bookings of the linked source belong to the share: %s", body)
		}
	})
}

func TestTokensStayOwnerOnly(t *testing.T) {
	h, st, svc, sum := demoServer(t, false)
	ctx := context.Background()
	ws := sum.PersonalWorkspaceID
	get := func(raw string) int {
		return doJSONReq(t, h, http.MethodGet, "/api/v1/workspaces/"+ws+"/accounts", nil, nil, raw).Code
	}
	second := newUser(t, st, "Second")
	if err := st.AddWorkspaceMember(ctx, &domain.WorkspaceMember{WorkspaceID: ws, UserID: second.ID, Role: domain.RoleOwner}); err != nil {
		t.Fatal(err)
	}
	_, raw, err := svc.CreateAPIToken(ctx, second.ID, ws, "script", []string{auth.ScopeAdmin}, "full", nil)
	if err != nil {
		t.Fatal(err)
	}
	if c := get(raw); c != http.StatusOK {
		t.Fatalf("owner's token: %d", c)
	}
	role := domain.RoleEditor
	if err := st.UpdateMember(ctx, ws, second.ID, store.MemberPatch{Role: &role}); err != nil {
		t.Fatal(err)
	}
	if c := get(raw); c != http.StatusForbidden {
		t.Fatalf("token of a demoted owner still works: %d", c)
	}
	if rec := doJSONReq(t, h, http.MethodPost, "/api/v1/tokens", map[string]any{"name": "x", "workspace_id": ws, "scopes": []string{"read:*"}}, sessionFor(t, svc, second.ID), ""); rec.Code != http.StatusForbidden {
		t.Fatalf("editors must not create tokens: %d %s", rec.Code, rec.Body.String())
	}
	for _, path := range []string{"/api/v1/devices", "/api/v1/tokens", "/api/v1/accounts", "/api/v1/audit-events", "/api/v1/admin/users"} {
		if rec := doJSONReq(t, h, http.MethodGet, path, nil, nil, demo.DemoMCPToken()); rec.Code != http.StatusForbidden {
			t.Errorf("API token on %s: %d", path, rec.Code)
		}
	}
	if got := fmt.Sprint(get(demo.DemoMCPToken())); got != "200" {
		t.Errorf("the owner's global token must keep working: %s", got)
	}
}
