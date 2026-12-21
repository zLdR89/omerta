package api

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/mcp"
	"github.com/zLdR89/omerta/internal/store"
)

func TestUserPreferencesRoundTrip(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "p.db")
	st, err := store.Open(ctx, "sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	vault, _ := crypto.NewVault(demo.DemoMasterKey())
	if _, err := demo.Seed(ctx, st, vault, demo.SeedOptions{DBDSN: dbPath}); err != nil {
		t.Fatal(err)
	}
	authSvc := auth.NewService(st, false, time.Hour)
	srv := NewServer(st, vault, authSvc, connector.NewSyncService(st, vault, connector.NewRegistry(), nil), nil, mcp.NewServer(st, authSvc, "test"), nil)
	h := srv.Handler()
	_, cookie, err := authSvc.Login(ctx, demo.DemoEmail, demo.DemoPassword)
	if err != nil {
		t.Fatal(err)
	}

	rec := doJSONReq(t, h, http.MethodGet, "/api/v1/auth/me/preferences", nil, cookie, "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "{}" {
		t.Fatalf("empty get: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSONReq(t, h, http.MethodPut, "/api/v1/auth/me/preferences", map[string]any{"sidebar": "rail", "analytics": map[string]any{"period": 1}}, cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("put: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSONReq(t, h, http.MethodGet, "/api/v1/auth/me/preferences", nil, cookie, "")
	if !strings.Contains(rec.Body.String(), `"sidebar":"rail"`) || !strings.Contains(rec.Body.String(), `"period":1`) {
		t.Fatalf("roundtrip: %s", rec.Body.String())
	}
	rec = doJSONReq(t, h, http.MethodPut, "/api/v1/auth/me/preferences", []int{1, 2}, cookie, "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("array body accepted: %d", rec.Code)
	}
	rec = doJSONReq(t, h, http.MethodPut, "/api/v1/auth/me/preferences", map[string]any{"x": strings.Repeat("a", store.MaxPreferencesBytes)}, cookie, "")
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize accepted: %d", rec.Code)
	}
	rec = doJSONReq(t, h, http.MethodGet, "/api/v1/auth/me/preferences", nil, nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous: %d", rec.Code)
	}
}
