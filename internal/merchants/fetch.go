package merchants

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// MaxIconBytes caps a stored website icon.
const MaxIconBytes = 256 << 10

// ErrNoIcon means the website offers no usable icon.
var ErrNoIcon = errors.New("no usable website icon")

// NewFetchClient returns an HTTP client for website icons that only connects to public
// addresses (no loopback, private, link-local or otherwise special networks), so neither a
// catalog domain nor a redirect can reach the server's own network.
func NewFetchClient() *http.Client {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if ip == nil || !publicIP(ip) {
				return fmt.Errorf("refusing to connect to non-public address %s", host)
			}
			return nil
		},
	}
	return &http.Client{
		Timeout: 20 * time.Second,
		Transport: &http.Transport{
			DialContext:         dialer.DialContext,
			TLSHandshakeTimeout: 10 * time.Second,
			MaxIdleConns:        4,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 4 || req.URL.Scheme != "https" {
				return errors.New("icon redirect is not allowed")
			}
			return nil
		},
	}
}

func publicIP(ip net.IP) bool {
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast() ||
		// carrier-grade NAT 100.64.0.0/10
		(ip.To4() != nil && ip.To4()[0] == 100 && ip.To4()[1]&0xc0 == 64))
}

var iconLinkRe = regexp.MustCompile(`(?is)<link\b[^>]*>`)
var attrRe = regexp.MustCompile(`(?is)\b(rel|href|sizes|type)\s*=\s*("([^"]*)"|'([^']*)'|([^\s>]+))`)

// FetchIcon fetches a raster icon (PNG, JPEG or WebP) for the brand website domain:
// the conventional apple-touch-icon first, then the largest icon the home page links.
func FetchIcon(ctx context.Context, client *http.Client, domain string) (string, []byte, string, error) {
	base := &url.URL{Scheme: "https", Host: domain, Path: "/"}
	candidates := []string{base.JoinPath("apple-touch-icon.png").String()}
	if page, err := get(ctx, client, base.String(), 1<<20); err == nil {
		candidates = append(candidates, iconLinks(base, page)...)
	}
	candidates = append(candidates, base.JoinPath("favicon.ico").String())
	for _, c := range candidates {
		data, err := get(ctx, client, c, MaxIconBytes)
		if err != nil {
			continue
		}
		if p := icoToPNG(data); p != nil {
			data = p
		}
		if ct := rasterType(data); ct != "" && !tinyPNG(data) {
			return ct, data, c, nil
		}
	}
	return "", nil, "", ErrNoIcon
}

// iconLinks returns the https icon URLs a page links, largest first.
func iconLinks(base *url.URL, page []byte) []string {
	type cand struct {
		u    string
		size int
	}
	var out []cand
	for _, tag := range iconLinkRe.FindAll(page, 50) {
		attrs := map[string]string{}
		for _, m := range attrRe.FindAllSubmatch(tag, -1) {
			v := string(m[3]) + string(m[4]) + string(m[5])
			attrs[strings.ToLower(string(m[1]))] = strings.TrimSpace(v)
		}
		rel := strings.ToLower(attrs["rel"])
		if !strings.Contains(rel, "icon") || attrs["href"] == "" {
			continue
		}
		ref, err := url.Parse(attrs["href"])
		if err != nil {
			continue
		}
		u := base.ResolveReference(ref)
		if u.Scheme != "https" || strings.HasSuffix(strings.ToLower(u.Path), ".svg") || strings.HasSuffix(strings.ToLower(u.Path), ".ico") {
			continue
		}
		size := 0
		_, _ = fmt.Sscanf(attrs["sizes"], "%d", &size)
		if strings.Contains(rel, "apple-touch") && size == 0 {
			size = 180
		}
		out = append(out, cand{u.String(), size})
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].size > out[j-1].size; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	urls := make([]string, 0, len(out))
	for _, c := range out {
		urls = append(urls, c.u)
	}
	return urls
}

func get(ctx context.Context, client *http.Client, u string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Omerta logo fetch)")
	req.Header.Set("Accept", "image/png,image/webp,image/jpeg,text/html;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("response too large")
	}
	return data, nil
}

// rasterType returns the content type of PNG, JPEG or WebP data by its signature, or "".
func rasterType(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return "image/jpeg"
	case len(b) > 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		return "image/webp"
	}
	return ""
}

// tinyPNG reports a PNG narrower than 48 px (a 16 px favicon looks broken as an avatar).
func tinyPNG(b []byte) bool {
	if len(b) < 24 || !bytes.HasPrefix(b, []byte("\x89PNG")) {
		return false
	}
	w := int(b[16])<<24 | int(b[17])<<16 | int(b[18])<<8 | int(b[19])
	return w < minIconSize
}
