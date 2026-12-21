package connector

import (
	"strings"
	"testing"

	"github.com/zLdR89/omerta/internal/domain"
)

// Import account labels are often full IBANs, card numbers or e-mail addresses: they must
// never stay in the database in clear, and a later import must still find its account.
func TestImportAccountKeysNeverHoldTheRawLabel(t *testing.T) {
	e := newDupEnv(t)
	legacyKey := "fg:" + strings.ToLower(e.gerIBN)
	legacy := &domain.Account{WorkspaceID: e.ws, ConnectionID: e.imp.ID, ExternalID: legacyKey,
		Name: "DE89 •••• 3000", AccountType: "checking", Currency: "EUR"}
	if err := e.st.UpsertAccount(e.ctx, legacy); err != nil {
		t.Fatal(err)
	}
	key := func(label string) string { return ImportAccountKey(e.vault, label) }
	n, err := e.st.ProtectImportAccountKeys(e.ctx, key, ImportAccountKeyPrefix)
	if err != nil || n != 1 {
		t.Fatalf("ProtectImportAccountKeys = %d, %v", n, err)
	}
	if again, _ := e.st.ProtectImportAccountKeys(e.ctx, key, ImportAccountKeyPrefix); again != 0 {
		t.Fatalf("second run changed %d accounts", again)
	}

	// The next export names the account by its IBAN column (upper case): same account.
	e.importExport(TransactionSnapshot{ExternalID: "x1", BookingDate: day(1), AmountMinor: -500, CounterpartyName: "Shop"})
	accts, err := e.st.ListAccountsWithLinked(e.ctx, e.ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(accts) != 1 {
		t.Fatalf("expected the legacy account to be reused, got %d accounts", len(accts))
	}
	a := accts[0]
	if !strings.HasPrefix(a.ExternalID, ImportAccountKeyPrefix) || strings.Contains(strings.ToUpper(a.ExternalID), "3704") {
		t.Fatalf("external id still holds the label: %q", a.ExternalID)
	}
	if a.BankName != "Commerzbank" {
		t.Fatalf("bank from the BLZ = %q", a.BankName)
	}
}
