package enablebanking

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/domain"
)

const ProviderName = "enable_banking"

// Config is stored AES-256-GCM encrypted in connections.encrypted_config.
type Config struct {
	AppID         string           `json:"app_id"`
	PrivateKeyPEM string           `json:"private_key_pem"`
	BaseURL       string           `json:"base_url,omitempty"`
	SessionID     string           `json:"session_id"`
	Accounts      []SessionAccount `json:"accounts,omitempty"`
}

// Connector implements connector.Connector for Enable Banking read-only AIS.
type Connector struct {
	httpClient *http.Client
}

// NewConnector constructs an Enable Banking connector adapter.
func NewConnector(httpClient *http.Client) *Connector {
	return &Connector{httpClient: httpClient}
}

func (c *Connector) Provider() string {
	return ProviderName
}

// Sync fetches balances and incremental transactions for all accounts in the AIS session.
func (c *Connector) Sync(ctx context.Context, cfgJSON []byte, since *time.Time) (*connector.SyncResult, error) {
	var cfg Config
	if err := json.Unmarshal(cfgJSON, &cfg); err != nil {
		return nil, fmt.Errorf("decode enable_banking config: %w", err)
	}
	if strings.TrimSpace(cfg.SessionID) == "" {
		return nil, errors.New("enable_banking session_id is missing; complete OAuth authorization first")
	}

	client, err := NewClient(cfg.AppID, []byte(cfg.PrivateKeyPEM), cfg.BaseURL, c.httpClient)
	if err != nil {
		return nil, err
	}

	sess, err := client.GetSession(ctx, cfg.SessionID)
	if err != nil {
		return nil, fmt.Errorf("fetch enable_banking session: %w", err)
	}

	var consentExpires *time.Time
	if sess.Access.ValidUntil != "" {
		if t, err := time.Parse(time.RFC3339Nano, sess.Access.ValidUntil); err == nil {
			u := t.UTC()
			consentExpires = &u
		} else if t, err := time.Parse(time.RFC3339, sess.Access.ValidUntil); err == nil {
			u := t.UTC()
			consentExpires = &u
		}
	}

	accounts := mergeSessionAccounts(sess.Accounts, cfg.Accounts)

	// Look back 7 days before last sync to catch pending -> booked transitions cleanly.
	var dateFrom *time.Time
	if since != nil {
		t := since.UTC().AddDate(0, 0, -7)
		dateFrom = &t
	}

	res := &connector.SyncResult{
		ConsentExpiresAt: consentExpires,
	}

	now := time.Now().UTC()
	for _, acc := range accounts {
		balList, err := client.GetBalances(ctx, acc.UID)
		if err != nil {
			return nil, fmt.Errorf("get balances for account %s: %w", acc.UID, err)
		}
		balMinor, balCur, balUpdated := selectPreferredBalance(balList, acc.Currency, now)

		name := strings.TrimSpace(acc.Name)
		if name == "" {
			name = strings.TrimSpace(acc.Product)
		}
		if name == "" {
			name = "Bank Account " + acc.UID
		}

		res.Accounts = append(res.Accounts, connector.AccountSnapshot{
			ExternalID:       acc.UID,
			Name:             name,
			IBAN:             acc.AccountID.IBAN,
			AccountType:      mapCashAccountType(acc.CashAccountType),
			Currency:         balCur,
			BalanceMinor:     balMinor,
			BalanceUpdatedAt: &balUpdated,
		})

		rawTxs, err := client.GetTransactions(ctx, acc.UID, dateFrom)
		if err != nil {
			return nil, fmt.Errorf("get transactions for account %s: %w", acc.UID, err)
		}
		for _, rt := range rawTxs {
			snap, err := normalizeTransaction(acc.UID, rt, balCur)
			if err != nil {
				continue
			}
			res.Transactions = append(res.Transactions, snap)
		}
	}

	if len(accounts) > 0 {
		cfg.Accounts = accounts
		if updated, err := json.Marshal(cfg); err == nil {
			res.UpdatedConfigJSON = updated
		}
	}

	return res, nil
}

func mergeSessionAccounts(live, cached []SessionAccount) []SessionAccount {
	if len(live) == 0 {
		return cached
	}
	cachedByUID := make(map[string]SessionAccount, len(cached))
	for _, c := range cached {
		if c.UID != "" {
			cachedByUID[c.UID] = c
		}
	}
	merged := make([]SessionAccount, 0, len(live))
	for _, a := range live {
		if prev, ok := cachedByUID[a.UID]; ok {
			if strings.TrimSpace(a.Name) == "" {
				a.Name = prev.Name
			}
			if strings.TrimSpace(a.Product) == "" {
				a.Product = prev.Product
			}
			if strings.TrimSpace(a.Currency) == "" {
				a.Currency = prev.Currency
			}
			if strings.TrimSpace(a.CashAccountType) == "" {
				a.CashAccountType = prev.CashAccountType
			}
			if strings.TrimSpace(a.AccountID.IBAN) == "" {
				a.AccountID.IBAN = prev.AccountID.IBAN
			}
		}
		merged = append(merged, a)
	}
	return merged
}

func selectPreferredBalance(balances []Balance, fallbackCurrency string, fallbackTime time.Time) (int64, string, time.Time) {
	cur := strings.ToUpper(strings.TrimSpace(fallbackCurrency))
	if cur == "" {
		cur = "EUR"
	}
	if len(balances) == 0 {
		return 0, cur, fallbackTime
	}

	// Prefer closing booked (CLBD), then interim available (ITAV), then expected (XPCD).
	priority := map[string]int{"CLBD": 1, "ITAV": 2, "XPCD": 3, "ITBD": 4}
	best := balances[0]
	bestRank := 99
	for _, b := range balances {
		r, ok := priority[strings.ToUpper(b.BalanceType)]
		if !ok {
			r = 50
		}
		if r < bestRank {
			best = b
			bestRank = r
		}
	}

	if best.BalanceAmount.Currency != "" {
		cur = strings.ToUpper(strings.TrimSpace(best.BalanceAmount.Currency))
	}
	minor, err := domain.ParseDecimalToMinor(best.BalanceAmount.Amount, cur)
	if err != nil {
		minor = 0
	}
	refTime := fallbackTime
	if best.ReferenceDate != "" {
		if t, err := time.Parse("2006-01-02", best.ReferenceDate); err == nil {
			refTime = t.UTC()
		}
	}
	return minor, cur, refTime
}

func normalizeTransaction(accountUID string, rt RawTransaction, fallbackCurrency string) (connector.TransactionSnapshot, error) {
	cur := strings.ToUpper(strings.TrimSpace(rt.TransactionAmount.Currency))
	if cur == "" {
		cur = fallbackCurrency
	}
	if cur == "" {
		cur = "EUR"
	}

	amountMinor, err := domain.ParseDecimalToMinor(rt.TransactionAmount.Amount, cur)
	if err != nil {
		return connector.TransactionSnapshot{}, err
	}

	ind := strings.ToUpper(strings.TrimSpace(rt.CreditDebitIndicator))
	switch ind {
	case "DBIT":
		if amountMinor > 0 {
			amountMinor = -amountMinor
		}
	case "CRDT":
		if amountMinor < 0 {
			amountMinor = -amountMinor
		}
	}

	bookingDate := time.Now().UTC()
	if rt.BookingDate != "" {
		if t, err := time.Parse("2006-01-02", rt.BookingDate); err == nil {
			bookingDate = t.UTC()
		}
	} else if rt.ValueDate != "" {
		if t, err := time.Parse("2006-01-02", rt.ValueDate); err == nil {
			bookingDate = t.UTC()
		}
	}

	var valueDate *time.Time
	if rt.ValueDate != "" {
		if t, err := time.Parse("2006-01-02", rt.ValueDate); err == nil {
			u := t.UTC()
			valueDate = &u
		}
	}

	counterpartyName := ""
	counterpartyIBAN := ""
	if amountMinor < 0 {
		if rt.Creditor != nil && rt.Creditor.Name != "" {
			counterpartyName = rt.Creditor.Name
		} else if rt.Debtor != nil {
			counterpartyName = rt.Debtor.Name
		}
		if rt.CreditorAccount != nil {
			counterpartyIBAN = rt.CreditorAccount.IBAN
		}
	} else {
		if rt.Debtor != nil && rt.Debtor.Name != "" {
			counterpartyName = rt.Debtor.Name
		} else if rt.Creditor != nil {
			counterpartyName = rt.Creditor.Name
		}
		if rt.DebtorAccount != nil {
			counterpartyIBAN = rt.DebtorAccount.IBAN
		}
	}

	extID := strings.TrimSpace(rt.EntryReference)
	if extID == "" {
		extID = strings.TrimSpace(rt.TransactionID)
	}

	status := "booked"
	if strings.EqualFold(rt.Status, "PDNG") || strings.EqualFold(rt.Status, "pending") {
		status = "pending"
	}

	rawJSON, _ := json.Marshal(rt)

	return connector.TransactionSnapshot{
		AccountExternalID: accountUID,
		ExternalID:        extID,
		BookingDate:       bookingDate,
		ValueDate:         valueDate,
		AmountMinor:       amountMinor,
		Currency:          cur,
		CounterpartyName:  strings.TrimSpace(counterpartyName),
		CounterpartyIBAN:  strings.TrimSpace(counterpartyIBAN),
		RemittanceInfo:    strings.TrimSpace(strings.Join(rt.RemittanceInformation, " ")),
		Status:            status,
		RawPayload:        string(rawJSON),
	}, nil
}

func mapCashAccountType(t string) string {
	switch strings.ToUpper(strings.TrimSpace(t)) {
	case "SVGS":
		return "savings"
	case "CARD":
		return "card"
	case "CASH":
		return "cash"
	case "OTHR":
		return "brokerage_cash"
	default:
		return "checking"
	}
}
