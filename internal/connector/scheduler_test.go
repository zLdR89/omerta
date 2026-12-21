package connector

import (
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

func TestShouldAutoSyncPSD2BudgetCooldownAndBackoff(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	conn := domain.Connection{
		ID:       "conn-psd2-1",
		Provider: "enable_banking",
		Status:   "active",
	}

	// Never synced before -> due.
	if ok, reason := ShouldAutoSync(conn, nil, 8*time.Hour, now); !ok || reason != "due" {
		t.Fatalf("expected due for first sync, got ok=%v reason=%s", ok, reason)
	}

	// Synced 3h ago -> blocked by cooldown (min 8h + jitter).
	t3h := now.Add(-3 * time.Hour)
	conn.LastSyncAt = &t3h
	if ok, reason := ShouldAutoSync(conn, []domain.SyncRun{{StartedAt: t3h, Status: "success"}}, 8*time.Hour, now); ok || reason != "cooldown" {
		t.Fatalf("expected cooldown at 3h, got ok=%v reason=%s", ok, reason)
	}

	// Synced 9h ago, only 1 run in 24h -> due.
	t9h := now.Add(-9 * time.Hour)
	conn.LastSyncAt = &t9h
	if ok, reason := ShouldAutoSync(conn, []domain.SyncRun{{StartedAt: t9h, Status: "success"}}, 8*time.Hour, now); !ok || reason != "due" {
		t.Fatalf("expected due at 9h, got ok=%v reason=%s", ok, reason)
	}

	// 3 runs in the last 24h -> daily budget reached (reserves >=1 slot for manual syncs under PSD2 4x/24h cap).
	runs3 := []domain.SyncRun{
		{StartedAt: now.Add(-9 * time.Hour), Status: "success"},
		{StartedAt: now.Add(-15 * time.Hour), Status: "success"},
		{StartedAt: now.Add(-21 * time.Hour), Status: "success"},
	}
	if ok, reason := ShouldAutoSync(conn, runs3, 8*time.Hour, now); ok || reason != "daily_budget_reached" {
		t.Fatalf("expected daily_budget_reached after 3 runs/24h, got ok=%v reason=%s", ok, reason)
	}

	// Rate-limited 3h ago -> blocked by 6h error backoff.
	conn.LastSyncAt = nil
	rateRun := []domain.SyncRun{{StartedAt: now.Add(-3 * time.Hour), Status: "error", ErrorMessage: ErrRateLimited.Error()}}
	if ok, reason := ShouldAutoSync(conn, rateRun, 8*time.Hour, now); ok || reason != "error_backoff" {
		t.Fatalf("expected error_backoff after rate limit, got ok=%v reason=%s", ok, reason)
	}

	// 3 consecutive errors -> paused.
	errRuns := []domain.SyncRun{
		{StartedAt: now.Add(-26 * time.Hour), Status: "error"},
		{StartedAt: now.Add(-30 * time.Hour), Status: "error"},
		{StartedAt: now.Add(-34 * time.Hour), Status: "error"},
	}
	if ok, reason := ShouldAutoSync(conn, errRuns, 8*time.Hour, now); ok || reason != "consecutive_errors_paused" {
		t.Fatalf("expected consecutive_errors_paused after 3 errors, got ok=%v reason=%s", ok, reason)
	}
}

func TestShouldAutoSyncOpenbankPayHardCircuitBreaker(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	conn := domain.Connection{
		ID:       "conn-obp-1",
		Provider: "openbankpay",
		Status:   "active",
	}

	// Without opted-in encrypted credentials -> never auto-syncs.
	if ok, reason := ShouldAutoSync(conn, nil, 8*time.Hour, now); ok || reason != "no_portal_credentials" {
		t.Fatalf("expected no_portal_credentials, got ok=%v reason=%s", ok, reason)
	}

	conn.EncryptedConfig = "enc-v1:ciphertext"

	// Synced 10h ago -> blocked by 12h portal cooldown.
	t10h := now.Add(-10 * time.Hour)
	conn.LastSyncAt = &t10h
	if ok, reason := ShouldAutoSync(conn, []domain.SyncRun{{StartedAt: t10h, Status: "success"}}, 8*time.Hour, now); ok || reason != "cooldown" {
		t.Fatalf("expected 12h cooldown for openbankpay, got ok=%v reason=%s", ok, reason)
	}

	// Synced 13h ago, 1 run in 24h -> due.
	t13h := now.Add(-13 * time.Hour)
	conn.LastSyncAt = &t13h
	if ok, reason := ShouldAutoSync(conn, []domain.SyncRun{{StartedAt: t13h, Status: "success"}}, 8*time.Hour, now); !ok || reason != "due" {
		t.Fatalf("expected due at 13h, got ok=%v reason=%s", ok, reason)
	}

	// Any prior error -> hard circuit breaker stops auto-sync immediately (0 retries).
	errRuns := []domain.SyncRun{{StartedAt: now.Add(-25 * time.Hour), Status: "error", ErrorMessage: "2fa_required"}}
	if ok, reason := ShouldAutoSync(conn, errRuns, 8*time.Hour, now); ok || reason != "portal_error_paused" {
		t.Fatalf("expected portal_error_paused on any error, got ok=%v reason=%s", ok, reason)
	}
}
