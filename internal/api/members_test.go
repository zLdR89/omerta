package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

const testPassword = "strong-test-password-123"

type membersEnv struct {
	t     *testing.T
	h     http.Handler
	st    *store.Store
	svc   *auth.Service
	ws    string
	owner *http.Cookie
	id    string
}

// newMembersEnv is an invite-only server whose first user owns one workspace.
func newMembersEnv(t *testing.T) *membersEnv {
	t.Helper()
	e, _ := newMembersEnvServer(t)
	return e
}

func newMembersEnvServer(t *testing.T) (*membersEnv, *Server) {
	t.Helper()
	srv, st := newTestAPIServer(t)
	srv.authSvc.SetDisableRegistration(true)
	srv.SetAuthRateLimit(100000, time.Minute)
	e := &membersEnv{t: t, h: srv.Handler(), st: st, svc: srv.authSvc}
	u, ws, err := srv.authSvc.Register(context.Background(), "owner@example.test", testPassword, "Home", "EUR")
	if err != nil {
		t.Fatal(err)
	}
	e.ws, e.id, e.owner = ws.ID, u.ID, sessionFor(t, srv.authSvc, u.ID)
	return e, srv
}

// call returns the status, the decoded body and the session cookie if one was set.
func (e *membersEnv) call(method, path string, body any, c *http.Cookie) (int, map[string]any, *http.Cookie) {
	e.t.Helper()
	rec := doJSONReq(e.t, e.h, method, "/api/v1"+path, body, c, "")
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	var set *http.Cookie
	if cs := rec.Result().Cookies(); len(cs) > 0 {
		set = cs[0]
	}
	return rec.Code, out, set
}

func (e *membersEnv) want(code int, method, path string, body any, c *http.Cookie) map[string]any {
	e.t.Helper()
	got, out, _ := e.call(method, path, body, c)
	if got != code {
		e.t.Fatalf("%s %s = %d, want %d: %v", method, path, got, code, out)
	}
	return out
}

func (e *membersEnv) invite(role string) string {
	e.t.Helper()
	out := e.want(http.StatusCreated, "POST", "/workspaces/"+e.ws+"/invites", map[string]any{"kind": "workspace", "role": role}, e.owner)
	if out["path"] != "/invite#"+out["secret"].(string) {
		e.t.Fatalf("invite link keeps the secret in the fragment: %v", out)
	}
	return out["secret"].(string)
}

type obj = map[string]any

func TestInviteLifecycle(t *testing.T) {
	e := newMembersEnv(t)
	e.want(http.StatusForbidden, "POST", "/auth/register", obj{"email": "x@example.test", "password": testPassword}, nil)

	secret := e.invite("editor")
	info := e.want(http.StatusOK, "POST", "/invites/lookup", obj{"secret": secret}, nil)
	if info["workspace_name"] != "Home" || info["invited_by"] != "owner" || info["role"] != "editor" {
		t.Fatalf("lookup = %v", info)
	}
	if b, _ := json.Marshal(info); strings.Contains(string(b), "@") {
		t.Fatalf("lookup reveals an email: %s", b)
	}

	// Unknown, revoked and used invites look alike.
	unknown := e.want(http.StatusNotFound, "POST", "/invites/lookup", obj{"secret": "nope"}, nil)
	revoked := e.invite("viewer")
	list := e.want(http.StatusOK, "GET", "/workspaces/"+e.ws+"/invites", nil, e.owner)["invites"].([]any)
	if len(list) != 2 {
		t.Fatalf("open invites = %v", list)
	}
	for _, i := range list {
		if i := i.(obj); i["role"] == "viewer" {
			e.want(http.StatusNoContent, "DELETE", "/workspaces/"+e.ws+"/invites/"+i["id"].(string), nil, e.owner)
		}
	}
	if got := e.want(http.StatusNotFound, "POST", "/invites/lookup", obj{"secret": revoked}, nil); got["error"] != unknown["error"] {
		t.Fatalf("revoked %v differs from unknown %v", got, unknown)
	}

	// A new user registers with the invite, is signed in and has a workspace of their own.
	e.want(http.StatusUnauthorized, "POST", "/invites/accept", obj{"secret": secret}, nil)
	e.want(http.StatusBadRequest, "POST", "/invites/accept", obj{"secret": secret, "email": "sam@example.test", "password": "short"}, nil)
	e.want(http.StatusConflict, "POST", "/invites/accept", obj{"secret": secret, "email": "owner@example.test", "password": testPassword}, nil)
	code, out, sam := e.call("POST", "/invites/accept", obj{"secret": secret, "email": "sam@example.test", "password": testPassword, "display_name": "Sam"}, nil)
	if code != http.StatusOK || out["registered"] != true || sam == nil {
		t.Fatalf("accept = %d %v", code, out)
	}
	if got := e.want(http.StatusNotFound, "POST", "/invites/lookup", obj{"secret": secret}, nil); got["error"] != unknown["error"] {
		t.Fatalf("used invite must look unknown: %v", got)
	}
	ws := e.want(http.StatusOK, "GET", "/workspaces", nil, sam)["workspaces"].([]any)
	roles := map[any]bool{}
	for _, w := range ws {
		roles[w.(obj)["role"]] = true
	}
	if len(ws) != 2 || !roles["owner"] || !roles["editor"] {
		t.Fatalf("Sam's workspaces = %v", ws)
	}

	// An existing user accepts while signed in; the inviter gets nothing from their own invite.
	again := e.invite("viewer")
	e.want(http.StatusConflict, "POST", "/invites/accept", obj{"secret": again}, sam)
	e.want(http.StatusConflict, "POST", "/invites/accept", obj{"secret": again}, e.owner)

	// Members see names, owners also emails.
	for _, m := range e.want(http.StatusOK, "GET", "/workspaces/"+e.ws+"/members", nil, sam)["members"].([]any) {
		if m := m.(obj); m["name"] == "owner" && m["email"] != nil {
			t.Fatalf("editors must not see other emails: %v", m)
		}
	}

	// The owner sees who joined.
	events := e.want(http.StatusOK, "GET", "/workspaces/"+e.ws+"/audit-events", nil, e.owner)["events"].([]any)
	seen := false
	for _, ev := range events {
		seen = seen || ev.(obj)["action"] == "invite.accepted" && ev.(obj)["actor_name"] == "Sam"
	}
	if !seen {
		t.Fatalf("audit events = %v", events)
	}
}

func TestInviteExpiryAndLimit(t *testing.T) {
	e := newMembersEnv(t)
	secret := e.invite("viewer")
	if _, err := e.st.DB().Exec(`UPDATE invites SET expires_at = ?`, time.Now().UTC().Add(-time.Minute).Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	e.want(http.StatusNotFound, "POST", "/invites/lookup", obj{"secret": secret}, nil)
	for range inviteAttemptLimit {
		e.call("POST", "/invites/lookup", obj{"secret": "guess"}, nil)
	}
	e.want(http.StatusTooManyRequests, "POST", "/invites/lookup", obj{"secret": "guess"}, nil)
}

func TestInvitePairsAPhone(t *testing.T) {
	e := newMembersEnv(t)
	phone := func(secret, email, pass string, register bool) obj {
		return obj{"secret": secret, "email": email, "password": pass, "register": register, "name": "Phone", "platform": "ios"}
	}
	out := e.want(http.StatusCreated, "POST", "/invites/pair", phone(e.invite("editor"), "sam@example.test", testPassword, true), nil)
	token := out["token"].(string)
	if rec := doJSONReq(t, e.h, "GET", "/api/v1/workspaces/"+e.ws+"/accounts", nil, nil, token); rec.Code != http.StatusOK {
		t.Fatalf("paired phone: %d", rec.Code)
	}
	server := e.want(http.StatusCreated, "POST", "/admin/invites", nil, e.owner)["secret"].(string)
	e.want(http.StatusConflict, "POST", "/invites/pair", phone(server, "sam@example.test", testPassword, false), nil)
	e.want(http.StatusUnauthorized, "POST", "/invites/pair", phone(server, "sam@example.test", "wrong-password", false), nil)
	e.want(http.StatusCreated, "POST", "/invites/pair", phone(server, "kim@example.test", testPassword, true), nil)
	users := e.want(http.StatusOK, "GET", "/admin/users", nil, e.owner)["users"].([]any)
	if len(users) != 3 {
		t.Fatalf("users = %v", users)
	}
}

func TestMemberRolesAndRemoval(t *testing.T) {
	e := newMembersEnv(t)
	ctx := context.Background()
	sam := newUser(t, e.st, "Sam")
	if err := e.st.CreateWorkspace(ctx, &domain.Workspace{Name: "Own"}, sam.ID); err != nil {
		t.Fatal(err)
	}
	cookie := sessionFor(t, e.svc, sam.ID)
	e.want(http.StatusOK, "POST", "/invites/accept", obj{"secret": e.invite("viewer")}, cookie)

	base := "/workspaces/" + e.ws
	e.want(http.StatusConflict, "DELETE", base+"/members/me", nil, e.owner)
	e.want(http.StatusConflict, "PATCH", base+"/members/"+e.id, obj{"role": "viewer"}, e.owner)
	e.want(http.StatusForbidden, "POST", base+"/categories", obj{"name": "x"}, cookie)
	e.want(http.StatusOK, "PATCH", base+"/members/"+sam.ID, obj{"role": "editor"}, e.owner)
	e.want(http.StatusCreated, "POST", base+"/categories", obj{"name": "x"}, cookie)
	e.want(http.StatusBadRequest, "PATCH", base+"/members/"+sam.ID, obj{"role": "boss"}, e.owner)

	e.want(http.StatusNoContent, "DELETE", base+"/members/"+sam.ID, nil, e.owner)
	e.want(http.StatusForbidden, "GET", base+"/accounts", nil, cookie)
	e.want(http.StatusNotFound, "DELETE", base+"/members/me", nil, cookie)
	// Everyone keeps a workspace of their own.
	e.want(http.StatusBadRequest, "DELETE", base, nil, e.owner)
}

func TestShareInvite(t *testing.T) {
	e := newMembersEnv(t)
	ctx := context.Background()
	conn := &domain.Connection{WorkspaceID: e.ws, Provider: "manual_import", Name: "m", Status: "active"}
	if err := e.st.CreateConnection(ctx, conn); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, n := range []string{"one", "two"} {
		a := &domain.Account{WorkspaceID: e.ws, ConnectionID: conn.ID, ExternalID: n, Name: n, Currency: "EUR", AccountType: "checking"}
		if err := e.st.UpsertAccount(ctx, a); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}
	base := "/workspaces/" + e.ws
	e.want(http.StatusBadRequest, "POST", base+"/invites", obj{"kind": "share", "access": "view", "account_ids": []string{"unknown"}}, e.owner)
	e.want(http.StatusBadRequest, "POST", base+"/invites", obj{"kind": "share", "access": "view"}, e.owner)
	secret := e.want(http.StatusCreated, "POST", base+"/invites", obj{"kind": "share", "access": "view", "account_ids": ids[:1]}, e.owner)["secret"]
	info := e.want(http.StatusOK, "POST", "/invites/lookup", obj{"secret": secret}, nil)
	if info["workspace_name"] != nil || info["account_count"] != 1.0 {
		t.Fatalf("a share does not name the workspace: %v", info)
	}
	_, _, sam := e.call("POST", "/invites/accept", obj{"secret": secret, "email": "sam@example.test", "password": testPassword}, nil)
	accts := e.want(http.StatusOK, "GET", base+"/accounts", nil, sam)["accounts"].([]any)
	if len(accts) != 1 {
		t.Fatalf("shared accounts = %v", accts)
	}
	shares := e.want(http.StatusOK, "GET", base+"/shares", nil, e.owner)["shares"].([]any)
	share := base + "/shares/" + shares[0].(obj)["id"].(string)
	e.want(http.StatusOK, "PATCH", share, obj{"access": "edit", "account_ids": ids}, e.owner)
	if accts := e.want(http.StatusOK, "GET", base+"/accounts", nil, sam)["accounts"].([]any); len(accts) != 2 {
		t.Fatalf("widened share = %v", accts)
	}
	e.want(http.StatusNoContent, "DELETE", share, nil, e.owner)
	e.want(http.StatusForbidden, "GET", base+"/accounts", nil, sam)
}

func TestPasswordsAndUserAdmin(t *testing.T) {
	e := newMembersEnv(t)
	_, _, sam := e.call("POST", "/invites/accept", obj{"secret": e.invite("viewer"), "email": "sam@example.test", "password": testPassword}, nil)
	login := func(pass string) (int, *http.Cookie) {
		code, _, c := e.call("POST", "/auth/login", obj{"email": "sam@example.test", "password": pass}, nil)
		return code, c
	}
	_, second := login(testPassword)

	// Changing the password needs the current one and ends the other sessions.
	const next = "another-test-password-456"
	e.want(http.StatusForbidden, "POST", "/auth/me/password", obj{"current_password": "wrong-password", "new_password": next}, sam)
	e.want(http.StatusBadRequest, "POST", "/auth/me/password", obj{"current_password": testPassword, "new_password": "short"}, sam)
	e.want(http.StatusOK, "POST", "/auth/me/password", obj{"current_password": testPassword, "new_password": next}, sam)
	e.want(http.StatusOK, "GET", "/auth/me", nil, sam)
	e.want(http.StatusUnauthorized, "GET", "/auth/me", nil, second)

	// Reset link by the admin: single use, not an invite, ends every session.
	e.want(http.StatusForbidden, "GET", "/admin/users", nil, sam)
	var samID string
	for _, u := range e.want(http.StatusOK, "GET", "/admin/users", nil, e.owner)["users"].([]any) {
		if u := u.(obj); u["email"] == "sam@example.test" {
			samID = u["id"].(string)
		}
	}
	link := e.want(http.StatusCreated, "POST", "/admin/users/"+samID+"/reset-link", nil, e.owner)["secret"]
	e.want(http.StatusNotFound, "POST", "/invites/accept", obj{"secret": link}, sam)
	e.want(http.StatusNotFound, "POST", "/auth/password-reset/redeem", obj{"secret": e.invite("viewer"), "new_password": testPassword}, nil)
	e.want(http.StatusOK, "POST", "/auth/password-reset/redeem", obj{"secret": link, "new_password": testPassword}, nil)
	e.want(http.StatusNotFound, "POST", "/auth/password-reset/redeem", obj{"secret": link, "new_password": testPassword}, nil)
	e.want(http.StatusUnauthorized, "GET", "/auth/me", nil, sam)

	// Disabling ends sessions, tokens and sign-in at once.
	_, sam = login(testPassword)
	_, tok, err := e.svc.CreateAPITokenMulti(context.Background(), samID, e.ws, nil, true, "t", []string{"read:*"}, "strict", nil)
	if err != nil {
		t.Fatal(err)
	}
	e.want(http.StatusConflict, "PATCH", "/admin/users/"+e.id, obj{"disabled": true}, e.owner)
	e.want(http.StatusOK, "PATCH", "/admin/users/"+samID, obj{"disabled": true}, e.owner)
	e.want(http.StatusUnauthorized, "GET", "/auth/me", nil, sam)
	if rec := doJSONReq(t, e.h, "GET", "/api/v1/workspaces", nil, nil, tok); rec.Code != http.StatusUnauthorized {
		t.Fatalf("token of a disabled user: %d", rec.Code)
	}
	if code, _ := login(testPassword); code != http.StatusForbidden {
		t.Fatalf("disabled sign-in = %d", code)
	}
	e.want(http.StatusOK, "PATCH", "/admin/users/"+samID, obj{"disabled": false}, e.owner)
	if code, _ := login(testPassword); code != http.StatusOK {
		t.Fatalf("enabled sign-in = %d", code)
	}
	e.want(http.StatusConflict, "DELETE", "/admin/users/"+e.id, nil, e.owner)
	e.want(http.StatusNoContent, "DELETE", "/admin/users/"+samID, nil, e.owner)
}

func TestSignInDelayPerAccount(t *testing.T) {
	e := newMembersEnv(t)
	for _, email := range []string{"owner@example.test", "nobody@example.test"} {
		for i := range 5 {
			if code, _, _ := e.call("POST", "/auth/login", obj{"email": email, "password": "wrong-password"}, nil); code != http.StatusUnauthorized {
				t.Fatalf("%s attempt %d = %d", email, i, code)
			}
		}
		rec := doJSONReq(t, e.h, "POST", "/api/v1/auth/login", obj{"email": email, "password": testPassword}, nil, "")
		if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
			t.Fatalf("%s should have to wait: %d", email, rec.Code)
		}
	}
	time.Sleep(1100 * time.Millisecond)
	e.want(http.StatusOK, "POST", "/auth/login", obj{"email": "owner@example.test", "password": testPassword}, nil)
}

func TestManualSyncRespectsDailyBudget(t *testing.T) {
	e := newMembersEnv(t)
	ctx := context.Background()
	conn := &domain.Connection{WorkspaceID: e.ws, Provider: "enable_banking", Name: "Bank", Status: "active"}
	if err := e.st.CreateConnection(ctx, conn); err != nil {
		t.Fatal(err)
	}
	for i := range 4 {
		if err := e.st.CreateSyncRun(ctx, &domain.SyncRun{ConnectionID: conn.ID, Status: "success", StartedAt: time.Now().UTC().Add(-time.Duration(i) * time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	rec := doJSONReq(t, e.h, "POST", "/api/v1/workspaces/"+e.ws+"/connections/"+conn.ID+"/sync", nil, e.owner, "")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("fifth sync of the day = %d %s", rec.Code, rec.Body.String())
	}
}

func TestDemoRefusesAccounts(t *testing.T) {
	h, _, svc, sum := demoServer(t, true)
	c := sessionFor(t, svc, sum.UserID)
	for path, method := range map[string]string{
		"/invites/accept": "POST", "/invites/pair": "POST", "/auth/password-reset/redeem": "POST", "/auth/me/password": "POST",
		"/admin/users/x": "PATCH", "/admin/users/x/reset-link": "POST",
	} {
		rec := doJSONReq(t, h, method, "/api/v1"+path, obj{}, c, "")
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), demoDisabledMsg) {
			t.Errorf("%s %s in the demo = %d %s", method, path, rec.Code, rec.Body.String())
		}
	}
	// Failed guesses at the public account never slow the demo sign-in down.
	for range 8 {
		doJSONReq(t, h, "POST", "/api/v1/auth/login", obj{"email": demo.DemoEmail, "password": "wrong-password"}, nil, "")
	}
	if rec := doJSONReq(t, h, "POST", "/api/v1/auth/demo-login", nil, nil, ""); rec.Code != http.StatusOK {
		t.Errorf("demo sign-in = %d", rec.Code)
	}
}
