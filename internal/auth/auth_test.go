package auth

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

func newTestAuthService(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewService(st, false, time.Hour), st
}

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	ok, err := VerifyPassword("correct-horse-battery-staple", hash)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword valid failed: ok=%v err=%v", ok, err)
	}
	ok, err = VerifyPassword("wrong-password-1234", hash)
	if err != nil || ok {
		t.Fatalf("VerifyPassword wrong should fail: ok=%v err=%v", ok, err)
	}
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected error for short password")
	}
}

func TestSessionAndScopedTokenAuthorization(t *testing.T) {
	ctx := context.Background()
	svc, st := newTestAuthService(t)

	user, ws1, err := svc.Register(ctx, "owner@example.test", "super-strong-pass-123", "Personal", "EUR")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if user.Role != "admin" {
		t.Fatalf("expected first user role admin, got %q", user.Role)
	}

	ws2 := &domain.Workspace{Name: "Business", DefaultCurrency: "EUR"}
	if err := st.CreateWorkspace(ctx, ws2, user.ID); err != nil {
		t.Fatalf("CreateWorkspace ws2: %v", err)
	}

	// Session login & cookie authentication
	_, cookie, err := svc.Login(ctx, "owner@example.test", "super-strong-pass-123")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if !cookie.HttpOnly {
		t.Fatal("session cookie must be HttpOnly")
	}

	req := httptest.NewRequest("GET", "/api/v1/workspaces", nil)
	req.AddCookie(cookie)
	p, err := svc.AuthenticateRequest(ctx, req)
	if err != nil || p.Kind != "session" || p.UserID != user.ID {
		t.Fatalf("AuthenticateRequest(session) failed: p=%+v err=%v", p, err)
	}
	if err := svc.AuthorizeWorkspace(ctx, p, ws1.ID, ScopeAdmin); err != nil {
		t.Fatalf("owner should have admin access to ws1: %v", err)
	}

	// Scoped Read-Only MCP token pinned to ws1
	tok, rawTok, err := svc.CreateAPIToken(ctx, user.ID, ws1.ID, "MCP Agent", []string{ScopeReadAll}, "strict", nil)
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}

	reqTok := httptest.NewRequest("GET", "/mcp", nil)
	reqTok.Header.Set("Authorization", "Bearer "+rawTok)
	tp, err := svc.AuthenticateRequest(ctx, reqTok)
	if err != nil || tp.Kind != "token" || tp.PIIMode != "strict" {
		t.Fatalf("AuthenticateRequest(token) failed: tp=%+v err=%v", tp, err)
	}

	// Read scopes allowed on ws1
	if err := svc.AuthorizeWorkspace(ctx, tp, ws1.ID, ScopeReadAccounts); err != nil {
		t.Fatalf("read:* token should access read:accounts on ws1: %v", err)
	}
	// Sync & Admin strictly forbidden for read-only token
	if err := svc.AuthorizeWorkspace(ctx, tp, ws1.ID, ScopeSyncTrigger); err != ErrForbidden {
		t.Fatalf("expected ErrForbidden for sync:trigger on read-only token, got %v", err)
	}
	if err := svc.AuthorizeWorkspace(ctx, tp, ws1.ID, ScopeAdmin); err != ErrForbidden {
		t.Fatalf("expected ErrForbidden for admin on read-only token, got %v", err)
	}
	// Cross-workspace access strictly forbidden
	if err := svc.AuthorizeWorkspace(ctx, tp, ws2.ID, ScopeReadAccounts); err != ErrForbidden {
		t.Fatalf("expected ErrForbidden for ws2 on ws1-scoped token, got %v", err)
	}

	// Revocation takes effect immediately
	if err := st.RevokeAPIToken(ctx, ws1.ID, tok.ID); err != nil {
		t.Fatalf("RevokeAPIToken: %v", err)
	}
	if _, err := svc.AuthenticateBearerToken(ctx, rawTok); err != ErrTokenRevoked {
		t.Fatalf("expected ErrTokenRevoked, got %v", err)
	}
}
