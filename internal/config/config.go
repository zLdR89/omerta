package config

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Config holds runtime configuration for Omerta.
// Secret fields are omitted from JSON/string output.
type Config struct {
	ListenAddr          string
	DBDriver            string
	DBDSN               string
	MasterKey           []byte `json:"-"`
	CookieSecure        bool
	SessionTTL          time.Duration
	DisableRegistration bool

	SyncEnabled      bool
	SyncInterval     time.Duration
	PortalSyncURL    string
	PortalSyncSecret string `json:"-"`

	// MerchantIconFetch lets the server fetch website icons of catalog brands that have no
	// embedded mark (only catalog domains, never anything from bookings). Off in demo mode.
	MerchantIconFetch bool

	AIPII   string
	AIBase  string
	AIModel string
	AIKey   string `json:"-"`

	DemoMode          bool
	DemoSandbox       bool
	DemoHideBadge     bool
	DemoResetInterval time.Duration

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
		DisableRegistration: parseBool(os.Getenv("OMERTA_DISABLE_REGISTRATION"), false),
		SyncEnabled:         parseBool(os.Getenv("OMERTA_SYNC_ENABLED"), true),
		SyncInterval:        parseDuration(os.Getenv("OMERTA_SYNC_INTERVAL"), 8*time.Hour),
		PortalSyncURL:       strings.TrimRight(strings.TrimSpace(os.Getenv("OMERTA_PORTAL_SYNC_URL")), "/"),
		PortalSyncSecret:    strings.TrimSpace(os.Getenv("OMERTA_PORTAL_SYNC_SECRET")),
		MerchantIconFetch:   parseBool(os.Getenv("OMERTA_MERCHANT_ICON_FETCH"), true) && !demoMode,
		AIPII:               strings.ToLower(envOrDefault("OMERTA_AI_PII_MODE", "disabled")),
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

	if cfg.DBDriver != "sqlite" && cfg.DBDriver != "postgres" {
		return Config{}, fmt.Errorf("unsupported OMERTA_DB_DRIVER %q: must be sqlite or postgres", cfg.DBDriver)
	}

	switch cfg.AIPII {
	case "disabled", "strict", "balanced", "full":
	default:
		return Config{}, fmt.Errorf("unsupported OMERTA_AI_PII_MODE %q: must be disabled, strict, balanced, or full", cfg.AIPII)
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

	if rawKey != "" {
		decoded, err := DecodeMasterKey(rawKey)
		if err != nil {
			return Config{}, fmt.Errorf("invalid OMERTA_MASTER_KEY: %w", err)
		}
		cfg.MasterKey = decoded
	}

	return cfg, nil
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
