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

// dupEnv is a workspace with one live bank connection and one import source.
type dupEnv struct {
	t      *testing.T
	ctx    context.Context
	st     *store.Store
	svc    *SyncService
	ws     string
	bank   *domain.Connection
	imp    *domain.Connection
	stub   *stubConnector
	vault  *crypto.Vault
	gerIBN string
}

func newDupEnv(t *testing.T) *dupEnv {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, "sqlite", filepath.Join(t.TempDir(), "dup.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	vault, err := crypto.NewVault(key)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	u := &domain.User{Email: "dup@example.test", PasswordHash: "x", Role: "admin"}
	_ = st.CreateUser(ctx, u)
	ws := &domain.Workspace{Name: "Personal", DefaultCurrency: "EUR"}
	_ = st.CreateWorkspace(ctx, ws, u.ID)
	bank := &domain.Connection{WorkspaceID: ws.ID, Provider: "stub_bank", Name: "Stub Bank", Status: "active"}
	if err := st.CreateConnection(ctx, bank); err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	enc, _ := vault.EncryptString(`{}`, ConnectionAAD(ws.ID, bank.ID))
	bank.EncryptedConfig = enc
	_ = st.UpdateConnection(ctx, bank)
	imp := &domain.Connection{WorkspaceID: ws.ID, Provider: "manual_import", Name: "Finanzguru XLSX Import", Status: "active"}
	if err := st.CreateConnection(ctx, imp); err != nil {
		t.Fatalf("CreateConnection import: %v", err)
	}
	stub := &stubConnector{provider: "stub_bank"}
	reg := NewRegistry()
	reg.Register(stub)
	return &dupEnv{t: t, ctx: ctx, st: st, svc: NewSyncService(st, vault, reg, nil), ws: ws.ID,
		bank: bank, imp: imp, stub: stub, vault: vault, gerIBN: "DE89370400440532013000"}
}

var dupDay = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)

func day(n int) time.Time { return dupDay.AddDate(0, 0, n) }

func (e *dupEnv) bankSync(accountUID string, txs ...TransactionSnapshot) {
	e.t.Helper()
	for i := range txs {
		txs[i].AccountExternalID = accountUID
		txs[i].Currency = "EUR"
	}
	e.stub.res = &SyncResult{
		Accounts:     []AccountSnapshot{{ExternalID: accountUID, Name: "Giro", IBAN: e.gerIBN, Currency: "EUR", BalanceMinor: 100000}},
		Transactions: txs,
	}
	if _, err := e.svc.SyncConnection(e.ctx, e.ws, e.bank.ID); err != nil {
		e.t.Fatalf("SyncConnection: %v", err)
	}
}

// importExport ingests one export: every call is a separate import run.
func (e *dupEnv) importExport(txs ...TransactionSnapshot) (added int) {
	e.t.Helper()
	ext := "fg:" + e.gerIBN
	for i := range txs {
		txs[i].AccountExternalID = ext
		txs[i].Currency = "EUR"
	}
	added, _, err := e.svc.IngestResult(e.ctx, e.ws, e.imp.ID, &SyncResult{
		Accounts:     []AccountSnapshot{{ExternalID: ext, Name: "Girokonto", IBAN: e.gerIBN, Currency: "EUR"}},
		Transactions: txs,
	})
	if err != nil {
		e.t.Fatalf("IngestResult: %v", err)
	}
	return added
}

func (e *dupEnv) visible() []domain.Transaction {
	e.t.Helper()
	txs, err := e.st.ListTransactions(e.ctx, domain.TransactionFilter{WorkspaceID: e.ws, Unlimited: true})
	if err != nil {
		e.t.Fatalf("ListTransactions: %v", err)
	}
	return txs
}

func (e *dupEnv) accounts() []domain.Account {
	e.t.Helper()
	accts, err := e.st.ListAccounts(e.ctx, e.ws)
	if err != nil {
		e.t.Fatalf("ListAccounts: %v", err)
	}
	return accts
}

func sumOf(txs []domain.Transaction) int64 {
	var s int64
	for _, t := range txs {
		s += t.AmountMinor
	}
	return s
}

func tx(d int, amount int64, cp, rem string) TransactionSnapshot {
	return TransactionSnapshot{BookingDate: day(d), AmountMinor: amount, CounterpartyName: cp, RemittanceInfo: rem, Status: "booked"}
}

func bankTx(ref string, d int, amount int64, cp, rem string) TransactionSnapshot {
	s := tx(d, amount, cp, rem)
	s.ExternalID = ref
	return s
}

func TestSameExportTwiceAddsNothing(t *testing.T) {
	e := newDupEnv(t)
	export := []TransactionSnapshot{tx(0, -1299, "Coffee Co", "Beans"), tx(3, -5000, "Grocer", "Weekly"), tx(9, 250000, "Employer", "Salary")}
	if n := e.importExport(append([]TransactionSnapshot{}, export...)...); n != 3 {
		t.Fatalf("first import added %d, want 3", n)
	}
	if n := e.importExport(append([]TransactionSnapshot{}, export...)...); n != 0 {
		t.Fatalf("second import of the same export added %d, want 0", n)
	}
	if got := e.visible(); len(got) != 3 || sumOf(got) != 243701 {
		t.Fatalf("expected 3 bookings summing 243701, got %d / %d", len(got), sumOf(got))
	}
	if len(e.accounts()) != 1 {
		t.Fatalf("expected one account, got %d", len(e.accounts()))
	}
}

func TestOverlappingExportsWithRewrittenText(t *testing.T) {
	e := newDupEnv(t)
	// January-to-June style export ...
	e.importExport(tx(0, -1299, "Coffee Co", "Beans"), tx(3, -5000, "Grocer", "Weekly shop"), tx(5, -8900, "Power Utility", "Bill 10"))
	// ... and a later one that overlaps: same bookings with rewritten text and one date off
	// by a day, plus new bookings.
	e.importExport(
		tx(0, -1299, "COFFEE CO GMBH", "Kartenzahlung Beans"),
		tx(4, -5000, "Grocer Markt", "Einkauf"),
		tx(5, -8900, "Power Utility", "Abschlag Bill 10"),
		tx(20, -4200, "Bookshop", "Novel"),
		tx(25, 250000, "Employer", "Salary"),
	)
	got := e.visible()
	if len(got) != 5 || sumOf(got) != 250000-1299-5000-8900-4200 {
		t.Fatalf("expected the union of 5 bookings, got %d (sum %d)", len(got), sumOf(got))
	}
}

func TestEqualBookingsOnOneDayStayApart(t *testing.T) {
	e := newDupEnv(t)
	twoCoffees := func() []TransactionSnapshot {
		return []TransactionSnapshot{tx(0, -450, "Bakery", "Coffee"), tx(0, -450, "Bakery", "Coffee")}
	}
	if n := e.importExport(twoCoffees()...); n != 2 {
		t.Fatalf("two equal coffees must stay two bookings, added %d", n)
	}
	e.importExport(twoCoffees()...)
	if got := e.visible(); len(got) != 2 {
		t.Fatalf("re-import must keep exactly two coffees, got %d", len(got))
	}
}

func TestImportAfterBankAndBankAfterImport(t *testing.T) {
	for _, bankFirst := range []bool{true, false} {
		e := newDupEnv(t)
		bank := func() {
			e.bankSync("uid-1",
				bankTx("ref-1", 10, -1999, "STREAMING SERVICE EU", "Abo 12345678"),
				bankTx("ref-2", 12, -5000, "Grocer Markt GmbH", "Lastschrift"),
				bankTx("ref-3", 15, 250000, "Employer AG", "Gehalt"),
			)
		}
		imp := func() {
			e.importExport(
				tx(1, -3000, "Old Shop", "History"), // only the import has it
				tx(11, -1999, "Streaming Service", "Abo"),
				tx(12, -5000, "Grocer", "Weekly"),
				tx(15, 250000, "Employer", "Salary"),
			)
		}
		if bankFirst {
			bank()
			imp()
		} else {
			imp()
			bank()
		}
		accts := e.accounts()
		if len(accts) != 1 || len(accts[0].LinkedSources) != 1 || accts[0].LinkedSources[0].HiddenDuplicates != 3 {
			t.Fatalf("bankFirst=%v: expected the live account with the import linked (3 hidden), got %+v", bankFirst, accts)
		}
		if accts[0].BalanceMinor != 100000 {
			t.Fatalf("bankFirst=%v: live balance must win, got %d", bankFirst, accts[0].BalanceMinor)
		}
		got := e.visible()
		if len(got) != 4 || sumOf(got) != 250000-1999-5000-3000 {
			t.Fatalf("bankFirst=%v: expected 4 visible bookings, got %d (sum %d)", bankFirst, len(got), sumOf(got))
		}
		for _, v := range got {
			if v.AccountID != accts[0].ID {
				t.Fatalf("bankFirst=%v: every booking shows under the live account", bankFirst)
			}
			if v.AmountMinor == -1999 && v.ExternalID != "ref-1" {
				t.Fatalf("bankFirst=%v: the bank copy must stay visible", bankFirst)
			}
		}
	}
}

func TestRenewedConsentWithNewAccountIDKeepsOneAccount(t *testing.T) {
	e := newDupEnv(t)
	e.bankSync("uid-session-1", bankTx("ref-1", 1, -1000, "Shop", "A"), bankTx("ref-2", 2, -2000, "Shop", "B"))
	e.bankSync("uid-session-2", bankTx("ref-2", 2, -2000, "Shop", "B"), bankTx("ref-3", 3, -3000, "Shop", "C"))
	all, err := e.st.ListAccountsWithLinked(e.ctx, e.ws)
	if err != nil {
		t.Fatalf("ListAccountsWithLinked: %v", err)
	}
	if len(all) != 1 {
		t.Fatalf("a renewed consent must not create a second account, got %d", len(all))
	}
	if got := e.visible(); len(got) != 3 {
		t.Fatalf("expected 3 bookings, got %d", len(got))
	}
}

func TestSuspectStaysVisibleUntilDecided(t *testing.T) {
	e := newDupEnv(t)
	e.bankSync("uid-1", bankTx("ref-1", 5, -2310, "Fuel Station North", "Pump 3"), bankTx("ref-2", 8, -990, "Kiosk", "Paper"))
	e.importExport(tx(5, -2310, "Supermarket South", "Groceries"), tx(8, -990, "Lottery Shop", "Ticket"))
	var suspects []domain.Transaction
	for _, v := range e.visible() {
		if v.DuplicateState == domain.DuplicateSuspect {
			suspects = append(suspects, v)
		}
	}
	if len(e.visible()) != 4 || len(suspects) != 2 {
		t.Fatalf("unlike text must leave both copies visible with a suspect mark, got %d visible / %d suspects", len(e.visible()), len(suspects))
	}
	if _, err := e.st.SetTransactionDuplicate(e.ctx, e.ws, suspects[0].ID, "confirm"); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	if _, err := e.st.SetTransactionDuplicate(e.ctx, e.ws, suspects[1].ID, "keep"); err != nil {
		t.Fatalf("keep: %v", err)
	}
	if err := e.st.RefreshLinks(e.ctx, e.ws); err != nil {
		t.Fatalf("RefreshLinks: %v", err)
	}
	got := e.visible()
	if len(got) != 3 {
		t.Fatalf("after the decisions 3 bookings stay visible, got %d", len(got))
	}
	for _, v := range got {
		if v.DuplicateState == domain.DuplicateSuspect {
			t.Fatalf("no open suspect may remain after the decisions")
		}
	}
	hidden, err := e.st.ListTransactions(e.ctx, domain.TransactionFilter{WorkspaceID: e.ws, OnlyDuplicates: true, Unlimited: true})
	if err != nil || len(hidden) != 1 || hidden[0].ID != suspects[0].ID {
		t.Fatalf("the confirmed copy must be listed among hidden duplicates, got %d err=%v", len(hidden), err)
	}
}

func TestRemovingTheBankKeepsImportedHistory(t *testing.T) {
	e := newDupEnv(t)
	e.bankSync("uid-1", bankTx("ref-1", 3, -5000, "Grocer Markt", "Lastschrift"))
	e.importExport(tx(1, -3000, "Old Shop", "History"), tx(3, -5000, "Grocer", "Weekly"))
	if got := e.visible(); len(got) != 2 {
		t.Fatalf("expected 2 visible bookings while linked, got %d", len(got))
	}
	if err := e.st.DeleteConnection(e.ctx, e.ws, e.bank.ID); err != nil {
		t.Fatalf("DeleteConnection: %v", err)
	}
	got := e.visible()
	if len(got) != 2 || sumOf(got) != -8000 {
		t.Fatalf("the import's own copies must come back when the bank goes, got %d (sum %d)", len(got), sumOf(got))
	}
	if accts := e.accounts(); len(accts) != 1 || accts[0].LinkedAccountID != nil {
		t.Fatalf("the import account must stand alone again, got %+v", accts)
	}
}

func TestCurrencyPocketsAreGroupedNotLinked(t *testing.T) {
	e := newDupEnv(t)
	e.stub.res = &SyncResult{Accounts: []AccountSnapshot{
		{ExternalID: "eur", Name: "EUR", IBAN: e.gerIBN, Currency: "EUR", BalanceMinor: 5000},
		{ExternalID: "usd", Name: "USD", IBAN: e.gerIBN, Currency: "USD"},
		{ExternalID: "gbp", Name: "GBP", IBAN: e.gerIBN, Currency: "GBP"},
	}, Transactions: []TransactionSnapshot{
		{AccountExternalID: "eur", ExternalID: "r1", BookingDate: day(1), AmountMinor: -100, Currency: "EUR"},
	}}
	if _, err := e.svc.SyncConnection(e.ctx, e.ws, e.bank.ID); err != nil {
		t.Fatalf("SyncConnection: %v", err)
	}
	accts := e.accounts()
	if len(accts) != 3 {
		t.Fatalf("pockets stay separate accounts, got %d", len(accts))
	}
	var eurID string
	for _, a := range accts {
		if a.Currency == "EUR" {
			eurID = a.ID
		}
	}
	for _, a := range accts {
		switch a.Currency {
		case "EUR":
			if a.CurrencyParentID != nil {
				t.Fatalf("the EUR pocket is the main account")
			}
		default:
			if a.CurrencyParentID == nil || *a.CurrencyParentID != eurID {
				t.Fatalf("pocket %s must be grouped under EUR, got %v", a.Currency, a.CurrencyParentID)
			}
		}
	}
}

// A bank delivers bookings without categories; the export that repeats them is hidden, but its
// categories reach the visible bookings, also when the export is imported a second time.
func TestImportedCategoriesReachBankBookings(t *testing.T) {
	e := newDupEnv(t)
	food := &domain.Category{WorkspaceID: e.ws, Name: "Groceries"}
	if err := e.st.CreateCategory(e.ctx, food); err != nil {
		t.Fatal(err)
	}
	e.bankSync("uid-1", bankTx("r1", 0, -1250, "Shop One", "purchase 1"), bankTx("r2", 1, -800, "Shop Two", "purchase 2"))
	plain := func() []TransactionSnapshot {
		return []TransactionSnapshot{tx(0, -1250, "Shop One", "purchase 1"), tx(1, -800, "Shop Two", "purchase 2")}
	}
	e.importExport(plain()...)
	named := plain()
	named[0].CategoryName, named[1].CategoryName = "Groceries", "No such category"
	e.importExport(named...)

	txs := e.visible()
	if len(txs) != 2 {
		t.Fatalf("visible bookings = %d, want 2", len(txs))
	}
	for _, b := range txs {
		if got := b.CategoryID != nil && *b.CategoryID == food.ID; got != (b.CounterpartyName == "Shop One") {
			t.Errorf("%s: category = %v", b.CounterpartyName, b.CategoryID)
		}
	}
}
