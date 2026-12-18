package api

import (
	"net/http/httptest"
	"testing"
)

func TestClientIPKeyTrustedProxies(t *testing.T) {
	proxies, err := ParseTrustedProxies("172.30.0.0/16, 10.0.0.5")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := ParseTrustedProxies("not-an-ip"); err == nil {
		t.Fatal("expected error for invalid proxy entry")
	}

	cases := []struct {
		name    string
		trusted bool
		remote  string
		xff     string
		want    string
	}{
		{"no proxies configured ignores XFF", false, "203.0.113.9:4000", "198.51.100.1", "203.0.113.9"},
		{"untrusted peer ignores XFF", true, "203.0.113.9:4000", "198.51.100.1", "203.0.113.9"},
		{"trusted peer uses client", true, "172.30.0.2:4000", "198.51.100.1", "198.51.100.1"},
		{"spoofed leading entry ignored", true, "172.30.0.2:4000", "1.2.3.4, 198.51.100.1", "198.51.100.1"},
		{"skips chained trusted hops", true, "172.30.0.2:4000", "198.51.100.1, 10.0.0.5", "198.51.100.1"},
		{"garbage XFF falls back to peer", true, "172.30.0.2:4000", "bogus", "172.30.0.2"},
		{"missing XFF falls back to peer", true, "172.30.0.2:4000", "", "172.30.0.2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := &Server{}
			if tc.trusted {
				s.SetTrustedProxies(proxies)
			}
			r := httptest.NewRequest("POST", "/api/v1/auth/login", nil)
			r.RemoteAddr = tc.remote
			if tc.xff != "" {
				r.Header.Set("X-Forwarded-For", tc.xff)
			}
			if got := s.clientIPKey(r); got != tc.want {
				t.Fatalf("clientIPKey = %q, want %q", got, tc.want)
			}
		})
	}
}
