package api

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultAuthRateLimit       = 20
	defaultAuthRateWindow      = time.Minute
	inviteAttemptLimit         = 10
	maxRateLimiterTrackedHosts = 4096
)

type rateBucket struct {
	count   int
	resetAt time.Time
}

// authRateLimiter provides a bounded, thread-safe per-IP fixed-window limiter
// for Argon2id authentication endpoints (/login, /register, /demo-login).
type authRateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	buckets map[string]rateBucket
}

func newAuthRateLimiter(limit int, window time.Duration) *authRateLimiter {
	if limit <= 0 {
		limit = defaultAuthRateLimit
	}
	if window <= 0 {
		window = defaultAuthRateWindow
	}
	return &authRateLimiter{
		limit:   limit,
		window:  window,
		buckets: make(map[string]rateBucket),
	}
}

func (l *authRateLimiter) Allow(key string, now time.Time) (allowed bool, retryAfter time.Duration) {
	if l == nil || l.limit <= 0 {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.buckets) >= maxRateLimiterTrackedHosts {
		for k, b := range l.buckets {
			if !now.Before(b.resetAt) {
				delete(l.buckets, k)
			}
		}
		if len(l.buckets) >= maxRateLimiterTrackedHosts {
			l.evict()
		}
	}

	b, ok := l.buckets[key]
	if !ok || !now.Before(b.resetAt) {
		l.buckets[key] = rateBucket{
			count:   1,
			resetAt: now.Add(l.window),
		}
		return true, 0
	}
	if b.count >= l.limit {
		return false, b.resetAt.Sub(now)
	}
	b.count++
	l.buckets[key] = b
	return true, 0
}

// evict keeps memory bounded under floods. Addresses that have used up their limit go last,
// so a flood does not hand them a fresh one.
func (l *authRateLimiter) evict() {
	room := maxRateLimiterTrackedHosts / 8
	for _, blocked := range []bool{false, true} {
		for k, b := range l.buckets {
			if room == 0 {
				return
			}
			if (b.count >= l.limit) == blocked {
				delete(l.buckets, k)
				room--
			}
		}
	}
}

// SetAuthRateLimit customizes the per-IP authentication rate limiter (primarily for tests).
func (s *Server) SetAuthRateLimit(limit int, window time.Duration) {
	s.authLimiter = newAuthRateLimiter(limit, window)
}

func (s *Server) rateLimitAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.authLimiter != nil {
			ip := s.clientIPKey(r)
			if ok, retryAfter := s.authLimiter.Allow(ip, time.Now().UTC()); !ok {
				secs := int(retryAfter.Seconds())
				if secs < 1 {
					secs = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				writeError(w, http.StatusTooManyRequests, "too many authentication attempts; please try again later")
				return
			}
		}
		next(w, r)
	}
}

// SetTrustedProxies configures reverse proxies (IPs or CIDRs) whose X-Forwarded-For
// header is honored when deriving the client IP for per-IP rate limiting.
// With no trusted proxies (the default), X-Forwarded-For is ignored entirely.
func (s *Server) SetTrustedProxies(prefixes []netip.Prefix) {
	s.trustedProxies = append([]netip.Prefix(nil), prefixes...)
}

// ParseTrustedProxies parses a comma-separated list of IPs and CIDRs.
func ParseTrustedProxies(raw string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "/") {
			p, err := netip.ParsePrefix(part)
			if err != nil {
				return nil, fmt.Errorf("invalid trusted proxy CIDR %q: %w", part, err)
			}
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(part)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy IP %q: %w", part, err)
		}
		a = a.Unmap()
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}

func (s *Server) isTrustedProxy(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range s.trustedProxies {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// clientIPKey returns the rate-limit key for a request. X-Forwarded-For is only
// consulted when the direct peer is a configured trusted proxy; the header is then
// walked right-to-left and the first non-trusted address is used, so clients cannot
// spoof their key by prepending fake entries.
func (s *Server) clientIPKey(r *http.Request) string {
	host := s.clientIP(r)
	// One IPv6 customer has at least a /64 to pick addresses from.
	if a, err := netip.ParseAddr(host); err == nil && a.Unmap().Is6() {
		if p, err := a.WithZone("").Prefix(64); err == nil {
			return p.String()
		}
	}
	return host
}

func (s *Server) clientIP(r *http.Request) string {
	remote := remoteHost(r)
	if len(s.trustedProxies) == 0 {
		return remote
	}
	peer, err := netip.ParseAddr(remote)
	if err != nil || !s.isTrustedProxy(peer) {
		return remote
	}
	var hops []string
	for _, v := range r.Header.Values("X-Forwarded-For") {
		for _, h := range strings.Split(v, ",") {
			if h = strings.TrimSpace(h); h != "" {
				hops = append(hops, h)
			}
		}
	}
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(hops[i])
		if err != nil {
			return remote
		}
		if !s.isTrustedProxy(a) {
			return a.Unmap().String()
		}
	}
	return remote
}

func remoteHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	if addr := strings.TrimSpace(r.RemoteAddr); addr != "" {
		return addr
	}
	return "unknown"
}

// validateCSRFOrigin enforces defense-in-depth CSRF protection for browser requests
// performing state-changing methods (POST, PUT, PATCH, DELETE) without Bearer token auth.
func validateCSRFOrigin(r *http.Request) error {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return nil
	}

	// Stateless Bearer API/MCP tokens are not ambient browser credentials.
	if authz := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		return nil
	}

	// Modern browsers send Sec-Fetch-Site on every request.
	if sfs := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); sfs == "cross-site" {
		return errors.New("cross-site request blocked")
	}

	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return nil
	}
	if strings.EqualFold(origin, "null") {
		return errors.New("cross-origin request blocked")
	}

	u, err := url.Parse(origin)
	if err != nil || u == nil || strings.TrimSpace(u.Host) == "" {
		return errors.New("invalid Origin header")
	}
	originHost := strings.ToLower(strings.TrimSpace(u.Host))

	if reqHost := strings.ToLower(strings.TrimSpace(r.Host)); reqHost != "" && originHost == reqHost {
		return nil
	}
	if fwdHost := firstHeaderHost(r.Header.Get("X-Forwarded-Host")); fwdHost != "" && originHost == fwdHost {
		return nil
	}
	return errors.New("cross-origin request blocked")
}

func firstHeaderHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if idx := strings.IndexByte(raw, ','); idx >= 0 {
		raw = raw[:idx]
	}
	return strings.ToLower(strings.TrimSpace(raw))
}
