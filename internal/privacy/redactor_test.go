package privacy

import (
	"strings"
	"testing"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

func TestRedactTransactionStrictVsBalancedVsFull(t *testing.T) {
	tx := domain.Transaction{
		ID:                  "tx-1",
		AccountID:           "acc-1",
		BookingDate:         time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC),
		AmountMinor:         -8500,
		Currency:            "EUR",
		CounterpartyName:    "Max Mustermann",
		RemittanceInfo:      "Rent DE89370400440532013000 BIC: COBADEFFXXX Musterstraße 12, 10115 Berlin contact@example.test +49 30 12345678 ref 987654321",
		Status:              "booked",
		RawPayloadEncrypted: "v1:must-never-appear",
	}

	strict := RedactTransaction(ModeStrict, tx, "Housing")
	if strings.Contains(strict.CounterpartyLabel, "Max") || strings.Contains(strict.CounterpartyLabel, "Mustermann") {
		t.Fatalf("strict mode leaked personal name: %q", strict.CounterpartyLabel)
	}
	if !strings.HasPrefix(strict.CounterpartyLabel, "PERSON_") {
		t.Fatalf("expected pseudonymized person label, got %q", strict.CounterpartyLabel)
	}
	for _, forbidden := range []string{"DE89370400440532013000", "COBADEFFXXX", "Musterstraße", "contact@example.test", "12345678", "987654321"} {
		if strings.Contains(strict.RemittanceSanitized, forbidden) {
			t.Fatalf("strict mode leaked %q in %q", forbidden, strict.RemittanceSanitized)
		}
	}

	// Known merchant names are kept in strict mode while IBAN/address in memo are still scrubbed.
	txMerchant := tx
	txMerchant.CounterpartyName = "Cloud Fiber GmbH"
	strictMerchant := RedactTransaction(ModeStrict, txMerchant, "Telecom")
	if strictMerchant.CounterpartyLabel != "Cloud Fiber GmbH" {
		t.Fatalf("expected merchant label preserved, got %q", strictMerchant.CounterpartyLabel)
	}

	balanced := RedactTransaction(ModeBalanced, tx, "Housing")
	if balanced.CounterpartyLabel != "Max Mustermann" {
		t.Fatalf("balanced mode should preserve counterparty name, got %q", balanced.CounterpartyLabel)
	}
	if strings.Contains(balanced.RemittanceSanitized, "DE89370400440532013000") {
		t.Fatalf("balanced mode must still redact IBAN: %q", balanced.RemittanceSanitized)
	}

	full := RedactTransaction(ModeFull, tx, "Housing")
	if full.RemittanceSanitized != tx.RemittanceInfo {
		t.Fatalf("full mode should pass full memo for local LLM")
	}
}

func TestRedactAccountStrictOmitsIBAN(t *testing.T) {
	acc := domain.Account{
		ID:           "a1",
		Name:         "Checking DE89370400440532013000",
		IBANMasked:   "DE89 **** **** **** 3000",
		AccountType:  "checking",
		Currency:     "EUR",
		BalanceMinor: 100000,
	}
	rStrict := RedactAccount(ModeStrict, acc)
	if rStrict.IBANMasked != "" || strings.Contains(rStrict.Name, "DE89370400440532013000") {
		t.Fatalf("strict account redaction leaked IBAN: %+v", rStrict)
	}
	rFull := RedactAccount(ModeFull, acc)
	if rFull.IBANMasked != acc.IBANMasked {
		t.Fatalf("full account redaction should include masked IBAN: %+v", rFull)
	}
}

func TestPossiblePerson(t *testing.T) {
	// Short company forms inside a name must not turn a person into a business.
	for _, n := range []string{"Nicole Mustermann", "Agnes Muster", "José Sample", "Max Mustermann und Erika Mustermann",
		"Otto Beispiel", "Dr. Erika Mustermann", "Erika Mustermann 1234", "Mustermann, Max", "Plusch Beispiel"} {
		if !PossiblePerson(n) {
			t.Errorf("%q must count as a possible person", n)
		}
		if got := RedactTransaction(ModeStrict, domain.Transaction{CounterpartyName: n}, "").CounterpartyLabel; !strings.HasPrefix(got, "PERSON_") {
			t.Errorf("strict mode sends %q", got)
		}
	}
	for _, n := range []string{"Muster & Co. KG", "Sample GmbH", "Turnverein Beispiel e.V.", "Stadtapotheke am Markt", "Pizzeria Beispiel",
		"REWE Markt 123", "PAYPAL *SAMPLE STORE", "beispiel-shop.de Order", "Stadt Beispielhausen", "Bakery", ""} {
		if PossiblePerson(n) {
			t.Errorf("%q must count as a business", n)
		}
	}
}
