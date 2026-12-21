package banks

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLogoKey(t *testing.T) {
	for in, want := range map[string]string{
		"C24 Bank":               "c24",
		"c24":                    "c24",
		"ING":                    "ing",
		"Deutsche Kreditbank AG": "deutschekreditbank",
		"Revolut":                "revolut",
	} {
		if got := LogoKey(in); got != want {
			t.Errorf("LogoKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFetchLogoRejectsForeignHosts(t *testing.T) {
	ctx := context.Background()
	for _, u := range []string{"http://enablebanking.com/x.png", "https://example.org/x.png", "https://enablebanking.com.evil.test/x", "file:///etc/passwd"} {
		if _, _, err := FetchLogo(ctx, http.DefaultClient, u); err == nil {
			t.Errorf("%s must be rejected", u)
		}
	}
}

// rewriteTransport sends every request to the test server, keeping the original
// host check meaningful (the URL host stays enablebanking.com).
type rewriteTransport struct{ target string }

func (rt rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.URL.Scheme = "http"
	r2.URL.Host = strings.TrimPrefix(rt.target, "http://")
	return http.DefaultTransport.RoundTrip(r2)
}

func TestFetchLogoChecksTypeAndSize(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("\x89PNG fake"))
		case "/page":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>"))
		case "/huge.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(make([]byte, MaxLogoBytes+10))
		}
	}))
	defer srv.Close()
	client := &http.Client{Transport: rewriteTransport{srv.URL}}
	ctx := context.Background()
	ct, data, err := FetchLogo(ctx, client, "https://enablebanking.com/ok.png")
	if err != nil || ct != "image/png" || len(data) == 0 {
		t.Fatalf("ok logo: %q %d %v", ct, len(data), err)
	}
	if _, _, err := FetchLogo(ctx, client, "https://enablebanking.com/page"); err == nil {
		t.Error("html must be rejected")
	}
	if _, _, err := FetchLogo(ctx, client, "https://enablebanking.com/huge.png"); err == nil {
		t.Error("oversized logo must be rejected")
	}
}
