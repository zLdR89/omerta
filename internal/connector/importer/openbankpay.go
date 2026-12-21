package importer

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/domain"
)

// ErrPortalSchemaChanged signals that an Openbank Pay portal capture was valid JSON
// but contained neither a recognizable card position nor any recognizable transactions.
var ErrPortalSchemaChanged = errors.New("portal_schema_changed")

// OpenbankPayOptions customizes Amazon Visa / Openbank Pay portal JSON parsing.
type OpenbankPayOptions struct {
	AccountName     string
	CardLast4       string
	DefaultCurrency string
	Now             time.Time
}

// OpenbankPayResult wraps the normalized SyncResult together with card balance metadata
// extracted from the Openbank Pay portal capture.
type OpenbankPayResult struct {
	SyncResult            *connector.SyncResult
	AccountName           string
	CardLast4             string
	Currency              string
	BalanceFound          bool
	BalanceMinor          int64
	CreditLimitMinor      *int64
	AvailableAmountMinor  *int64
	AuthorizedAmountMinor *int64
	BookedCount           int
	PendingCount          int
}

const maxOpenbankPayMinor int64 = 1_000_000_000_000_000 // 10 trillion in minor units

var (
	obpDateKeys = []string{
		"bookingdate", "booking_date", "bookeddate", "booked_date",
		"operationdate", "operation_date", "transactiondate", "transaction_date",
		"postingdate", "posting_date", "postdate", "post_date",
		"chargedate", "charge_date", "valuedate", "value_date",
		"date", "datum", "bookingdatetime", "timestamp",
	}
	obpValueDateKeys = []string{
		"valuedate", "value_date", "settlementdate", "settlement_date",
		"liquidationdate", "liquidation_date",
	}
	obpMerchantKeys = []string{
		"merchantname", "merchant_name", "merchant",
		"counterpartyname", "counterparty_name", "counterparty",
		"description", "concept", "title", "name", "text", "beschreibung",
	}
	obpRemittanceKeys = []string{
		"remittanceinformation", "remittance_information",
		"extendeddetails", "extended_details", "details",
		"purpose", "description", "concept", "reference",
	}
	obpAmountKeys = []string{
		"amounts", "signedamount", "signed_amount",
		"totalamount", "total_amount",
		"transactionamount", "transaction_amount",
		"billingamount", "billing_amount",
		"amount", "amountvalue", "amount_value",
		"betrag", "value", "localamount", "local_amount",
	}
	obpIDKeys = []string{
		"transactionid", "transaction_id",
		"movementid", "movement_id",
		"operationid", "operation_id",
		"identifier", "entryreference", "entry_reference",
		"referencenumber", "reference_number", "id",
	}
	obpIndicatorKeys = []string{
		"creditdebitindicator", "credit_debit_indicator",
		"debitcreditindicator", "debit_credit_indicator",
		"direction", "transactiontype", "transaction_type", "type",
	}
	obpStatusKeys = []string{
		"transactionstatuscode", "transaction_status_code",
		"statuscode", "status_code", "status", "state",
	}
	obpCardNumberKeys = []string{
		"last4digitspan", "last_4_digits_pan",
		"lastfourdigits", "last_four_digits", "cardlastfourdigits", "card_last_four_digits",
		"cardlast4", "card_last4", "endingdigits", "ending_digits",
		"maskedpan", "masked_pan", "cardnumbermasked", "card_number_masked",
		"cardnumber", "card_number", "pan", "cmscardid", "cms_card_id", "cardalias", "card_alias",
	}
)

type obpCardPosition struct {
	found            bool
	balanceMinor     int64
	currency         string
	creditLimit      *int64
	availableAmount  *int64
	authorizedAmount *int64
}

// ParseOpenbankPayJSON parses one or more JSON responses captured from the Openbank Pay
// (Amazon Visa) customer portal into a normalized connector.SyncResult using strictly
// integer minor-unit arithmetic (zero floats).
func ParseOpenbankPayJSON(r io.Reader, opts OpenbankPayOptions) (*OpenbankPayResult, error) {
	raw, err := io.ReadAll(io.LimitReader(r, 25<<20))
	if err != nil {
		return nil, fmt.Errorf("read openbankpay json: %w", err)
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, fmt.Errorf("%w: empty JSON payload", ErrPortalSchemaChanged)
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("invalid JSON payload: %w", err)
	}

	curDefault := strings.ToUpper(strings.TrimSpace(opts.DefaultCurrency))
	if len(curDefault) != 3 {
		curDefault = "EUR"
	}
	now := opts.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	// Unwrap optional capture envelope metadata if present at the root.
	accountName := strings.TrimSpace(opts.AccountName)
	cardLast4 := extractLast4Digits(opts.CardLast4)
	roots := []any{root}
	if obj, ok := root.(map[string]any); ok {
		if accountName == "" {
			if s, ok := getStringCI(obj, "account_name", "accountname"); ok {
				accountName = s
			}
		}
		if cardLast4 == "" {
			if s, ok := getStringCI(obj, "card_last4", "cardlast4", "last4"); ok {
				cardLast4 = extractLast4Digits(s)
			}
		}
		if c, ok := getStringCI(obj, "currency"); ok && len(c) == 3 {
			curDefault = strings.ToUpper(c)
		}
		if v, ok := getCI(obj, "responses"); ok {
			if arr, ok := v.([]any); ok {
				roots = unwrapCaptureResponses(arr)
			}
		} else if v, ok := getCI(obj, "payload"); ok {
			roots = []any{v}
		}
	}

	var pos obpCardPosition
	var detectedLast4 string
	var primaryTxs []connector.TransactionSnapshot
	var fallbackTxs []connector.TransactionSnapshot

	for _, item := range roots {
		walkOpenbankPay(item, curDefault, false, &pos, &detectedLast4, &primaryTxs, &fallbackTxs)
	}

	if cardLast4 == "" {
		cardLast4 = detectedLast4
	}
	txs := primaryTxs
	if len(txs) == 0 {
		txs = fallbackTxs
	}

	if !pos.found && len(txs) == 0 {
		return nil, fmt.Errorf("%w: no recognizable Openbank Pay card balance or transactions found in JSON payload", ErrPortalSchemaChanged)
	}

	currency := curDefault
	if pos.currency != "" {
		currency = pos.currency
	} else if len(txs) > 0 && txs[0].Currency != "" {
		currency = txs[0].Currency
	}

	acctExt := "openbankpay:amazon-visa"
	acctIdentity := "openbankpay:amazon-visa"
	if cardLast4 != "" {
		acctExt = "openbankpay:card:" + cardLast4
		acctIdentity = "card_last4:" + cardLast4
	}
	if accountName == "" {
		if cardLast4 != "" {
			accountName = "Amazon Visa •••• " + cardLast4
		} else {
			accountName = "Amazon Visa"
		}
	}

	deduped := dedupeOpenbankPayTxs(txs, acctExt)

	bookedCount := 0
	pendingCount := 0
	for _, tx := range deduped {
		if tx.Status == "pending" {
			pendingCount++
		} else {
			bookedCount++
		}
	}

	acctSnap := connector.AccountSnapshot{
		ExternalID:  acctExt,
		BankName:    "Openbank Pay",
		Product:     "Amazon Visa",
		Name:        accountName,
		Identity:    acctIdentity,
		AccountType: "credit_card",
		Currency:    currency,
	}
	if pos.found {
		acctSnap.BalanceMinor = pos.balanceMinor
		acctSnap.BalanceUpdatedAt = &now
	}

	return &OpenbankPayResult{
		SyncResult: &connector.SyncResult{
			Accounts:     []connector.AccountSnapshot{acctSnap},
			Transactions: deduped,
		},
		AccountName:           accountName,
		CardLast4:             cardLast4,
		Currency:              currency,
		BalanceFound:          pos.found,
		BalanceMinor:          pos.balanceMinor,
		CreditLimitMinor:      pos.creditLimit,
		AvailableAmountMinor:  pos.availableAmount,
		AuthorizedAmountMinor: pos.authorizedAmount,
		BookedCount:           bookedCount,
		PendingCount:          pendingCount,
	}, nil
}

func unwrapCaptureResponses(items []any) []any {
	out := make([]any, 0, len(items))
	for _, item := range items {
		switch v := item.(type) {
		case string:
			// Allow stringified JSON responses inside the envelope.
			dec := json.NewDecoder(strings.NewReader(v))
			dec.UseNumber()
			var parsed any
			if err := dec.Decode(&parsed); err == nil {
				out = append(out, parsed)
			}
		case map[string]any:
			if body, ok := getCI(v, "body", "json"); ok {
				if s, ok := body.(string); ok {
					dec := json.NewDecoder(strings.NewReader(s))
					dec.UseNumber()
					var parsed any
					if err := dec.Decode(&parsed); err == nil {
						out = append(out, parsed)
						continue
					}
				}
				out = append(out, body)
				continue
			}
			out = append(out, v)
		default:
			out = append(out, v)
		}
	}
	return out
}

func walkOpenbankPay(
	node any,
	defaultCurrency string,
	inComposeData bool,
	pos *obpCardPosition,
	last4 *string,
	primaryTxs *[]connector.TransactionSnapshot,
	fallbackTxs *[]connector.TransactionSnapshot,
) {
	switch v := node.(type) {
	case map[string]any:
		if *last4 == "" {
			if rawCard, ok := getStringCI(v, obpCardNumberKeys...); ok {
				if l4 := extractLast4Digits(rawCard); l4 != "" {
					*last4 = l4
				}
			}
		}

		// Live card balance position (historical composeData is excluded).
		if !inComposeData {
			if extracted, ok := extractCardPosition(v, defaultCurrency); ok {
				*pos = extracted
			}
		}

		// Traverse children in sorted key order for 100% deterministic extraction.
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			childCompose := inComposeData || strings.EqualFold(k, "composedata") || strings.EqualFold(k, "compose_data")
			walkOpenbankPay(v[k], defaultCurrency, childCompose, pos, last4, primaryTxs, fallbackTxs)
		}

	case []any:
		// Check whether this array is a transaction list.
		parsedRows := make([]connector.TransactionSnapshot, 0, len(v))
		for _, elem := range v {
			obj, ok := elem.(map[string]any)
			if !ok {
				continue
			}
			if *last4 == "" {
				if rawCard, ok := getStringCI(obj, obpCardNumberKeys...); ok {
					if l4 := extractLast4Digits(rawCard); l4 != "" {
						*last4 = l4
					}
				}
			}
			if tx, ok := parseOpenbankPayTx(obj, defaultCurrency); ok {
				parsedRows = append(parsedRows, tx)
			}
		}
		if len(parsedRows) > 0 {
			if inComposeData {
				*fallbackTxs = append(*fallbackTxs, parsedRows...)
			} else {
				*primaryTxs = append(*primaryTxs, parsedRows...)
			}
			return
		}
		for _, elem := range v {
			walkOpenbankPay(elem, defaultCurrency, inComposeData, pos, last4, primaryTxs, fallbackTxs)
		}
	}
}

func extractCardPosition(obj map[string]any, defaultCurrency string) (obpCardPosition, bool) {
	balVal, hasBal := getCI(obj,
		"currentbalance", "current_balance",
		"bookedbalance", "booked_balance",
		"settledbalance", "settled_balance",
		"drawnamount", "drawn_amount",
		"usedamount", "used_amount",
		"spentamount", "spent_amount",
	)
	if !hasBal {
		return obpCardPosition{}, false
	}
	// Require at least one companion card-position field so loose balance fields on
	// historical statements or sub-objects are not misread as the live card position.
	_, hasAvail := getCI(obj, "availableamount", "available_amount", "availablecredit", "available_credit", "availablebalance", "available_balance")
	_, hasLimit := getCI(obj, "limit", "creditlimit", "credit_limit", "cardlimit", "card_limit")
	_, hasAuth := getCI(obj, "currentamountauthorized", "current_amount_authorized", "authorizedamount", "pendingamount", "pending_amount")
	_, hasCard := getCI(obj, "cardnumber", "card_number", "maskedpan", "masked_pan", "lastfourdigits", "cardlastfourdigits", "pan", "cardid", "contractid")
	if !hasAvail && !hasLimit && !hasAuth && !hasCard {
		return obpCardPosition{}, false
	}

	cur := extractCurrencyFromObj(obj, defaultCurrency)
	balMinor, balCur, ok := parseAmountValue(balVal, cur)
	if !ok {
		return obpCardPosition{}, false
	}
	if balCur != "" {
		cur = balCur
	}

	out := obpCardPosition{
		found:        true,
		balanceMinor: balMinor,
		currency:     cur,
	}
	if v, ok := getCI(obj, "limit", "creditlimit", "credit_limit", "cardlimit", "card_limit"); ok {
		if m, _, ok := parseAmountValue(v, cur); ok {
			out.creditLimit = &m
		}
	}
	if v, ok := getCI(obj, "availableamount", "available_amount", "availablecredit", "available_credit", "availablebalance", "available_balance"); ok {
		if m, _, ok := parseAmountValue(v, cur); ok {
			out.availableAmount = &m
		}
	}
	if v, ok := getCI(obj, "currentamountauthorized", "current_amount_authorized", "authorizedamount", "pendingamount", "pending_amount"); ok {
		if m, _, ok := parseAmountValue(v, cur); ok {
			out.authorizedAmount = &m
		}
	}
	// When both credit limit and available amount are present (Openbank Pay's
	// /cb-api-cards/v3/cards creditDetails), compute the effective card balance including
	// pending authorizations: availableAmount - limit (negative when owing, 0 when settled,
	// positive on genuine overpayment). This ensures upcoming card debits reflect both booked
	// charges and pending holds accurately in net-worth / liquidity calculations.
	if out.creditLimit != nil && *out.creditLimit > 0 && out.availableAmount != nil {
		out.balanceMinor = *out.availableAmount - *out.creditLimit
	}
	return out, true
}

func parseOpenbankPayTx(obj map[string]any, defaultCurrency string) (connector.TransactionSnapshot, bool) {
	// Reject declined / cancelled / reversed authorizations cleanly.
	status := "booked"
	if rawStatus, ok := getStringCI(obj, obpStatusKeys...); ok {
		upper := strings.ToUpper(strings.TrimSpace(rawStatus))
		switch upper {
		case "AUTHORIZED", "AUTHORISED", "PENDING", "PRE_AUTHORIZED", "PREAUTHORIZED", "HOLD":
			status = "pending"
		case "CANCELLED", "CANCELED", "DECLINED", "REJECTED", "REVERSED", "FAILED", "DENIED":
			return connector.TransactionSnapshot{}, false
		case "LIQUIDATED", "BOOKED", "POSTED", "SETTLED", "COMPLETED", "":
			status = "booked"
		}
	}

	dateVal, hasDate := getCI(obj, obpDateKeys...)
	if !hasDate {
		return connector.TransactionSnapshot{}, false
	}
	bookingDate, ok := parsePortalDate(dateVal)
	if !ok {
		return connector.TransactionSnapshot{}, false
	}

	amtVal, hasAmt := getCI(obj, obpAmountKeys...)
	if !hasAmt {
		return connector.TransactionSnapshot{}, false
	}
	cur := extractCurrencyFromObj(obj, defaultCurrency)
	amtMinor, amtCur, ok := parseAmountValue(amtVal, cur)
	if !ok {
		return connector.TransactionSnapshot{}, false
	}
	if amtCur != "" {
		cur = amtCur
	}

	// Apply explicit credit/debit indicator when present; otherwise keep Openbank Pay's native sign.
	if ind, ok := getStringCI(obj, obpIndicatorKeys...); ok {
		switch strings.ToUpper(strings.TrimSpace(ind)) {
		case "DBIT", "DEBIT", "DR", "PURCHASE", "CHARGE", "OUTFLOW":
			if amtMinor > 0 {
				amtMinor = -amtMinor
			}
		case "CRDT", "CREDIT", "CR", "REFUND", "PAYMENT", "REPAYMENT", "CASHBACK", "INFLOW":
			if amtMinor < 0 {
				amtMinor = -amtMinor
			}
		}
	}

	merchant := extractTextCI(obj, obpMerchantKeys...)
	remittance := extractTextCI(obj, obpRemittanceKeys...)
	if merchant == "" && remittance == "" {
		return connector.TransactionSnapshot{}, false
	}
	if merchant == "" {
		merchant = remittance
	}
	if strings.EqualFold(remittance, merchant) {
		remittance = ""
	}
	if city, ok := getStringCI(obj, "merchantcity", "merchant_city", "city"); ok && city != "" {
		if remittance == "" {
			remittance = city
		} else if !strings.Contains(strings.ToLower(remittance), strings.ToLower(city)) {
			remittance = remittance + " · " + city
		}
	}

	var valDate *time.Time
	if vdv, ok := getCI(obj, obpValueDateKeys...); ok {
		if vt, ok := parsePortalDate(vdv); ok {
			valDate = &vt
		}
	}

	extID := ""
	if v, ok := getCI(obj, obpIDKeys...); ok {
		extID = scalarToString(v)
	}

	return connector.TransactionSnapshot{
		ExternalID:       extID,
		BookingDate:      bookingDate,
		ValueDate:        valDate,
		AmountMinor:      amtMinor,
		Currency:         cur,
		CounterpartyName: merchant,
		RemittanceInfo:   remittance,
		Status:           status,
	}, true
}

func dedupeOpenbankPayTxs(in []connector.TransactionSnapshot, acctExt string) []connector.TransactionSnapshot {
	out := make([]connector.TransactionSnapshot, 0, len(in))
	indexByKey := make(map[string]int, len(in))
	for _, tx := range in {
		tx.AccountExternalID = acctExt
		key := ""
		if strings.TrimSpace(tx.ExternalID) != "" {
			key = "id:" + strings.TrimSpace(tx.ExternalID)
		} else {
			key = fmt.Sprintf("f:%s|%d|%s|%s|%s",
				tx.BookingDate.UTC().Format("2006-01-02"),
				tx.AmountMinor,
				strings.ToUpper(tx.Currency),
				strings.ToLower(strings.TrimSpace(tx.CounterpartyName)),
				tx.Status,
			)
		}
		if idx, exists := indexByKey[key]; exists {
			// Prefer booked over pending when the same ExternalID is captured twice.
			if out[idx].Status == "pending" && tx.Status == "booked" {
				out[idx] = tx
			}
			continue
		}
		indexByKey[key] = len(out)
		out = append(out, tx)
	}
	return out
}

func extractCurrencyFromObj(obj map[string]any, fallback string) string {
	for _, k := range []string{"currency", "currencycode", "currency_code", "billingcurrency", "billing_currency"} {
		if s, ok := getStringCI(obj, k); ok && len(s) == 3 {
			return strings.ToUpper(s)
		}
	}
	return fallback
}

func parseAmountValue(v any, defaultCurrency string) (int64, string, bool) {
	switch x := v.(type) {
	case json.Number:
		m, err := domain.ParseDecimalToMinor(x.String(), defaultCurrency)
		if err != nil || m > maxOpenbankPayMinor || m < -maxOpenbankPayMinor {
			return 0, "", false
		}
		return m, defaultCurrency, true
	case string:
		m, err := domain.ParseDecimalToMinor(x, defaultCurrency)
		if err != nil || m > maxOpenbankPayMinor || m < -maxOpenbankPayMinor {
			return 0, "", false
		}
		return m, defaultCurrency, true
	case []any:
		// Openbank Pay frequently sends `amounts: [{currency: "EUR", totalAmount: -42.50}]`.
		// Prefer billing/EUR entry if multiple currencies exist; fall back to first entry.
		for _, elem := range x {
			if mObj, ok := elem.(map[string]any); ok {
				if cur := extractCurrencyFromObj(mObj, ""); cur == defaultCurrency {
					if m, c, ok := parseAmountValue(mObj, defaultCurrency); ok {
						return m, c, true
					}
				}
			}
		}
		for _, elem := range x {
			if m, c, ok := parseAmountValue(elem, defaultCurrency); ok {
				return m, c, true
			}
		}
		return 0, "", false
	case map[string]any:
		cur := extractCurrencyFromObj(x, defaultCurrency)
		for _, k := range []string{"totalamount", "total_amount", "amount", "value", "rawamount", "raw_amount", "localizedvalue", "raw"} {
			if sub, ok := getCI(x, k); ok {
				if m, c, ok := parseAmountValue(sub, cur); ok {
					return m, c, true
				}
			}
		}
		return 0, "", false
	default:
		return 0, "", false
	}
}

func parsePortalDate(v any) (time.Time, bool) {
	switch x := v.(type) {
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return time.Time{}, false
		}
		if t, err := parseFlexibleDate(s); err == nil {
			return t.UTC(), true
		}
		// Handle ISO timestamps with fractional seconds or timezone offsets without colon.
		if len(s) >= 10 {
			if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
				return t.UTC(), true
			}
		}
		return time.Time{}, false
	case json.Number:
		n, err := x.Int64()
		if err != nil || n <= 0 {
			return time.Time{}, false
		}
		// Epoch milliseconds vs epoch seconds.
		if n > 1_000_000_000_000 {
			return time.UnixMilli(n).UTC(), true
		}
		if n > 946_684_800 { // >= 2000-01-01
			return time.Unix(n, 0).UTC(), true
		}
		return time.Time{}, false
	default:
		return time.Time{}, false
	}
}

func getCI(obj map[string]any, keys ...string) (any, bool) {
	for _, want := range keys {
		for k, v := range obj {
			if v != nil && strings.EqualFold(k, want) {
				return v, true
			}
		}
	}
	return nil, false
}

func getStringCI(obj map[string]any, keys ...string) (string, bool) {
	v, ok := getCI(obj, keys...)
	if !ok {
		return "", false
	}
	s := scalarToString(v)
	if s == "" {
		return "", false
	}
	return s, true
}

func extractTextCI(obj map[string]any, keys ...string) string {
	for _, k := range keys {
		v, ok := getCI(obj, k)
		if !ok {
			continue
		}
		if s := valueToText(v); s != "" {
			return s
		}
	}
	return ""
}

func valueToText(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return strings.TrimSpace(x.String())
	case []any:
		parts := make([]string, 0, len(x))
		for _, elem := range x {
			if s := valueToText(elem); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " ")
	case map[string]any:
		return extractTextCI(x, obpMerchantKeys...)
	default:
		return ""
	}
}

func scalarToString(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return strings.TrimSpace(x.String())
	default:
		return ""
	}
}

// extractLast4Digits returns the last 4 ASCII digits from a masked PAN or card string
// (e.g. "4546 **** **** 4242" -> "4242"), never retaining the full card number.
func extractLast4Digits(raw string) string {
	var digits []rune
	for _, r := range raw {
		if unicode.IsDigit(r) && r <= '9' {
			digits = append(digits, r)
		}
	}
	if len(digits) < 4 {
		return ""
	}
	return string(digits[len(digits)-4:])
}
