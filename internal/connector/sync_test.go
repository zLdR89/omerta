package connector

import (
	"context"
	"crypto/rand"
	"path/filepath"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/store"
)

type stubConnector struct {
	provider string
	res      *SyncResult
	calls    int
}

func (s *stubConnector) Provider() string { return s.provider }

func (s *stubConnector) Sync(_ context.Context, _ []byte, _ *time.Time) (*SyncResult, error) {
	s.calls++
	return s.res, nil
}

func TestSyncServiceDedupAndInternalTransfer(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "sync.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	key := make([]byte, 32)
	_, _ = rand.Read(key)
	vault, err := crypto.NewVault(key)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	u := &domain.User{Email: "sync@example.test", PasswordHash: "dummy", Role: "admin"}
	_ = st.CreateUser(ctx, u)
	ws := &domain.Workspace{Name: "Personal", DefaultCurrency: "EUR"}
	_ = st.CreateWorkspace(ctx, ws, u.ID)

	conn := &domain.Connection{
		WorkspaceID: ws.ID,
		Provider:    "stub_bank",
		Name:        "Stub Bank",
		Status:      "active",
	}
	if err := st.CreateConnection(ctx, conn); err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	encCfg, err := vault.EncryptString(`{"mode":"read_only"}`, ConnectionAAD(ws.ID, conn.ID))
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}
	conn.EncryptedConfig = encCfg
	_ = st.UpdateConnection(ctx, conn)

	day := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	stub := &stubConnector{
		provider: "stub_bank",
		res: &SyncResult{
			Accounts: []AccountSnapshot{
				{ExternalID: "acc-1", Name: "Checking", IBAN: "DE89370400440532013000", Currency: "EUR", BalanceMinor: 100000},
				{ExternalID: "acc-2", Name: "Savings", IBAN: "DE00000000000000000000", Currency: "EUR", BalanceMinor: 500000},
			},
			Transactions: []TransactionSnapshot{
				{AccountExternalID: "acc-1", ExternalID: "tx-1", BookingDate: day, AmountMinor: -25000, Currency: "EUR", CounterpartyName: "Own Savings", RemittanceInfo: "Transfer"},
				{AccountExternalID: "acc-2", ExternalID: "tx-2", BookingDate: day.AddDate(0, 0, 1), AmountMinor: 25000, Currency: "EUR", CounterpartyName: "Own Checking", RemittanceInfo: "Transfer"},
				{AccountExternalID: "acc-1", ExternalID: "tx-3", BookingDate: day, AmountMinor: -1299, Currency: "EUR", CounterpartyName: "Coffee Co", RemittanceInfo: "Beans"},
			},
		},
	}

	reg := NewRegistry()
	reg.Register(stub)
	svc := NewSyncService(st, vault, reg, nil)

	run1, err := svc.SyncConnection(ctx, ws.ID, conn.ID)
	if err != nil {
		t.Fatalf("SyncConnection 1: %v", err)
	}
	if run1.TransactionsAdded != 3 || run1.TransactionsUpdated != 0 {
		t.Fatalf("expected 3 added / 0 updated on run 1, got %d / %d", run1.TransactionsAdded, run1.TransactionsUpdated)
	}

	// Second sync must be idempotent (0 added, 3 updated).
	run2, err := svc.SyncConnection(ctx, ws.ID, conn.ID)
	if err != nil {
		t.Fatalf("SyncConnection 2: %v", err)
	}
	if run2.TransactionsAdded != 0 || run2.TransactionsUpdated != 3 {
		t.Fatalf("expected 0 added / 3 updated on run 2, got %d / %d", run2.TransactionsAdded, run2.TransactionsUpdated)
	}

	// Verify internal transfer detection paired tx-1 and tx-2, leaving tx-3 untouched.
	nonTransfers, err := st.ListTransactions(ctx, domain.TransactionFilter{
		WorkspaceID:             ws.ID,
		ExcludeInternalTransfer: true,
	})
	if err != nil {
		t.Fatalf("ListTransactions: %v", err)
	}
	if len(nonTransfers) != 1 || nonTransfers[0].CounterpartyName != "Coffee Co" {
		t.Fatalf("expected only Coffee Co non-transfer, got %+v", nonTransfers)
	}

	// Verify sync_runs audit trail recorded both runs.
	runs, err := st.ListSyncRuns(ctx, conn.ID, 10)
	if err != nil || len(runs) != 2 {
		t.Fatalf("expected 2 sync runs, got %d err=%v", len(runs), err)
	}
}

func TestMoveAccountAcrossWorkspacesNoDuplicateSync(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "sync_move.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	key := make([]byte, 32)
	_, _ = rand.Read(key)
	vault, err := crypto.NewVault(key)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	reencrypt := func(ct, oldAAD, newAAD string) (string, error) {
		pt, err := vault.DecryptString(ct, oldAAD)
		if err != nil {
			return "", err
		}
		return vault.EncryptString(pt, newAAD)
	}

	u := &domain.User{Email: "move@example.test", PasswordHash: "dummy", Role: "admin"}
	if err := st.CreateUser(ctx, u); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	ws1 := &domain.Workspace{Name: "Personal", Kind: "personal", DefaultCurrency: "EUR"}
	if err := st.CreateWorkspace(ctx, ws1, u.ID); err != nil {
		t.Fatalf("CreateWorkspace ws1: %v", err)
	}
	ws2 := &domain.Workspace{Name: "Business", Kind: "business", DefaultCurrency: "EUR"}
	if err := st.CreateWorkspace(ctx, ws2, u.ID); err != nil {
		t.Fatalf("CreateWorkspace ws2: %v", err)
	}

	conn := &domain.Connection{
		WorkspaceID: ws1.ID,
		Provider:    "stub",
		Name:        "Multi-Currency Bank",
		Status:      "active",
	}
	if err := st.CreateConnection(ctx, conn); err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	encCfg, err := vault.EncryptString(`{"session_id":"sess-1"}`, ConnectionAAD(ws1.ID, conn.ID))
	if err != nil {
		t.Fatalf("EncryptString: %v", err)
	}
	conn.EncryptedConfig = encCfg
	if err := st.UpdateConnection(ctx, conn); err != nil {
		t.Fatalf("UpdateConnection: %v", err)
	}

	now := time.Now().UTC()
	stub := &stubConnector{
		provider: "stub",
		res: &SyncResult{
			Accounts: []AccountSnapshot{
				{ExternalID: "acct-eur", Name: "EUR", Currency: "EUR", BalanceMinor: 100000},
				{ExternalID: "acct-gbp", Name: "GBP", Currency: "GBP", BalanceMinor: 50000},
				{ExternalID: "acct-usd", Name: "USD", Currency: "USD", BalanceMinor: 25000},
			},
			Transactions: []TransactionSnapshot{
				{AccountExternalID: "acct-eur", ExternalID: "t-eur-1", BookingDate: now, AmountMinor: -1200, Currency: "EUR", CounterpartyName: "EUR Vendor"},
				{AccountExternalID: "acct-gbp", ExternalID: "t-gbp-1", BookingDate: now, AmountMinor: -800, Currency: "GBP", CounterpartyName: "GBP Vendor"},
				{AccountExternalID: "acct-usd", ExternalID: "t-usd-1", BookingDate: now, AmountMinor: -500, Currency: "USD", CounterpartyName: "USD Vendor"},
			},
		},
	}

	reg := NewRegistry()
	reg.Register(stub)
	svc := NewSyncService(st, vault, reg, nil)

	postSyncHits := map[string]int{}
	svc.SetPostSyncHook(func(_ context.Context, wsID string) error {
		postSyncHits[wsID]++
		return nil
	})

	if _, err := svc.SyncConnection(ctx, ws1.ID, conn.ID); err != nil {
		t.Fatalf("initial sync: %v", err)
	}
	accts1, _ := st.ListAccounts(ctx, ws1.ID)
	if len(accts1) != 3 {
		t.Fatalf("expected 3 accounts in ws1, got %d", len(accts1))
	}

	// Move 1st account to ws2 -> connection must NOT be cloned!
	if _, err := st.MoveAccountToWorkspace(ctx, ws1.ID, accts1[0].ID, ws2.ID, reencrypt, false); err != nil {
		t.Fatalf("move acct 1: %v", err)
	}
	c1, _ := st.ListConnections(ctx, ws1.ID)
	c2, _ := st.ListConnections(ctx, ws2.ID)
	if len(c1) != 1 || len(c2) != 0 {
		t.Fatalf("expected 1 conn in ws1 and 0 in ws2 (no clone), got ws1=%d ws2=%d", len(c1), len(c2))
	}

	// Sync while accounts are split across ws1 and ws2 -> zero duplicates, both workspaces synced & postSync triggered!
	stub.res.Transactions = append(stub.res.Transactions, TransactionSnapshot{
		AccountExternalID: accts1[0].ExternalID,
		ExternalID:        "t-new-in-ws2",
		BookingDate:       now,
		AmountMinor:       -3300,
		Currency:          accts1[0].Currency,
		CounterpartyName:  "New Split Vendor",
	})
	postSyncHits = map[string]int{}
	if _, err := svc.SyncConnection(ctx, ws1.ID, conn.ID); err != nil {
		t.Fatalf("split sync: %v", err)
	}
	allAccts, _ := st.ListAllAccountsForUser(ctx, u.ID)
	if len(allAccts) != 3 {
		t.Fatalf("expected exactly 3 accounts total after split sync (no duplicates), got %d", len(allAccts))
	}
	if postSyncHits[ws1.ID] == 0 || postSyncHits[ws2.ID] == 0 {
		t.Fatalf("expected postSync on both workspaces, got %+v", postSyncHits)
	}
	ws2Txs, _ := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: ws2.ID})
	if len(ws2Txs) != 2 {
		t.Fatalf("expected 2 transactions in ws2 for moved account, got %d", len(ws2Txs))
	}

	// Move split account back to ws1 -> must work even though connection lives in ws1!
	if _, err := st.MoveAccountToWorkspace(ctx, ws2.ID, accts1[0].ID, ws1.ID, reencrypt, false); err != nil {
		t.Fatalf("move back to ws1: %v", err)
	}

	// Now move ALL 3 accounts one-by-one from ws1 -> ws2.
	for _, a := range accts1 {
		if _, err := st.MoveAccountToWorkspace(ctx, ws1.ID, a.ID, ws2.ID, reencrypt, false); err != nil {
			t.Fatalf("move account %s to ws2: %v", a.ExternalID, err)
		}
	}

	// Verify: 0 connections in ws1, exactly 1 connection in ws2, 3 accounts in ws2, and sync in ws2 succeeds (AAD re-encrypted)!
	c1, _ = st.ListConnections(ctx, ws1.ID)
	c2, _ = st.ListConnections(ctx, ws2.ID)
	if len(c1) != 0 || len(c2) != 1 {
		t.Fatalf("expected 0 conns in ws1 and 1 in ws2 after moving all accounts, got ws1=%d ws2=%d", len(c1), len(c2))
	}
	if _, err := svc.SyncConnection(ctx, ws2.ID, conn.ID); err != nil {
		t.Fatalf("sync after relocating connection to ws2 (AAD check): %v", err)
	}
	allAccts, _ = st.ListAllAccountsForUser(ctx, u.ID)
	if len(allAccts) != 3 {
		t.Fatalf("expected 3 accounts total after full relocation + sync, got %d", len(allAccts))
	}
}
