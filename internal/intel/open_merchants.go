package intel

import (
	"context"
	"sort"

	"github.com/zLdR89/omerta/internal/store"
)

// OpenMerchant is a merchant whose bookings have no category yet. A category for its latest
// booking also reaches the others (ApplyMerchantMemory).
type OpenMerchant struct {
	Key           string `json:"key"`
	Name          string `json:"name"`
	MoneyIn       bool   `json:"money_in"`
	Bookings      int    `json:"bookings"`
	TransactionID string `json:"transaction_id"` // latest booking
}

// OpenMerchants lists them, most bookings first, and counts the uncategorized bookings that say
// no merchant ("PayPal", empty names). Categories a user removed are not open.
func OpenMerchants(ctx context.Context, st *store.Store, workspaceID string) ([]OpenMerchant, int, error) {
	rows, err := st.ListCategoryEvidence(ctx, workspaceID)
	if err != nil {
		return nil, 0, err
	}
	list, unnamed := openMerchants(rows)
	return list, unnamed, nil
}

func openMerchants(rows []store.CategoryEvidence) ([]OpenMerchant, int) {
	by, unnamed := map[string]*OpenMerchant{}, 0
	for _, r := range rows { // oldest first
		if r.CategoryID != "" || r.Source == store.CategoryFromUser {
			continue
		}
		key := merchantKey(r.Counterparty, r.AmountMinor)
		if key == "" {
			unnamed++
			continue
		}
		m := by[key]
		if m == nil {
			m = &OpenMerchant{Key: key, MoneyIn: r.AmountMinor > 0}
			by[key] = m
		}
		m.Bookings++
		m.Name, m.TransactionID = r.Counterparty, r.ID
	}
	out := make([]OpenMerchant, 0, len(by))
	for _, m := range by {
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Bookings != out[j].Bookings {
			return out[i].Bookings > out[j].Bookings
		}
		return out[i].Key < out[j].Key
	})
	return out, unnamed
}
