package intel

import (
	"context"
	"strings"
	"unicode"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/merchants"
	"github.com/zLdR89/omerta/internal/store"
)

// Categorize runs after every sync, import and category change: first the workspace's rules,
// then what earlier bookings say about their merchants. It returns the changed bookings.
func Categorize(ctx context.Context, st *store.Store, workspaceID string) (int, error) {
	ruled, err := ApplyRulesToWorkspace(ctx, st, workspaceID)
	if err != nil {
		return ruled, err
	}
	learned, err := ApplyMerchantMemory(ctx, st, workspaceID)
	return ruled + learned, err
}

// ApplyMerchantMemory gives uncategorized bookings the category of their merchant. Nothing is
// stored apart from the bookings: choices of a user decide, without any those of an import, the
// most frequent one first and the latest among equals. Merchants nobody categorized yet get the
// category of the brand catalog, if it knows them. Correcting a booking therefore also
// corrects the ones derived before; categories set by users, imports and rules never change.
func ApplyMerchantMemory(ctx context.Context, st *store.Store, workspaceID string) (int, error) {
	rows, err := st.ListCategoryEvidence(ctx, workspaceID)
	if err != nil {
		return 0, err
	}
	cats, err := st.ListCategories(ctx, workspaceID)
	if err != nil {
		return 0, err
	}
	return st.SetMerchantCategories(ctx, workspaceID, deriveCategories(rows, catalogCategories(cats)))
}

// catalogCategories maps the merchant keys of known brands to the workspace's categories. A
// brand whose category the workspace lacks is left out.
func catalogCategories(cats []domain.Category) map[string]string {
	byName := map[string]string{}
	for _, c := range cats {
		byName[c.Name] = c.ID
	}
	out := map[string]string{}
	for _, m := range merchants.All() {
		if id := byName[m.Category]; m.Category != "" && id != "" {
			out["-brand:"+m.Key] = id // money spent; a refund or payout says nothing
		}
	}
	return out
}

func deriveCategories(rows []store.CategoryEvidence, catalog map[string]string) map[string]string {
	type vote struct {
		n    int
		last string
	}
	type votes map[string]*vote // category id
	user, other := map[string]votes{}, map[string]votes{}
	keys := make([]string, len(rows))
	for i, r := range rows {
		keys[i] = merchantKey(r.Counterparty, r.AmountMinor)
		if keys[i] == "" || r.CategoryID == "" || r.Source == store.CategoryFromMerchant || r.Source == store.CategoryFromRule {
			continue
		}
		into := other
		if r.Source == store.CategoryFromUser {
			into = user
		}
		if into[keys[i]] == nil {
			into[keys[i]] = votes{}
		}
		v := into[keys[i]][r.CategoryID]
		if v == nil {
			v = &vote{}
			into[keys[i]][r.CategoryID] = v
		}
		v.n++
		v.last = max(v.last, r.SetAt)
	}
	best := func(vs votes) string {
		id, top := "", vote{}
		for c, v := range vs {
			if v.n > top.n || v.n == top.n && (v.last > top.last || v.last == top.last && c < id) {
				id, top = c, *v
			}
		}
		return id
	}
	out := map[string]string{}
	for i, r := range rows {
		// An empty category set by the user was removed on purpose.
		if keys[i] == "" || (r.CategoryID == "" && r.Source == store.CategoryFromUser) ||
			(r.CategoryID != "" && r.Source != store.CategoryFromMerchant) {
			continue
		}
		want := best(user[keys[i]])
		if want == "" {
			want = best(other[keys[i]])
		}
		if want == "" {
			want = catalog[keys[i]]
		}
		if want != "" && want != r.CategoryID {
			out[r.ID] = want
		}
	}
	return out
}

// merchantKey groups bookings of one merchant: the catalog's brand, else the name without
// digits and punctuation ("Cafe XY 0123" and "CAFE XY"). Money in and out are kept apart. A bare
// payment service ("PayPal") says nothing about what was bought and gets no key.
func merchantKey(counterparty string, amountMinor int64) string {
	sign := "-"
	if amountMinor > 0 {
		sign = "+"
	}
	if m := merchants.Match(counterparty); m != nil {
		if merchants.IsPaymentService(m) {
			return ""
		}
		return sign + "brand:" + m.Key
	}
	words := strings.FieldsFunc(strings.ToLower(counterparty), func(r rune) bool { return !unicode.IsLetter(r) })
	name := strings.Join(words, " ")
	if len([]rune(name)) < 3 {
		return ""
	}
	return sign + name
}
