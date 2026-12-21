package importer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseOpenbankPayJSONCaptureEnvelope(t *testing.T) {
	payload := `{
		"source": "openbankpay-portal",
		"responses": [
			{
				"url": "https://kunden.openbankpay.com/api/overview",
				"body": {
					"maskedPan": "4546 **** **** 4242",
					"currency": "EUR",
					"currentBalance": -184.50,
					"currentAmountAuthorized": 219.40,
					"availableAmount": 1780.60,
					"limit": 2000.00,
					"composeData": {
						"currentBalance": -999.99,
						"limit": 2000.00
					}
				}
			},
			{
				"url": "https://kunden.openbankpay.com/api/movements",
				"body": {
					"movements": [
						{
							"transactionId": "tx-1",
							"bookingDate": "2026-12-15",
							"merchantName": "AMAZON EU SARL",
							"merchantCity": "LUXEMBOURG",
							"transactionStatusCode": "LIQUIDATED",
							"amounts": [{"currency": "EUR", "totalAmount": -49.99}]
						},
						{
							"transactionId": "tx-2",
							"operationDate": "18.12.2026",
							"merchantName": "PENDING CAFE",
							"transactionStatusCode": "AUTHORIZED",
							"amounts": [{"currency": "EUR", "totalAmount": "-4,50"}]
						},
						{
							"transactionId": "tx-declined",
							"bookingDate": "2026-12-18",
							"merchantName": "DECLINED SHOP",
							"transactionStatusCode": "DECLINED",
							"amounts": [{"currency": "EUR", "totalAmount": -99.00}]
						}
					]
				}
			},
			{
				"url": "https://kunden.openbankpay.com/api/movements?page=1",
				"body": [
					{
						"transactionId": "tx-1",
						"bookingDate": "2026-12-15",
						"merchantName": "AMAZON EU SARL",
						"transactionStatusCode": "AUTHORIZED",
						"amounts": [{"currency": "EUR", "totalAmount": -49.99}]
					}
				]
			}
		]
	}`

	fixedNow := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	res, err := ParseOpenbankPayJSON(strings.NewReader(payload), OpenbankPayOptions{Now: fixedNow})
	if err != nil {
		t.Fatalf("ParseOpenbankPayJSON failed: %v", err)
	}
	if !res.BalanceFound || res.BalanceMinor != -21940 {
		t.Fatalf("expected live balance incl. pending -21940 (availableAmount - limit, ignoring composeData), got found=%v minor=%d", res.BalanceFound, res.BalanceMinor)
	}
	if res.CreditLimitMinor == nil || *res.CreditLimitMinor != 200000 {
		t.Fatalf("expected credit limit 200000, got %v", res.CreditLimitMinor)
	}
	if res.AvailableAmountMinor == nil || *res.AvailableAmountMinor != 178060 {
		t.Fatalf("expected available amount 178060, got %v", res.AvailableAmountMinor)
	}
	if res.CardLast4 != "4242" || res.AccountName != "Amazon Visa •••• 4242" {
		t.Fatalf("unexpected card identity: last4=%q name=%q", res.CardLast4, res.AccountName)
	}
	if len(res.SyncResult.Accounts) != 1 {
		t.Fatalf("expected 1 account, got %d", len(res.SyncResult.Accounts))
	}
	acct := res.SyncResult.Accounts[0]
	if acct.AccountType != "credit_card" || acct.BankName != "Openbank Pay" || acct.Identity != "card_last4:4242" {
		t.Fatalf("unexpected account snapshot: %+v", acct)
	}
	if res.BookedCount != 1 || res.PendingCount != 1 || len(res.SyncResult.Transactions) != 2 {
		t.Fatalf("expected 1 booked + 1 pending (declined skipped, dup tx-1 merged), got booked=%d pending=%d total=%d",
			res.BookedCount, res.PendingCount, len(res.SyncResult.Transactions))
	}
	if res.SyncResult.Transactions[0].Status != "booked" || res.SyncResult.Transactions[0].AmountMinor != -4999 {
		t.Fatalf("unexpected tx[0]: %+v", res.SyncResult.Transactions[0])
	}
	if res.SyncResult.Transactions[1].Status != "pending" || res.SyncResult.Transactions[1].AmountMinor != -450 {
		t.Fatalf("unexpected tx[1]: %+v", res.SyncResult.Transactions[1])
	}
}

func TestParseOpenbankPayJSONZeroBalanceAndSchemaChanged(t *testing.T) {
	// Zero balance card position alone is valid.
	zeroRes, err := ParseOpenbankPayJSON(strings.NewReader(`{
		"currentBalance": 0,
		"availableAmount": 2000.00,
		"limit": 2000.00,
		"currency": "EUR"
	}`), OpenbankPayOptions{})
	if err != nil {
		t.Fatalf("zero balance capture failed: %v", err)
	}
	if !zeroRes.BalanceFound || zeroRes.BalanceMinor != 0 {
		t.Fatalf("expected found zero balance, got found=%v minor=%d", zeroRes.BalanceFound, zeroRes.BalanceMinor)
	}

	// Unrecognized schema must fail loudly with ErrPortalSchemaChanged.
	_, err = ParseOpenbankPayJSON(strings.NewReader(`{"hello":"world","items":[{"foo":"bar"}]}`), OpenbankPayOptions{})
	if !errors.Is(err, ErrPortalSchemaChanged) {
		t.Fatalf("expected ErrPortalSchemaChanged, got %v", err)
	}
}

func TestParseOpenbankPayDemoFixture(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "..", "..", "docs", "demo", "sample-openbankpay.json"))
	if err != nil {
		t.Fatalf("open demo fixture: %v", err)
	}
	defer f.Close()
	res, err := ParseOpenbankPayJSON(f, OpenbankPayOptions{})
	if err != nil {
		t.Fatalf("parse demo fixture: %v", err)
	}
	if !res.BalanceFound || res.BalanceMinor != -21940 || res.BookedCount != 3 || res.PendingCount != 1 {
		t.Fatalf("unexpected demo fixture parse: %+v", res)
	}
}

func TestParseOpenbankPayCardsV3PositiveDebtSignAndLast4DigitsPan(t *testing.T) {
	// Mirrors live /cb-api-cards/v3/cards response where creditDetails reports debt as
	// positive currentBalance alongside limit and availableAmount < limit.
	debtPayload := `{
		"elements": [{
			"last4DigitsPan": "4242",
			"currencyCode": "EUR",
			"creditDetails": {
				"availableAmount": 4964.92,
				"drawnAmount": 0.0,
				"limit": 8000.0,
				"currentBalance": 2920.49
			}
		}]
	}`
	res, err := ParseOpenbankPayJSON(strings.NewReader(debtPayload), OpenbankPayOptions{})
	if err != nil {
		t.Fatalf("ParseOpenbankPayJSON debt payload: %v", err)
	}
	if res.CardLast4 != "4242" || res.AccountName != "Amazon Visa •••• 4242" {
		t.Fatalf("expected last4 4242, got last4=%q name=%q", res.CardLast4, res.AccountName)
	}
	if !res.BalanceFound || res.BalanceMinor != -303508 {
		t.Fatalf("expected negative credit-card debt incl. pending -303508 (availableAmount - limit), got found=%v minor=%d", res.BalanceFound, res.BalanceMinor)
	}
	if res.CreditLimitMinor == nil || *res.CreditLimitMinor != 800000 || res.AvailableAmountMinor == nil || *res.AvailableAmountMinor != 496492 {
		t.Fatalf("unexpected limit/avail: limit=%v avail=%v", res.CreditLimitMinor, res.AvailableAmountMinor)
	}

	// Genuine card overpayment (availableAmount > limit) must remain positive.
	overpayPayload := `{
		"elements": [{
			"last4DigitsPan": "4242",
			"currencyCode": "EUR",
			"creditDetails": {
				"availableAmount": 2150.00,
				"limit": 2000.00,
				"currentBalance": 150.00
			}
		}]
	}`
	overRes, err := ParseOpenbankPayJSON(strings.NewReader(overpayPayload), OpenbankPayOptions{})
	if err != nil {
		t.Fatalf("ParseOpenbankPayJSON overpayment: %v", err)
	}
	if overRes.BalanceMinor != 15000 {
		t.Fatalf("expected positive overpayment +15000, got %d", overRes.BalanceMinor)
	}
}
