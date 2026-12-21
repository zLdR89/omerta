package connector

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

// failingConnector fails with err for its first failures calls, then succeeds.
type failingConnector struct {
	err      error
	failures int
	calls    int
}

func (f *failingConnector) Provider() string { return "flaky_bank" }

func (f *failingConnector) Sync(_ context.Context, _ []byte, _ *time.Time) (*SyncResult, error) {
	f.calls++
	if f.calls <= f.failures {
		return nil, f.err
	}
	return &SyncResult{Accounts: []AccountSnapshot{{ExternalID: "a", Name: "Giro", Currency: "EUR", BalanceMinor: 100}}}, nil
}

func TestSyncFailuresHealOnTheNextScheduledRun(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "rl.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	vault, _ := crypto.NewVault(key)
	u := &domain.User{Email: "rl@example.test", PasswordHash: "x", Role: "admin"}
	_ = st.CreateUser(ctx, u)
	ws := &domain.Workspace{Name: "P", DefaultCurrency: "EUR"}
	_ = st.CreateWorkspace(ctx, ws, u.ID)

	for _, tc := range []struct {
		name       string
		err        error
		wantCalls  int
		wantStatus string
	}{
		// A reached access limit is never retried at once: every attempt counts as an access.
		{"rate limit", fmt.Errorf("%w: status 429", ErrRateLimited), 1, "active"},
		{"other failure", errors.New("bank down"), 3, "error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := &domain.Connection{WorkspaceID: ws.ID, Provider: "flaky_bank", Name: tc.name, Status: "active"}
			if err := st.CreateConnection(ctx, conn); err != nil {
				t.Fatal(err)
			}
			fc := &failingConnector{err: tc.err, failures: 3}
			reg := NewRegistry()
			reg.Register(fc)
			svc := NewSyncService(st, vault, reg, nil)
			svc.baseDelay = time.Millisecond

			run, err := svc.SyncConnection(ctx, ws.ID, conn.ID)
			if err == nil || run.Status != "error" {
				t.Fatalf("first sync should fail, got run %+v err %v", run, err)
			}
			if fc.calls != tc.wantCalls {
				t.Fatalf("provider calls = %d, want %d", fc.calls, tc.wantCalls)
			}
			got, _ := st.GetConnection(ctx, ws.ID, conn.ID)
			if got.Status != tc.wantStatus {
				t.Fatalf("status = %q, want %q", got.Status, tc.wantStatus)
			}

			// The scheduler still picks the connection up and the next run heals it.
			listed, _ := st.ListActiveConnections(ctx)
			found := false
			for _, c := range listed {
				found = found || c.ID == conn.ID
			}
			if !found {
				t.Fatal("scheduler must keep syncing a connection whose last sync failed")
			}
			fc.failures = 0
			if _, err := svc.SyncConnection(ctx, ws.ID, conn.ID); err != nil {
				t.Fatalf("next sync: %v", err)
			}
			got, _ = st.GetConnection(ctx, ws.ID, conn.ID)
			if got.Status != "active" {
				t.Fatalf("status after healing sync = %q", got.Status)
			}
		})
	}
}
