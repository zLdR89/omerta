package safehttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBlockedHost(t *testing.T) {
	for host, want := range map[string]bool{
		"169.254.169.254": true, "[fe80::1]": false, "fe80::1": true, "0.0.0.0": true, "fd00:ec2::254": true,
		"::ffff:169.254.169.254": true, "metadata.google.internal.": true, "": true,
		"172.16.0.10": false, "127.0.0.1": false, "ntfy.sh": false,
	} {
		if got := BlockedHost(host); got != want {
			t.Errorf("BlockedHost(%q) = %v, want %v", host, got, want)
		}
	}
}

// The address is checked when connecting, so a DNS name cannot smuggle one in.
func TestConnectChecksTheResolvedAddress(t *testing.T) {
	for addr, ok := range map[string]bool{
		"169.254.169.254:80": false, "[fe80::1%eth0]:80": false, "[::ffff:169.254.169.254]:80": false, "0.0.0.0:80": false,
		"172.16.0.10:8123": true, "127.0.0.1:80": true, "[2001:db8::1]:443": true,
	} {
		if err := control("tcp", addr, nil); (err == nil) != ok {
			t.Errorf("connect to %s: %v, want allowed=%v", addr, err, ok)
		}
	}
	if _, err := NewClient(time.Second).Get("http://169.254.169.254/latest/meta-data"); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Errorf("metadata address must be refused before connecting: %v", err)
	}
}

func TestRedirectsStayOnTheServer(t *testing.T) {
	leaked := false
	other := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { leaked = r.Header.Get("X-Key") != "" }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, strings.Replace(other.URL, "127.0.0.1", "localhost", 1), http.StatusTemporaryRedirect)
		case "/same":
			http.Redirect(w, r, "/ok", http.StatusTemporaryRedirect)
		}
	}))
	defer srv.Close()
	get := func(path string) error {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Header.Set("X-Key", "synthetic")
		resp, err := NewClient(5 * time.Second).Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
		return err
	}
	if err := get("/away"); err == nil || leaked {
		t.Errorf("redirect to another host: err=%v, header leaked=%v", err, leaked)
	}
	if err := get("/same"); err != nil {
		t.Errorf("redirect on the same host: %v", err)
	}
}
