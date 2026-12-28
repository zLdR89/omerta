package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

type fakeAI struct {
	*httptest.Server
	auth  atomic.Value
	calls atomic.Int32
}

func newFakeAI(t *testing.T) *fakeAI {
	t.Helper()
	f := &fakeAI{}
	f.auth.Store("")
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		f.auth.Store(r.Header.Get("Authorization"))
		_, _ = io.Copy(io.Discard, r.Body)
		if strings.HasSuffix(r.URL.Path, "/models") {
			_, _ = w.Write([]byte(`{"data":[{"id":"small"},{"id":"large"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"category_name\":\"Groceries\",\"confidence\":97}"}}]}`))
	}))
	t.Cleanup(f.Close)
	return f
}

func TestAISettingsLifecycle(t *testing.T) {
	e, srv := newMembersEnvServer(t)
	f, other := newFakeAI(t), newFakeAI(t)
	if got := e.want(200, "GET", "/admin/ai", nil, e.owner); got["source"] != "none" || got["pii_mode"] != "disabled" || got["default_category_prompt"] == "" {
		t.Fatalf("initial = %v", got)
	}
	form := func(over obj) obj {
		o := obj{"provider": "openai_compatible", "base_url": f.URL + "/v1", "model": "small", "pii_mode": "strict", "category_prompt": ""}
		for k, v := range over {
			o[k] = v
		}
		return o
	}
	e.want(400, "PUT", "/admin/ai", form(obj{"model": ""}), e.owner)
	e.want(400, "PUT", "/admin/ai", form(obj{"pii_mode": "nonsense"}), e.owner)
	e.want(400, "PUT", "/admin/ai", form(obj{"provider": "anthropic"}), e.owner)

	// The unsaved form can be tested and changes nothing.
	if got := e.want(200, "POST", "/admin/ai/test", form(obj{"api_key": "first-key"}), e.owner); got["category_name"] != "Groceries" {
		t.Fatalf("test = %v", got)
	}
	if e.want(200, "GET", "/system/status", nil, e.owner)["ai_enabled"] != false {
		t.Fatal("a test must not enable AI")
	}

	saved := e.want(200, "PUT", "/admin/ai", form(obj{"api_key": "first-key", "category_prompt": "Mine"}), e.owner)
	if saved["source"] != "settings" || saved["has_api_key"] != true || saved["category_prompt"] != "Mine" || saved["api_key"] != nil {
		t.Fatalf("saved = %v", saved)
	}
	if got := e.want(200, "GET", "/system/status", nil, e.owner); got["ai_enabled"] != true || got["ai_model"] != "small" || got["ai_pii_mode"] != "strict" {
		t.Fatalf("status = %v", got)
	}
	enc, err := srv.store.GetMetadata(context.Background(), aiSettingsKey)
	if err != nil || strings.Contains(enc, "first-key") || !strings.HasPrefix(enc, "v1:") {
		t.Fatalf("stored value is not encrypted: %q, %v", enc, err)
	}

	// Without a new key the stored one is used, but only for the same address.
	if got := e.want(200, "POST", "/admin/ai/models", form(nil), e.owner); len(got["models"].([]any)) != 2 || f.auth.Load() != "Bearer first-key" {
		t.Fatalf("models = %v, auth %v", got, f.auth.Load())
	}
	e.want(200, "POST", "/admin/ai/models", form(obj{"base_url": other.URL + "/v1"}), e.owner)
	if other.calls.Load() != 1 || other.auth.Load() != "" {
		t.Fatalf("the stored key went to another address: %v", other.auth.Load())
	}
	if got := e.want(200, "PUT", "/admin/ai", form(obj{"model": "large"}), e.owner); got["has_api_key"] != true {
		t.Fatalf("key lost: %v", got)
	}

	// A restart loads the saved settings; an unreadable value turns AI off.
	srv.ai.Store(srv.aiEnv)
	if err := srv.LoadAISettings(context.Background()); err != nil || srv.ai.Load().cfg.Model != "large" || srv.ai.Load().cfg.APIKey != "first-key" {
		t.Fatalf("reload: %v, %+v", err, srv.ai.Load().cfg.Model)
	}
	if err := srv.store.SetMetadata(context.Background(), aiSettingsKey, "v1:broken"); err != nil {
		t.Fatal(err)
	}
	if err := srv.LoadAISettings(context.Background()); err == nil || srv.ai.Load().enabled() {
		t.Fatalf("broken settings must turn AI off, err %v", err)
	}

	if got := e.want(200, "DELETE", "/admin/ai", nil, e.owner); got["source"] != "none" || got["has_api_key"] != false {
		t.Fatalf("removed = %v", got)
	}
}

func TestAISettingsRefusedInDemo(t *testing.T) {
	h, _, svc, sum := demoServer(t, true)
	c := sessionFor(t, svc, sum.UserID)
	f := newFakeAI(t)
	body := obj{"provider": "openai_compatible", "base_url": f.URL, "model": "m", "pii_mode": "strict", "category_prompt": ""}
	for _, r := range []string{"PUT /api/v1/admin/ai", "DELETE /api/v1/admin/ai", "POST /api/v1/admin/ai/test", "POST /api/v1/admin/ai/models"} {
		method, path, _ := strings.Cut(r, " ")
		if rec := doJSONReq(t, h, method, path, body, c, ""); rec.Code != http.StatusForbidden {
			t.Errorf("%s = %d", r, rec.Code)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("the demo made an outbound call")
	}
}

func TestAIOutsideAddressNeedsConfirmation(t *testing.T) {
	e, srv := newMembersEnvServer(t)
	form := func(over obj) obj {
		o := obj{"provider": "openai_compatible", "base_url": "https://198.51.100.7/v1", "model": "m", "pii_mode": "balanced", "category_prompt": ""}
		for k, v := range over {
			o[k] = v
		}
		return o
	}
	for _, route := range [][2]string{{"PUT", "/admin/ai"}, {"POST", "/admin/ai/test"}, {"POST", "/admin/ai/models"}} {
		e.want(409, route[0], route[1], form(nil), e.owner)
	}
	if e.want(200, "GET", "/admin/ai", nil, e.owner)["source"] != "none" {
		t.Fatal("a refused address was saved")
	}
	e.want(400, "PUT", "/admin/ai", form(obj{"provider": "openai", "api_key": "k", "outside_confirmed": true}), e.owner)

	if got := e.want(200, "PUT", "/admin/ai", form(obj{"outside_confirmed": true}), e.owner); got["pii_mode"] != "balanced" || got["outside_confirmed"] != true {
		t.Fatalf("confirmed = %v", got)
	}
	// It survives a restart, but counts only for the request it was sent with.
	if err := srv.LoadAISettings(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := e.want(200, "GET", "/admin/ai", nil, e.owner); got["pii_mode"] != "balanced" || got["outside_confirmed"] != true {
		t.Fatalf("after a restart = %v", got)
	}
	e.want(409, "PUT", "/admin/ai", form(obj{"base_url": "https://198.51.100.8/v1"}), e.owner)
	if got := e.want(200, "PUT", "/admin/ai", form(obj{"pii_mode": "strict", "outside_confirmed": true}), e.owner); got["outside_confirmed"] != false {
		t.Fatalf("strict keeps a confirmation: %v", got)
	}
}
