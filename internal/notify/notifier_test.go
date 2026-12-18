package notify

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

func TestNotifierPresetsAndDeduplication(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "notify.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	key := make([]byte, 32)
	_, _ = rand.Read(key)
	vault, _ := crypto.NewVault(key)

	var mu sync.Mutex
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits = append(hits, r.Method+" "+r.URL.Path+"|"+r.Header.Get("Authorization")+"|"+r.Header.Get("Title"))
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	user := &domain.User{Email: "alert@example.test", PasswordHash: "h", Role: "admin"}
	_ = st.CreateUser(ctx, user)
	ws := &domain.Workspace{Name: "Personal", Kind: "personal", DefaultCurrency: "EUR"}
	_ = st.CreateWorkspace(ctx, ws, user.ID)

	// Create 3 channels: Home Assistant, ntfy, Matrix.
	presets := []struct {
		name   string
		preset string
		cfg    ChannelConfig
	}{
		{"HA", PresetHomeAssistant, ChannelConfig{URL: srv.URL, Service: "mobile_app_phone", Token: "ha-tok"}},
		{"Ntfy", PresetNtfy, ChannelConfig{URL: srv.URL, Topic: "omerta-alerts", Token: "ntfy-tok"}},
		{"Matrix", PresetMatrix, ChannelConfig{URL: srv.URL, RoomID: "!room:example.test", Token: "mx-tok"}},
	}

	notifier := NewService(st, vault, srv.Client(), nil)
	for _, p := range presets {
		ch := &domain.NotificationChannel{
			ID:      "ch-" + p.preset,
			UserID:  user.ID,
			Name:    p.name,
			Preset:  p.preset,
			Events:  []string{EventConsentExpiring, EventBudgetExceeded},
			Enabled: true,
		}
		raw, _ := json.Marshal(p.cfg)
		enc, _ := vault.EncryptString(string(raw), ChannelAAD(user.ID, ch.ID))
		ch.EncryptedConfig = enc
		if err := st.CreateNotificationChannel(ctx, ch); err != nil {
			t.Fatalf("CreateNotificationChannel %s: %v", p.preset, err)
		}
		if err := notifier.SendTest(ctx, ch); err != nil {
			t.Fatalf("SendTest %s: %v", p.preset, err)
		}
	}

	if len(hits) != 3 {
		t.Fatalf("expected 3 test hits, got %d: %v", len(hits), hits)
	}
	if !strings.Contains(hits[0], "/api/services/notify/mobile_app_phone") || !strings.Contains(hits[1], "/omerta-alerts") || !strings.Contains(hits[2], "/_matrix/client/v3/rooms/") {
		t.Fatalf("unexpected preset request paths: %v", hits)
	}

	// Trigger an expiring consent and verify deduplication (fires once, not twice).
	exp := time.Now().UTC().Add(5 * 24 * time.Hour)
	_ = st.CreateConnection(ctx, &domain.Connection{
		WorkspaceID:      ws.ID,
		Provider:         "enable_banking",
		Name:             "Demo Bank",
		Status:           "active",
		ConsentExpiresAt: &exp,
	})

	sent1, err := notifier.EvaluateWorkspace(ctx, ws.ID, time.Now().UTC())
	if err != nil || sent1 != 3 {
		t.Fatalf("EvaluateWorkspace first run: sent=%d err=%v", sent1, err)
	}
	sent2, err := notifier.EvaluateWorkspace(ctx, ws.ID, time.Now().UTC())
	if err != nil || sent2 != 0 {
		t.Fatalf("EvaluateWorkspace second run should deduplicate (0 sent), got sent=%d err=%v", sent2, err)
	}
}
