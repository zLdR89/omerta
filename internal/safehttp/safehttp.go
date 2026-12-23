// Package safehttp builds the HTTP client for addresses a user can choose (webhooks, FinTS
// servers). Homelab targets on the LAN stay reachable; link-local addresses and cloud
// metadata services never are, whatever name or redirect leads there.
package safehttp

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"
)

var awsMetadataV6 = net.ParseIP("fd00:ec2::254")

// BlockedIP reports link-local, unspecified and cloud metadata addresses.
func BlockedIP(ip net.IP) bool {
	return ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.Equal(awsMetadataV6)
}

// BlockedHost reports hosts that are refused by name or as a literal address.
func BlockedHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	switch h {
	case "", "metadata.google.internal", "metadata.goog", "metadata.azure.com", "instance-data":
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && BlockedIP(ip)
}

// NewClient returns a client that checks every address it connects to after name resolution
// and follows redirects only on the same host, never from https to http.
func NewClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: control}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: 10 * time.Second,
			ForceAttemptHTTP2:   true,
			MaxIdleConns:        10,
			IdleConnTimeout:     90 * time.Second,
		},
		CheckRedirect: checkRedirect,
	}
}

func control(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	host, _, _ = strings.Cut(host, "%") // IPv6 zone
	if ip := net.ParseIP(host); ip == nil || BlockedIP(ip) {
		return errors.New("refusing to connect to a link-local or metadata address")
	}
	return nil
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	first := via[0].URL
	if len(via) >= 4 || !strings.EqualFold(req.URL.Hostname(), first.Hostname()) || (first.Scheme == "https" && req.URL.Scheme != "https") {
		return fmt.Errorf("redirect from %s to another server is not followed", first.Hostname())
	}
	return nil
}
