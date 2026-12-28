package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/privacy"
)

func TestNormalize(t *testing.T) {
	for name, tc := range map[string]struct {
		in   Config
		base string // "" means an error is expected
	}{
		"local":             {Config{BaseURL: " http://127.0.0.1:11434/v1/ "}, "http://127.0.0.1:11434/v1"},
		"full endpoint":     {Config{BaseURL: "http://127.0.0.1:1234/v1/chat/completions"}, "http://127.0.0.1:1234/v1"},
		"local full mode":   {Config{BaseURL: "http://127.0.0.1:1234/v1", PIIMode: privacy.ModeFull}, "http://127.0.0.1:1234/v1"},
		"fixed address":     {Config{Provider: ProviderAnthropic, APIKey: "k", BaseURL: "http://elsewhere.test"}, "https://api.anthropic.com/v1"},
		"no url":            {Config{}, ""},
		"no scheme":         {Config{BaseURL: "127.0.0.1:1234/v1"}, ""},
		"credentials":       {Config{BaseURL: "http://u:p@127.0.0.1/v1"}, ""},
		"cloud metadata":    {Config{BaseURL: "http://metadata.google.internal/v1"}, ""},
		"file":              {Config{BaseURL: "file:///etc/passwd"}, ""},
		"cloud without key": {Config{Provider: ProviderOpenAI}, ""},
		"cloud full mode":   {Config{Provider: ProviderGemini, APIKey: "k", PIIMode: privacy.ModeFull}, ""},
		"unknown provider":  {Config{Provider: "other", BaseURL: "http://127.0.0.1/v1"}, ""},
		"long prompt":       {Config{BaseURL: "http://127.0.0.1/v1", CategoryPrompt: strings.Repeat("x", maxPromptLength+1)}, ""},
	} {
		got, err := tc.in.Normalize()
		if (err != nil) != (tc.base == "") || err == nil && got.BaseURL != tc.base {
			t.Errorf("%s: base %q, err %v", name, got.BaseURL, err)
		}
	}
}

// rewrite sends every request to the test server, whatever its address.
type rewrite struct{ to string }

func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	req.URL.Scheme, req.URL.Host = "http", strings.TrimPrefix(r.to, "http://")
	return http.DefaultTransport.RoundTrip(req)
}

func TestAnthropicWireFormatAndCustomPrompt(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "test-key" || r.Header.Get("anthropic-version") == "" || r.Header.Get("Authorization") != "" {
			t.Errorf("unexpected request %s %v", r.URL.Path, r.Header)
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		_, _ = w.Write([]byte(`{"stop_reason":"end_turn","content":[{"type":"thinking","thinking":""},{"type":"text","text":"{\"category_name\":\"Dining\",\"confidence\":90,\"reason\":\"x\"}"}]}`))
	}))
	defer srv.Close()
	c, err := NewClient(Config{Provider: ProviderAnthropic, Model: "m", APIKey: "test-key",
		CategoryPrompt: "Kiosks are Dining. Mine is DE89370400440532013000."}, &http.Client{Transport: rewrite{srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.SuggestCategory(context.Background(), domain.Transaction{}, []domain.Category{{Name: "Dining"}}, nil)
	if err != nil || got.CategoryName != "Dining" {
		t.Fatalf("got %+v, %v", got, err)
	}
	system, _ := body["system"].(string)
	if !strings.HasPrefix(system, "Kiosks are Dining.") || !strings.HasSuffix(system, categoryFormat) || strings.Contains(system, "DE8937") {
		t.Fatalf("system prompt = %q", system)
	}
	if body["max_tokens"] == nil {
		t.Fatal("max_tokens is required")
	}
}

func TestAnthropicRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"stop_reason":"refusal","content":[]}`))
	}))
	defer srv.Close()
	c, _ := NewClient(Config{Provider: ProviderAnthropic, Model: "m", APIKey: "k"}, &http.Client{Transport: rewrite{srv.URL}})
	if _, err := c.SuggestCategory(context.Background(), domain.Transaction{}, nil, nil); err == nil || !strings.Contains(err.Error(), "declined") {
		t.Fatalf("err = %v", err)
	}
}

func TestListModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1beta/openai/models" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"models/b"},{"id":"models/a"}]}`))
	}))
	defer srv.Close()
	got, err := ListModels(context.Background(), Config{Provider: ProviderGemini, APIKey: "k"}, &http.Client{Transport: rewrite{srv.URL}})
	if err != nil || strings.Join(got, ",") != "a,b" {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestRedirectsAreNotFollowedAndKeysNotEchoed(t *testing.T) {
	leaked := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { leaked = true }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
			return
		}
		http.Error(w, "bad key "+r.Header.Get("Authorization"), http.StatusUnauthorized)
	}))
	defer srv.Close()
	cfg := Config{BaseURL: srv.URL, Model: "m", APIKey: "very-private"}
	if _, err := ListModels(context.Background(), cfg, nil); err == nil || leaked {
		t.Fatalf("redirect followed (leaked=%v, err=%v)", leaked, err)
	}
	c, _ := NewClient(cfg, nil)
	_, err := c.SuggestCategory(context.Background(), domain.Transaction{}, nil, nil)
	if err == nil || strings.Contains(err.Error(), "very-private") {
		t.Fatalf("err = %v", err)
	}
}
