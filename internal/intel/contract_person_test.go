package intel

import (
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

func TestContractsOfPersonInheritsThePayer(t *testing.T) {
	str := func(s string) *string { return &s }
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	accounts := []domain.Account{
		{ID: "a-alex", PersonID: str("alex")},
		{ID: "a-sam", PersonID: str("sam")},
		{ID: "a-import", LinkedAccountID: str("a-alex")},
		{ID: "a-nobody"},
	}
	tx := func(account, name string, d int, amount int64) domain.Transaction {
		return domain.Transaction{AccountID: account, CounterpartyName: name, Currency: "EUR", BookingDate: day(d), AmountMinor: amount}
	}
	linked := tx("a-sam", "Something else", 1, -5)
	linked.ContractID = str("linked")
	own := tx("a-sam", "Gym", 3, -5)
	own.PersonID = str("alex")
	txs := []domain.Transaction{
		linked, own,
		tx("a-sam", "Streaming 111", 1, -5), tx("a-alex", "Streaming 222", 2, -5), // the latest booking decides
		tx("a-import", "Insurance", 1, -5),
		tx("a-nobody", "Unknown", 1, -5),
		tx("a-sam", "Employer", 1, 500),
	}
	contracts := []domain.Contract{
		{ID: "explicit", ProviderName: "Streaming", Currency: "EUR", PersonID: str("sam")},
		{ID: "linked", ProviderName: "Streaming", Currency: "EUR"},
		{ID: "streaming", ProviderName: "Streaming", Currency: "EUR"},
		{ID: "gym", ProviderName: "Gym", Currency: "EUR"},
		{ID: "insurance", ProviderName: "Insurance", Currency: "EUR"},
		{ID: "unknown", ProviderName: "Unknown", Currency: "EUR"},
		{ID: "nobooking", ProviderName: "Nowhere", Currency: "EUR"},
		{ID: "salary", ProviderName: "Employer", Currency: "EUR", Kind: domain.ContractKindIncome},
		{ID: "cost", ProviderName: "Employer", Currency: "EUR"},
	}
	for person, want := range map[string]string{"alex": "streaming gym insurance ", "sam": "explicit linked salary "} {
		got := ""
		for _, c := range ContractsOfPerson(contracts, accounts, txs, person) {
			got += c.ID + " "
			if c.ID != "explicit" && c.PersonID != nil {
				t.Errorf("%s: the derived person must not be written to the contract", c.ID)
			}
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", person, got, want)
		}
	}
}
