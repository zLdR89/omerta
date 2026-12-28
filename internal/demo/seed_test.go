package demo_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/ai"
	"github.com/zLdR89/omerta/internal/api"
	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/connector/enablebanking"
	"github.com/zLdR89/omerta/internal/connector/fints"
	"github.com/zLdR89/omerta/internal/connector/importer"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/demo"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/intel"
	"github.com/zLdR89/omerta/internal/mcp"
	"github.com/zLdR89/omerta/internal/notify"
	"github.com/zLdR89/omerta/internal/privacy"
	"github.com/zLdR89/omerta/internal/store"
)

func openTestSQLite(t *testing.T) (*store.Store, string) {
	t.Helper()
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "omerta-demo-test.db")
	st, err := store.Open(ctx, "sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate sqlite: %v", err)
	}
	return st, dbPath
}

func TestSeedSQLiteParityAndDeterminism(t *testing.T) {
	st, dbPath := openTestSQLite(t)
	runDemoParitySuite(t, st, dbPath)
}

func TestSeedPostgresParity(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("OMERTA_TEST_POSTGRES_DSN"))
	if dsn == "" {
		t.Skip("OMERTA_TEST_POSTGRES_DSN not set; skipping PostgreSQL demo parity test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	st, err := store.Open(ctx, "postgres", dsn)
	if err != nil {
		t.Skipf("PostgreSQL unreachable (%v); skipping", err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate postgres: %v", err)
	}
	if err := st.ResetAllData(ctx); err != nil {
		t.Fatalf("clean postgres before demo parity: %v", err)
	}
	runDemoParitySuite(t, st, dsn)
}

func runDemoParitySuite(t *testing.T, st *store.Store, dbDSN string) {
	t.Helper()
	ctx := context.Background()
	vault, err := crypto.NewVault(demo.DemoMasterKey())
	if err != nil {
		t.Fatalf("new vault: %v", err)
	}

	fixedNow := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	sum1, err := demo.Seed(ctx, st, vault, demo.SeedOptions{DBDSN: dbDSN, Now: fixedNow})
	if err != nil {
		t.Fatalf("Seed #1 failed: %v", err)
	}

	// Verify idempotent SkipIfAlreadySeeded
	sumSkip, err := demo.Seed(ctx, st, vault, demo.SeedOptions{
		DBDSN:               dbDSN,
		Now:                 fixedNow,
		SkipIfAlreadySeeded: true,
	})
	if err != nil || !sumSkip.AlreadySeeded {
		t.Fatalf("expected AlreadySeeded=true, got sum=%+v err=%v", sumSkip, err)
	}

	// Verify full determinism across re-seed with identical Now
	sum2, err := demo.Seed(ctx, st, vault, demo.SeedOptions{DBDSN: dbDSN, Now: fixedNow})
	if err != nil {
		t.Fatalf("Seed #2 failed: %v", err)
	}
	if sum1.Transactions != sum2.Transactions ||
		sum1.Accounts != sum2.Accounts ||
		sum1.Contracts != sum2.Contracts ||
		sum1.PersonalWorkspaceID != sum2.PersonalWorkspaceID ||
		sum1.BusinessWorkspaceID != sum2.BusinessWorkspaceID {
		t.Fatalf("non-deterministic seed output: sum1=%+v sum2=%+v", sum1, sum2)
	}

	// Verify Workspaces
	workspaces, err := st.ListWorkspacesForUser(ctx, demo.DemoUserID())
	if err != nil || len(workspaces) != 2 {
		t.Fatalf("expected 2 workspaces, got %d (err=%v)", len(workspaces), err)
	}

	// Verify Persons (3 in Personal)
	persons, err := st.ListPersons(ctx, sum1.PersonalWorkspaceID)
	if err != nil || len(persons) != 3 {
		t.Fatalf("expected 3 persons, got %d (err=%v)", len(persons), err)
	}

	// Verify Connections (4 in Personal, C24 consent expiring in 11 days, ING FinTS has zero PIN)
	conns, err := st.ListConnections(ctx, sum1.PersonalWorkspaceID)
	if err != nil || len(conns) != 4 {
		t.Fatalf("expected 4 personal connections, got %d (err=%v)", len(conns), err)
	}
	var foundC24, foundING, foundXLSX bool
	for _, c := range conns {
		switch c.Name {
		case "C24 Bank":
			foundC24 = true
			if c.ConsentExpiresAt == nil {
				t.Fatalf("C24 Bank missing ConsentExpiresAt")
			}
			days := int(c.ConsentExpiresAt.UTC().Sub(time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)).Hours() / 24)
			if days != 11 {
				t.Fatalf("expected C24 Bank consent expiry in 11 days, got %d", days)
			}
		case "ING (DE)":
			foundING = true
			if c.Provider != "fints" {
				t.Fatalf("expected ING provider=fints, got %s", c.Provider)
			}
			plain, decErr := vault.DecryptString(c.EncryptedConfig, connector.ConnectionAAD(sum1.PersonalWorkspaceID, c.ID))
			if decErr != nil {
				t.Fatalf("decrypt ING config: %v", decErr)
			}
			if strings.Contains(strings.ToLower(plain), `"pin"`) {
				t.Fatalf("FinTS config must never store PIN")
			}
		case "Finanzguru Historical Import":
			foundXLSX = true
		}
	}
	if !foundC24 || !foundING || !foundXLSX {
		t.Fatalf("missing expected personal connections: c24=%v ing=%v xlsx=%v", foundC24, foundING, foundXLSX)
	}

	// Verify Accounts (5 personal incl. a wallet: the import is linked into its live account; 4 business incl. USD and GBP pockets)
	pAccts, err := st.ListAccounts(ctx, sum1.PersonalWorkspaceID)
	if err != nil || len(pAccts) != 5 {
		t.Fatalf("expected 5 personal accounts, got %d (err=%v)", len(pAccts), err)
	}
	bAccts, err := st.ListAccounts(ctx, sum1.BusinessWorkspaceID)
	if err != nil || len(bAccts) != 4 {
		t.Fatalf("expected 4 business accounts, got %d (err=%v)", len(bAccts), err)
	}
	hasUSD := false
	for _, a := range bAccts {
		if a.Currency == "USD" {
			hasUSD = true
		}
	}
	if !hasUSD {
		t.Fatalf("expected USD multi-currency account in Nordic Studio UG")
	}

	// Accounts carry a display bank; currency pockets sharing an IBAN are no merge candidates.
	for _, wsID := range []string{sum1.PersonalWorkspaceID, sum1.BusinessWorkspaceID} {
		accts, err := st.ListAccounts(ctx, wsID)
		if err != nil {
			t.Fatalf("list accounts: %v", err)
		}
		for _, a := range accts {
			if a.BankName == "" || (a.Product == "" && a.AccountType != "wallet") {
				t.Fatalf("demo account %q lacks bank/product: %+v", a.Name, a)
			}
		}
	}
	if bizSug, err := st.ListAccountMergeSuggestions(ctx, sum1.BusinessWorkspaceID); err != nil || len(bizSug) != 0 {
		t.Fatalf("currency pockets must not be merge candidates: %d (err=%v)", len(bizSug), err)
	}

	// The historical import is linked into its live account at seed time: no suggestion
	// remains, the account list shows the live account once with the import as source, and
	// the 5 overlapping bookings are hidden (40 stay visible).
	if suggestions, err := st.ListAccountMergeSuggestions(ctx, sum1.PersonalWorkspaceID); err != nil || len(suggestions) != 0 {
		t.Fatalf("expected no merge suggestion after auto-linking, got %d (err=%v)", len(suggestions), err)
	}
	pAccts, err = st.ListAccounts(ctx, sum1.PersonalWorkspaceID)
	if err != nil {
		t.Fatalf("list personal accounts: %v", err)
	}
	// Startup re-derives account types: the pocket set by hand stays an everyday account and
	// the wallet carries the catalog's brand mark.
	if n, err := st.BackfillAccountTypes(ctx); err != nil || n != 0 {
		t.Fatalf("demo account types must be final: n=%d err=%v", n, err)
	}
	walletOK := false
	for _, a := range pAccts {
		walletOK = walletOK || (a.AccountType == "wallet" && a.BankLogo == "/api/v1/merchant-logos/paypal.svg")
	}
	if !walletOK {
		t.Fatalf("expected a wallet with a brand mark")
	}
	var giro *domain.Account
	for i := range pAccts {
		if pAccts[i].Name == "C24 Giro (XLSX Import)" {
			t.Fatalf("linked import must not be listed on its own")
		}
		if pAccts[i].Name == "C24 Smart Giro" {
			giro = &pAccts[i]
		}
	}
	if giro == nil || len(giro.LinkedSources) != 1 || giro.LinkedSources[0].Name != "C24 Giro (XLSX Import)" ||
		giro.LinkedSources[0].TransactionCount != 45 || giro.LinkedSources[0].HiddenDuplicates != 5 {
		t.Fatalf("expected the import linked into C24 Smart Giro with 5 of 45 hidden, got %+v", giro)
	}
	bAccts, err = st.ListAccounts(ctx, sum1.BusinessWorkspaceID)
	if err != nil {
		t.Fatalf("list business accounts: %v", err)
	}
	pockets := 0
	for _, a := range bAccts {
		if a.CurrencyParentID != nil {
			pockets++
		}
	}
	if pockets != 2 {
		t.Fatalf("expected the USD and GBP pockets grouped under the EUR account, got %d", pockets)
	}

	// Verify Transactions counts (~340+ total, 12 uncategorized, internal transfers present)
	pTxs, err := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: sum1.PersonalWorkspaceID, Unlimited: true})
	if err != nil {
		t.Fatalf("list personal txs: %v", err)
	}
	bTxs, err := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: sum1.BusinessWorkspaceID, Unlimited: true})
	if err != nil {
		t.Fatalf("list business txs: %v", err)
	}
	totalTxs := len(pTxs) + len(bTxs)
	if totalTxs < 320 {
		t.Fatalf("expected >= 320 total transactions, got %d", totalTxs)
	}
	uncatCount := 0
	transferCount := 0
	linkedContractTxCount := 0
	for _, tx := range pTxs {
		if tx.CategoryID == nil {
			uncatCount++
		}
		if tx.IsInternalTransfer {
			transferCount++
		}
		if tx.ContractID != nil && *tx.ContractID != "" {
			linkedContractTxCount++
		}
	}
	if uncatCount != 12 {
		t.Fatalf("expected exactly 12 uncategorized transactions, got %d", uncatCount)
	}
	if transferCount < 20 {
		t.Fatalf("expected >= 20 internal transfer entries, got %d", transferCount)
	}
	if linkedContractTxCount < 45 {
		t.Fatalf("expected >= 45 contract-linked transactions, got %d", linkedContractTxCount)
	}

	// Verify Contracts (9 Personal + 3 Business = 12) + 2 Price-Increase Alerts + 12-day Cancellation Deadline
	pContracts, err := st.ListContracts(ctx, sum1.PersonalWorkspaceID)
	if err != nil || len(pContracts) != 13 {
		t.Fatalf("expected 13 personal contracts, got %d (err=%v)", len(pContracts), err)
	}
	kinds := map[string]domain.Contract{}
	for _, c := range pContracts {
		kinds[c.ProviderName] = c
	}
	if kinds["Helios Software Systems GmbH"].Kind != domain.ContractKindIncome || kinds["Rundfunk Beitragsservice"].Interval != "quarterly" ||
		!intel.ContractLapsed(kinds["IronWorks Gym"], time.Now().UTC()) || intel.ContractLapsed(kinds["Nordhaus Immobilien GmbH"], time.Now().UTC()) {
		t.Fatalf("demo should show income, a quarterly fee and one ended contract: %+v", kinds)
	}
	bContracts, err := st.ListContracts(ctx, sum1.BusinessWorkspaceID)
	if err != nil || len(bContracts) != 3 {
		t.Fatalf("expected 3 business contracts, got %d (err=%v)", len(bContracts), err)
	}
	alerts := intel.DetectPriceIncreasesFromContracts(sum1.PersonalWorkspaceID, pContracts, pTxs)
	if len(alerts) != 2 {
		t.Fatalf("expected 2 price increase alerts, got %d: %+v", len(alerts), alerts)
	}
	foundCancel12d := false
	for _, c := range pContracts {
		if c.Name == "FitPulse Studio" && c.RenewalDate != nil {
			deadline := c.RenewalDate.UTC().AddDate(0, 0, -c.CancellationNoticeDays)
			daysLeft := int(deadline.Sub(time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)).Hours() / 24)
			if daysLeft == 12 {
				foundCancel12d = true
			}
		}
	}
	if !foundCancel12d {
		t.Fatalf("expected FitPulse Studio cancellation deadline in 12 days")
	}

	// Verify 5 Category Budgets (ok, warning, exceeded)
	budgets, err := st.ListBudgets(ctx, sum1.PersonalWorkspaceID, "")
	if err != nil || len(budgets) != 5 {
		t.Fatalf("expected 5 budgets, got %d (err=%v)", len(budgets), err)
	}
	pCats, _ := st.ListCategories(ctx, sum1.PersonalWorkspaceID)
	statuses := intel.ComputeBudgetStatuses(budgets, pCats, pAccts, pTxs, fixedNow)
	statusByCat := map[string]intel.BudgetStatus{}
	for _, bs := range statuses {
		statusByCat[bs.CategoryName] = bs
	}
	expectedBudgets := map[string]struct {
		status string
		pct    int
	}{
		"Groceries":     {"ok", 72},
		"Dining":        {"warning", 88},
		"Shopping":      {"exceeded", 112},
		"Transport":     {"ok", 54},
		"Subscriptions": {"warning", 95},
	}
	for name, exp := range expectedBudgets {
		got, ok := statusByCat[name]
		if !ok {
			t.Fatalf("missing budget status for %s", name)
		}
		if got.Status != exp.status || got.PercentUsed != exp.pct {
			t.Fatalf("budget %s: got status=%s pct=%d%%, want status=%s pct=%d%%",
				name, got.Status, got.PercentUsed, exp.status, exp.pct)
		}
	}

	// Verify 5 Portfolio Holdings (exact int64 math + visual P&L contrast)
	holdings, err := st.ListHoldingDetails(ctx, sum1.PersonalWorkspaceID, "")
	if err != nil || len(holdings) != 5 {
		t.Fatalf("expected 5 holdings, got %d (err=%v)", len(holdings), err)
	}
	posCount, negCount := 0, 0
	for _, h := range holdings {
		if h.UnrealizedGainMinor > 0 {
			posCount++
		} else if h.UnrealizedGainMinor < 0 {
			negCount++
		}
	}
	if posCount != 4 || negCount != 1 {
		t.Fatalf("expected 4 positive + 1 negative P&L holdings, got pos=%d neg=%d", posCount, negCount)
	}

	// Verify Global Tokens (2) & Notification Channels (2) + Deliveries (3 + 2)
	tokens, err := st.ListAPITokensForUser(ctx, demo.DemoUserID())
	if err != nil || len(tokens) != 2 {
		t.Fatalf("expected 2 API/MCP tokens, got %d (err=%v)", len(tokens), err)
	}
	channels, err := st.ListNotificationChannelsForUser(ctx, demo.DemoUserID())
	if err != nil || len(channels) != 2 {
		t.Fatalf("expected 2 notification channels, got %d (err=%v)", len(channels), err)
	}
	totalDelivs := 0
	for _, ch := range channels {
		ds, err := st.ListNotificationDeliveries(ctx, ch.ID, 20)
		if err != nil {
			t.Fatalf("list deliveries: %v", err)
		}
		totalDelivs += len(ds)
	}
	if totalDelivs != 5 {
		t.Fatalf("expected 5 total notification deliveries (3+2), got %d", totalDelivs)
	}

	// Verify paired showcase device + audit trail (ADR-0009 parity); the demo device token
	// authenticates but can never be elevated (no biometric key).
	devices, err := st.ListDevicesForUser(ctx, demo.DemoUserID())
	if err != nil || len(devices) != 1 || devices[0].HasBiometricKey || devices[0].Platform != "ios" {
		t.Fatalf("expected 1 showcase device without biometric key, got %+v (err=%v)", devices, err)
	}
	if sum1.Devices != 1 || sum1.AuditEvents != 5 {
		t.Fatalf("unexpected device/audit summary: %+v", sum1)
	}
	if dev, err := st.GetDeviceByTokenHash(ctx, auth.HashToken(demo.DemoDeviceToken())); err != nil || dev.ID != devices[0].ID {
		t.Fatalf("demo device token lookup failed: %v", err)
	}
	audit, err := st.ListAuditEvents(ctx, demo.DemoUserID(), 50)
	if err != nil || len(audit) != 5 || audit[0].Action != "device.renamed" {
		t.Fatalf("expected 5 audit events newest-first, got %+v (err=%v)", audit, err)
	}

	// Verify the other people of the demo (ADR-0012): an editor, a viewer, one open invite and
	// one read-only account share, none of whom can sign in.
	members, err := st.ListMembers(ctx, sum1.PersonalWorkspaceID)
	if err != nil || len(members) != 3 || members[0].UserID != demo.DemoUserID() || members[0].PersonID == nil ||
		members[1].Name != "Sam" || members[1].Role != domain.RoleEditor || members[2].Role != domain.RoleViewer {
		t.Fatalf("unexpected demo members %+v (err=%v)", members, err)
	}
	if invites, err := st.ListOpenInvites(ctx, sum1.PersonalWorkspaceID, fixedNow); err != nil || len(invites) != 1 {
		t.Fatalf("expected 1 open invite, got %+v (err=%v)", invites, err)
	}
	shared, err := st.ListSharedEntries(ctx, demo.DemoUserID())
	if err != nil || len(shared) != 1 || shared[0].SharedBy != "Sam" || shared[0].Access != domain.AccessView ||
		len(shared[0].AccountIDs) != 1 || shared[0].AccountIDs[0] != demo.DemoSharedAccountID() {
		t.Fatalf("unexpected demo share %+v (err=%v)", shared, err)
	}
	// Verify the saved combined view (ADR-0013). It never opens on its own, and what moves
	// between its sources counts as an ordinary booking in each workspace.
	views, err := st.ListCombinedViews(ctx, demo.DemoUserID())
	if err != nil || len(views) != 1 || views[0].ID != demo.DemoCombinedViewID() || views[0].Start || len(views[0].SourceIDs) != 3 {
		t.Fatalf("unexpected demo views %+v (err=%v)", views, err)
	}
	shares := 0
	for _, tx := range pTxs {
		if tx.CounterpartyName == "Sam" && tx.AmountMinor == -25000 && !tx.IsInternalTransfer {
			shares++
		}
	}
	if shares != 6 {
		t.Fatalf("expected 6 monthly shares for the travel fund, got %d", shares)
	}
	for _, email := range []string{"sam@omerta.local", "robin@omerta.local"} {
		if _, _, err := auth.NewService(st, false, time.Hour).Login(ctx, email, demo.DemoPassword); !errors.Is(err, auth.ErrInvalidCreds) {
			t.Fatalf("nobody may sign in as %s: %v", email, err)
		}
	}

	// Verify cached synthetic ECB FX rates (ADR-0001 parity)
	fxRates, err := st.ListFXRates(ctx)
	if err != nil || len(fxRates) < 5 {
		t.Fatalf("expected >= 5 seeded demo FX rates, got %d (err=%v)", len(fxRates), err)
	}

	// Verify budgets still hit exact targets even on the 1st of a month!
	firstOfMonth := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	if _, err := demo.Seed(ctx, st, vault, demo.SeedOptions{DBDSN: dbDSN, Now: firstOfMonth}); err != nil {
		t.Fatalf("Seed on 1st of month failed: %v", err)
	}
	pTxs1, _ := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: sum1.PersonalWorkspaceID, Unlimited: true})
	budgets1, _ := st.ListBudgets(ctx, sum1.PersonalWorkspaceID, "")
	pCats1, _ := st.ListCategories(ctx, sum1.PersonalWorkspaceID)
	pAccts1, _ := st.ListAccounts(ctx, sum1.PersonalWorkspaceID)
	for _, bs := range intel.ComputeBudgetStatuses(budgets1, pCats1, pAccts1, pTxs1, firstOfMonth) {
		exp := expectedBudgets[bs.CategoryName]
		if bs.Status != exp.status || bs.PercentUsed != exp.pct {
			t.Fatalf("1st-of-month budget %s: got %s (%d%%), want %s (%d%%)",
				bs.CategoryName, bs.Status, bs.PercentUsed, exp.status, exp.pct)
		}
	}
}

func TestSafetyGuardRefusesNonDemoAndProtectedPaths(t *testing.T) {
	ctx := context.Background()
	st, dbPath := openTestSQLite(t)
	vault, _ := crypto.NewVault(demo.DemoMasterKey())

	// Populate as a normal non-demo database.
	authSvc := auth.NewService(st, false, time.Hour)
	if _, _, err := authSvc.Register(ctx, "real-owner@example.test", "StrongPassw0rd!", "Main", "EUR"); err != nil {
		t.Fatalf("register real user: %v", err)
	}

	// 1. Must refuse without --force-reset
	_, err := demo.Seed(ctx, st, vault, demo.SeedOptions{DBDSN: dbPath, ForceReset: false})
	if !errors.Is(err, demo.ErrNonDemoDatabase) {
		t.Fatalf("expected ErrNonDemoDatabase, got %v", err)
	}
	// Verify real user is untouched.
	if _, err := st.GetUserByEmail(ctx, "real-owner@example.test"); err != nil {
		t.Fatalf("real user should remain untouched after safety guard refusal: %v", err)
	}

	// 2. Must ALWAYS refuse protected production paths even with ForceReset=true
	for _, prodPath := range []string{"/var/lib/omerta/omerta.db", "/etc/omerta/omerta.db", "/var/lib/omerta"} {
		_, err := demo.Seed(ctx, st, vault, demo.SeedOptions{DBDSN: prodPath, ForceReset: true})
		if !errors.Is(err, demo.ErrProtectedDatabasePath) {
			t.Fatalf("expected ErrProtectedDatabasePath for %s, got %v", prodPath, err)
		}
	}

	// 3. ForceReset=true on a non-production path is permitted and marks DB as demo.
	if _, err := demo.Seed(ctx, st, vault, demo.SeedOptions{DBDSN: dbPath, ForceReset: true}); err != nil {
		t.Fatalf("expected ForceReset on temp path to succeed, got %v", err)
	}
	val, err := st.GetMetadata(ctx, demo.MetadataDemoKey)
	if err != nil || val != demo.MetadataDemoValue {
		t.Fatalf("expected demo_mode metadata=true after force reset, got %q (err=%v)", val, err)
	}
}

func TestSandboxInterceptionDemoLoginAndMCP(t *testing.T) {
	ctx := context.Background()
	st, dbPath := openTestSQLite(t)
	vault, _ := crypto.NewVault(demo.DemoMasterKey())
	summary, err := demo.Seed(ctx, st, vault, demo.SeedOptions{DBDSN: dbPath})
	if err != nil {
		t.Fatalf("seed demo: %v", err)
	}

	authSvc := auth.NewService(st, false, time.Hour)
	authSvc.SetDisableRegistration(true)

	reg := connector.NewRegistry()
	reg.Register(demo.NewSandboxConnector(enablebanking.ProviderName))
	reg.Register(demo.NewSandboxConnector(fints.ProviderName))

	notifier := notify.NewService(st, vault, &http.Client{Transport: demo.NewSandboxWebhookTransport()}, nil)
	syncSvc := connector.NewSyncService(st, vault, reg, nil)

	aiCli, err := ai.NewClient(ai.Config{
		BaseURL: "https://sandbox.omerta.local/v1",
		Model:   "omerta-demo-classifier",
		PIIMode: privacy.ModeStrict,
	}, &http.Client{Transport: demo.NewSandboxAITransport()})
	if err != nil {
		t.Fatalf("init sandbox AI: %v", err)
	}

	mcpSrv := mcp.NewServer(st, authSvc, "test")
	srv := api.NewServer(st, vault, authSvc, syncSvc, aiCli, mcpSrv, nil)
	srv.SetNotifier(notifier)
	srv.SetSystemInfo(api.SystemInfo{
		Version:       "test",
		DemoMode:      true,
		DemoSandbox:   true,
		DemoHideBadge: false,
	})
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Auth status exposes demo flags
	resp, err := http.Get(ts.URL + "/api/v1/auth/status")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/auth/status failed: resp=%v err=%v", resp, err)
	}
	var authSt map[string]bool
	_ = json.NewDecoder(resp.Body).Decode(&authSt)
	_ = resp.Body.Close()
	if !authSt["demo_mode"] || !authSt["demo_sandbox"] || authSt["demo_hide_badge"] {
		t.Fatalf("unexpected auth status: %+v", authSt)
	}

	// 2. 1-Click Demo Login sets session cookie
	loginResp, err := http.Post(ts.URL+"/api/v1/auth/demo-login", "application/json", nil)
	if err != nil || loginResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/auth/demo-login failed: resp=%v err=%v", loginResp, err)
	}
	cookies := loginResp.Cookies()
	_ = loginResp.Body.Close()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie from demo-login")
	}

	doAuthed := func(method, path string, body string) *http.Response {
		t.Helper()
		var rdr *strings.Reader
		if body != "" {
			rdr = strings.NewReader(body)
		} else {
			rdr = strings.NewReader("")
		}
		req, _ := http.NewRequest(method, ts.URL+path, rdr)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, path, err)
		}
		return r
	}

	// 3. Simulated Enable Banking Sync (Zero outbound network)
	conns, _ := st.ListConnections(ctx, summary.PersonalWorkspaceID)
	var c24ID, ingID string
	for _, c := range conns {
		if c.Provider == "enable_banking" {
			c24ID = c.ID
		}
		if c.Provider == "fints" {
			ingID = c.ID
		}
	}
	syncResp := doAuthed(http.MethodPost, "/api/v1/workspaces/"+summary.PersonalWorkspaceID+"/connections/"+c24ID+"/sync", "")
	if syncResp.StatusCode != http.StatusOK {
		t.Fatalf("simulated enable_banking sync status = %d", syncResp.StatusCode)
	}
	var syncRun domain.SyncRun
	_ = json.NewDecoder(syncResp.Body).Decode(&syncRun)
	_ = syncResp.Body.Close()
	if syncRun.TransactionsAdded != 2 {
		t.Fatalf("expected +2 simulated transactions, got %d", syncRun.TransactionsAdded)
	}

	// 4. Simulated FinTS Sync (Zero outbound network)
	fintsResp := doAuthed(http.MethodPost, "/api/v1/workspaces/"+summary.PersonalWorkspaceID+"/connections/fints/"+ingID+"/sync", `{"pin":"00000"}`)
	if fintsResp.StatusCode != http.StatusOK {
		t.Fatalf("simulated fints sync status = %d", fintsResp.StatusCode)
	}
	_ = fintsResp.Body.Close()

	// 5. Simulated Enable Banking ASPSP list & Authorize (Zero outbound network)
	aspspResp := doAuthed(http.MethodGet, "/api/v1/workspaces/"+summary.PersonalWorkspaceID+"/connections/enable-banking/aspsps?country=DE", "")
	if aspspResp.StatusCode != http.StatusOK {
		t.Fatalf("simulated ASPSPs status = %d", aspspResp.StatusCode)
	}
	_ = aspspResp.Body.Close()

	// 6. Simulated Webhook Test (Zero SSRF / Zero outbound network)
	chans, _ := st.ListNotificationChannelsForUser(ctx, demo.DemoUserID())
	whResp := doAuthed(http.MethodPost, "/api/v1/notifications/channels/"+chans[0].ID+"/test", "")
	if whResp.StatusCode != http.StatusOK {
		t.Fatalf("simulated webhook test status = %d", whResp.StatusCode)
	}
	var whBody map[string]any
	_ = json.NewDecoder(whResp.Body).Decode(&whBody)
	_ = whResp.Body.Close()
	if whBody["status"] != "sent" || whBody["simulated"] != true {
		t.Fatalf("unexpected webhook test response: %+v", whBody)
	}

	// 7. Simulated AI Batch Suggest (Zero outbound network, real PII redaction)
	aiResp := doAuthed(http.MethodPost, "/api/v1/workspaces/"+summary.PersonalWorkspaceID+"/transactions/suggest-categories", `{"limit":15}`)
	if aiResp.StatusCode != http.StatusOK {
		t.Fatalf("simulated AI batch suggest status = %d", aiResp.StatusCode)
	}
	var aiBody struct {
		Suggestions []map[string]any `json:"suggestions"`
	}
	_ = json.NewDecoder(aiResp.Body).Decode(&aiBody)
	_ = aiResp.Body.Close()
	// The syncs above already categorized the open bookings of merchants the demo knows.
	if len(aiBody.Suggestions) < 5 {
		t.Fatalf("expected >= 5 simulated AI suggestions, got %d", len(aiBody.Suggestions))
	}

	// 8. MCP list_workspaces using deterministic DemoMCPToken()
	mcpPayload := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_workspaces","arguments":{}}}`
	mcpReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/mcp", strings.NewReader(mcpPayload))
	mcpReq.Header.Set("Content-Type", "application/json")
	mcpReq.Header.Set("Authorization", "Bearer "+demo.DemoMCPToken())
	mcpResp, err := http.DefaultClient.Do(mcpReq)
	if err != nil || mcpResp.StatusCode != http.StatusOK {
		t.Fatalf("MCP list_workspaces failed: resp=%v err=%v", mcpResp, err)
	}
	var mcpRaw bytes.Buffer
	_, _ = mcpRaw.ReadFrom(mcpResp.Body)
	_ = mcpResp.Body.Close()
	if !strings.Contains(mcpRaw.String(), "Personal") || !strings.Contains(mcpRaw.String(), "Nordic Studio UG") {
		t.Fatalf("expected both workspaces in MCP response, got: %s", mcpRaw.String())
	}

	// 9. Verify demo-login is rejected when DemoMode is false
	prodSrv := api.NewServer(st, vault, authSvc, syncSvc, nil, nil, nil)
	prodSrv.SetSystemInfo(api.SystemInfo{DemoMode: false})
	prodRec := httptest.NewRecorder()
	prodSrv.Handler().ServeHTTP(prodRec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/demo-login", nil))
	if prodRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for demo-login when DemoMode=false, got %d", prodRec.Code)
	}
}

func TestAutoResetPreservesSessionsAndRestoresState(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	st, dbPath := openTestSQLite(t)
	vault, _ := crypto.NewVault(demo.DemoMasterKey())
	summary, err := demo.Seed(ctx, st, vault, demo.SeedOptions{DBDSN: dbPath})
	if err != nil {
		t.Fatalf("seed demo: %v", err)
	}

	authSvc := auth.NewService(st, false, time.Hour)
	_, cookie, err := authSvc.Login(ctx, demo.DemoEmail, demo.DemoPassword)
	if err != nil {
		t.Fatalf("demo login: %v", err)
	}

	offer, err := authSvc.CreatePairing(ctx, summary.UserID)
	if err != nil {
		t.Fatalf("create pairing: %v", err)
	}
	_, visitorDeviceToken, err := authSvc.RedeemPairing(ctx, offer.Secret, auth.DeviceRegistration{Name: "Visitor Phone", Platform: "android"})
	if err != nil {
		t.Fatalf("redeem pairing: %v", err)
	}

	// Mutate DB: add a temporary category and delete a budget.
	if err := st.CreateCategory(ctx, &domain.Category{
		WorkspaceID: summary.PersonalWorkspaceID,
		Name:        "Visitor Polluted Category",
	}); err != nil {
		t.Fatalf("create temp category: %v", err)
	}
	budgets, _ := st.ListBudgets(ctx, summary.PersonalWorkspaceID, "")
	if err := st.DeleteBudget(ctx, summary.PersonalWorkspaceID, budgets[0].ID); err != nil {
		t.Fatalf("delete budget: %v", err)
	}

	// Start auto-reset ticker with short interval and wait for reset.
	done := make(chan struct{})
	go func() {
		demo.StartAutoReset(ctx, st, vault, dbPath, 40*time.Millisecond, nil)
		close(done)
	}()

	// Generous, because the race detector on a busy machine is slow; the loop ends on success.
	deadline := time.Now().Add(30 * time.Second)
	restored := false
	for time.Now().Before(deadline) {
		_, catErr := st.GetCategoryByName(ctx, summary.PersonalWorkspaceID, "Visitor Polluted Category")
		curBudgets, _ := st.ListBudgets(ctx, summary.PersonalWorkspaceID, "")
		if errors.Is(catErr, store.ErrNotFound) && len(curBudgets) == 5 {
			restored = true
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	cancel()
	<-done

	if !restored {
		t.Fatalf("auto-reset did not restore pristine demo state in time")
	}

	// Active browser session cookie must STILL authenticate cleanly after reset!
	if _, err := authSvc.AuthenticateSession(context.Background(), cookie.Value); err != nil {
		t.Fatalf("expected active demo session to survive auto-reset, got err=%v", err)
	}
	// A visitor-paired mobile device must survive the reset too.
	if _, err := authSvc.AuthenticateBearerToken(context.Background(), visitorDeviceToken); err != nil {
		t.Fatalf("expected paired demo device to survive auto-reset, got err=%v", err)
	}
}

func TestWebhookSinkHandlerRedactsAuth(t *testing.T) {
	var buf bytes.Buffer
	h := demo.NewWebhookSinkHandler(&buf)
	req := httptest.NewRequest(http.MethodPost, "/ha", strings.NewReader(`{"title":"Budget exceeded","message":"Shopping 112%"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer super-secret-token")
	req.Header.Set("Title", "Omerta Test")
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}
	printed := buf.String()
	if strings.Contains(printed, "super-secret-token") {
		t.Fatalf("webhook sink leaked Authorization header")
	}
	if !strings.Contains(printed, "[REDACTED]") || !strings.Contains(printed, "Budget exceeded") {
		t.Fatalf("unexpected sink output:\n%s", printed)
	}
}

func TestSampleDemoCSVFilesParseCleanly(t *testing.T) {
	bankCSV, err := os.Open(filepath.Join("..", "..", "docs", "demo", "sample-bank.csv"))
	if err != nil {
		t.Fatalf("open sample-bank.csv: %v", err)
	}
	defer bankCSV.Close()
	bankRes, err := importer.ParseCSV(bankCSV, importer.CSVOptions{AccountName: "Demo CSV Import", DefaultCurrency: "EUR"})
	if err != nil {
		t.Fatalf("parse sample-bank.csv: %v", err)
	}
	if len(bankRes.Transactions) < 10 {
		t.Fatalf("expected >= 10 transactions in sample-bank.csv, got %d", len(bankRes.Transactions))
	}

	portCSV, err := os.Open(filepath.Join("..", "..", "docs", "demo", "sample-portfolio.csv"))
	if err != nil {
		t.Fatalf("open sample-portfolio.csv: %v", err)
	}
	defer portCSV.Close()
	rows, err := importer.ParsePortfolioCSV(portCSV, "EUR")
	if err != nil {
		t.Fatalf("parse sample-portfolio.csv: %v", err)
	}
	if len(rows) != 5 {
		t.Fatalf("expected 5 positions in sample-portfolio.csv, got %d", len(rows))
	}

	obpFile, err := os.Open(filepath.Join("..", "..", "docs", "demo", "sample-openbankpay.json"))
	if err != nil {
		t.Fatalf("open sample-openbankpay.json: %v", err)
	}
	defer obpFile.Close()
	obpRes, err := importer.ParseOpenbankPayJSON(obpFile, importer.OpenbankPayOptions{})
	if err != nil {
		t.Fatalf("parse sample-openbankpay.json: %v", err)
	}
	if !obpRes.BalanceFound || obpRes.BalanceMinor != -21940 || len(obpRes.SyncResult.Transactions) != 4 {
		t.Fatalf("unexpected sample-openbankpay.json result: %+v", obpRes)
	}
}

func TestDemoResetClearsNonIBANIdentityAccounts(t *testing.T) {
	ctx := context.Background()
	st, dsn := openTestSQLite(t)
	vault, err := crypto.NewVault([]byte("01234567890123456789012345678901"))
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	sum, err := demo.Seed(ctx, st, vault, demo.SeedOptions{DBDSN: dsn})
	if err != nil {
		t.Fatalf("demo.Seed: %v", err)
	}
	conn := &domain.Connection{
		WorkspaceID: sum.PersonalWorkspaceID,
		Provider:    enablebanking.ProviderName,
		Name:        "PayPal",
		Status:      "active",
	}
	if err := st.CreateConnection(ctx, conn); err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	pp := &domain.Account{
		WorkspaceID:  sum.PersonalWorkspaceID,
		ConnectionID: conn.ID,
		ExternalID:   "demo-pp-uid",
		Name:         "demo@omerta.local",
		IdentityHash: vault.HashIdentity("email", "demo@omerta.local"),
		AccountType:  "cash",
		Currency:     "EUR",
	}
	if err := st.UpsertAccount(ctx, pp); err != nil {
		t.Fatalf("UpsertAccount: %v", err)
	}
	if err := st.ResetAllData(ctx); err != nil {
		t.Fatalf("ResetAllData: %v", err)
	}
	empty, err := st.IsEmptyDatabase(ctx)
	if err != nil || !empty {
		t.Fatalf("expected empty DB after ResetAllData, empty=%v err=%v", empty, err)
	}
}
