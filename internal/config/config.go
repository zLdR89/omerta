package config

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime configuration for Omerta.
// Secret fields are omitted from JSON/string output.
type Config struct {
	ListenAddr   string
	DBDriver     string
	DBDSN        string
	MasterKey    []byte `json:"-"`
	CookieSecure bool
	SessionTTL   time.Duration
	// DisableRegistration makes the server invite-only (the default); the first user can
	// always register.
	DisableRegistration bool

	SyncEnabled      bool
	SyncInterval     time.Duration
	PortalSyncURL    string
	PortalSyncSecret string `json:"-"`

	// MerchantIconFetch lets the server fetch website icons of catalog brands that have no
	// embedded mark (only catalog domains, never anything from bookings). Off in demo mode.
	MerchantIconFetch bool

	AIPII      string
	AIBase     string
	AIProvider string
	AIModel    string
	AIKey      string `json:"-"`

	DemoMode          bool
	DemoSandbox       bool
	DemoHideBadge     bool
	DemoResetInterval time.Duration

	// PublicURL is the address people reach this server at; links in mails start with it.
	PublicURL string
	// Optional mail server for invites, password resets and security notices.
	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string `json:"-"`
	SMTPFrom     string

	// Optional sign-in with an OpenID Connect provider, next to the local passwords.
	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret string `json:"-"`
	OIDCName         string
	OIDCAutoRegister bool

	// TrustedProxies is a comma-separated list of reverse-proxy IPs/CIDRs whose
	// X-Forwarded-For header is honored for per-IP rate limiting.
	TrustedProxies string

	LogLevel string
}

// Load reads configuration from environment variables with secure defaults.
func Load() (Config, error) {
	demoSandbox := parseBool(os.Getenv("OMERTA_DEMO_SANDBOX"), false)
	demoMode := parseBool(os.Getenv("OMERTA_DEMO_MODE"), false) || demoSandbox
	defaultReset := time.Duration(0)
	if demoSandbox {
		defaultReset = 60 * time.Minute
	}

	cfg := Config{
		ListenAddr:          envOrDefault("OMERTA_LISTEN_ADDR", "127.0.0.1:8080"),
		DBDriver:            strings.ToLower(envOrDefault("OMERTA_DB_DRIVER", "sqlite")),
		DBDSN:               envOrDefault("OMERTA_DB_DSN", "./data/omerta.db"),
		CookieSecure:        parseBool(os.Getenv("OMERTA_COOKIE_SECURE"), false),
		SessionTTL:          parseDuration(os.Getenv("OMERTA_SESSION_TTL"), 7*24*time.Hour),
		DisableRegistration: true,
		SyncEnabled:         parseBool(os.Getenv("OMERTA_SYNC_ENABLED"), true),
		SyncInterval:        parseDuration(os.Getenv("OMERTA_SYNC_INTERVAL"), 8*time.Hour),
		PortalSyncURL:       strings.TrimRight(strings.TrimSpace(os.Getenv("OMERTA_PORTAL_SYNC_URL")), "/"),
		PortalSyncSecret:    strings.TrimSpace(os.Getenv("OMERTA_PORTAL_SYNC_SECRET")),
		MerchantIconFetch:   parseBool(os.Getenv("OMERTA_MERCHANT_ICON_FETCH"), true) && !demoMode,
		AIPII:               strings.ToLower(envOrDefault("OMERTA_AI_PII_MODE", "disabled")),
		AIProvider:          strings.ToLower(envOrDefault("OMERTA_AI_PROVIDER", "openai_compatible")),
		AIBase:              strings.TrimSpace(os.Getenv("OMERTA_AI_BASE_URL")),
		AIModel:             strings.TrimSpace(os.Getenv("OMERTA_AI_MODEL")),
		AIKey:               strings.TrimSpace(os.Getenv("OMERTA_AI_API_KEY")),
		DemoMode:            demoMode,
		DemoSandbox:         demoSandbox,
		DemoHideBadge:       parseBool(os.Getenv("OMERTA_DEMO_HIDE_BADGE"), false),
		DemoResetInterval:   parseOptionalDuration(os.Getenv("OMERTA_DEMO_RESET_INTERVAL"), defaultReset),
		TrustedProxies:      strings.TrimSpace(os.Getenv("OMERTA_TRUSTED_PROXIES")),
		LogLevel:            strings.ToLower(envOrDefault("OMERTA_LOG_LEVEL", "info")),
	}

	switch mode := strings.ToLower(envOrDefault("OMERTA_REGISTRATION", "invite")); mode {
	case "invite":
	case "open":
		// The older OMERTA_DISABLE_REGISTRATION=true keeps meaning invite-only.
		cfg.DisableRegistration = parseBool(os.Getenv("OMERTA_DISABLE_REGISTRATION"), false)
	default:
		return Config{}, fmt.Errorf("unsupported OMERTA_REGISTRATION %q: must be invite or open", mode)
	}

	if cfg.DBDriver != "sqlite" && cfg.DBDriver != "postgres" {
		return Config{}, fmt.Errorf("unsupported OMERTA_DB_DRIVER %q: must be sqlite or postgres", cfg.DBDriver)
	}

	switch cfg.AIPII {
	case "disabled", "strict", "balanced", "full":
	default:
		return Config{}, fmt.Errorf("unsupported OMERTA_AI_PII_MODE %q: must be disabled, strict, balanced, or full", cfg.AIPII)
	}

	switch cfg.AIProvider {
	case "openai_compatible", "openai", "anthropic", "gemini":
	default:
		return Config{}, fmt.Errorf("unsupported OMERTA_AI_PROVIDER %q: must be openai_compatible, openai, anthropic, or gemini", cfg.AIProvider)
	}

	rawKey := strings.TrimSpace(os.Getenv("OMERTA_MASTER_KEY"))
	if rawKey == "" {
		if keyFile := strings.TrimSpace(os.Getenv("OMERTA_MASTER_KEY_FILE")); keyFile != "" {
			data, err := os.ReadFile(filepath.Clean(keyFile)) // #nosec G304,G703 -- operator-configured master key file path
			if err != nil {
				return Config{}, fmt.Errorf("read OMERTA_MASTER_KEY_FILE: %w", err)
			}
			rawKey = strings.TrimSpace(string(data))
		}
	}

	if err := cfg.loadMail(); err != nil {
		return Config{}, err
	}
	if err := cfg.loadOIDC(); err != nil {
		return Config{}, err
	}

	if rawKey != "" {
		decoded, err := DecodeMasterKey(rawKey)
		if err != nil {
			return Config{}, fmt.Errorf("invalid OMERTA_MASTER_KEY: %w", err)
		}
		cfg.MasterKey = decoded
	}

	return cfg, nil
}

func (c *Config) loadMail() error {
	c.PublicURL = strings.TrimRight(strings.TrimSpace(os.Getenv("OMERTA_PUBLIC_URL")), "/")
	if c.PublicURL != "" {
		u, err := url.Parse(c.PublicURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
			return fmt.Errorf("OMERTA_PUBLIC_URL %q must be an http(s) address without query", c.PublicURL)
		}
	}
	c.SMTPHost = strings.TrimSpace(os.Getenv("OMERTA_SMTP_HOST"))
	if c.SMTPHost == "" {
		return nil
	}
	port, err := strconv.Atoi(envOrDefault("OMERTA_SMTP_PORT", "587"))
	if err != nil {
		return fmt.Errorf("invalid OMERTA_SMTP_PORT: %w", err)
	}
	c.SMTPPort = port
	c.SMTPUsername = strings.TrimSpace(os.Getenv("OMERTA_SMTP_USERNAME"))
	if c.SMTPPassword, err = secretFromEnv("OMERTA_SMTP_PASSWORD"); err != nil {
		return err
	}
	c.SMTPFrom = strings.TrimSpace(os.Getenv("OMERTA_SMTP_FROM"))
	if c.SMTPFrom == "" || c.PublicURL == "" {
		return errors.New("OMERTA_SMTP_HOST also needs OMERTA_SMTP_FROM and OMERTA_PUBLIC_URL (the address used in mailed links)")
	}
	return nil
}

func (c *Config) loadOIDC() (err error) {
	c.OIDCIssuer = strings.TrimSpace(os.Getenv("OMERTA_OIDC_ISSUER"))
	if c.OIDCIssuer == "" {
		return nil
	}
	c.OIDCClientID = strings.TrimSpace(os.Getenv("OMERTA_OIDC_CLIENT_ID"))
	if c.OIDCClientSecret, err = secretFromEnv("OMERTA_OIDC_CLIENT_SECRET"); err != nil {
		return err
	}
	c.OIDCName = envOrDefault("OMERTA_OIDC_NAME", "SSO")
	c.OIDCAutoRegister = parseBool(os.Getenv("OMERTA_OIDC_AUTO_REGISTER"), false)
	if c.OIDCClientID == "" || c.PublicURL == "" {
		return errors.New("OMERTA_OIDC_ISSUER also needs OMERTA_OIDC_CLIENT_ID and OMERTA_PUBLIC_URL (the address the provider sends people back to)")
	}
	return nil
}

// secretFromEnv reads KEY, or the file named by KEY_FILE.
func secretFromEnv(key string) (string, error) {
	v := os.Getenv(key)
	f := strings.TrimSpace(os.Getenv(key + "_FILE"))
	if v != "" || f == "" {
		return v, nil
	}
	data, err := os.ReadFile(filepath.Clean(f)) // #nosec G304,G703 -- operator-configured secret file path
	if err != nil {
		return "", fmt.Errorf("read %s_FILE: %w", key, err)
	}
	return strings.TrimRight(string(data), "\r\n"), nil
}

// DecodeMasterKey parses a 32-byte master key encoded as base64 (standard/raw/URL) or 64-char hex.
func DecodeMasterKey(raw string) ([]byte, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("master key is empty")
	}

	if len(raw) == 64 {
		if b, err := hex.DecodeString(raw); err == nil && len(b) == 32 {
			return b, nil
		}
	}

	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	for _, enc := range encodings {
		if b, err := enc.DecodeString(raw); err == nil && len(b) == 32 {
			return b, nil
		}
	}

	return nil, errors.New("master key must decode to exactly 32 bytes (base64 or 64-char hex)")
}

func envOrDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func parseBool(raw string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func parseDuration(raw string, def time.Duration) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return def
	}
	return d
}

func parseOptionalDuration(raw string, def time.Duration) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def
	}
	switch strings.ToLower(raw) {
	case "0", "0s", "off", "false", "disabled", "none":
		return 0
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d < 0 {
		return def
	}
	return d
}
