package store

import (
	"testing"

	"github.com/zLdR89/omerta/internal/domain"
)

func TestTextsCompatible(t *testing.T) {
	cases := []struct {
		aCP, aRem, bCP, bRem string
		want                 bool
	}{
		{"REWE Markt GmbH", "Sagt Danke 12345", "REWE", "", true},
		{"", "", "Anything", "Text", true},
		{"Streaming Service", "Abo", "STREAMING SERVICE EU", "Abo 12345678", true},
		{"PayPal Europe", "1043920348 . Example Shop, Ihr Einkauf", "Example Shop", "PayPal", true},
		{"Fuel Station North", "Pump 3", "Supermarket South", "Groceries", false},
		{"Kiosk", "Paper", "Lottery Shop", "Ticket", false},
		{"Max Mustermann", "Miete Dezember", "Erika Musterfrau", "Geschenk", false},
	}
	for _, c := range cases {
		if got := textsCompatible(c.aCP, c.aRem, c.bCP, c.bRem); got != c.want {
			t.Errorf("textsCompatible(%q/%q, %q/%q) = %v, want %v", c.aCP, c.aRem, c.bCP, c.bRem, got, c.want)
		}
	}
}

func TestMatchDuplicatesOneToOneAndClosestDate(t *testing.T) {
	rows := []dupRow{
		// Live source: two equal 50.00 payments three days apart.
		{ID: "b1", Batch: "bank", Day: 10, Amount: -5000, Cur: "EUR", CP: "Grocer"},
		{ID: "b2", Batch: "bank", Day: 13, Amount: -5000, Cur: "EUR", CP: "Grocer"},
		// Import: the same two payments, each a day off, plus a third that only it knows.
		{ID: "i1", Batch: "imp", Day: 11, Amount: -5000, Cur: "EUR", CP: "Grocer"},
		{ID: "i2", Batch: "imp", Day: 12, Amount: -5000, Cur: "EUR", CP: "Grocer"},
		{ID: "i3", Batch: "imp", Day: 40, Amount: -5000, Cur: "EUR", CP: "Grocer"},
	}
	got := matchDuplicates(rows, []string{"bank", "imp"})
	if got["i1"].DupOf != "b1" || got["i2"].DupOf != "b2" {
		t.Fatalf("each bank row must absorb exactly one import row, closest first: %+v", got)
	}
	if got["i3"].DupOf != "" || got["b1"].DupOf != "" || got["b2"].DupOf != "" {
		t.Fatalf("rows without a partner and the trusted source stay visible: %+v", got)
	}
}

func TestMatchDuplicatesKeepsUserDecisions(t *testing.T) {
	rows := []dupRow{
		{ID: "b1", Batch: "bank", Day: 5, Amount: -990, Cur: "EUR", CP: "Kiosk"},
		{ID: "i1", Batch: "imp", Day: 5, Amount: -990, Cur: "EUR", CP: "Kiosk", State: domain.DuplicateKept},
		{ID: "b2", Batch: "bank", Day: 8, Amount: -100, Cur: "EUR", CP: "Fee"},
		{ID: "i2", Batch: "imp", Day: 8, Amount: -100, Cur: "EUR", CP: "Bank charge", State: domain.DuplicateConfirmed, DupOf: "b2"},
	}
	got := matchDuplicates(rows, []string{"bank", "imp"})
	if got["i1"].State != domain.DuplicateKept || got["i1"].DupOf != "" {
		t.Fatalf("a kept row is never matched again: %+v", got["i1"])
	}
	if got["i2"].State != domain.DuplicateConfirmed || got["i2"].DupOf != "b2" {
		t.Fatalf("a confirmed duplicate keeps its target: %+v", got["i2"])
	}
}

func TestMatchDuplicatesNeverWithinOneBatchOrAcrossCurrencies(t *testing.T) {
	rows := []dupRow{
		{ID: "a", Batch: "imp", Day: 1, Amount: -450, Cur: "EUR", CP: "Bakery"},
		{ID: "b", Batch: "imp", Day: 1, Amount: -450, Cur: "EUR", CP: "Bakery"},
		{ID: "c", Batch: "other", Day: 1, Amount: -450, Cur: "USD", CP: "Bakery"},
	}
	got := matchDuplicates(rows, nil)
	for id, d := range got {
		if d.DupOf != "" {
			t.Fatalf("%s must not be a duplicate: %+v", id, d)
		}
	}
}
