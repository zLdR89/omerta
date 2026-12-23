package intel

import (
	"strings"

	"github.com/zLdR89/omerta/internal/domain"
)

// ContractsOfPerson returns the contracts of one person. A contract without a person of its
// own (detected ones have none) belongs to whoever pays it: the person of its latest
// booking, which is the booking's own person or else its account's, a linked import
// counting as its primary account. accounts must include linked sources.
func ContractsOfPerson(contracts []domain.Contract, accounts []domain.Account, txs []domain.Transaction, personID string) []domain.Contract {
	accountByID := make(map[string]domain.Account, len(accounts))
	for _, a := range accounts {
		accountByID[a.ID] = a
	}
	payer := func(t domain.Transaction) string {
		if t.PersonID != nil && *t.PersonID != "" {
			return *t.PersonID
		}
		a := accountByID[t.AccountID]
		if a.LinkedAccountID != nil {
			if p := accountByID[*a.LinkedAccountID]; p.PersonID != nil && *p.PersonID != "" {
				return *p.PersonID
			}
		}
		if a.PersonID != nil {
			return *a.PersonID
		}
		return ""
	}
	matchKey := func(provider, currency string, income bool) string {
		k := normalizeProviderKey(provider)
		if k == "" {
			return ""
		}
		if income {
			return "in|" + strings.ToUpper(currency) + "|" + k
		}
		return "out|" + strings.ToUpper(currency) + "|" + k
	}
	latestLinked, latestNamed := map[string]domain.Transaction{}, map[string]domain.Transaction{}
	keep := func(m map[string]domain.Transaction, k string, t domain.Transaction) {
		if old, ok := m[k]; k != "" && (!ok || t.BookingDate.After(old.BookingDate)) {
			m[k] = t
		}
	}
	for _, t := range txs {
		if t.ContractID != nil {
			keep(latestLinked, *t.ContractID, t)
		}
		keep(latestNamed, matchKey(t.CounterpartyName, t.Currency, t.AmountMinor > 0), t)
	}

	var out []domain.Contract
	for _, c := range contracts {
		owner := ""
		if c.PersonID != nil && *c.PersonID != "" {
			owner = *c.PersonID
		} else if t, ok := latestLinked[c.ID]; ok {
			owner = payer(t)
		} else if t, ok := latestNamed[matchKey(c.ProviderName, c.Currency, c.Kind == domain.ContractKindIncome)]; ok {
			owner = payer(t)
		}
		if owner == personID {
			out = append(out, c)
		}
	}
	return out
}
