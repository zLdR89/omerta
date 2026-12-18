package config

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("OMERTA_LISTEN_ADDR", "")
	t.Setenv("OMERTA_DB_DRIVER", "")
	t.Setenv("OMERTA_DB_DSN", "")
	t.Setenv("OMERTA_MASTER_KEY", "")
	t.Setenv("OMERTA_MASTER_KEY_FILE", "")
	t.Setenv("OMERTA_AI_PII_MODE", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.ListenAddr != "127.0.0.1:8080" {
		t.Fatalf("expected default listen addr 127.0.0.1:8080, got %q", cfg.ListenAddr)
	}
	if cfg.DBDriver != "sqlite" {
		t.Fatalf("expected default driver sqlite, got %q", cfg.DBDriver)
	}
	if cfg.AIPII != "disabled" {
		t.Fatalf("expected default AI PII mode disabled, got %q", cfg.AIPII)
	}
}

func TestDecodeMasterKeyFormats(t *testing.T) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}

	b64 := base64.StdEncoding.EncodeToString(raw)
	gotB64, err := DecodeMasterKey(b64)
	if err != nil || string(gotB64) != string(raw) {
		t.Fatalf("DecodeMasterKey(base64) failed: err=%v", err)
	}

	hx := hex.EncodeToString(raw)
	gotHex, err := DecodeMasterKey(hx)
	if err != nil || string(gotHex) != string(raw) {
		t.Fatalf("DecodeMasterKey(hex) failed: err=%v", err)
	}

	if _, err := DecodeMasterKey("too-short"); err == nil {
		t.Fatal("expected error for invalid short key")
	}
}

func TestLoadMasterKeyFromFile(t *testing.T) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	keyPath := filepath.Join(t.TempDir(), "master.key")
	if err := os.WriteFile(keyPath, []byte(base64.StdEncoding.EncodeToString(raw)+"\n"), 0o600); err != nil {
		t.Fatalf("write key file: %v", err)
	}

	t.Setenv("OMERTA_MASTER_KEY", "")
	t.Setenv("OMERTA_MASTER_KEY_FILE", keyPath)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load(): %v", err)
	}
	if len(cfg.MasterKey) != 32 {
		t.Fatalf("expected 32-byte key, got %d", len(cfg.MasterKey))
	}
}

func TestLoadDemoAndSandboxConfig(t *testing.T) {
	t.Setenv("OMERTA_DEMO_MODE", "")
	t.Setenv("OMERTA_DEMO_SANDBOX", "true")
	t.Setenv("OMERTA_DEMO_HIDE_BADGE", "true")
	t.Setenv("OMERTA_DEMO_RESET_INTERVAL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load(): %v", err)
	}
	if !cfg.DemoMode || !cfg.DemoSandbox || !cfg.DemoHideBadge {
		t.Fatalf("expected DemoMode, DemoSandbox, DemoHideBadge=true, got %+v", cfg)
	}
	if cfg.DemoResetInterval != 60*time.Minute {
		t.Fatalf("expected default sandbox reset interval 60m, got %s", cfg.DemoResetInterval)
	}

	t.Setenv("OMERTA_DEMO_RESET_INTERVAL", "0")
	cfgOff, err := Load()
	if err != nil {
		t.Fatalf("Load() with reset=0: %v", err)
	}
	if cfgOff.DemoResetInterval != 0 {
		t.Fatalf("expected reset interval 0 when disabled, got %s", cfgOff.DemoResetInterval)
	}
}
