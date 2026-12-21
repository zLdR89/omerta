package banks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

// MaxLogoBytes caps a stored bank logo.
const MaxLogoBytes = 256 << 10

// LogoKey normalises a bank name to the key its logo is stored under
// ("C24 Bank" and "c24" share "c24"; "Deutsche Kreditbank AG" -> "deutschekreditbank").
func LogoKey(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, suffix := range []string{" ag", " se", " gmbh", " bank"} {
		n = strings.TrimSuffix(n, suffix)
	}
	var b strings.Builder
	for _, r := range n {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var allowedLogoTypes = map[string]bool{
	"image/png":     true,
	"image/jpeg":    true,
	"image/webp":    true,
	"image/svg+xml": true,
}

// logoHostAllowed limits logo downloads to Enable Banking's own hosts, so a logo URL
// can never make the server fetch an arbitrary (internal) address.
func logoHostAllowed(host string) bool {
	h := strings.ToLower(host)
	return h == "enablebanking.com" || strings.HasSuffix(h, ".enablebanking.com")
}

// FetchLogo downloads a bank logo over HTTPS from an allowed host and returns its
// content type and bytes. It rejects other hosts, redirects elsewhere, non-image
// content and files over MaxLogoBytes.
func FetchLogo(ctx context.Context, client *http.Client, rawURL string) (string, []byte, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Scheme != "https" || !logoHostAllowed(u.Hostname()) {
		return "", nil, errors.New("logo URL is not an allowed https address")
	}
	c := *client
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || req.URL.Scheme != "https" || !logoHostAllowed(req.URL.Hostname()) {
			return errors.New("logo redirect is not allowed")
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", nil, err
	}
	req.Header.Set("Accept", "image/png,image/svg+xml,image/webp,image/jpeg")
	resp, err := c.Do(req)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("logo download: HTTP %d", resp.StatusCode)
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	if !allowedLogoTypes[ct] {
		return "", nil, fmt.Errorf("logo has unsupported content type %q", ct)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxLogoBytes+1))
	if err != nil {
		return "", nil, err
	}
	if len(data) == 0 || len(data) > MaxLogoBytes {
		return "", nil, errors.New("logo is empty or too large")
	}
	return ct, data, nil
}
