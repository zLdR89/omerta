package api

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/zLdR89/omerta/internal/auth"
)

const ssoPublicURL = "https://omerta.example.test"

// fakeIDP is a small OpenID Connect provider. claims and key can be changed to play an attacker.
type fakeIDP struct {
	*httptest.Server
	key       *rsa.PrivateKey // signs the tokens
	claims    map[string]any
	challenge string
}

func newFakeIDP(t *testing.T) *fakeIDP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	idp := &fakeIDP{key: key, claims: map[string]any{}}
	public := key.Public()
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{
			"issuer": idp.URL, "authorization_endpoint": idp.URL + "/authorize", "token_endpoint": idp.URL + "/token",
			"jwks_uri": idp.URL + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: public, KeyID: "k", Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if r.FormValue("code") != "good" || base64.RawURLEncoding.EncodeToString(sum[:]) != idp.challenge {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: idp.key}, (&jose.SignerOptions{}).WithHeader("kid", "k"))
		if err != nil {
			t.Error(err)
			return
		}
		raw, err := jwt.Signed(signer).Claims(idp.claims).Serialize()
		if err != nil {
			t.Error(err)
			return
		}
		reply(w, map[string]any{"access_token": "a", "token_type": "Bearer", "id_token": raw})
	})
	idp.Server = httptest.NewServer(mux)
	t.Cleanup(idp.Close)
	return idp
}

type ssoEnv struct {
	*membersEnv
	srv *Server
	idp *fakeIDP
}

func newSSOEnv(t *testing.T, autoRegister bool) *ssoEnv {
	t.Helper()
	e, srv := newMembersEnvServer(t)
	idp := newFakeIDP(t)
	o, err := auth.NewOIDC(auth.OIDCConfig{
		Issuer: idp.URL, ClientID: "omerta", ClientSecret: "test", RedirectURL: ssoPublicURL + OIDCCallbackPath, AutoRegister: autoRegister,
	}, srv.authSvc, srv.vault)
	if err != nil {
		t.Fatal(err)
	}
	srv.SetOIDC(o, "Home ID", ssoPublicURL)
	return &ssoEnv{membersEnv: e, srv: srv, idp: idp}
}

// start returns the flow cookie and the state after preparing the provider's answer.
func (e *ssoEnv) start(address, subject string, cookies []*http.Cookie) (*http.Cookie, string) {
	e.t.Helper()
	u, err := url.Parse(address)
	if err != nil || !strings.HasPrefix(address, e.idp.URL+"/authorize") {
		e.t.Fatalf("not sent to the provider: %q", address)
	}
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("redirect_uri") != ssoPublicURL+OIDCCallbackPath {
		e.t.Fatalf("unexpected request %v", q)
	}
	e.idp.challenge = q.Get("code_challenge")
	e.idp.claims = map[string]any{
		"iss": e.idp.URL, "aud": "omerta", "sub": subject, "nonce": q.Get("nonce"),
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
		"email": subject + "@example.test", "email_verified": true, "name": "Kim",
	}
	for _, c := range cookies {
		if c.Name == oidcCookie {
			if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
				e.t.Fatalf("weak cookie %+v", c)
			}
			return c, q.Get("state")
		}
	}
	e.t.Fatal("no flow cookie")
	return nil, ""
}

func (e *ssoEnv) login(subject string) (*http.Cookie, string) {
	e.t.Helper()
	rec := doJSONReq(e.t, e.h, "GET", oidcPath+"/login", nil, nil, "")
	return e.start(rec.Header().Get("Location"), subject, rec.Result().Cookies())
}

func (e *ssoEnv) connect(session *http.Cookie, subject string) (*http.Cookie, string) {
	e.t.Helper()
	req := httptest.NewRequest("POST", ssoPublicURL+"/api/v1/auth/me/oidc", strings.NewReader(`{"password":"`+testPassword+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(session)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	var out map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("connect = %d %s", rec.Code, rec.Body)
	}
	return e.start(out["url"], subject, rec.Result().Cookies())
}

// back plays the provider's redirect and returns the target and a new session, if any.
func (e *ssoEnv) back(state, code string, cookies ...*http.Cookie) (string, *http.Cookie) {
	e.t.Helper()
	req := httptest.NewRequest("GET", oidcPath+"/callback?"+url.Values{"state": {state}, "code": {code}}.Encode(), nil)
	for _, c := range cookies {
		if c != nil {
			req.AddCookie(c)
		}
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	var session *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.SessionCookieName {
			session = c
		}
	}
	return strings.TrimPrefix(rec.Header().Get("Location"), ssoPublicURL), session
}

func TestSSOConnectThenSignIn(t *testing.T) {
	e := newSSOEnv(t, false)
	flow, state := e.login("owner") // same e-mail address as the owner: still not connected
	if to, s := e.back(state, "good", flow); to != "/?sso_error=not_connected" || s != nil {
		t.Fatalf("unknown identity: %q, session %v", to, s)
	}
	if code, _, _ := e.call("POST", "/auth/me/oidc", map[string]any{"password": testPassword}, e.owner); code != http.StatusConflict {
		t.Fatalf("other address than the public one = %d", code)
	}
	flow, state = e.connect(e.owner, "owner")
	if to, _ := e.back(state, "good", flow, e.owner); to != "/settings/account?sso_connected=1" {
		t.Fatalf("connect ends at %q", to)
	}
	if out := e.want(200, "GET", "/auth/me/oidc", nil, e.owner); out["connected"] != true || out["has_password"] != true || out["name"] != "Home ID" {
		t.Fatalf("status %v", out)
	}
	flow, state = e.login("owner")
	to, session := e.back(state, "good", flow)
	if to != "/" || session == nil {
		t.Fatalf("sign in ends at %q, session %v", to, session)
	}
	if out := e.want(200, "GET", "/auth/me", nil, session); out["user_id"] != e.id {
		t.Fatalf("signed in as %v", out)
	}
	e.want(200, "DELETE", "/auth/me/oidc", nil, e.owner)
	flow, state = e.login("owner")
	if to, s := e.back(state, "good", flow); to != "/?sso_error=not_connected" || s != nil {
		t.Fatalf("disconnected identity still works: %q", to)
	}
}

func TestSSORefusesManipulatedAnswers(t *testing.T) {
	e := newSSOEnv(t, true)
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	real := e.idp.key
	for name, c := range map[string]struct {
		change func()
		state  string
		code   string
		cookie bool
		want   string
	}{
		"foreign state":   {state: "x", code: "good", cookie: true, want: "expired"},
		"no cookie":       {code: "good", want: "expired"},
		"no code":         {cookie: true, want: "expired"},
		"wrong code":      {code: "bad", cookie: true, want: "failed"},
		"wrong nonce":     {change: func() { e.idp.claims["nonce"] = "x" }, code: "good", cookie: true, want: "expired"},
		"other audience":  {change: func() { e.idp.claims["aud"] = "x" }, code: "good", cookie: true, want: "failed"},
		"other issuer":    {change: func() { e.idp.claims["iss"] = "https://x.test" }, code: "good", cookie: true, want: "failed"},
		"expired token":   {change: func() { e.idp.claims["exp"] = 1 }, code: "good", cookie: true, want: "failed"},
		"other key":       {change: func() { e.idp.key = other }, code: "good", cookie: true, want: "failed"},
		"unverified mail": {change: func() { e.idp.claims["email_verified"] = false }, code: "good", cookie: true, want: "no_email"},
		"known mail":      {change: func() { e.idp.claims["email"] = "owner@example.test" }, code: "good", cookie: true, want: "not_connected"},
	} {
		flow, state := e.login("mallory")
		if c.change != nil {
			c.change()
		}
		if c.state != "" {
			state = c.state
		}
		if !c.cookie {
			flow = nil
		}
		if to, s := e.back(state, c.code, flow); to != "/?sso_error="+c.want || s != nil {
			t.Errorf("%s: %q, session %v", name, to, s)
		}
		e.idp.key = real
	}
}

func TestSSOConnectNeedsTheSameSession(t *testing.T) {
	e := newSSOEnv(t, false)
	secret := e.invite("viewer")
	e.want(200, "POST", "/invites/accept", map[string]any{"secret": secret, "email": "two@example.test", "password": testPassword}, nil)
	_, _, two := e.call("POST", "/auth/login", map[string]any{"email": "two@example.test", "password": testPassword}, nil)

	flow, state := e.connect(e.owner, "owner")
	for _, session := range []*http.Cookie{nil, two} {
		if to, _ := e.back(state, "good", flow, session); !strings.HasSuffix(to, "sso_error=expired") {
			t.Fatalf("flow of another user: %q", to)
		}
	}
	if to, _ := e.back(state, "good", flow, e.owner); to != "/settings/account?sso_connected=1" {
		t.Fatal(to)
	}
	flow, state = e.connect(two, "owner")
	if to, _ := e.back(state, "good", flow, two); to != "/settings/account?sso_error=taken" {
		t.Fatalf("one identity for two users: %q", to)
	}
	if code, _, _ := e.call("POST", "/auth/me/oidc", map[string]any{"password": "wrong-password"}, e.owner); code == 200 {
		t.Fatal("connected without the password")
	}
}

func TestSSOAutoRegister(t *testing.T) {
	e := newSSOEnv(t, true)
	flow, state := e.login("kim")
	to, session := e.back(state, "good", flow)
	if to != "/" || session == nil {
		t.Fatalf("new user ends at %q", to)
	}
	me := e.want(200, "GET", "/auth/me", nil, session)
	if me["role"] != "user" || me["email"] != "kim@example.test" || me["display_name"] != "Kim" {
		t.Fatalf("new user %v", me)
	}
	if ws := e.want(200, "GET", "/workspaces", nil, session)["workspaces"].([]any); len(ws) != 1 {
		t.Fatalf("workspaces %v", ws)
	}
	e.want(409, "DELETE", "/auth/me/oidc", nil, session) // the only way to sign in
	for _, pw := range []string{"", testPassword} {
		if code, _, _ := e.call("POST", "/auth/login", map[string]any{"email": "kim@example.test", "password": pw}, nil); code != http.StatusUnauthorized {
			t.Fatalf("password sign-in of a user without one = %d", code)
		}
	}
	now := time.Now().UTC()
	if err := e.st.SetUserDisabled(context.Background(), me["user_id"].(string), true, now); err != nil {
		t.Fatal(err)
	}
	flow, state = e.login("kim")
	if to, s := e.back(state, "good", flow); to != "/?sso_error=disabled" || s != nil {
		t.Fatalf("disabled user: %q", to)
	}
}

func TestSSOOff(t *testing.T) {
	e := newMembersEnv(t)
	e.want(404, "GET", "/auth/oidc/login", nil, nil)
	if out := e.want(200, "GET", "/auth/status", nil, nil); out["oidc"] != nil {
		t.Fatalf("offered without settings: %v", out)
	}
	if out := e.want(200, "GET", "/auth/me/oidc", nil, e.owner); out["available"] != false {
		t.Fatalf("%v", out)
	}
	for _, issuer := range []string{"http://id.example.test", "id.example.test", ""} {
		if _, err := auth.NewOIDC(auth.OIDCConfig{Issuer: issuer, ClientID: "x"}, nil, nil); err == nil {
			t.Errorf("issuer %q accepted", issuer)
		}
	}
}
