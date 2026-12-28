package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

func TestRebindQuery(t *testing.T) {
	q := "SELECT * FROM transactions WHERE workspace_id = ? AND remittance_info <> 'what?' AND amount_minor < ?"
	gotPG := RebindQuery("postgres", q)
	wantPG := "SELECT * FROM transactions WHERE workspace_id = $1 AND remittance_info <> 'what?' AND amount_minor < $2"
	if gotPG != wantPG {
		t.Fatalf("RebindQuery(postgres) = %q, want %q", gotPG, wantPG)
	}
	gotSQLite := RebindQuery("sqlite", q)
	if gotSQLite != q {
		t.Fatalf("RebindQuery(sqlite) unexpectedly altered query: %q", gotSQLite)
	}
}

func TestStoreSQLiteParity(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "omerta_test.db")
	st, err := Open(ctx, "sqlite", dbPath)
	if err != nil {
		t.Fatalf("Open sqlite: %v", err)
	}
	defer st.Close()

	// Verify WAL journal mode is enabled.
	var mode string
	if err := st.DB().QueryRowContext(ctx, "PRAGMA journal_mode;").Scan(&mode); err != nil {
		t.Fatalf("check journal_mode: %v", err)
	}
	if strings.ToLower(mode) != "wal" {
		t.Fatalf("expected WAL journal_mode, got %q", mode)
	}

	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate 1: %v", err)
	}
	// Migrations must be idempotent.
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate 2 (idempotent): %v", err)
	}

	runRepositoryParitySuite(t, st)
	runMembersParitySuite(t, st)
	runMoveParitySuite(t, st)
	runViewsParitySuite(t, st)
	runViewTransfersParitySuite(t, st)
	runMetadataParitySuite(t, st)
	runCategorySourceParitySuite(t, st)
	runAIFunctionsParitySuite(t, st)
}

func TestStorePostgresParity(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("OMERTA_TEST_POSTGRES_DSN"))
	if dsn == "" {
		t.Skip("OMERTA_TEST_POSTGRES_DSN not set; skipping live PostgreSQL integration parity test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	st, err := Open(ctx, "postgres", dsn)
	if err != nil {
		t.Skipf("PostgreSQL test instance unreachable (%v); skipping live PostgreSQL parity test", err)
	}
	defer st.Close()

	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Postgres Migrate: %v", err)
	}

	// Clean tables for isolated parity run.
	for _, tbl := range []string{
		"ai_suggestions", "view_transfer_decisions", "combined_view_sources", "combined_views", "invite_accounts", "invites", "account_shares",
		"holdings", "securities", "budgets", "notification_deliveries", "notification_channels",
		"enable_banking_apps", "oauth_states", "sync_runs", "api_tokens", "audit_events", "device_pairings", "devices", "rules", "transactions", "contracts",
		"categories", "accounts", "persons", "connections", "workspace_members",
		"workspaces", "sessions", "users", "fx_rates", "instance_metadata",
	} {
		if _, err := st.DB().ExecContext(ctx, "DELETE FROM "+tbl); err != nil {
			t.Fatalf("clean table %s: %v", tbl, err)
		}
	}

	runRepositoryParitySuite(t, st)
	runMembersParitySuite(t, st)
	runMoveParitySuite(t, st)
	runViewsParitySuite(t, st)
	runViewTransfersParitySuite(t, st)
	runMetadataParitySuite(t, st)
	runCategorySourceParitySuite(t, st)
	runAIFunctionsParitySuite(t, st)
}

func runRepositoryParitySuite(t *testing.T, st *Store) {
	t.Helper()
	ctx := context.Background()

	// 1. Users & Sessions
	user := &domain.User{
		Email:        "alice@example.test",
		PasswordHash: "argon2id$dummyhash",
		Role:         "admin",
	}
	if err := st.CreateUser(ctx, user); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	gotUser, err := st.GetUserByEmail(ctx, "ALICE@example.test")
	if err != nil || gotUser.ID != user.ID {
		t.Fatalf("GetUserByEmail: got=%v err=%v", gotUser, err)
	}

	// Per-user UI preferences: empty document first, then upsert twice.
	if prefs, err := st.GetUserPreferences(ctx, user.ID); err != nil || prefs != "{}" {
		t.Fatalf("GetUserPreferences empty: got=%q err=%v", prefs, err)
	}
	for _, doc := range []string{`{"sidebar":"rail"}`, `{"analytics.period":3}`} {
		if err := st.SetUserPreferences(ctx, user.ID, doc); err != nil {
			t.Fatalf("SetUserPreferences: %v", err)
		}
		if prefs, err := st.GetUserPreferences(ctx, user.ID); err != nil || prefs != doc {
			t.Fatalf("GetUserPreferences: got=%q want=%q err=%v", prefs, doc, err)
		}
	}
	sess := &domain.Session{
		UserID:    user.ID,
		TokenHash: "sha256-session-hash-1",
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}
	if err := st.CreateSession(ctx, sess); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if _, err := st.GetSessionByHash(ctx, sess.TokenHash); err != nil {
		t.Fatalf("GetSessionByHash: %v", err)
	}

	// 2. Workspaces & Isolation
	wsPersonal := &domain.Workspace{Name: "Personal", DefaultCurrency: "EUR"}
	wsBusiness := &domain.Workspace{Name: "Business", DefaultCurrency: "EUR"}
	if err := st.CreateWorkspace(ctx, wsPersonal, user.ID); err != nil {
		t.Fatalf("CreateWorkspace personal: %v", err)
	}
	if err := st.CreateWorkspace(ctx, wsBusiness, user.ID); err != nil {
		t.Fatalf("CreateWorkspace business: %v", err)
	}
	workspaces, err := st.ListWorkspacesForUser(ctx, user.ID)
	if err != nil || len(workspaces) != 2 {
		t.Fatalf("ListWorkspacesForUser: len=%d err=%v", len(workspaces), err)
	}

	if err := st.SeedDefaultCategories(ctx, wsPersonal.ID); err != nil {
		t.Fatalf("SeedDefaultCategories: %v", err)
	}
	cats, err := st.ListCategories(ctx, wsPersonal.ID)
	if err != nil || len(cats) < 5 {
		t.Fatalf("ListCategories: len=%d err=%v", len(cats), err)
	}

	// 3. Connections & Accounts
	exp := time.Now().UTC().Add(90 * 24 * time.Hour)
	conn := &domain.Connection{
		WorkspaceID:      wsPersonal.ID,
		Provider:         "enable_banking",
		Name:             "Demo Bank",
		Status:           "active",
		ConsentExpiresAt: &exp,
		EncryptedConfig:  "v1:encryptedblob",
	}
	if err := st.CreateConnection(ctx, conn); err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	// Cross-workspace lookup must fail.
	if _, err := st.GetConnection(ctx, wsBusiness.ID, conn.ID); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound for cross-workspace connection access, got %v", err)
	}

	now := time.Now().UTC()
	acct := &domain.Account{
		WorkspaceID:      wsPersonal.ID,
		ConnectionID:     conn.ID,
		ExternalID:       "ext-acct-1",
		Name:             "Main Checking",
		IBANMasked:       "DE89 **** **** **** 3000",
		IBANHash:         "hmac-hash-1",
		AccountType:      "checking",
		Currency:         "EUR",
		BalanceMinor:     250050,
		BalanceUpdatedAt: &now,
	}
	if err := st.UpsertAccount(ctx, acct); err != nil {
		t.Fatalf("UpsertAccount insert: %v", err)
	}
	acct.BalanceMinor = 260075
	if err := st.UpsertAccount(ctx, acct); err != nil {
		t.Fatalf("UpsertAccount update: %v", err)
	}
	accts, err := st.ListAccounts(ctx, wsPersonal.ID)
	if err != nil || len(accts) != 1 || accts[0].BalanceMinor != 260075 {
		t.Fatalf("ListAccounts after upsert: %+v err=%v", accts, err)
	}

	// 4. Transactions & Idempotent Dedup
	tx1 := &domain.Transaction{
		WorkspaceID:      wsPersonal.ID,
		AccountID:        acct.ID,
		ExternalID:       "ext-tx-1",
		DedupHash:        "dedup-hash-001",
		BookingDate:      now.AddDate(0, 0, -2),
		AmountMinor:      -1499,
		Currency:         "EUR",
		CounterpartyName: "Example Stream Co",
		RemittanceInfo:   "Monthly subscription",
		Status:           "booked",
	}
	created, err := st.UpsertTransaction(ctx, tx1)
	if err != nil || !created {
		t.Fatalf("UpsertTransaction insert: created=%v err=%v", created, err)
	}
	created2, err := st.UpsertTransaction(ctx, tx1)
	if err != nil || created2 {
		t.Fatalf("UpsertTransaction idempotent update: created=%v err=%v", created2, err)
	}

	txList, err := st.ListTransactions(ctx, domain.TransactionFilter{
		WorkspaceID: wsPersonal.ID,
		Search:      "stream",
	})
	if err != nil || len(txList) != 1 || txList[0].AmountMinor != -1499 {
		t.Fatalf("ListTransactions search: %+v err=%v", txList, err)
	}
	// Cross-workspace isolation on transactions.
	bizTx, err := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: wsBusiness.ID})
	if err != nil || len(bizTx) != 0 {
		t.Fatalf("expected 0 transactions in Business workspace, got %d err=%v", len(bizTx), err)
	}

	// 5. Rules
	rule := &domain.Rule{
		WorkspaceID:     wsPersonal.ID,
		Name:            "Streaming Rule",
		Priority:        10,
		Enabled:         true,
		MatchConditions: json.RawMessage(`{"counterparty_contains":"stream"}`),
		Actions:         json.RawMessage(`{"rename_counterparty":"Stream Plus"}`),
	}
	if err := st.CreateRule(ctx, rule); err != nil {
		t.Fatalf("CreateRule: %v", err)
	}
	rules, err := st.ListRules(ctx, wsPersonal.ID)
	if err != nil || len(rules) != 1 {
		t.Fatalf("ListRules: %+v err=%v", rules, err)
	}

	// 6. Contracts
	due := now.AddDate(0, 1, 0)
	prev := int64(1299)
	contract := &domain.Contract{
		WorkspaceID:         wsPersonal.ID,
		Name:                "Stream Plus",
		ProviderName:        "Example Stream Co",
		AmountMinor:         1499,
		PreviousAmountMinor: &prev,
		Currency:            "EUR",
		Interval:            "monthly",
		IntervalDays:        30,
		NextDueDate:         &due,
		ConfidenceScore:     92,
		DetectionSource:     "heuristic",
		Status:              "active",
	}
	if err := st.CreateContract(ctx, contract); err != nil {
		t.Fatalf("CreateContract: %v", err)
	}
	contracts, err := st.ListContracts(ctx, wsPersonal.ID)
	if err != nil || len(contracts) != 1 || contracts[0].AmountMinor != 1499 {
		t.Fatalf("ListContracts: %+v err=%v", contracts, err)
	}

	// 7. API Tokens
	tok := &domain.APIToken{
		UserID:      user.ID,
		WorkspaceID: wsPersonal.ID,
		Name:        "MCP Read-Only",
		TokenHash:   "sha256-token-hash-1",
		TokenPrefix: "omrt_abcd",
		Scopes:      []string{"read:accounts", "read:transactions", "read:analytics"},
		PIIMode:     "strict",
	}
	if err := st.CreateAPIToken(ctx, tok); err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}
	gotTok, err := st.GetAPITokenByHash(ctx, tok.TokenHash)
	if err != nil || len(gotTok.Scopes) != 3 || gotTok.PIIMode != "strict" {
		t.Fatalf("GetAPITokenByHash: %+v err=%v", gotTok, err)
	}
	if err := st.RevokeAPIToken(ctx, wsPersonal.ID, tok.ID); err != nil {
		t.Fatalf("RevokeAPIToken: %v", err)
	}
	revokedTok, err := st.GetAPITokenByHash(ctx, tok.TokenHash)
	if err != nil || revokedTok.RevokedAt == nil {
		t.Fatalf("expected RevokedAt to be set, got %+v err=%v", revokedTok, err)
	}

	// 8. Sync Runs
	run := &domain.SyncRun{ConnectionID: conn.ID, Status: "running"}
	if err := st.CreateSyncRun(ctx, run); err != nil {
		t.Fatalf("CreateSyncRun: %v", err)
	}
	run.Status = "success"
	run.TransactionsAdded = 1
	if err := st.FinishSyncRun(ctx, run); err != nil {
		t.Fatalf("FinishSyncRun: %v", err)
	}
	runs, err := st.ListSyncRuns(ctx, conn.ID, 10)
	if err != nil || len(runs) != 1 || runs[0].TransactionsAdded != 1 || runs[0].FinishedAt == nil {
		t.Fatalf("ListSyncRuns: %+v err=%v", runs, err)
	}

	// 9. Ephemeral Single-Use OAuth States
	validState := &domain.OAuthState{
		State:        "oauth-state-valid-1",
		WorkspaceID:  wsPersonal.ID,
		ConnectionID: conn.ID,
		ExpiresAt:    now.Add(15 * time.Minute),
	}
	if err := st.CreateOAuthState(ctx, validState); err != nil {
		t.Fatalf("CreateOAuthState valid: %v", err)
	}
	gotState, err := st.GetOAuthState(ctx, validState.State)
	if err != nil || gotState.WorkspaceID != wsPersonal.ID || gotState.ConnectionID != conn.ID {
		t.Fatalf("GetOAuthState: %+v err=%v", gotState, err)
	}
	consumed, err := st.ConsumeOAuthState(ctx, validState.State, now)
	if err != nil || consumed.ConnectionID != conn.ID {
		t.Fatalf("ConsumeOAuthState first use: %+v err=%v", consumed, err)
	}
	if _, err := st.ConsumeOAuthState(ctx, validState.State, now); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound on replayed OAuth state, got %v", err)
	}

	expiredState := &domain.OAuthState{
		State:        "oauth-state-expired-1",
		WorkspaceID:  wsPersonal.ID,
		ConnectionID: conn.ID,
		ExpiresAt:    now.Add(-1 * time.Minute),
	}
	if err := st.CreateOAuthState(ctx, expiredState); err != nil {
		t.Fatalf("CreateOAuthState expired: %v", err)
	}
	if _, err := st.ConsumeOAuthState(ctx, expiredState.State, now); err != ErrOAuthStateExpired {
		t.Fatalf("expected ErrOAuthStateExpired, got %v", err)
	}
	if _, err := st.GetOAuthState(ctx, expiredState.State); err != ErrNotFound {
		t.Fatalf("expected expired OAuth state to be purged on consumption, got %v", err)
	}

	staleState := &domain.OAuthState{
		State:        "oauth-state-stale-1",
		WorkspaceID:  wsPersonal.ID,
		ConnectionID: conn.ID,
		ExpiresAt:    now.Add(-5 * time.Minute),
	}
	if err := st.CreateOAuthState(ctx, staleState); err != nil {
		t.Fatalf("CreateOAuthState stale: %v", err)
	}
	if err := st.DeleteExpiredOAuthStates(ctx, now); err != nil {
		t.Fatalf("DeleteExpiredOAuthStates: %v", err)
	}
	if _, err := st.GetOAuthState(ctx, staleState.State); err != ErrNotFound {
		t.Fatalf("expected stale OAuth state to be deleted, got %v", err)
	}

	// 10. Phase 2: Workspace Kind Update, Persons, Attribution & Filtering
	wsBusiness.Kind = "business"
	wsBusiness.Name = "Consulting GmbH"
	if err := st.UpdateWorkspace(ctx, wsBusiness); err != nil {
		t.Fatalf("UpdateWorkspace: %v", err)
	}
	gotBiz, err := st.GetWorkspace(ctx, wsBusiness.ID)
	if err != nil || gotBiz.Kind != "business" || gotBiz.Name != "Consulting GmbH" {
		t.Fatalf("GetWorkspace after update: %+v err=%v", gotBiz, err)
	}

	personA := &domain.Person{WorkspaceID: wsPersonal.ID, Name: "Alex", Color: "#51dba4", IsShared: false}
	personShared := &domain.Person{WorkspaceID: wsPersonal.ID, Name: "Household", Color: "#d4ae61", IsShared: true}
	if err := st.CreatePerson(ctx, personA); err != nil {
		t.Fatalf("CreatePerson Alex: %v", err)
	}
	if err := st.CreatePerson(ctx, personShared); err != nil {
		t.Fatalf("CreatePerson Household: %v", err)
	}
	persons, err := st.ListPersons(ctx, wsPersonal.ID)
	if err != nil || len(persons) != 2 {
		t.Fatalf("ListPersons: len=%d err=%v", len(persons), err)
	}
	if err := st.UpdateAccountMetadata(ctx, wsPersonal.ID, acct.ID, AccountPatch{PersonID: &personA.ID}); err != nil {
		t.Fatalf("UpdateAccountMetadata person: %v", err)
	}
	filteredAccts, err := st.ListAccountsFiltered(ctx, wsPersonal.ID, personA.ID)
	if err != nil || len(filteredAccts) != 1 || filteredAccts[0].PersonID == nil || *filteredAccts[0].PersonID != personA.ID {
		t.Fatalf("ListAccountsFiltered: %+v err=%v", filteredAccts, err)
	}
	// Transactions inherit account person_id in filter.
	txByPerson, err := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: wsPersonal.ID, PersonID: personA.ID})
	if err != nil || len(txByPerson) != 1 {
		t.Fatalf("ListTransactions inherited person filter: len=%d err=%v", len(txByPerson), err)
	}
	totalByPerson, err := st.CountTransactions(ctx, domain.TransactionFilter{WorkspaceID: wsPersonal.ID, PersonID: personA.ID})
	if err != nil || totalByPerson != 1 {
		t.Fatalf("CountTransactions by person: total=%d err=%v", totalByPerson, err)
	}

	// 11. Phase 2: Enable Banking Reusable App Credentials
	ebApp := &domain.EnableBankingApp{
		WorkspaceID:         wsPersonal.ID,
		Name:                "Primary EU App",
		AppID:               "eb-app-uuid-1",
		CertificatePEM:      "-----BEGIN CERTIFICATE-----\nDEMO\n-----END CERTIFICATE-----",
		EncryptedPrivateKey: "v1:encrypted-private-key",
		RedirectURL:         "https://omerta.example.test/api/v1/connections/enable-banking/callback",
	}
	if err := st.CreateEnableBankingApp(ctx, ebApp); err != nil {
		t.Fatalf("CreateEnableBankingApp: %v", err)
	}
	apps, err := st.ListEnableBankingApps(ctx, wsPersonal.ID)
	if err != nil || len(apps) != 1 || !apps[0].HasPrivateKey {
		t.Fatalf("ListEnableBankingApps: %+v err=%v", apps, err)
	}
	ebApp.Name = "Primary EU App Updated"
	if err := st.UpdateEnableBankingApp(ctx, ebApp); err != nil {
		t.Fatalf("UpdateEnableBankingApp: %v", err)
	}

	// 12. Phase 2: Account Merge (IBAN match + overlap deduplication)
	impConn := &domain.Connection{
		WorkspaceID: wsPersonal.ID,
		Provider:    "manual_import",
		Name:        "Historical Import",
		Status:      "active",
	}
	if err := st.CreateConnection(ctx, impConn); err != nil {
		t.Fatalf("CreateConnection import: %v", err)
	}
	impAcct := &domain.Account{
		WorkspaceID:  wsPersonal.ID,
		ConnectionID: impConn.ID,
		ExternalID:   "imp-acct-1",
		Name:         "Imported Checking",
		IBANMasked:   "DE89 **** **** **** 3000",
		IBANHash:     "hmac-hash-1", // same IBANHash as live acct
		AccountType:  "checking",
		Currency:     "EUR",
		BalanceMinor: 100000,
	}
	if err := st.UpsertAccount(ctx, impAcct); err != nil {
		t.Fatalf("UpsertAccount import: %v", err)
	}
	// Overlapping tx (same date, amount, counterparty as tx1) + unique historical tx.
	_, _ = st.UpsertTransaction(ctx, &domain.Transaction{
		WorkspaceID:      wsPersonal.ID,
		AccountID:        impAcct.ID,
		DedupHash:        "imp-dedup-overlap",
		BookingDate:      now.AddDate(0, 0, -2),
		AmountMinor:      -1499,
		Currency:         "EUR",
		CounterpartyName: "Example Stream Co",
		RemittanceInfo:   "Imported overlap",
		Status:           "booked",
	})
	_, _ = st.UpsertTransaction(ctx, &domain.Transaction{
		WorkspaceID:      wsPersonal.ID,
		AccountID:        impAcct.ID,
		DedupHash:        "imp-dedup-hist",
		BookingDate:      now.AddDate(0, -3, 0),
		AmountMinor:      -8500,
		Currency:         "EUR",
		CounterpartyName: "Historic Utility",
		RemittanceInfo:   "Older bill",
		Status:           "booked",
	})
	suggestions, err := st.ListAccountMergeSuggestions(ctx, wsPersonal.ID)
	if err != nil || len(suggestions) != 1 || suggestions[0].SourceAccount.ID != impAcct.ID || suggestions[0].TargetAccount.ID != acct.ID {
		t.Fatalf("ListAccountMergeSuggestions: %+v err=%v", suggestions, err)
	}
	dryRes, err := st.MergeAccounts(ctx, wsPersonal.ID, impAcct.ID, acct.ID, true)
	if err != nil || !dryRes.DryRun || dryRes.TransactionsMoved != 1 || dryRes.TransactionsDeduplicated != 1 || dryRes.SourceDeleted {
		t.Fatalf("MergeAccounts dry-run: %+v err=%v", dryRes, err)
	}
	mergeRes, err := st.MergeAccounts(ctx, wsPersonal.ID, impAcct.ID, acct.ID, false)
	if err != nil || mergeRes.TransactionsMoved != 1 || mergeRes.TransactionsDeduplicated != 1 || mergeRes.SourceDeleted {
		t.Fatalf("MergeAccounts execute: %+v err=%v", mergeRes, err)
	}
	// Merging links: the source stays stored, but is listed only under its primary.
	linkedSrc, err := st.GetAccount(ctx, wsPersonal.ID, impAcct.ID)
	if err != nil || linkedSrc.LinkedAccountID == nil || *linkedSrc.LinkedAccountID != acct.ID {
		t.Fatalf("expected the source linked into the target, got %+v err=%v", linkedSrc, err)
	}
	listed, err := st.ListAccounts(ctx, wsPersonal.ID)
	if err != nil {
		t.Fatalf("ListAccounts: %v", err)
	}
	for _, a := range listed {
		if a.ID == impAcct.ID {
			t.Fatalf("linked source must not be listed")
		}
		if a.ID == acct.ID && (len(a.LinkedSources) != 1 || a.LinkedSources[0].HiddenDuplicates != 1) {
			t.Fatalf("expected one linked source with one hidden duplicate, got %+v", a.LinkedSources)
		}
	}
	mergedTxs, err := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: wsPersonal.ID, AccountID: acct.ID})
	if err != nil || len(mergedTxs) != 2 {
		t.Fatalf("expected 2 deduplicated transactions on target account, got %d err=%v", len(mergedTxs), err)
	}
	for _, mt := range mergedTxs {
		if mt.AccountID != acct.ID {
			t.Fatalf("linked bookings must show under the primary account, got %s", mt.AccountID)
		}
	}
	if n, err := st.CountTransactions(ctx, domain.TransactionFilter{WorkspaceID: wsPersonal.ID, AccountID: acct.ID}); err != nil || n != 2 {
		t.Fatalf("CountTransactions must skip hidden duplicates: %d err=%v", n, err)
	}
	// Live target balance must remain intact.
	reloadedTarget, err := st.GetAccount(ctx, wsPersonal.ID, acct.ID)
	if err != nil || reloadedTarget.BalanceMinor != 260075 {
		t.Fatalf("expected live target balance 260075 preserved, got %+v err=%v", reloadedTarget, err)
	}
	// Unlinking splits the accounts again, brings the hidden copy back and stays split.
	if err := st.UnlinkAccount(ctx, wsPersonal.ID, impAcct.ID); err != nil {
		t.Fatalf("UnlinkAccount: %v", err)
	}
	if all, err := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: wsPersonal.ID}); err != nil || len(all) != 3 {
		t.Fatalf("expected 3 visible bookings after unlinking, got %d err=%v", len(all), err)
	}
	if err := st.RefreshLinks(ctx, wsPersonal.ID); err != nil {
		t.Fatalf("RefreshLinks: %v", err)
	}
	if again, _ := st.GetAccount(ctx, wsPersonal.ID, impAcct.ID); again.LinkedAccountID != nil {
		t.Fatalf("a split link must not be restored automatically")
	}
	if sug, _ := st.ListAccountMergeSuggestions(ctx, wsPersonal.ID); len(sug) != 0 {
		t.Fatalf("a split link must not be suggested again, got %d", len(sug))
	}
	// Delete the import again so the move test below sees the live account alone.
	if err := st.DeleteConnection(ctx, wsPersonal.ID, impConn.ID); err != nil {
		t.Fatalf("DeleteConnection import: %v", err)
	}

	// 13. Phase 2: Move Connection Between Workspaces with AAD Re-Encryption
	reencCalled := false
	_, err = st.MoveConnectionToWorkspace(ctx, wsPersonal.ID, conn.ID, wsBusiness.ID, func(ct, oldAAD, newAAD string) (string, error) {
		reencCalled = true
		if !strings.Contains(oldAAD, wsPersonal.ID) || !strings.Contains(newAAD, wsBusiness.ID) {
			t.Fatalf("unexpected AAD transition: %q -> %q", oldAAD, newAAD)
		}
		return "reencrypted:" + newAAD, nil
	}, false)
	if err != nil || !reencCalled {
		t.Fatalf("MoveConnectionToWorkspace: err=%v reencCalled=%v", err, reencCalled)
	}
	movedConn, err := st.GetConnection(ctx, wsBusiness.ID, conn.ID)
	if err != nil || !strings.Contains(movedConn.EncryptedConfig, wsBusiness.ID) {
		t.Fatalf("moved connection check failed: %+v err=%v", movedConn, err)
	}
	bizAccts, err := st.ListAccounts(ctx, wsBusiness.ID)
	if err != nil || len(bizAccts) != 1 || bizAccts[0].PersonID != nil {
		t.Fatalf("expected moved account in business workspace with cleared person_id, got %+v err=%v", bizAccts, err)
	}
	bizMovedTxs, err := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: wsBusiness.ID})
	if err != nil || len(bizMovedTxs) != 1 {
		t.Fatalf("expected 1 moved transaction in business workspace, got %d err=%v", len(bizMovedTxs), err)
	}

	// 14. Phase 2.5: Multi-Workspace API Tokens, Notification Channels, Budgets, Securities & Holdings
	mwTok := &domain.APIToken{
		UserID:        user.ID,
		WorkspaceID:   wsPersonal.ID,
		WorkspaceIDs:  []string{wsPersonal.ID, wsBusiness.ID},
		AllWorkspaces: false,
		Name:          "Multi-WS MCP",
		TokenHash:     "sha256-multiws-token-hash",
		TokenPrefix:   "omrt_multi",
		Scopes:        []string{"read:accounts", "read:analytics"},
		PIIMode:       "strict",
	}
	if err := st.CreateAPIToken(ctx, mwTok); err != nil {
		t.Fatalf("CreateAPIToken multi-ws: %v", err)
	}
	gotMW, err := st.GetAPITokenByHash(ctx, mwTok.TokenHash)
	if err != nil || len(gotMW.WorkspaceIDs) != 2 || gotMW.AllWorkspaces {
		t.Fatalf("GetAPITokenByHash multi-ws: %+v err=%v", gotMW, err)
	}
	allAccts, err := st.ListAllAccountsForUser(ctx, user.ID)
	if err != nil || len(allAccts) != 1 {
		t.Fatalf("ListAllAccountsForUser: len=%d err=%v", len(allAccts), err)
	}

	ch := &domain.NotificationChannel{
		UserID:          user.ID,
		Name:            "Ntfy Alerts",
		Preset:          "ntfy",
		EncryptedConfig: "v1:enc-webhook",
		Events:          []string{"consent_expiring", "price_increase"},
		Enabled:         true,
	}
	if err := st.CreateNotificationChannel(ctx, ch); err != nil {
		t.Fatalf("CreateNotificationChannel: %v", err)
	}
	if err := st.RecordNotificationDelivery(ctx, &domain.NotificationDelivery{
		ChannelID: ch.ID,
		DedupKey:  "consent:conn-1:14d",
		EventType: "consent_expiring",
		Status:    "sent",
	}); err != nil {
		t.Fatalf("RecordNotificationDelivery: %v", err)
	}
	hasDel, err := st.HasNotificationDelivery(ctx, ch.ID, "consent:conn-1:14d")
	if err != nil || !hasDel {
		t.Fatalf("HasNotificationDelivery: has=%v err=%v", hasDel, err)
	}

	budget := &domain.Budget{
		WorkspaceID:       wsPersonal.ID,
		CategoryID:        cats[0].ID,
		Period:            "monthly",
		LimitMinor:        50000,
		Currency:          "EUR",
		AlertThresholdPct: 80,
	}
	if err := st.CreateBudget(ctx, budget); err != nil {
		t.Fatalf("CreateBudget: %v", err)
	}
	budgets, err := st.ListBudgets(ctx, wsPersonal.ID, "")
	if err != nil || len(budgets) != 1 || budgets[0].LimitMinor != 50000 {
		t.Fatalf("ListBudgets: %+v err=%v", budgets, err)
	}

	sec := &domain.Security{
		WorkspaceID:    wsPersonal.ID,
		ISIN:           "IE00B4L5Y983",
		Ticker:         "EUNL",
		Name:           "Synthetic World ETF",
		AssetClass:     "etf",
		Currency:       "EUR",
		LastPriceMinor: 10000,
	}
	if err := st.UpsertSecurity(ctx, sec); err != nil {
		t.Fatalf("UpsertSecurity: %v", err)
	}
	hold := &domain.Holding{
		WorkspaceID:      wsPersonal.ID,
		SecurityID:       sec.ID,
		QuantityMicros:   12_500_000, // 12.5 shares
		AvgCostMinor:     8000,       // 80.00 EUR -> cost basis 1000.00 EUR
		MarketValueMinor: 125000,     // 1250.00 EUR -> +250.00 EUR (+25.00% = 2500 bps)
		Currency:         "EUR",
		Source:           "manual",
	}
	if err := st.UpsertHoldingBySecurity(ctx, hold); err != nil {
		t.Fatalf("UpsertHoldingBySecurity: %v", err)
	}
	details, err := st.ListHoldingDetails(ctx, wsPersonal.ID, "")
	if err != nil || len(details) != 1 || details[0].CostBasisMinor != 100000 || details[0].UnrealizedGainMinor != 25000 || details[0].UnrealizedGainBps != 2500 {
		t.Fatalf("ListHoldingDetails: %+v err=%v", details, err)
	}

	runDeviceParitySuite(t, st, user.ID)
	runAccountLabelParitySuite(t, st, wsBusiness.ID)
	presWS := &domain.Workspace{Name: "Presentation", DefaultCurrency: "EUR"}
	if err := st.CreateWorkspace(context.Background(), presWS, user.ID); err != nil {
		t.Fatalf("CreateWorkspace presentation: %v", err)
	}
	runAccountPresentationParitySuite(t, st, presWS.ID)
}

func runMetadataParitySuite(t *testing.T, st *Store) {
	t.Helper()
	ctx := context.Background()
	for _, v := range []string{"one", "two"} {
		if err := st.SetMetadata(ctx, "parity", v); err != nil {
			t.Fatal(err)
		}
		if got, err := st.GetMetadata(ctx, "parity"); err != nil || got != v {
			t.Fatalf("metadata = %q, %v", got, err)
		}
	}
	for range 2 { // removing a missing key is no error
		if err := st.DeleteMetadata(ctx, "parity"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.GetMetadata(ctx, "parity"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("metadata still there: %v", err)
	}
}
