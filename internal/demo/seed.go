package demo

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zLdR89/omerta/internal/auth"
	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/intel"
	"github.com/zLdR89/omerta/internal/notify"
	"github.com/zLdR89/omerta/internal/store"
)

const (
	// DemoEmail is the synthetic local login email for the isolated demo environment.
	DemoEmail = "demo@omerta.local"
	// DemoPassword is the synthetic local password for the isolated demo environment.
	DemoPassword = "omerta-demo-2026" // #nosec G101 -- documented synthetic demo login password
	// DemoSeed fixes the deterministic PRNG sequence for repeatable demo fixtures.
	DemoSeed int64 = 20260401

	// DefaultDemoDBPath is the default isolated SQLite path for demo commands.
	DefaultDemoDBPath = "./demo-data/omerta-demo.db"
	// DefaultDemoAddr is the default local bind address for `omerta demo`.
	DefaultDemoAddr = "127.0.0.1:8081"
	// DefaultWebhookSinkAddr is the default local bind address for `omerta demo-webhook-sink`.
	DefaultWebhookSinkAddr = "127.0.0.1:8099"

	MetadataDemoKey     = "demo_mode"
	MetadataDemoValue   = "true"
	MetadataSeededAtKey = "demo_seeded_at"

	// Synthetic well-known German test IBAN (allowlisted in .gitleaks.toml).
	demoPrimaryIBAN = "DE89370400440532013000"
)

var (
	// ErrNonDemoDatabase is returned when refusing to overwrite a database lacking the demo marker.
	ErrNonDemoDatabase = errors.New("refusing to overwrite a non-demo database without --force-reset")
	// ErrProtectedDatabasePath is returned when targeting a protected production database path.
	ErrProtectedDatabasePath = errors.New("refusing to run demo seeder against a protected production path")

	demoNamespaceUUID = uuid.MustParse("9b2f5a10-4b78-4f88-9c3c-7f1f89c54d26")
)

// DemoMasterKey returns a deterministic 32-byte AES-256 master key strictly for isolated demo usage.
func DemoMasterKey() []byte {
	sum := sha256.Sum256([]byte("omerta-isolated-demo-master-key-v1"))
	out := make([]byte, 32)
	copy(out, sum[:])
	return out
}

// DemoMCPToken returns the deterministic read-only global MCP bearer token seeded in demo mode.
func DemoMCPToken() string {
	sum := sha256.Sum256([]byte("omerta-demo-global-mcp-token-v1"))
	return "omrt_" + hex.EncodeToString(sum[:20])
}

// DemoBudgetScriptToken returns the deterministic single-workspace API token seeded in demo mode.
func DemoBudgetScriptToken() string {
	sum := sha256.Sum256([]byte("omerta-demo-personal-script-token-v1"))
	return "omrt_" + hex.EncodeToString(sum[:20])
}

// DemoUserID returns the deterministic UUID of the demo user.
func DemoUserID() string {
	return demoID("user:" + DemoEmail)
}

func demoID(key string) string {
	return uuid.NewSHA1(demoNamespaceUUID, []byte(key)).String()
}

// SeedOptions configures deterministic demo seeding and safety guard behavior.
type SeedOptions struct {
	DBDSN               string
	ForceReset          bool
	SkipIfAlreadySeeded bool
	PreserveSessions    bool
	Now                 time.Time
}

// SeedSummary reports counts created by Seed.
type SeedSummary struct {
	AlreadySeeded       bool
	UserID              string
	PersonalWorkspaceID string
	BusinessWorkspaceID string
	Connections         int
	Accounts            int
	Transactions        int
	Contracts           int
	Budgets             int
	Holdings            int
	Tokens              int
	NotificationChans   int
	Deliveries          int
	Devices             int
	AuditEvents         int
	MCPToken            string
}

// IsProtectedPath returns true for known production database locations that demo mode must never touch.
func IsProtectedPath(dsn string) bool {
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" || strings.Contains(trimmed, ":memory:") {
		return false
	}
	raw := strings.TrimPrefix(trimmed, "file:")
	if idx := strings.IndexByte(raw, '?'); idx >= 0 {
		raw = raw[:idx]
	}
	cleaned := filepath.ToSlash(filepath.Clean(raw))
	protectedPrefixes := []string{
		"/var/lib/omerta",
		"/etc/omerta",
	}
	for _, p := range protectedPrefixes {
		if cleaned == p || strings.HasPrefix(cleaned, p+"/") {
			return true
		}
	}
	return false
}

// CheckSafetyGuard verifies that seeding/resetting the target database is safe.
// It always refuses protected production paths, and refuses non-empty non-demo DBs unless forceReset is true.
func CheckSafetyGuard(ctx context.Context, st *store.Store, dbDSN string, forceReset bool) (isDemoDB bool, isEmpty bool, err error) {
	if IsProtectedPath(dbDSN) {
		return false, false, fmt.Errorf("%w (%s)", ErrProtectedDatabasePath, dbDSN)
	}
	val, metaErr := st.GetMetadata(ctx, MetadataDemoKey)
	if metaErr == nil && val == MetadataDemoValue {
		isDemoDB = true
	} else if metaErr != nil && !errors.Is(metaErr, store.ErrNotFound) {
		return false, false, fmt.Errorf("check demo metadata: %w", metaErr)
	}

	isEmpty, err = st.IsEmptyDatabase(ctx)
	if err != nil {
		return false, false, fmt.Errorf("inspect database emptiness: %w", err)
	}

	if !isEmpty && !isDemoDB && !forceReset {
		return false, false, ErrNonDemoDatabase
	}
	return isDemoDB, isEmpty, nil
}

// Seed populates a 100% synthetic, deterministic demo dataset anchored relative to opts.Now (default: today UTC).
// Strictly integer minor units and micro-shares (zero floating-point arithmetic).
func Seed(ctx context.Context, st *store.Store, vault *crypto.Vault, opts SeedOptions) (*SeedSummary, error) {
	if st == nil {
		return nil, errors.New("store is required")
	}
	if vault == nil {
		var err error
		vault, err = crypto.NewVault(DemoMasterKey())
		if err != nil {
			return nil, err
		}
	}

	now := opts.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, time.UTC)

	isDemoDB, isEmpty, err := CheckSafetyGuard(ctx, st, opts.DBDSN, opts.ForceReset)
	if err != nil {
		return nil, err
	}

	if isDemoDB && !isEmpty && opts.SkipIfAlreadySeeded && !opts.ForceReset {
		return &SeedSummary{
			AlreadySeeded:       true,
			UserID:              DemoUserID(),
			PersonalWorkspaceID: demoID("ws:personal"),
			BusinessWorkspaceID: demoID("ws:business"),
			MCPToken:            DemoMCPToken(),
		}, nil
	}

	var preservedSessions []store.SessionSnapshot
	var preservedDevices []domain.Device
	if opts.PreserveSessions && isDemoDB {
		preservedSessions, _ = st.ListActiveSessionsForUser(ctx, DemoUserID(), now)
		// Keep visitor-paired mobile app devices alive across scheduled resets (ADR-0009);
		// the seeded showcase device is recreated below.
		if devs, err := st.ListDevicesForUser(ctx, DemoUserID()); err == nil {
			for _, d := range devs {
				if d.ID != demoID("device:showcase-phone") {
					d.ElevatedUntil, d.ChallengeHash, d.ChallengeExpiresAt = nil, "", nil
					preservedDevices = append(preservedDevices, d)
				}
			}
		}
	}

	if !isEmpty {
		if err := st.ResetAllData(ctx); err != nil {
			return nil, fmt.Errorf("reset demo database: %w", err)
		}
	}

	// Mark immediately as a demo database.
	if err := st.SetMetadata(ctx, MetadataDemoKey, MetadataDemoValue); err != nil {
		return nil, fmt.Errorf("set demo marker: %w", err)
	}
	if err := st.SetMetadata(ctx, MetadataSeededAtKey, today.Format(time.RFC3339)); err != nil {
		return nil, fmt.Errorf("set demo seeded_at: %w", err)
	}

	rng := rand.New(rand.NewSource(DemoSeed)) // #nosec G404 -- deterministic non-crypto PRNG for synthetic demo fixtures only
	summary := &SeedSummary{
		UserID:              DemoUserID(),
		PersonalWorkspaceID: demoID("ws:personal"),
		BusinessWorkspaceID: demoID("ws:business"),
		MCPToken:            DemoMCPToken(),
	}

	// 1. Demo User (Argon2id hashed)
	pwHash, err := auth.HashPassword(DemoPassword)
	if err != nil {
		return nil, fmt.Errorf("hash demo password: %w", err)
	}
	demoUser := &domain.User{
		ID:           summary.UserID,
		Email:        DemoEmail,
		PasswordHash: pwHash,
		Role:         "admin",
		DisplayName:  "Alex",
		CreatedAt:    today.AddDate(0, -12, 0),
	}
	if err := st.CreateUser(ctx, demoUser); err != nil {
		return nil, fmt.Errorf("create demo user: %w", err)
	}

	for _, snap := range preservedSessions {
		_ = st.RestoreSessionSnapshot(ctx, snap)
	}
	for i := range preservedDevices {
		_ = st.CreateDevice(ctx, &preservedDevices[i])
	}

	// 2. Workspace 1 — Personal (EUR)
	wsPersonal := &domain.Workspace{
		ID:              summary.PersonalWorkspaceID,
		Name:            "Personal",
		Kind:            "personal",
		DefaultCurrency: "EUR",
		CreatedAt:       today.AddDate(0, -12, 0),
	}
	if err := st.CreateWorkspace(ctx, wsPersonal, demoUser.ID); err != nil {
		return nil, fmt.Errorf("create personal workspace: %w", err)
	}
	personalCats, err := seedWorkspaceCategories(ctx, st, wsPersonal.ID, today)
	if err != nil {
		return nil, err
	}

	// Persons (3)
	alex := &domain.Person{ID: demoID("person:alex"), WorkspaceID: wsPersonal.ID, Name: "Alex", Color: "#10b981", IsShared: false, CreatedAt: today.AddDate(0, -12, 0)}
	sam := &domain.Person{ID: demoID("person:sam"), WorkspaceID: wsPersonal.ID, Name: "Sam", Color: "#3b82f6", IsShared: false, CreatedAt: today.AddDate(0, -12, 0)}
	household := &domain.Person{ID: demoID("person:household"), WorkspaceID: wsPersonal.ID, Name: "Household", ShortName: "HH", Color: "#f59e0b", IsShared: true, CreatedAt: today.AddDate(0, -12, 0)}
	for _, p := range []*domain.Person{alex, sam, household} {
		if err := st.CreatePerson(ctx, p); err != nil {
			return nil, fmt.Errorf("create person %s: %w", p.Name, err)
		}
	}

	// Connections in Personal (3)
	consent11d := today.AddDate(0, 0, 11)
	lastSync2h := now.Add(-2 * time.Hour)
	lastSync3h := now.Add(-3 * time.Hour)
	lastSync14d := today.AddDate(0, 0, -14)

	connC24ID := demoID("conn:personal:c24")
	c24Cfg, err := encryptDemoJSON(vault, connector.ConnectionAAD(wsPersonal.ID, connC24ID), map[string]any{
		"demo_provider":       "enable_banking",
		"aspsp":               "C24 Bank",
		"account_external_id": "c24-smart-giro",
		"currency":            "EUR",
	})
	if err != nil {
		return nil, err
	}
	connC24 := &domain.Connection{
		ID:               connC24ID,
		WorkspaceID:      wsPersonal.ID,
		Provider:         "enable_banking",
		Name:             "C24 Bank",
		Status:           "active",
		ConsentExpiresAt: &consent11d,
		EncryptedConfig:  c24Cfg,
		HasConfig:        true,
		LastSyncAt:       &lastSync2h,
		CreatedAt:        today.AddDate(0, -6, 0),
	}

	connINGID := demoID("conn:personal:ing")
	// FinTS connection config — strictly zero PIN stored.
	ingCfg, err := encryptDemoJSON(vault, connector.ConnectionAAD(wsPersonal.ID, connINGID), map[string]any{
		"blz":                 "50010517",
		"fints_url":           "https://fints.ing.de/fints/",
		"user_id":             "demo-ing-user",
		"account_iban":        demoPrimaryIBAN,
		"account_name":        "ING Extra-Konto",
		"account_external_id": "ing-extra-konto",
		"demo_provider":       "fints",
	})
	if err != nil {
		return nil, err
	}
	connING := &domain.Connection{
		ID:              connINGID,
		WorkspaceID:     wsPersonal.ID,
		Provider:        "fints",
		Name:            "ING (DE)",
		Status:          "active",
		EncryptedConfig: ingCfg,
		HasConfig:       true,
		LastSyncAt:      &lastSync3h,
		CreatedAt:       today.AddDate(0, -6, 0),
	}

	connXLSX := &domain.Connection{
		ID:          demoID("conn:personal:xlsx"),
		WorkspaceID: wsPersonal.ID,
		Provider:    "finanzguru_xlsx",
		Name:        "Finanzguru Historical Import",
		Status:      "active",
		LastSyncAt:  &lastSync14d,
		CreatedAt:   today.AddDate(0, -5, 0),
	}

	connPayPal := &domain.Connection{
		ID:          demoID("conn:personal:paypal"),
		WorkspaceID: wsPersonal.ID,
		Provider:    "manual_import",
		Name:        "PayPal Import",
		Status:      "active",
		LastSyncAt:  &lastSync14d,
		CreatedAt:   today.AddDate(0, -5, 0),
	}

	for _, c := range []*domain.Connection{connC24, connING, connXLSX, connPayPal} {
		if err := st.CreateConnection(ctx, c); err != nil {
			return nil, fmt.Errorf("create connection %s: %w", c.Name, err)
		}
		summary.Connections++
	}

	// Seed recent successful sync runs for live bank connections.
	syncFinished2h := lastSync2h.Add(4 * time.Second)
	_ = st.CreateSyncRun(ctx, &domain.SyncRun{
		ID:                  demoID("syncrun:c24:1"),
		ConnectionID:        connC24.ID,
		StartedAt:           lastSync2h,
		FinishedAt:          &syncFinished2h,
		Status:              "success",
		TransactionsAdded:   4,
		TransactionsUpdated: 1,
	})
	syncFinished3h := lastSync3h.Add(3 * time.Second)
	_ = st.CreateSyncRun(ctx, &domain.SyncRun{
		ID:                  demoID("syncrun:ing:1"),
		ConnectionID:        connING.ID,
		StartedAt:           lastSync3h,
		FinishedAt:          &syncFinished3h,
		Status:              "success",
		TransactionsAdded:   2,
		TransactionsUpdated: 0,
	})

	// Accounts in Personal (6)
	primaryIBANHash := vault.HashIBAN(demoPrimaryIBAN)
	primaryIBANMasked := crypto.MaskIBAN(demoPrimaryIBAN)
	balUpdated := lastSync2h

	acctC24Giro := &domain.Account{
		ID:               demoID("acct:personal:c24-giro"),
		WorkspaceID:      wsPersonal.ID,
		ConnectionID:     connC24.ID,
		ExternalID:       "c24-smart-giro",
		Name:             "C24 Smart Giro",
		BankName:         "C24",
		Product:          "Smart Giro",
		IBANMasked:       primaryIBANMasked,
		IBANHash:         primaryIBANHash,
		AccountType:      "checking",
		Currency:         "EUR",
		BalanceMinor:     684250,
		BalanceUpdatedAt: &balUpdated,
		PersonID:         strPtr(alex.ID),
		CreatedAt:        today.AddDate(0, -6, 0),
	}
	acctPocket := &domain.Account{
		ID:               demoID("acct:personal:c24-pocket"),
		WorkspaceID:      wsPersonal.ID,
		ConnectionID:     connC24.ID,
		ExternalID:       "c24-household-pocket",
		Name:             "C24 Household Pocket",
		BankName:         "C24",
		Product:          "Pocket",
		IBANMasked:       "•••• 4931",
		IBANHash:         vault.HashIBAN("OMERTA-DEMO-POCKET-4931"),
		AccountType:      "checking",
		Currency:         "EUR",
		BalanceMinor:     245080,
		BalanceUpdatedAt: &balUpdated,
		PersonID:         strPtr(household.ID),
		CreatedAt:        today.AddDate(0, -6, 0),
	}
	acctINGSavings := &domain.Account{
		ID:               demoID("acct:personal:ing-extra"),
		WorkspaceID:      wsPersonal.ID,
		ConnectionID:     connING.ID,
		ExternalID:       "ing-extra-konto",
		Name:             "ING Extra-Konto",
		BankName:         "ING",
		Product:          "Extra-Konto",
		IBANMasked:       "•••• 2051",
		IBANHash:         vault.HashIBAN("OMERTA-DEMO-SAVINGS-2051"),
		AccountType:      "savings",
		Currency:         "EUR",
		BalanceMinor:     1850000,
		BalanceUpdatedAt: &lastSync3h,
		PersonID:         strPtr(alex.ID),
		CreatedAt:        today.AddDate(0, -6, 0),
	}
	acctVisa := &domain.Account{
		ID:               demoID("acct:personal:visa-everyday"),
		WorkspaceID:      wsPersonal.ID,
		ConnectionID:     connC24.ID,
		ExternalID:       "visa-everyday-card",
		Name:             "Visa Everyday Card",
		BankName:         "C24",
		Product:          "Visa Card",
		IBANMasked:       "•••• 4821",
		IBANHash:         vault.HashIBAN("OMERTA-DEMO-VISA-4821"),
		AccountType:      "card",
		Currency:         "EUR",
		BalanceMinor:     -64230,
		BalanceUpdatedAt: &balUpdated,
		PersonID:         strPtr(sam.ID),
		CreatedAt:        today.AddDate(0, -6, 0),
	}
	// Historical XLSX account with IDENTICAL IBANHash as C24 Smart Giro -> triggers auto merge suggestion!
	acctXLSX := &domain.Account{
		ID:               demoID("acct:personal:c24-xlsx"),
		WorkspaceID:      wsPersonal.ID,
		ConnectionID:     connXLSX.ID,
		ExternalID:       "finanzguru-c24-giro-hist",
		Name:             "C24 Giro (XLSX Import)",
		BankName:         "C24",
		Product:          "Smart Giro",
		IBANMasked:       primaryIBANMasked,
		IBANHash:         primaryIBANHash,
		AccountType:      "checking",
		Currency:         "EUR",
		BalanceMinor:     0,
		BalanceUpdatedAt: &lastSync14d,
		PersonID:         strPtr(alex.ID),
		CreatedAt:        today.AddDate(0, -5, 0),
	}

	// A wallet: titled by its provider and shown with the catalog's brand mark.
	acctPayPal := &domain.Account{
		ID:               demoID("acct:personal:paypal"),
		WorkspaceID:      wsPersonal.ID,
		ConnectionID:     connPayPal.ID,
		ExternalID:       "paypal-wallet",
		Name:             "PayPal",
		BankName:         "PayPal",
		AccountType:      "wallet",
		Currency:         "EUR",
		BalanceMinor:     4215,
		BalanceUpdatedAt: &lastSync14d,
		PersonID:         strPtr(alex.ID),
		CreatedAt:        today.AddDate(0, -5, 0),
	}

	for _, a := range []*domain.Account{acctC24Giro, acctPocket, acctINGSavings, acctVisa, acctXLSX, acctPayPal} {
		if err := st.UpsertAccount(ctx, a); err != nil {
			return nil, fmt.Errorf("upsert account %s: %w", a.Name, err)
		}
		summary.Accounts++
	}
	// A pocket counts as savings by default. This one pays the household bills, so its type
	// is set by hand, which later syncs and restarts keep.
	if err := st.UpdateAccountMetadata(ctx, wsPersonal.ID, acctPocket.ID, store.AccountPatch{AccountType: &acctPocket.AccountType}); err != nil {
		return nil, fmt.Errorf("set household pocket type: %w", err)
	}

	// Contracts in Personal (9)
	personalContracts, err := seedPersonalContracts(ctx, st, wsPersonal.ID, personalCats, alex.ID, sam.ID, household.ID, today)
	if err != nil {
		return nil, err
	}
	summary.Contracts += len(personalContracts)

	// Transactions in Personal (~275 over 6 months + 45 XLSX history/overlap)
	personalTxCount, err := seedPersonalTransactions(
		ctx, st, rng, wsPersonal.ID, personalCats, personalContracts,
		acctC24Giro, acctPocket, acctINGSavings, acctVisa, acctXLSX,
		alex.ID, sam.ID, household.ID, today,
	)
	if err != nil {
		return nil, err
	}
	summary.Transactions += personalTxCount

	// Category Budgets in Personal (5: ok, warning, exceeded, ok, warning)
	budgetDefs := []struct {
		key       string
		category  string
		limit     int64
		threshold int
	}{
		{"groceries", "Groceries", 60000, 80},         // 43200 spent -> 72% (ok)
		{"dining", "Dining", 25000, 80},               // 22000 spent -> 88% (warning)
		{"shopping", "Shopping", 30000, 80},           // 33600 spent -> 112% (exceeded)
		{"transport", "Transport", 20000, 80},         // 10800 spent -> 54% (ok)
		{"subscriptions", "Subscriptions", 10000, 80}, // 9500 spent  -> 95% (warning)
	}
	for _, bd := range budgetDefs {
		b := &domain.Budget{
			ID:                demoID("budget:personal:" + bd.key),
			WorkspaceID:       wsPersonal.ID,
			CategoryID:        personalCats[bd.category],
			Period:            "monthly",
			LimitMinor:        bd.limit,
			Currency:          "EUR",
			AlertThresholdPct: bd.threshold,
			CreatedAt:         today.AddDate(0, -3, 0),
		}
		if err := st.CreateBudget(ctx, b); err != nil {
			return nil, fmt.Errorf("create budget %s: %w", bd.category, err)
		}
		summary.Budgets++
	}

	// Deterministic Rules in Personal (4)
	ruleDefs := []struct {
		key      string
		name     string
		priority int
		contains string
		category string
	}{
		{"rent", "Apartment Rent Auto-Tag", 10, "Nordhaus Immobilien", "Housing"},
		{"power", "Green Electricity Utility", 20, "Nordstrom Energie", "Utilities"},
		{"fiber", "Fiber Internet Provider", 30, "Glasfaser Nord", "Telecom"},
		{"cloud", "VaultCloud Storage Plan", 40, "VaultCloud EU", "Subscriptions"},
	}
	for _, rd := range ruleDefs {
		condBytes, _ := json.Marshal(domain.RuleCondition{
			CounterpartyContains: rd.contains,
			Direction:            "debit",
		})
		actBytes, _ := json.Marshal(domain.RuleAction{
			AssignCategoryID: strPtr(personalCats[rd.category]),
		})
		if err := st.CreateRule(ctx, &domain.Rule{
			ID:              demoID("rule:personal:" + rd.key),
			WorkspaceID:     wsPersonal.ID,
			Name:            rd.name,
			Priority:        rd.priority,
			Enabled:         true,
			MatchConditions: condBytes,
			Actions:         actBytes,
			CreatedAt:       today.AddDate(0, -4, 0),
		}); err != nil {
			return nil, fmt.Errorf("create rule %s: %w", rd.name, err)
		}
	}

	// Portfolio / Depot Holdings in Personal (5 holdings, exact int64 micro-shares)
	holdingsCount, err := seedPersonalPortfolio(ctx, st, wsPersonal.ID, alex.ID, today)
	if err != nil {
		return nil, err
	}
	summary.Holdings += holdingsCount

	// 3. Workspace 2 — Nordic Studio UG (Business, EUR + USD)
	wsBusiness := &domain.Workspace{
		ID:              summary.BusinessWorkspaceID,
		Name:            "Nordic Studio UG",
		Kind:            "business",
		DefaultCurrency: "EUR",
		CreatedAt:       today.AddDate(0, -10, 0),
	}
	if err := st.CreateWorkspace(ctx, wsBusiness, demoUser.ID); err != nil {
		return nil, fmt.Errorf("create business workspace: %w", err)
	}
	bizCats, err := seedWorkspaceCategories(ctx, st, wsBusiness.ID, today)
	if err != nil {
		return nil, err
	}

	bizConns, bizAccts, bizContracts, bizTxs, err := seedBusinessWorkspace(ctx, st, vault, rng, wsBusiness.ID, bizCats, today, now)
	if err != nil {
		return nil, err
	}
	summary.Connections += bizConns
	summary.Accounts += bizAccts
	summary.Contracts += bizContracts
	summary.Transactions += bizTxs

	// 4. Global Settings Showcase — API / MCP Tokens (2)
	mcpRaw := DemoMCPToken()
	tokGlobal := &domain.APIToken{
		ID:            demoID("token:global-mcp"),
		UserID:        demoUser.ID,
		WorkspaceID:   wsPersonal.ID,
		WorkspaceIDs:  []string{wsPersonal.ID, wsBusiness.ID},
		AllWorkspaces: true,
		Name:          "Claude / Gemini Global Agent",
		TokenHash:     auth.HashToken(mcpRaw),
		TokenPrefix:   mcpRaw[:12],
		Scopes: []string{
			auth.ScopeReadAccounts,
			auth.ScopeReadTransactions,
			auth.ScopeReadContracts,
			auth.ScopeReadAnalytics,
			auth.ScopeReadRules,
		},
		PIIMode:   "strict",
		CreatedAt: today.AddDate(0, -2, 0),
	}
	scriptRaw := DemoBudgetScriptToken()
	tokPersonal := &domain.APIToken{
		ID:            demoID("token:personal-script"),
		UserID:        demoUser.ID,
		WorkspaceID:   wsPersonal.ID,
		WorkspaceIDs:  []string{},
		AllWorkspaces: false,
		Name:          "Personal Budget Script",
		TokenHash:     auth.HashToken(scriptRaw),
		TokenPrefix:   scriptRaw[:12],
		Scopes: []string{
			auth.ScopeReadAccounts,
			auth.ScopeReadTransactions,
			auth.ScopeReadAnalytics,
		},
		PIIMode:   "balanced",
		CreatedAt: today.AddDate(0, -1, 0),
	}
	for _, tok := range []*domain.APIToken{tokGlobal, tokPersonal} {
		if err := st.CreateAPIToken(ctx, tok); err != nil {
			return nil, fmt.Errorf("create demo api token %s: %w", tok.Name, err)
		}
		summary.Tokens++
	}

	// 5. Global Settings Showcase — Notification Channels (2) + Delivery Log (5)
	chCount, delivCount, err := seedDemoNotifications(ctx, st, vault, demoUser.ID, wsPersonal.ID, today)
	if err != nil {
		return nil, err
	}
	summary.NotificationChans += chCount
	summary.Deliveries += delivCount

	// 5b. Paired mobile device + security audit log showcase (ADR-0009)
	devCount, auditCount, err := seedDemoDevices(ctx, st, demoUser.ID, wsPersonal.ID, today)
	if err != nil {
		return nil, err
	}
	summary.Devices += devCount
	summary.AuditEvents += auditCount

	// 5b2. Other people: an editor, a viewer, an open invite and an account share (ADR-0012)
	if err := seedDemoSharing(ctx, st, vault, demoUser.ID, wsPersonal.ID, alex.ID, sam.ID, today); err != nil {
		return nil, err
	}

	// 5b3. A combined view and money moving between its sources (ADR-0013)
	n, err := seedDemoCombinedView(ctx, st, demoUser.ID, wsPersonal.ID, wsBusiness.ID, personalCats, bizCats, today)
	if err != nil {
		return nil, err
	}
	summary.Transactions += n

	// 5c. Generated bookings and fixed balances do not add up on their own; lift
	// balances so the history walked back from today stays plausible.
	for _, ws := range []string{wsPersonal.ID, wsBusiness.ID} {
		if err := settleDemoBalances(ctx, st, ws, today); err != nil {
			return nil, err
		}
	}

	// 6. Cached Synthetic ECB Reference FX Rates (exact int64 micro-scaled, zero floats)
	fxDate := today.Format("2006-01-02")
	demoRates := []domain.FXRate{
		{BaseCurrency: "EUR", QuoteCurrency: "USD", RateMicros: 1_085_000, Source: "ecb_demo", AsOfDate: fxDate, UpdatedAt: today},
		{BaseCurrency: "EUR", QuoteCurrency: "CHF", RateMicros: 942_000, Source: "ecb_demo", AsOfDate: fxDate, UpdatedAt: today},
		{BaseCurrency: "EUR", QuoteCurrency: "GBP", RateMicros: 845_000, Source: "ecb_demo", AsOfDate: fxDate, UpdatedAt: today},
		{BaseCurrency: "EUR", QuoteCurrency: "SEK", RateMicros: 11_420_000, Source: "ecb_demo", AsOfDate: fxDate, UpdatedAt: today},
		{BaseCurrency: "EUR", QuoteCurrency: "NOK", RateMicros: 11_680_000, Source: "ecb_demo", AsOfDate: fxDate, UpdatedAt: today},
		{BaseCurrency: "EUR", QuoteCurrency: "PLN", RateMicros: 4_280_000, Source: "ecb_demo", AsOfDate: fxDate, UpdatedAt: today},
		{BaseCurrency: "EUR", QuoteCurrency: "DKK", RateMicros: 7_458_000, Source: "ecb_demo", AsOfDate: fxDate, UpdatedAt: today},
		{BaseCurrency: "EUR", QuoteCurrency: "JPY", RateMicros: 164_200_000, Source: "ecb_demo", AsOfDate: fxDate, UpdatedAt: today},
	}
	for i := range demoRates {
		if err := st.UpsertFXRate(ctx, &demoRates[i]); err != nil {
			return nil, fmt.Errorf("seed demo FX rate %s: %w", demoRates[i].QuoteCurrency, err)
		}
	}

	// 7. Link the historical import into its live account and hide the overlap, as a real
	// import would.
	if err := st.RefreshAllLinks(ctx); err != nil {
		return nil, fmt.Errorf("link demo accounts: %w", err)
	}

	return summary, nil
}

func seedWorkspaceCategories(ctx context.Context, st *store.Store, workspaceID string, today time.Time) (map[string]string, error) {
	defaults := []struct {
		name  string
		icon  string
		color string
	}{
		{"Income", "banknote", "#16a34a"},
		{"Housing", "home", "#2563eb"},
		{"Utilities", "zap", "#eab308"},
		{"Groceries", "shopping-cart", "#22c55e"},
		{"Dining", "utensils", "#f97316"},
		{"Transport", "car", "#06b6d4"},
		{"Subscriptions", "repeat", "#8b5cf6"},
		{"Insurance", "shield", "#64748b"},
		{"Telecom", "wifi", "#0ea5e9"},
		{"Health", "heart", "#ef4444"},
		{"Shopping", "bag", "#ec4899"},
		{"Taxes & Fees", "landmark", "#78716c"},
		{"Transfer", "arrow-left-right", "#94a3b8"},
	}
	out := make(map[string]string, len(defaults))
	for _, d := range defaults {
		c := &domain.Category{
			ID:          demoID("cat:" + workspaceID + ":" + strings.ToLower(d.name)),
			WorkspaceID: workspaceID,
			Name:        d.name,
			Icon:        d.icon,
			Color:       d.color,
			IsSystem:    true,
			CreatedAt:   today.AddDate(0, -12, 0),
		}
		if err := st.CreateCategory(ctx, c); err != nil {
			return nil, fmt.Errorf("create category %s: %w", d.name, err)
		}
		out[d.name] = c.ID
	}
	return out, nil
}

func seedPersonalContracts(
	ctx context.Context,
	st *store.Store,
	wsID string,
	cats map[string]string,
	alexID, samID, householdID string,
	today time.Time,
) (map[string]*domain.Contract, error) {
	prevStream := int64(1564)             // +15.02% -> 1799
	prevFit := int64(4000)                // +12.00% -> 4480
	fitRenewal := today.AddDate(0, 0, 42) // 30d notice -> cancellation deadline in 12 days!

	defs := []struct {
		key          string
		name         string
		provider     string
		category     string
		personID     string
		amount       int64
		prevAmount   *int64
		interval     string
		intervalDays int
		nextDueDays  int
		noticeDays   int
		renewalDate  *time.Time
		confidence   int
	}{
		{"rent", "Apartment Rent", "Nordhaus Immobilien GmbH", "Housing", householdID, 135000, nil, "monthly", 30, 5, 90, nil, 99},
		{"electricity", "Green Electricity", "Nordstrom Energie AG", "Utilities", householdID, 9800, nil, "monthly", 30, 8, 30, nil, 96},
		{"fiber", "Fiber Internet 250", "Glasfaser Nord Telecom", "Telecom", householdID, 4499, nil, "monthly", 30, 11, 30, nil, 95},
		{"mobile", "Mobile Plan 5G", "Mobilfunk Plus", "Telecom", alexID, 2499, nil, "monthly", 30, 14, 30, nil, 94},
		{"cloud", "Cloud Storage 2TB", "VaultCloud EU", "Subscriptions", alexID, 999, nil, "monthly", 30, 16, 14, nil, 95},
		{"streaming", "StreamBox Ultra", "StreamBox Media", "Subscriptions", householdID, 1799, &prevStream, "monthly", 30, 9, 14, nil, 93},
		{"fitness", "FitPulse Studio", "FitPulse Fitness GmbH", "Health", samID, 4480, &prevFit, "monthly", 30, 19, 30, &fitRenewal, 94},
		{"music", "MusicWave Family", "MusicWave Audio", "Subscriptions", householdID, 1699, nil, "monthly", 30, 22, 14, nil, 92},
		{"car_ins", "Car Insurance", "Hanseatische Assekuranz", "Insurance", alexID, 64800, nil, "yearly", 365, 74, 30, nil, 91},
	}

	out := make(map[string]*domain.Contract, len(defs))
	for _, d := range defs {
		due := today.AddDate(0, 0, d.nextDueDays)
		c := &domain.Contract{
			ID:                     demoID("contract:personal:" + d.key),
			WorkspaceID:            wsID,
			Name:                   d.name,
			ProviderName:           d.provider,
			CategoryID:             strPtr(cats[d.category]),
			PersonID:               strPtr(d.personID),
			AmountMinor:            d.amount,
			PreviousAmountMinor:    d.prevAmount,
			Currency:               "EUR",
			Interval:               d.interval,
			IntervalDays:           d.intervalDays,
			NextDueDate:            &due,
			CancellationNoticeDays: d.noticeDays,
			RenewalDate:            d.renewalDate,
			ConfidenceScore:        d.confidence,
			DetectionSource:        "heuristic",
			Status:                 "active",
			CreatedAt:              today.AddDate(0, -6, 0),
		}
		if err := st.CreateContract(ctx, c); err != nil {
			return nil, fmt.Errorf("create contract %s: %w", d.name, err)
		}
		out[d.key] = c
	}

	// Recurring income, a quarterly fee and a subscription that stopped: real data has
	// all of them, so the demo shows how they are grouped and left out of totals.
	nextMonth := func(day int) time.Time {
		return time.Date(today.Year(), today.Month()+1, day, 12, 0, 0, 0, time.UTC)
	}
	extras := []struct {
		key, name, provider, category, personID, interval, kind string
		amount                                                  int64
		intervalDays, confidence                                int
		due                                                     time.Time
	}{
		{"salary_alex", "Salary Alex", "Helios Software Systems GmbH", "Income", alexID, "monthly", domain.ContractKindIncome, 425000, 30, 97, nextMonth(1)},
		{"salary_sam", "Salary Sam", "Vektor Design Lab GmbH", "Income", samID, "monthly", domain.ContractKindIncome, 315000, 30, 97, nextMonth(2)},
		{"broadcast", "Broadcast Fee", "Rundfunk Beitragsservice", "Taxes & Fees", householdID, "quarterly", domain.ContractKindExpense, 5508, 90, 90, anchoredMonthDate(today, 2, 15).AddDate(0, 3, 0)},
		{"oldgym", "IronWorks Membership", "IronWorks Gym", "Health", samID, "monthly", domain.ContractKindExpense, 2990, 30, 88, anchoredMonthDate(today, 3, 20).AddDate(0, 1, 0)},
	}
	for _, d := range extras {
		due := d.due
		c := &domain.Contract{
			ID:              demoID("contract:personal:" + d.key),
			WorkspaceID:     wsID,
			Name:            d.name,
			ProviderName:    d.provider,
			CategoryID:      strPtr(cats[d.category]),
			PersonID:        strPtr(d.personID),
			AmountMinor:     d.amount,
			Currency:        "EUR",
			Interval:        d.interval,
			IntervalDays:    d.intervalDays,
			NextDueDate:     &due,
			ConfidenceScore: d.confidence,
			DetectionSource: "heuristic",
			Status:          "active",
			Kind:            d.kind,
			CreatedAt:       today.AddDate(0, -6, 0),
		}
		if err := st.CreateContract(ctx, c); err != nil {
			return nil, fmt.Errorf("create contract %s: %w", d.name, err)
		}
		out[d.key] = c
	}
	return out, nil
}

func seedPersonalTransactions(
	ctx context.Context,
	st *store.Store,
	rng *rand.Rand,
	wsID string,
	cats map[string]string,
	contracts map[string]*domain.Contract,
	acctGiro, acctPocket, acctSavings, acctVisa, acctXLSX *domain.Account,
	alexID, samID, householdID string,
	today time.Time,
) (int, error) {
	txSeq := 0
	insertTx := func(tx *domain.Transaction) error {
		txSeq++
		if tx.ID == "" {
			tx.ID = demoID(fmt.Sprintf("tx:personal:%04d", txSeq))
		}
		if tx.DedupHash == "" {
			tx.DedupHash = demoDedupHash(tx.AccountID, tx.ID)
		}
		if tx.Status == "" {
			tx.Status = "booked"
		}
		if tx.Currency == "" {
			tx.Currency = "EUR"
		}
		tx.CreatedAt = tx.BookingDate
		_, err := st.UpsertTransaction(ctx, tx)
		return err
	}

	// Track 5 live C24 Smart Giro transactions to duplicate onto C24 Giro (XLSX Import) for realistic merge overlap.
	type overlapSample struct {
		bookingDate  time.Time
		amountMinor  int64
		counterparty string
		remittance   string
		categoryID   *string
	}
	var overlaps []overlapSample

	// Quarterly broadcast fee and a gym membership that ended three months ago.
	for _, b := range []struct {
		key       string
		monthsAgo int
		day       int
		acct      *domain.Account
	}{
		{"broadcast", 5, 15, acctPocket}, {"broadcast", 2, 15, acctPocket},
		{"oldgym", 5, 20, acctGiro}, {"oldgym", 4, 20, acctGiro}, {"oldgym", 3, 20, acctGiro},
	} {
		c := contracts[b.key]
		if err := insertTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        b.acct.ID,
			ExternalID:       fmt.Sprintf("c24-contract-%s-%d", b.key, b.monthsAgo),
			BookingDate:      anchoredMonthDate(today, b.monthsAgo, b.day),
			AmountMinor:      -c.AmountMinor,
			CounterpartyName: c.ProviderName,
			RemittanceInfo:   c.Name,
			CategoryID:       c.CategoryID,
			ContractID:       strPtr(c.ID),
			PersonID:         c.PersonID,
		}); err != nil {
			return txSeq, err
		}
	}

	// A. 6 months of salary, contracts, and internal transfers (monthsAgo = 5..0)
	for monthsAgo := 5; monthsAgo >= 0; monthsAgo-- {
		// Salaries (Income)
		salAlexDate := anchoredMonthDate(today, monthsAgo, 1)
		if err := insertTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        acctGiro.ID,
			ExternalID:       fmt.Sprintf("c24-sal-alex-%d", monthsAgo),
			BookingDate:      salAlexDate,
			AmountMinor:      425000,
			CounterpartyName: "Helios Software Systems GmbH",
			RemittanceInfo:   fmt.Sprintf("Monthly Salary %s", salAlexDate.Format("2006-01")),
			CategoryID:       strPtr(cats["Income"]),
			PersonID:         strPtr(alexID),
			ContractID:       strPtr(contracts["salary_alex"].ID),
		}); err != nil {
			return txSeq, err
		}

		salSamDate := anchoredMonthDate(today, monthsAgo, 2)
		if err := insertTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        acctPocket.ID,
			ExternalID:       fmt.Sprintf("c24-sal-sam-%d", monthsAgo),
			BookingDate:      salSamDate,
			AmountMinor:      315000,
			CounterpartyName: "Vektor Design Lab GmbH",
			RemittanceInfo:   fmt.Sprintf("Monthly Salary %s", salSamDate.Format("2006-01")),
			CategoryID:       strPtr(cats["Income"]),
			PersonID:         strPtr(samID),
			ContractID:       strPtr(contracts["salary_sam"].ID),
		}); err != nil {
			return txSeq, err
		}

		// Monthly Contracts (8 monthly contracts linked via contract_id)
		monthlyContractItems := []struct {
			key   string
			acct  *domain.Account
			day   int
			memo  string
			price func(c *domain.Contract) int64
		}{
			{"rent", acctPocket, 2, "Apartment Rent Monthly", func(c *domain.Contract) int64 { return c.AmountMinor }},
			{"electricity", acctPocket, 5, "Green Electricity Monthly Prepayment", func(c *domain.Contract) int64 { return c.AmountMinor }},
			{"fiber", acctPocket, 8, "Fiber Internet 250 Invoice", func(c *domain.Contract) int64 { return c.AmountMinor }},
			{"mobile", acctGiro, 10, "Mobile Plan 5G Monthly", func(c *domain.Contract) int64 { return c.AmountMinor }},
			{"cloud", acctGiro, 12, "VaultCloud 2TB Subscription", func(c *domain.Contract) int64 { return c.AmountMinor }},
			{"streaming", acctVisa, 14, "StreamBox Ultra Plan", func(c *domain.Contract) int64 {
				if monthsAgo == 0 {
					return c.AmountMinor // 1799 (after +15% price increase)
				}
				return *c.PreviousAmountMinor // 1564
			}},
			{"fitness", acctGiro, 15, "FitPulse Studio Membership", func(c *domain.Contract) int64 {
				if monthsAgo == 0 {
					return c.AmountMinor // 4480 (after +12% price increase)
				}
				return *c.PreviousAmountMinor // 4000
			}},
			{"music", acctVisa, 18, "MusicWave Family Plan", func(c *domain.Contract) int64 { return c.AmountMinor }},
		}

		for _, mc := range monthlyContractItems {
			c := contracts[mc.key]
			amt := mc.price(c)
			dt := anchoredMonthDate(today, monthsAgo, mc.day)
			txItem := &domain.Transaction{
				WorkspaceID:      wsID,
				AccountID:        mc.acct.ID,
				ExternalID:       fmt.Sprintf("c24-contract-%s-%d", mc.key, monthsAgo),
				BookingDate:      dt,
				AmountMinor:      -amt,
				CounterpartyName: c.ProviderName,
				RemittanceInfo:   mc.memo,
				CategoryID:       c.CategoryID,
				ContractID:       strPtr(c.ID),
				PersonID:         c.PersonID,
			}
			if err := insertTx(txItem); err != nil {
				return txSeq, err
			}
			// Pick 3 contract transactions from monthsAgo == 5 on C24 Smart Giro for XLSX overlap.
			if monthsAgo == 5 && mc.acct.ID == acctGiro.ID && len(overlaps) < 3 {
				overlaps = append(overlaps, overlapSample{
					bookingDate:  dt,
					amountMinor:  -amt,
					counterparty: c.ProviderName,
					remittance:   mc.memo,
					categoryID:   c.CategoryID,
				})
			}
		}

		// Internal transfers (checking -> savings and checking -> household pocket)
		tr1Date := anchoredMonthDate(today, monthsAgo, 3)
		if err := insertTx(&domain.Transaction{
			WorkspaceID:        wsID,
			AccountID:          acctGiro.ID,
			ExternalID:         fmt.Sprintf("tr-sav-out-%d", monthsAgo),
			BookingDate:        tr1Date,
			AmountMinor:        -50000,
			CounterpartyName:   "ING Extra-Konto",
			RemittanceInfo:     "Monthly Savings Transfer",
			CategoryID:         strPtr(cats["Transfer"]),
			PersonID:           strPtr(alexID),
			IsInternalTransfer: true,
		}); err != nil {
			return txSeq, err
		}
		if err := insertTx(&domain.Transaction{
			WorkspaceID:        wsID,
			AccountID:          acctSavings.ID,
			ExternalID:         fmt.Sprintf("tr-sav-in-%d", monthsAgo),
			BookingDate:        tr1Date,
			AmountMinor:        50000,
			CounterpartyName:   "C24 Smart Giro",
			RemittanceInfo:     "Monthly Savings Transfer",
			CategoryID:         strPtr(cats["Transfer"]),
			PersonID:           strPtr(alexID),
			IsInternalTransfer: true,
		}); err != nil {
			return txSeq, err
		}

		tr2Date := anchoredMonthDate(today, monthsAgo, 4)
		if err := insertTx(&domain.Transaction{
			WorkspaceID:        wsID,
			AccountID:          acctGiro.ID,
			ExternalID:         fmt.Sprintf("tr-hh-out-%d", monthsAgo),
			BookingDate:        tr2Date,
			AmountMinor:        -120000,
			CounterpartyName:   "C24 Household Pocket",
			RemittanceInfo:     "Monthly Household Contribution",
			CategoryID:         strPtr(cats["Transfer"]),
			PersonID:           strPtr(householdID),
			IsInternalTransfer: true,
		}); err != nil {
			return txSeq, err
		}
		if err := insertTx(&domain.Transaction{
			WorkspaceID:        wsID,
			AccountID:          acctPocket.ID,
			ExternalID:         fmt.Sprintf("tr-hh-in-%d", monthsAgo),
			BookingDate:        tr2Date,
			AmountMinor:        120000,
			CounterpartyName:   "C24 Smart Giro",
			RemittanceInfo:     "Monthly Household Contribution",
			CategoryID:         strPtr(cats["Transfer"]),
			PersonID:           strPtr(householdID),
			IsInternalTransfer: true,
		}); err != nil {
			return txSeq, err
		}
	}

	// Yearly Car Insurance transaction (linked via contract_id, 4 months ago)
	carIns := contracts["car_ins"]
	if err := insertTx(&domain.Transaction{
		WorkspaceID:      wsID,
		AccountID:        acctGiro.ID,
		ExternalID:       "c24-car-insurance-annual",
		BookingDate:      anchoredMonthDate(today, 4, 15),
		AmountMinor:      -carIns.AmountMinor,
		CounterpartyName: carIns.ProviderName,
		RemittanceInfo:   "Annual Comprehensive Car Insurance Policy",
		CategoryID:       carIns.CategoryID,
		ContractID:       strPtr(carIns.ID),
		PersonID:         carIns.PersonID,
	}); err != nil {
		return txSeq, err
	}

	// B. Variable spending for past 5 months (monthsAgo = 5..1): 22 txs/month = 110 txs.
	// Use varied merchants & irregular day offsets so variable retail/dining never falsely
	// looks like a fixed 30-day recurring contract in heuristic price-increase detection.
	pastTemplates := []struct {
		merchants []string
		memo      string
		category  string
		minAmt    int64
		maxAmt    int64
		acct      *domain.Account
		personID  string
	}{
		{[]string{"REWE Markt", "REWE City", "REWE Center"}, "Weekly Groceries", "Groceries", 5800, 11400, acctPocket, householdID},
		{[]string{"EDEKA Center", "EDEKA Aktiv Markt"}, "Fresh Produce & Groceries", "Groceries", 4900, 9600, acctPocket, householdID},
		{[]string{"ALDI Nord", "Lidl Filiale", "Penny Markt"}, "Household Essentials", "Groceries", 3400, 6800, acctPocket, householdID},
		{[]string{"dm-drogerie markt", "Rossmann Drogerie", "Mueller Markt"}, "Drugstore & Household", "Groceries", 2200, 4800, acctGiro, alexID},
		{[]string{"REWE Markt", "BioMarkt Gruen", "Alnatura Supermarkt"}, "Weekend Groceries", "Groceries", 4500, 8900, acctPocket, householdID},
		{[]string{"EDEKA Center", "Denn's Biomarkt"}, "Organic Market Run", "Groceries", 3900, 7400, acctGiro, samID},
		{[]string{"Trattoria Sole", "Osteria Bella", "Taverna Olive"}, "Dinner for Two", "Dining", 4200, 7800, acctVisa, householdID},
		{[]string{"Cafe Roestwerk", "Kaffeebar Mitte", "Espresso Lab"}, "Specialty Coffee & Pastry", "Dining", 1200, 2400, acctGiro, alexID},
		{[]string{"Bistro Nord", "Deli Hafen", "Bowl Kitchen"}, "Lunch Bowl", "Dining", 1600, 2900, acctVisa, samID},
		{[]string{"Ramen House Koto", "Izakaya Sabi", "Pho Street"}, "Evening Dinner", "Dining", 3600, 6200, acctVisa, householdID},
		{[]string{"DB Bahn Fernverkehr", "FlixTrain GmbH", "Metronom Rail"}, "Train Ticket", "Transport", 3900, 8400, acctGiro, alexID},
		{[]string{"Shell Station", "Aral Tankstelle", "Jet Tankstelle"}, "Fuel Refill", "Transport", 5400, 7600, acctGiro, alexID},
		{[]string{"Stadtwerke Transit", "HVV Ticketshop", "City Mobility Pass"}, "Regional Transit Ticket", "Transport", 4900, 4900, acctGiro, samID},
		{[]string{"Nordic Home Goods", "Wohnkultur Store", "Design Studio Home"}, "Kitchen Accessories", "Shopping", 4500, 11500, acctVisa, householdID},
		{[]string{"TechDepot Online", "CyberParts GmbH", "ElectroWorld"}, "USB-C Dock & Cables", "Shopping", 3800, 9900, acctVisa, alexID},
		{[]string{"Bookshop Meridian", "Buchhandlung Nord", "Papeterie Fine"}, "Books & Stationery", "Shopping", 2100, 4600, acctGiro, samID},
		{[]string{"Urban Apparel Store", "Nordic Denim Co", "Outfitter Hafen"}, "Seasonal Clothing", "Shopping", 5900, 13400, acctVisa, samID},
		{[]string{"Apotheke am Park", "Stern Apotheke", "Linden Apotheke"}, "Pharmacy Items", "Health", 1800, 4200, acctGiro, alexID},
		{[]string{"NewsPulse Digital", "TechJournal Pass"}, "Digital News Pass", "Subscriptions", 1499, 1499, acctVisa, alexID},
		{[]string{"DevNotes Pro", "Markdown Sync Tool"}, "Productivity App", "Subscriptions", 1200, 1200, acctVisa, alexID},
		{[]string{"REWE Markt", "Tegut Markt", "Hit Supermarkt"}, "Midweek Top-Up", "Groceries", 2800, 5600, acctPocket, householdID},
		{[]string{"Baeckerei Kornfeld", "Handwerksbaecker", "Backstube Nord"}, "Artisan Bread & Coffee", "Dining", 1100, 1900, acctGiro, alexID},
	}

	for monthsAgo := 5; monthsAgo >= 1; monthsAgo-- {
		for idx, tmpl := range pastTemplates {
			amt := tmpl.minAmt
			if tmpl.maxAmt > tmpl.minAmt {
				amt += rng.Int63n(tmpl.maxAmt - tmpl.minAmt + 1)
			}
			merchant := tmpl.merchants[(monthsAgo+idx)%len(tmpl.merchants)]
			day := 1 + int(rng.Int63n(27))
			dt := anchoredMonthDate(today, monthsAgo, day)
			if err := insertTx(&domain.Transaction{
				WorkspaceID:      wsID,
				AccountID:        tmpl.acct.ID,
				ExternalID:       fmt.Sprintf("c24-var-%d-%d", monthsAgo, idx),
				BookingDate:      dt,
				AmountMinor:      -amt,
				CounterpartyName: merchant,
				RemittanceInfo:   tmpl.memo,
				CategoryID:       strPtr(cats[tmpl.category]),
				PersonID:         strPtr(tmpl.personID),
			}); err != nil {
				return txSeq, err
			}
			// Pick 2 additional transactions from monthsAgo == 5 on C24 Smart Giro for XLSX overlap (total 5).
			if monthsAgo == 5 && tmpl.acct.ID == acctGiro.ID && len(overlaps) < 5 {
				overlaps = append(overlaps, overlapSample{
					bookingDate:  dt,
					amountMinor:  -amt,
					counterparty: merchant,
					remittance:   tmpl.memo,
					categoryID:   strPtr(cats[tmpl.category]),
				})
			}
		}
	}

	// C. Current month (monthsAgo == 0) EXACT budget-calibrated transactions.
	// Guaranteed to land in [monthStart, today] regardless of day-of-month, so budgets always show:
	//   Groceries:     43200 / 60000 =  72% (ok)
	//   Dining:        22000 / 25000 =  88% (warning)
	//   Shopping:      33600 / 30000 = 112% (exceeded)
	//   Transport:     10800 / 20000 =  54% (ok)
	//   Subscriptions:  9500 / 10000 =  95% (warning)  [includes 999+1799+1699=4497 from current-month contracts + 5003 below]
	currentMonthItems := []struct {
		merchant string
		memo     string
		category string
		amount   int64
		acct     *domain.Account
		personID string
	}{
		// Groceries = 43200
		{"REWE Markt", "Weekly Groceries", "Groceries", 11200, acctPocket, householdID},
		{"EDEKA Center", "Fresh Produce", "Groceries", 8950, acctPocket, householdID},
		{"ALDI Nord", "Pantry Stock-Up", "Groceries", 6850, acctPocket, householdID},
		{"dm-drogerie markt", "Household & Care", "Groceries", 4400, acctGiro, alexID},
		{"REWE Markt", "Weekend Groceries", "Groceries", 7300, acctPocket, householdID},
		{"BioMarkt Gruen", "Organic Bakery & Fruit", "Groceries", 4500, acctGiro, samID},
		// Dining = 22000
		{"Osteria Centrale", "Friday Dinner", "Dining", 7400, acctVisa, householdID},
		{"Ramen House Koto", "Weekend Dinner", "Dining", 5600, acctVisa, householdID},
		{"Bistro Nord", "Lunch Meeting", "Dining", 3800, acctGiro, alexID},
		{"Cafe Roestwerk", "Coffee & Cake", "Dining", 2900, acctGiro, samID},
		{"Baeckerei Kornfeld", "Sunday Breakfast", "Dining", 2300, acctGiro, householdID},
		// Shopping = 33600
		{"TechDepot Online", "Mechanical Keyboard", "Shopping", 14900, acctVisa, alexID},
		{"Urban Apparel Store", "Winter Jacket", "Shopping", 11200, acctVisa, samID},
		{"Nordic Home Goods", "Desk Lamp & Organizer", "Shopping", 4800, acctGiro, householdID},
		{"Bookshop Meridian", "Engineering Books", "Shopping", 2700, acctGiro, alexID},
		// Transport = 10800
		{"DB Bahn Fernverkehr", "Regional & ICE Ticket", "Transport", 5900, acctGiro, alexID},
		{"Shell Station", "Fuel Top-Up", "Transport", 4900, acctGiro, alexID},
		// Subscriptions extras = 5003 (4497 contracts + 5003 = 9500)
		{"NewsPulse Digital", "Monthly Digital Subscription", "Subscriptions", 1499, acctVisa, alexID},
		{"DevNotes Pro", "Workspace Sync Plan", "Subscriptions", 1200, acctVisa, alexID},
		{"AudioBooks Plus", "Annual-Equivalent Monthly Pack", "Subscriptions", 2304, acctVisa, samID},
		// Health extra
		{"Apotheke am Park", "Vitamins & First Aid", "Health", 2850, acctGiro, alexID},
	}

	maxCurrentDay := today.Day()
	if maxCurrentDay < 1 {
		maxCurrentDay = 1
	}
	for idx, item := range currentMonthItems {
		day := 1
		if maxCurrentDay > 1 {
			day = 1 + (idx*(maxCurrentDay-1))/len(currentMonthItems)
		}
		dt := time.Date(today.Year(), today.Month(), day, 12, 0, 0, 0, time.UTC)
		if err := insertTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        item.acct.ID,
			ExternalID:       fmt.Sprintf("c24-cur-%d", idx),
			BookingDate:      dt,
			AmountMinor:      -item.amount,
			CounterpartyName: item.merchant,
			RemittanceInfo:   item.memo,
			CategoryID:       strPtr(cats[item.category]),
			PersonID:         strPtr(item.personID),
		}); err != nil {
			return txSeq, err
		}
	}

	// D. 12 Uncategorized Transactions (for 1-Click Rule Creation & AI Batch Suggest)
	uncatItems := []struct {
		merchant string
		memo     string
		amount   int64
		daysAgo  int
		acct     *domain.Account
		personID string
	}{
		{"REWE City Express", "POS Purchase Card 4821", 3490, 1, acctGiro, alexID},
		{"Shell Mobility Hub", "Fuel & Wash Station 081", 6120, 2, acctGiro, alexID},
		{"SumUp  *CAFE ESPRESSO BAR", "Cappuccino & Croissant", 1180, 3, acctVisa, samID},
		{"IKEA Einrichtungshaus", "Home Storage Boxes", 7850, 4, acctVisa, householdID},
		{"DB Vertrieb GmbH", "City Ticket Single", 1450, 5, acctGiro, alexID},
		{"Apotheke Nordstern", "Prescription Copay", 1640, 6, acctGiro, samID},
		{"dm-drogerie Filiale 19", "Everyday Supplies", 2730, 8, acctPocket, householdID},
		{"Bookshop Atlas", "Design Handbook", 3200, 9, acctVisa, alexID},
		{"Bio-Baeckerei Korn", "Sourdough & Rolls", 1390, 11, acctGiro, householdID},
		{"Kino Lichtspielhaus", "Two Evening Tickets", 2800, 12, acctVisa, householdID},
		{"Urban Bike Service", "Brake Pad Replacement", 4600, 14, acctGiro, alexID},
		{"Hardware Depot 24", "LED Bulbs & Cable Clips", 2990, 16, acctPocket, householdID},
	}
	for idx, u := range uncatItems {
		dt := today.AddDate(0, 0, -u.daysAgo)
		if err := insertTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        u.acct.ID,
			ExternalID:       fmt.Sprintf("c24-uncat-%d", idx),
			BookingDate:      dt,
			AmountMinor:      -u.amount,
			CounterpartyName: u.merchant,
			RemittanceInfo:   u.memo,
			CategoryID:       nil, // Intentionally uncategorized!
			PersonID:         strPtr(u.personID),
		}); err != nil {
			return txSeq, err
		}
	}

	// E. Historical XLSX Account (`C24 Giro (XLSX Import)`):
	//    40 older transactions (monthsAgo 7..12) + 5 exact overlapping transactions -> Merge preview: 40 moved, 5 deduplicated!
	histMerchants := []struct {
		merchant string
		memo     string
		category string
		amount   int64
	}{
		{"REWE Markt", "Historical Groceries", "Groceries", -7420},
		{"EDEKA Center", "Historical Supermarket", "Groceries", -6380},
		{"DB Bahn Fernverkehr", "Historical Train Booking", "Transport", -5400},
		{"Shell Station", "Historical Fuel", "Transport", -6850},
		{"Trattoria Sole", "Historical Dinner", "Dining", -5900},
		{"Nordhaus Immobilien GmbH", "Historical Rent", "Housing", -135000},
		{"Nordstrom Energie AG", "Historical Electricity", "Utilities", -9400},
		{"Helios Software Systems GmbH", "Historical Salary", "Income", 415000},
	}
	for i := 0; i < 40; i++ {
		m := histMerchants[i%len(histMerchants)]
		daysBack := 200 + i*4
		dt := today.AddDate(0, 0, -daysBack)
		amt := m.amount
		if amt < 0 {
			amt -= int64((i % 5) * 135)
		}
		if err := insertTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        acctXLSX.ID,
			ExternalID:       "", // Empty ExternalID so overlap matching works naturally on date+amount+counterparty.
			BookingDate:      dt,
			AmountMinor:      amt,
			CounterpartyName: m.merchant,
			RemittanceInfo:   fmt.Sprintf("%s (XLSX #%02d)", m.memo, i+1),
			CategoryID:       strPtr(cats[m.category]),
			PersonID:         strPtr(alexID),
		}); err != nil {
			return txSeq, err
		}
	}

	// 5 exact overlaps with C24 Smart Giro (same date, exact amount, same counterparty, empty ExternalID)
	for i, ov := range overlaps {
		if err := insertTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        acctXLSX.ID,
			ExternalID:       "",
			BookingDate:      ov.bookingDate,
			AmountMinor:      ov.amountMinor,
			CounterpartyName: ov.counterparty,
			RemittanceInfo:   ov.remittance,
			CategoryID:       ov.categoryID,
			PersonID:         strPtr(alexID),
		}); err != nil {
			return txSeq, err
		}
		_ = i
	}

	return txSeq, nil
}

func seedPersonalPortfolio(
	ctx context.Context,
	st *store.Store,
	wsID, alexID string,
	today time.Time,
) (int, error) {
	positions := []struct {
		isin       string
		ticker     string
		name       string
		assetClass string
		qtyMicros  int64
		avgCost    int64
		lastPrice  int64
	}{
		{"IE00B4L5Y983", "IWDA", "Core MSCI World UCITS ETF", "etf", 145_500_000, 8240, 10185},
		{"IE00B5BMR087", "CSPX", "Core S&P 500 UCITS ETF", "etf", 18_250_000, 44200, 56840},
		{"DE0007164600", "SAP", "SAP SE", "stock", 35_000_000, 14850, 21960},
		{"US0378331005", "AAPL", "Apple Inc.", "stock", 24_000_000, 21400, 19850}, // Slight negative P&L for visual contrast
		{"IE00B3RBWM25", "VWRL", "FTSE All-World High Dividend ETF", "etf", 92_400_000, 5620, 6490},
	}

	priceTs := today
	count := 0
	for _, pos := range positions {
		sec := &domain.Security{
			ID:             demoID("sec:personal:" + pos.isin),
			WorkspaceID:    wsID,
			ISIN:           pos.isin,
			Ticker:         pos.ticker,
			Name:           pos.name,
			AssetClass:     pos.assetClass,
			Currency:       "EUR",
			LastPriceMinor: pos.lastPrice,
			PriceUpdatedAt: &priceTs,
			CreatedAt:      today.AddDate(0, -10, 0),
		}
		if err := st.UpsertSecurity(ctx, sec); err != nil {
			return count, fmt.Errorf("upsert security %s: %w", pos.isin, err)
		}
		mv := domain.MultiplyMicrosByMinor(pos.qtyMicros, pos.lastPrice)
		h := &domain.Holding{
			ID:               demoID("holding:personal:" + pos.isin),
			WorkspaceID:      wsID,
			PersonID:         strPtr(alexID),
			SecurityID:       sec.ID,
			QuantityMicros:   pos.qtyMicros,
			AvgCostMinor:     pos.avgCost,
			MarketValueMinor: mv,
			Currency:         "EUR",
			Source:           "trade_republic_csv",
			UpdatedAt:        today,
		}
		if err := st.UpsertHoldingBySecurity(ctx, h); err != nil {
			return count, fmt.Errorf("upsert holding %s: %w", pos.isin, err)
		}
		count++
	}
	return count, nil
}

func seedBusinessWorkspace(
	ctx context.Context,
	st *store.Store,
	vault *crypto.Vault,
	rng *rand.Rand,
	wsID string,
	cats map[string]string,
	today, now time.Time,
) (connCount, acctCount, contractCount, txCount int, err error) {
	consent68d := today.AddDate(0, 0, 68)
	lastSync1h := now.Add(-1 * time.Hour)
	connID := demoID("conn:business:revolut")
	revCfg, err := encryptDemoJSON(vault, connector.ConnectionAAD(wsID, connID), map[string]any{
		"demo_provider":       "enable_banking",
		"aspsp":               "Revolut Business",
		"account_external_id": "revolut-biz-eur",
		"currency":            "EUR",
	})
	if err != nil {
		return 0, 0, 0, 0, err
	}
	connRev := &domain.Connection{
		ID:               connID,
		WorkspaceID:      wsID,
		Provider:         "enable_banking",
		Name:             "Revolut Business",
		Status:           "active",
		ConsentExpiresAt: &consent68d,
		EncryptedConfig:  revCfg,
		HasConfig:        true,
		LastSyncAt:       &lastSync1h,
		CreatedAt:        today.AddDate(0, -10, 0),
	}
	if err := st.CreateConnection(ctx, connRev); err != nil {
		return 0, 0, 0, 0, fmt.Errorf("create business connection: %w", err)
	}
	connCount = 1

	acctEUR := &domain.Account{
		ID:               demoID("acct:biz:rev-eur"),
		WorkspaceID:      wsID,
		ConnectionID:     connRev.ID,
		ExternalID:       "revolut-biz-eur",
		Name:             "Revolut Business EUR",
		BankName:         "Revolut",
		Product:          "Business",
		IBANMasked:       "•••• 7104",
		IBANHash:         vault.HashIBAN("OMERTA-DEMO-BIZ-EUR-7104"),
		AccountType:      "checking",
		Currency:         "EUR",
		BalanceMinor:     3428000,
		BalanceUpdatedAt: &lastSync1h,
		CreatedAt:        today.AddDate(0, -10, 0),
	}
	acctUSD := &domain.Account{
		ID:           demoID("acct:biz:rev-usd"),
		WorkspaceID:  wsID,
		ConnectionID: connRev.ID,
		ExternalID:   "revolut-biz-usd",
		Name:         "Revolut Business USD",
		BankName:     "Revolut",
		Product:      "Business",
		// Multi-currency pocket: same IBAN as the EUR account (like real Revolut pockets);
		// merge suggestions must not pair them.
		IBANMasked:       "•••• 7104",
		IBANHash:         vault.HashIBAN("OMERTA-DEMO-BIZ-EUR-7104"),
		AccountType:      "checking",
		Currency:         "USD",
		BalanceMinor:     1285000,
		BalanceUpdatedAt: &lastSync1h,
		CreatedAt:        today.AddDate(0, -10, 0),
	}
	// An empty pocket in a third currency: listed under the EUR account, folded away.
	acctGBP := &domain.Account{
		ID:               demoID("acct:biz:rev-gbp"),
		WorkspaceID:      wsID,
		ConnectionID:     connRev.ID,
		ExternalID:       "revolut-biz-gbp",
		Name:             "Revolut Business GBP",
		BankName:         "Revolut",
		Product:          "Business",
		IBANMasked:       "•••• 7104",
		IBANHash:         vault.HashIBAN("OMERTA-DEMO-BIZ-EUR-7104"),
		AccountType:      "checking",
		Currency:         "GBP",
		BalanceUpdatedAt: &lastSync1h,
		CreatedAt:        today.AddDate(0, -10, 0),
	}
	acctTax := &domain.Account{
		ID:               demoID("acct:biz:tax-vault"),
		WorkspaceID:      wsID,
		ConnectionID:     connRev.ID,
		ExternalID:       "revolut-tax-vault",
		Name:             "Tax Reserve Vault",
		BankName:         "Revolut",
		Product:          "Savings Vault",
		IBANMasked:       "•••• 7120",
		IBANHash:         vault.HashIBAN("OMERTA-DEMO-BIZ-TAX-7120"),
		AccountType:      "savings",
		Currency:         "EUR",
		BalanceMinor:     1940000,
		BalanceUpdatedAt: &lastSync1h,
		CreatedAt:        today.AddDate(0, -10, 0),
	}
	for _, a := range []*domain.Account{acctEUR, acctUSD, acctGBP, acctTax} {
		if err := st.UpsertAccount(ctx, a); err != nil {
			return connCount, acctCount, 0, 0, fmt.Errorf("upsert business account %s: %w", a.Name, err)
		}
		acctCount++
	}

	// Contracts in Business (3)
	dueHetzner := today.AddDate(0, 0, 6)
	cHetzner := &domain.Contract{
		ID:                     demoID("contract:biz:hetzner"),
		WorkspaceID:            wsID,
		Name:                   "Hetzner Cloud Fleet",
		ProviderName:           "Hetzner Online GmbH",
		CategoryID:             strPtr(cats["Subscriptions"]),
		AmountMinor:            18900,
		Currency:               "EUR",
		Interval:               "monthly",
		IntervalDays:           30,
		NextDueDate:            &dueHetzner,
		CancellationNoticeDays: 14,
		ConfidenceScore:        98,
		DetectionSource:        "heuristic",
		Status:                 "active",
		CreatedAt:              today.AddDate(0, -6, 0),
	}
	dueGitHub := today.AddDate(0, 0, 10)
	cGitHub := &domain.Contract{
		ID:                     demoID("contract:biz:github"),
		WorkspaceID:            wsID,
		Name:                   "GitHub Team",
		ProviderName:           "GitHub Inc.",
		CategoryID:             strPtr(cats["Subscriptions"]),
		AmountMinor:            9600,
		Currency:               "USD",
		Interval:               "monthly",
		IntervalDays:           30,
		NextDueDate:            &dueGitHub,
		CancellationNoticeDays: 14,
		ConfidenceScore:        97,
		DetectionSource:        "heuristic",
		Status:                 "active",
		CreatedAt:              today.AddDate(0, -6, 0),
	}
	dueIns := today.AddDate(0, 0, 120)
	cLiability := &domain.Contract{
		ID:                     demoID("contract:biz:liability"),
		WorkspaceID:            wsID,
		Name:                   "Business Liability Insurance",
		ProviderName:           "Hanseatic Business Liability",
		CategoryID:             strPtr(cats["Insurance"]),
		AmountMinor:            114000,
		Currency:               "EUR",
		Interval:               "yearly",
		IntervalDays:           365,
		NextDueDate:            &dueIns,
		CancellationNoticeDays: 30,
		ConfidenceScore:        94,
		DetectionSource:        "heuristic",
		Status:                 "active",
		CreatedAt:              today.AddDate(0, -6, 0),
	}
	for _, c := range []*domain.Contract{cHetzner, cGitHub, cLiability} {
		if err := st.CreateContract(ctx, c); err != nil {
			return connCount, acctCount, contractCount, 0, fmt.Errorf("create business contract %s: %w", c.Name, err)
		}
		contractCount++
	}

	// Transactions in Business (~81 over 6 months)
	insertBizTx := func(tx *domain.Transaction) error {
		txCount++
		tx.ID = demoID(fmt.Sprintf("tx:biz:%04d", txCount))
		tx.DedupHash = demoDedupHash(tx.AccountID, tx.ID)
		tx.Status = "booked"
		tx.CreatedAt = tx.BookingDate
		_, err := st.UpsertTransaction(ctx, tx)
		return err
	}

	for monthsAgo := 5; monthsAgo >= 0; monthsAgo-- {
		// Client Invoices (EUR & USD)
		inv1 := int64(680000) + rng.Int63n(120000)
		if err := insertBizTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        acctEUR.ID,
			ExternalID:       fmt.Sprintf("biz-inv-eur1-%d", monthsAgo),
			BookingDate:      anchoredMonthDate(today, monthsAgo, 3),
			AmountMinor:      inv1,
			Currency:         "EUR",
			CounterpartyName: "Northwind Digital GmbH",
			RemittanceInfo:   fmt.Sprintf("Invoice NS-2026-%02d Retainer", 12-monthsAgo),
			CategoryID:       strPtr(cats["Income"]),
		}); err != nil {
			return connCount, acctCount, contractCount, txCount, err
		}

		inv2 := int64(320000) + rng.Int63n(90000)
		if err := insertBizTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        acctEUR.ID,
			ExternalID:       fmt.Sprintf("biz-inv-eur2-%d", monthsAgo),
			BookingDate:      anchoredMonthDate(today, monthsAgo, 16),
			AmountMinor:      inv2,
			Currency:         "EUR",
			CounterpartyName: "Fjord Labs AB",
			RemittanceInfo:   fmt.Sprintf("Invoice NS-2026-%02d Architecture Sprint", 22-monthsAgo),
			CategoryID:       strPtr(cats["Income"]),
		}); err != nil {
			return connCount, acctCount, contractCount, txCount, err
		}

		invUSD := int64(420000) + rng.Int63n(85000)
		if err := insertBizTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        acctUSD.ID,
			ExternalID:       fmt.Sprintf("biz-inv-usd1-%d", monthsAgo),
			BookingDate:      anchoredMonthDate(today, monthsAgo, 11),
			AmountMinor:      invUSD,
			Currency:         "USD",
			CounterpartyName: "Alpine Systems Inc.",
			RemittanceInfo:   fmt.Sprintf("USD Advisory Retainer M%02d", 6-monthsAgo),
			CategoryID:       strPtr(cats["Income"]),
		}); err != nil {
			return connCount, acctCount, contractCount, txCount, err
		}

		// Recurring Infrastructure & SaaS
		if err := insertBizTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        acctEUR.ID,
			ExternalID:       fmt.Sprintf("biz-hetzner-%d", monthsAgo),
			BookingDate:      anchoredMonthDate(today, monthsAgo, 6),
			AmountMinor:      -cHetzner.AmountMinor,
			Currency:         "EUR",
			CounterpartyName: cHetzner.ProviderName,
			RemittanceInfo:   "Hetzner Cloud Infrastructure Invoice",
			CategoryID:       cHetzner.CategoryID,
			ContractID:       strPtr(cHetzner.ID),
		}); err != nil {
			return connCount, acctCount, contractCount, txCount, err
		}

		if err := insertBizTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        acctUSD.ID,
			ExternalID:       fmt.Sprintf("biz-github-%d", monthsAgo),
			BookingDate:      anchoredMonthDate(today, monthsAgo, 10),
			AmountMinor:      -cGitHub.AmountMinor,
			Currency:         "USD",
			CounterpartyName: cGitHub.ProviderName,
			RemittanceInfo:   "GitHub Team Monthly Seats",
			CategoryID:       cGitHub.CategoryID,
			ContractID:       strPtr(cGitHub.ID),
		}); err != nil {
			return connCount, acctCount, contractCount, txCount, err
		}

		if err := insertBizTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        acctUSD.ID,
			ExternalID:       fmt.Sprintf("biz-figma-%d", monthsAgo),
			BookingDate:      anchoredMonthDate(today, monthsAgo, 12),
			AmountMinor:      -4500,
			Currency:         "USD",
			CounterpartyName: "Figma Inc.",
			RemittanceInfo:   "Figma Organization Seat",
			CategoryID:       strPtr(cats["Subscriptions"]),
		}); err != nil {
			return connCount, acctCount, contractCount, txCount, err
		}

		if err := insertBizTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        acctEUR.ID,
			ExternalID:       fmt.Sprintf("biz-acct-%d", monthsAgo),
			BookingDate:      anchoredMonthDate(today, monthsAgo, 14),
			AmountMinor:      -3490,
			Currency:         "EUR",
			CounterpartyName: "Lexoffice Accounting",
			RemittanceInfo:   "Bookkeeping & E-Invoicing SaaS",
			CategoryID:       strPtr(cats["Subscriptions"]),
		}); err != nil {
			return connCount, acctCount, contractCount, txCount, err
		}

		if err := insertBizTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        acctEUR.ID,
			ExternalID:       fmt.Sprintf("biz-taxadv-%d", monthsAgo),
			BookingDate:      anchoredMonthDate(today, monthsAgo, 19),
			AmountMinor:      -48000,
			Currency:         "EUR",
			CounterpartyName: "Kanzlei Nord Steuerberatung",
			RemittanceInfo:   "Monthly Tax Advisory & Payroll",
			CategoryID:       strPtr(cats["Taxes & Fees"]),
		}); err != nil {
			return connCount, acctCount, contractCount, txCount, err
		}

		if err := insertBizTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        acctEUR.ID,
			ExternalID:       fmt.Sprintf("biz-cowork-%d", monthsAgo),
			BookingDate:      anchoredMonthDate(today, monthsAgo, 21),
			AmountMinor:      -39000,
			Currency:         "EUR",
			CounterpartyName: "Harbor Co-Working Space",
			RemittanceInfo:   "Dedicated Studio Desk",
			CategoryID:       strPtr(cats["Housing"]),
		}); err != nil {
			return connCount, acctCount, contractCount, txCount, err
		}

		if err := insertBizTx(&domain.Transaction{
			WorkspaceID:      wsID,
			AccountID:        acctUSD.ID,
			ExternalID:       fmt.Sprintf("biz-dns-%d", monthsAgo),
			BookingDate:      anchoredMonthDate(today, monthsAgo, 23),
			AmountMinor:      -2800,
			Currency:         "USD",
			CounterpartyName: "Cloudflare Edge Services",
			RemittanceInfo:   "Pro Plan & DNS",
			CategoryID:       strPtr(cats["Subscriptions"]),
		}); err != nil {
			return connCount, acctCount, contractCount, txCount, err
		}

		// Internal transfer to Tax Reserve Vault
		trDate := anchoredMonthDate(today, monthsAgo, 24)
		if err := insertBizTx(&domain.Transaction{
			WorkspaceID:        wsID,
			AccountID:          acctEUR.ID,
			ExternalID:         fmt.Sprintf("biz-tax-out-%d", monthsAgo),
			BookingDate:        trDate,
			AmountMinor:        -200000,
			Currency:           "EUR",
			CounterpartyName:   "Tax Reserve Vault",
			RemittanceInfo:     "Monthly Corporate & VAT Reserve",
			CategoryID:         strPtr(cats["Transfer"]),
			IsInternalTransfer: true,
		}); err != nil {
			return connCount, acctCount, contractCount, txCount, err
		}
		if err := insertBizTx(&domain.Transaction{
			WorkspaceID:        wsID,
			AccountID:          acctTax.ID,
			ExternalID:         fmt.Sprintf("biz-tax-in-%d", monthsAgo),
			BookingDate:        trDate,
			AmountMinor:        200000,
			Currency:           "EUR",
			CounterpartyName:   "Revolut Business EUR",
			RemittanceInfo:     "Monthly Corporate & VAT Reserve",
			CategoryID:         strPtr(cats["Transfer"]),
			IsInternalTransfer: true,
		}); err != nil {
			return connCount, acctCount, contractCount, txCount, err
		}

		// Quarterly VAT Prepayments (monthsAgo == 4 and 1)
		if monthsAgo == 4 || monthsAgo == 1 {
			if err := insertBizTx(&domain.Transaction{
				WorkspaceID:      wsID,
				AccountID:        acctTax.ID,
				ExternalID:       fmt.Sprintf("biz-vat-%d", monthsAgo),
				BookingDate:      anchoredMonthDate(today, monthsAgo, 10),
				AmountMinor:      -285000,
				Currency:         "EUR",
				CounterpartyName: "Finanzamt Tax Office",
				RemittanceInfo:   "Quarterly VAT & Corporate Tax Prepayment",
				CategoryID:       strPtr(cats["Taxes & Fees"]),
			}); err != nil {
				return connCount, acctCount, contractCount, txCount, err
			}
		}
	}

	// Yearly Business Liability Insurance (linked via contract_id)
	if err := insertBizTx(&domain.Transaction{
		WorkspaceID:      wsID,
		AccountID:        acctEUR.ID,
		ExternalID:       "biz-liability-annual",
		BookingDate:      anchoredMonthDate(today, 3, 15),
		AmountMinor:      -cLiability.AmountMinor,
		Currency:         "EUR",
		CounterpartyName: cLiability.ProviderName,
		RemittanceInfo:   "Annual Professional & Cyber Liability Policy",
		CategoryID:       cLiability.CategoryID,
		ContractID:       strPtr(cLiability.ID),
	}); err != nil {
		return connCount, acctCount, contractCount, txCount, err
	}

	return connCount, acctCount, contractCount, txCount, nil
}

func seedDemoNotifications(
	ctx context.Context,
	st *store.Store,
	vault *crypto.Vault,
	userID, personalWSID string,
	today time.Time,
) (chCount int, delivCount int, err error) {
	allEvents := []string{
		notify.EventConsentExpiring,
		notify.EventPriceIncrease,
		notify.EventCancellationDeadline,
		notify.EventBudgetExceeded,
		notify.EventWeeklyDigest,
		notify.EventMonthlyDigest,
	}

	haID := demoID("notif:ha-push")
	haCfg, err := encryptDemoJSON(vault, notify.ChannelAAD(userID, haID), notify.ChannelConfig{ // #nosec G101 -- synthetic placeholder token for local demo webhook sink
		URL:     "http://127.0.0.1:8099/ha",
		Service: "notify.mobile_app_demo",
		Token:   "demo-ha-webhook-token",
	})
	if err != nil {
		return 0, 0, err
	}
	chHA := &domain.NotificationChannel{
		ID:              haID,
		UserID:          userID,
		WorkspaceID:     nil, // All workspaces
		Name:            "Home Assistant Push",
		Preset:          notify.PresetHomeAssistant,
		EncryptedConfig: haCfg,
		HasConfig:       true,
		Events:          allEvents,
		Enabled:         true,
		CreatedAt:       today.AddDate(0, -3, 0),
	}
	if err := st.CreateNotificationChannel(ctx, chHA); err != nil {
		return 0, 0, fmt.Errorf("create HA notification channel: %w", err)
	}
	chCount++

	ntfyID := demoID("notif:ntfy-homelab")
	ntfyCfg, err := encryptDemoJSON(vault, notify.ChannelAAD(userID, ntfyID), notify.ChannelConfig{
		URL:   "http://127.0.0.1:8099",
		Topic: "omerta-demo-alerts",
	})
	if err != nil {
		return chCount, 0, err
	}
	chNtfy := &domain.NotificationChannel{
		ID:              ntfyID,
		UserID:          userID,
		WorkspaceID:     strPtr(personalWSID),
		Name:            "ntfy Homelab Alerts",
		Preset:          notify.PresetNtfy,
		EncryptedConfig: ntfyCfg,
		HasConfig:       true,
		Events:          allEvents,
		Enabled:         true,
		CreatedAt:       today.AddDate(0, -2, 0),
	}
	if err := st.CreateNotificationChannel(ctx, chNtfy); err != nil {
		return chCount, 0, fmt.Errorf("create ntfy notification channel: %w", err)
	}
	chCount++

	deliveries := []domain.NotificationDelivery{
		{
			ID:        demoID("deliv:ha:1"),
			ChannelID: chHA.ID,
			DedupKey:  "demo:consent:c24:14d",
			EventType: notify.EventConsentExpiring,
			Status:    "sent",
			SentAt:    today.AddDate(0, 0, -2),
		},
		{
			ID:        demoID("deliv:ha:2"),
			ChannelID: chHA.ID,
			DedupKey:  "demo:price:streambox:1564:1799",
			EventType: notify.EventPriceIncrease,
			Status:    "sent",
			SentAt:    today.AddDate(0, 0, -5),
		},
		{
			ID:        demoID("deliv:ha:3"),
			ChannelID: chHA.ID,
			DedupKey:  "demo:budget:shopping:exceeded",
			EventType: notify.EventBudgetExceeded,
			Status:    "sent",
			SentAt:    today.AddDate(0, 0, -1),
		},
		{
			ID:        demoID("deliv:ntfy:1"),
			ChannelID: chNtfy.ID,
			DedupKey:  "demo:cancel:fitpulse:12d",
			EventType: notify.EventCancellationDeadline,
			Status:    "sent",
			SentAt:    today.AddDate(0, 0, -3),
		},
		{
			ID:        demoID("deliv:ntfy:2"),
			ChannelID: chNtfy.ID,
			DedupKey:  "demo:price:fitpulse:4000:4480",
			EventType: notify.EventPriceIncrease,
			Status:    "sent",
			SentAt:    today.AddDate(0, 0, -4),
		},
	}
	for i := range deliveries {
		if err := st.RecordNotificationDelivery(ctx, &deliveries[i]); err != nil {
			return chCount, delivCount, fmt.Errorf("record demo delivery: %w", err)
		}
		delivCount++
	}
	return chCount, delivCount, nil
}

func encryptDemoJSON(vault *crypto.Vault, aad string, v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return vault.EncryptString(string(b), aad)
}

func anchoredMonthDate(today time.Time, monthsAgo int, targetDay int) time.Time {
	firstOfTarget := time.Date(today.Year(), today.Month(), 1, 12, 0, 0, 0, time.UTC).AddDate(0, -monthsAgo, 0)
	lastDay := firstOfTarget.AddDate(0, 1, -1).Day()
	day := targetDay
	if day < 1 {
		day = 1
	}
	if day > lastDay {
		day = lastDay
	}
	if monthsAgo == 0 && day > today.Day() {
		day = today.Day()
	}
	return time.Date(firstOfTarget.Year(), firstOfTarget.Month(), day, 12, 0, 0, 0, time.UTC)
}

func demoDedupHash(accountID, key string) string {
	sum := sha256.Sum256([]byte("demo-tx:" + accountID + ":" + key))
	return hex.EncodeToString(sum[:])
}

func strPtr(s string) *string {
	v := s
	return &v
}

// DemoDeviceToken returns the deterministic bearer token of the seeded showcase mobile device.
func DemoDeviceToken() string {
	sum := sha256.Sum256([]byte("omerta-demo-showcase-device-token-v1"))
	return "omrd_" + hex.EncodeToString(sum[:20])
}

// seedDemoDevices creates one paired showcase phone (no biometric key, so it can never be elevated)
// and a short, date-relative audit trail.
func seedDemoDevices(ctx context.Context, st *store.Store, userID, personalWSID string, today time.Time) (int, int, error) {
	raw := DemoDeviceToken()
	lastSeen := today.Add(-2 * time.Hour)
	dev := &domain.Device{
		ID:          demoID("device:showcase-phone"),
		UserID:      userID,
		Name:        "Demo Phone",
		Platform:    "ios",
		Model:       "iPhone",
		AppVersion:  "1.0.1",
		TokenHash:   auth.HashToken(raw),
		TokenPrefix: raw[:12],
		LastSeenAt:  &lastSeen,
		CreatedAt:   today.AddDate(0, 0, -14),
	}
	if err := st.CreateDevice(ctx, dev); err != nil {
		return 0, 0, fmt.Errorf("create demo device: %w", err)
	}
	devID := dev.ID
	ws := personalWSID
	events := []domain.AuditEvent{
		{ID: demoID("audit:1"), ActorKind: "session", Action: "device.pairing_created", CreatedAt: today.AddDate(0, 0, -14)},
		{ID: demoID("audit:2"), ActorKind: "device", DeviceID: &devID, Action: "device.paired", Detail: "Demo Phone (ios)", CreatedAt: today.AddDate(0, 0, -14).Add(time.Minute)},
		{ID: demoID("audit:3"), ActorKind: "device", DeviceID: &devID, Action: "device.elevated", Detail: "biometric confirmation", CreatedAt: today.AddDate(0, 0, -3)},
		{ID: demoID("audit:4"), ActorKind: "device", DeviceID: &devID, WorkspaceID: &ws, Action: "admin.action", Detail: "POST /api/v1/workspaces/{workspaceId}/contracts/detect", CreatedAt: today.AddDate(0, 0, -3).Add(time.Minute)},
		{ID: demoID("audit:5"), ActorKind: "session", Action: "device.renamed", Detail: devID, CreatedAt: today.AddDate(0, 0, -1)},
	}
	for i := range events {
		events[i].UserID = userID
		if err := st.CreateAuditEvent(ctx, &events[i]); err != nil {
			return 0, 0, fmt.Errorf("create demo audit event: %w", err)
		}
	}
	return 1, len(events), nil
}

// settleDemoBalances raises an account's balance just enough (rounded up to 500.00)
// that no month end in the last 14 months, walked back from today, is below zero.
// Cards keep their balance: a negative card balance is normal.
func settleDemoBalances(ctx context.Context, st *store.Store, wsID string, today time.Time) error {
	accts, err := st.ListAccounts(ctx, wsID)
	if err != nil {
		return fmt.Errorf("list demo accounts: %w", err)
	}
	txs, err := st.ListTransactions(ctx, domain.TransactionFilter{WorkspaceID: wsID, Unlimited: true})
	if err != nil {
		return fmt.Errorf("list demo transactions: %w", err)
	}
	const step = 50000
	for _, a := range accts {
		var last time.Time
		for _, tx := range txs {
			if tx.AccountID == a.ID && tx.BookingDate.After(last) {
				last = tx.BookingDate
			}
		}
		if a.AccountType == "card" || !intel.BalanceKnown(a, last, today) {
			continue
		}
		var lowest int64
		for _, m := range intel.ComputeBalanceHistory([]domain.Account{a}, txs, 14, today) {
			lowest = min(lowest, m.BalanceMinor)
		}
		if lowest >= 0 {
			continue
		}
		lift := (-lowest + step - 1) / step * step
		if err := st.SetAccountBalance(ctx, wsID, a.ID, a.BalanceMinor+lift); err != nil {
			return fmt.Errorf("settle demo balance: %w", err)
		}
	}
	return nil
}
