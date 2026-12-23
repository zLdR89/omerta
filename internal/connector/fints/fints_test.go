package fints

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const sampleMT940 = `:20:STARTUMS
:25:DE89370400440532013000
:28C:00001/001
:60F:C260101EUR1000,00
:61:2601100110D49,99N005NONREF
:86:166?00SEPA-LASTSCHRIFT?20Fiber Internet Jan 2026?31DE00000000000000000000?32Cloud Fiber GmbH
:61:2601150115C2500,50N051//SALARY-01
:86:152?00SEPA-GUTSCHRIFT?20Monthly Salary?32Acme Corp
:62F:C260115EUR3450,51
-`

func TestParseMT940ExactMinorUnits(t *testing.T) {
	stmt, err := ParseMT940(sampleMT940, "")
	if err != nil {
		t.Fatalf("ParseMT940: %v", err)
	}
	if stmt.AccountID != "DE89370400440532013000" {
		t.Fatalf("unexpected account ID: %q", stmt.AccountID)
	}
	if stmt.Currency != "EUR" || stmt.ClosingBalance != 345051 {
		t.Fatalf("expected closing balance 345051 EUR, got %d %s", stmt.ClosingBalance, stmt.Currency)
	}
	if len(stmt.Transactions) != 2 {
		t.Fatalf("expected 2 transactions, got %d", len(stmt.Transactions))
	}
	tx0 := stmt.Transactions[0]
	if tx0.AmountMinor != -4999 || tx0.CounterpartyName != "Cloud Fiber GmbH" || !strings.Contains(tx0.RemittanceInfo, "Fiber Internet") {
		t.Fatalf("unexpected tx0: %+v", tx0)
	}
	tx1 := stmt.Transactions[1]
	if tx1.AmountMinor != 250050 || tx1.CounterpartyName != "Acme Corp" || tx1.ExternalID != "SALARY-01" {
		t.Fatalf("unexpected tx1: %+v", tx1)
	}
}

func TestFinTSReadOnlyDialogAndSCAChallenge(t *testing.T) {
	step := 0
	mockBank := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		decoded, _ := base64.StdEncoding.DecodeString(string(raw))
		msg := string(decoded)
		// Security invariant: verify ZERO payment initiation segments ever sent.
		for _, pis := range []string{"HKCCS", "HKDSE", "HKCDL", "HKCCM"} {
			if strings.Contains(msg, pis) {
				t.Errorf("FORBIDDEN PIS segment %s sent in FinTS request!", pis)
			}
		}
		step++
		var reply string
		if step == 1 {
			reply = "HNHBK:1:3+000000000100+300+dlg-001+1'HIRMG:2:2+3955::Approve in app'HITAN:3:6+S++ref-tan-1+Approve login in Banking App'HNHBS:4:1+1'"
		} else {
			reply = "HNHBK:1:3+000000000200+300+dlg-001+2'HIKAZ:2:6@100@" + sampleMT940 + "'HNHBS:3:1+2'"
			// Fix length prefix syntax to match @len@
			reply = "HNHBK:1:3+000000000200+300+dlg-001+2'HIKAZ:2:6+@100@" + sampleMT940 + "'HNHBS:3:1+2'"
		}
		_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString([]byte(reply))))
	}))
	defer mockBank.Close()

	cli := NewClient(mockBank.Client())
	cfg := Config{
		BLZ:         "50010517",
		FinTSURL:    mockBank.URL,
		UserID:      "1234567890",
		AccountIBAN: "DE89370400440532013000",
		AccountName: "ING FinTS Giro",
	}

	out1, err := cli.FetchReadOnly(context.Background(), cfg, "ephemeral-pin-123", nil)
	if err != nil {
		t.Fatalf("FetchReadOnly step 1: %v", err)
	}
	if !out1.ChallengeRequired || out1.DialogID != "dlg-001" || out1.OrderRef != "ref-tan-1" {
		t.Fatalf("expected SCA challenge, got %+v", out1)
	}

	out2, err := cli.SubmitTAN(context.Background(), cfg, "ephemeral-pin-123", out1.DialogID, out1.OrderRef, "123456")
	if err != nil {
		t.Fatalf("SubmitTAN step 2: %v", err)
	}
	if out2.ChallengeRequired || out2.Result == nil || len(out2.Result.Accounts) != 1 || len(out2.Result.Transactions) != 2 {
		t.Fatalf("expected completed MT940 sync result, got %+v", out2)
	}
	if out2.Result.Accounts[0].BalanceMinor != 345051 {
		t.Fatalf("expected balance 345051, got %d", out2.Result.Accounts[0].BalanceMinor)
	}
}

// The dialog carries the PIN, so only https (or a gateway on this machine) is accepted.
func TestFinTSURLSafety(t *testing.T) {
	for u, ok := range map[string]bool{
		"https://fints.bank.example/fints": true, "http://127.0.0.1:9000": true, "http://fints.bank.example/fints": false,
		"http://localhost.bank.example": false, "https://169.254.169.254/": false, "ftp://bank.example": false, "": false,
	} {
		if err := ValidateConfig(Config{BLZ: "12030000", FinTSURL: u, UserID: "synthetic"}); (err == nil) != ok {
			t.Errorf("%q: %v, want accepted=%v", u, err, ok)
		}
	}
}
