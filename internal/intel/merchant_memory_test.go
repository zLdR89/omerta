package intel

import (
	"testing"

	"github.com/zLdR89/omerta/internal/store"
)

func TestDeriveCategories(t *testing.T) {
	type ev = store.CategoryEvidence
	run := func(rows ...ev) map[string]string {
		for i := range rows {
			if rows[i].AmountMinor == 0 {
				rows[i].AmountMinor = -100
			}
		}
		return deriveCategories(rows, map[string]string{"-brand:rewe": "catalog", "-brand:lidl": "catalog"})
	}
	want := func(name string, got map[string]string, id, cat string) {
		t.Helper()
		if got[id] != cat {
			t.Errorf("%s: booking %s got %q, want %q", name, id, got[id], cat)
		}
	}

	got := run(ev{ID: "1", Counterparty: "REWE Markt 123", CategoryID: "food", Source: "user"},
		ev{ID: "2", Counterparty: "REWE SAGT DANKE 99"}, ev{ID: "3", Counterparty: "Cafe Muster"},
		ev{ID: "4", Counterparty: "REWE", AmountMinor: 500})
	want("same brand", got, "2", "food")
	want("other merchant", got, "3", "")
	want("money in is separate", got, "4", "")
	got = run(ev{ID: "1", Counterparty: "LIDL 55"}, ev{ID: "2", Counterparty: "Lidl", AmountMinor: 500},
		ev{ID: "3", Counterparty: "Lidl", Source: "user"}, ev{ID: "4", Counterparty: "Rewe", CategoryID: "a", Source: "import"}, ev{ID: "5", Counterparty: "Rewe"})
	want("brand catalog", got, "1", "catalog")
	want("the catalog is about spending", got, "2", "")
	want("removed on purpose, catalog or not", got, "3", "")
	want("earlier bookings beat the catalog", got, "5", "a")

	got = run(ev{ID: "1", Counterparty: "Cafe Muster 01", CategoryID: "a", Source: "import"},
		ev{ID: "2", Counterparty: "CAFE MUSTER", CategoryID: "a", Source: "import"},
		ev{ID: "3", Counterparty: "Cafe Muster", CategoryID: "b", Source: "user"},
		ev{ID: "4", Counterparty: "cafe muster 77"}, ev{ID: "5", Counterparty: "Cafe Muster", CategoryID: "a", Source: "merchant"},
		ev{ID: "6", Counterparty: "Cafe Muster", Source: "user"})
	want("user beats imports", got, "4", "b")
	want("a correction reaches derived ones", got, "5", "b")
	want("imported stays", got, "1", "")
	want("removed on purpose stays empty", got, "6", "")

	got = run(ev{ID: "1", Counterparty: "Laden", CategoryID: "a", Source: "user", SetAt: "1"},
		ev{ID: "2", Counterparty: "Laden", CategoryID: "b", Source: "user", SetAt: "2"}, ev{ID: "3", Counterparty: "Laden"})
	want("latest among equals", got, "3", "b")
	got = run(ev{ID: "1", Counterparty: "Laden", CategoryID: "a", Source: "user", SetAt: "1"},
		ev{ID: "2", Counterparty: "Laden", CategoryID: "a", Source: "user", SetAt: "2"},
		ev{ID: "3", Counterparty: "Laden", CategoryID: "b", Source: "user", SetAt: "3"}, ev{ID: "4", Counterparty: "Laden"})
	want("one exception does not win", got, "4", "a")

	got = run(ev{ID: "1", Counterparty: "PayPal", CategoryID: "a", Source: "user"}, ev{ID: "2", Counterparty: "PayPal"},
		ev{ID: "3", Counterparty: "", CategoryID: "a", Source: "user"}, ev{ID: "4", Counterparty: ""},
		ev{ID: "5", Counterparty: "Verein", CategoryID: "a", Source: "rule"}, ev{ID: "6", Counterparty: "Verein"})
	if len(got) != 0 {
		t.Errorf("payment services, empty names and rules must teach nothing, got %v", got)
	}
}
