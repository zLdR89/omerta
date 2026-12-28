package demo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/store"
)

// SandboxConnector implements connector.Connector with 100% in-memory simulated responses
// so demo/sandbox bank syncs NEVER perform outbound network requests.
type SandboxConnector struct {
	provider string
	counter  atomic.Int64
}

// NewSandboxConnector creates a simulated read-only bank connector for demo/sandbox mode.
func NewSandboxConnector(provider string) *SandboxConnector {
	return &SandboxConnector{provider: provider}
}

func (c *SandboxConnector) Provider() string {
	return c.provider
}

func (c *SandboxConnector) Sync(_ context.Context, configJSON []byte, _ *time.Time) (*connector.SyncResult, error) {
	var cfg struct {
		ASPSP             string `json:"aspsp"`
		AccountExternalID string `json:"account_external_id"`
		AccountName       string `json:"account_name"`
		Currency          string `json:"currency"`
	}
	_ = json.Unmarshal(configJSON, &cfg)

	extID := strings.TrimSpace(cfg.AccountExternalID)
	acctName := strings.TrimSpace(cfg.AccountName)
	cur := strings.ToUpper(strings.TrimSpace(cfg.Currency))
	iban := demoPrimaryIBAN
	acctType := "checking"
	balMinor := int64(684250)

	switch extID {
	case "ing-extra-konto":
		if acctName == "" {
			acctName = "ING Extra-Konto"
		}
		if cur == "" {
			cur = "EUR"
		}
		iban = ""
		acctType = "savings"
		balMinor = 1850000
	case "revolut-biz-eur":
		if acctName == "" {
			acctName = "Revolut Business EUR"
		}
		if cur == "" {
			cur = "EUR"
		}
		iban = ""
		balMinor = 3428000
	default:
		if extID == "" {
			extID = "c24-smart-giro"
		}
		if acctName == "" {
			acctName = "C24 Smart Giro"
		}
		if cur == "" {
			cur = "EUR"
		}
	}

	seq := c.counter.Add(1)
	now := time.Now().UTC()
	return &connector.SyncResult{
		Accounts: []connector.AccountSnapshot{
			{
				ExternalID:       extID,
				Name:             acctName,
				IBAN:             iban,
				AccountType:      acctType,
				Currency:         cur,
				BalanceMinor:     balMinor - (seq * 1840),
				BalanceUpdatedAt: &now,
			},
		},
		Transactions: []connector.TransactionSnapshot{
			{
				AccountExternalID: extID,
				ExternalID:        fmt.Sprintf("demo-sync-%s-%d-a", c.provider, seq),
				BookingDate:       now,
				AmountMinor:       -1290,
				Currency:          cur,
				CounterpartyName:  "Cafe Roestwerk",
				RemittanceInfo:    fmt.Sprintf("Simulated Live Sync #%d — Coffee & Lunch", seq),
				Status:            "booked",
			},
			{
				AccountExternalID: extID,
				ExternalID:        fmt.Sprintf("demo-sync-%s-%d-b", c.provider, seq),
				BookingDate:       now,
				AmountMinor:       -550,
				Currency:          cur,
				CounterpartyName:  "Stadtwerke Transit",
				RemittanceInfo:    fmt.Sprintf("Simulated Live Sync #%d — City Ticket", seq),
				Status:            "booked",
			},
		},
	}, nil
}

// SimulatedFinTSResult builds a realistic +2 transaction FinTS sync payload without dialing any bank.
func SimulatedFinTSResult(accountExternalID, accountName string) *connector.SyncResult {
	if strings.TrimSpace(accountExternalID) == "" {
		accountExternalID = "ing-extra-konto"
	}
	if strings.TrimSpace(accountName) == "" {
		accountName = "ING Extra-Konto"
	}
	now := time.Now().UTC()
	ts := now.UnixNano()
	return &connector.SyncResult{
		Accounts: []connector.AccountSnapshot{
			{
				ExternalID:       accountExternalID,
				Name:             accountName,
				AccountType:      "savings",
				Currency:         "EUR",
				BalanceMinor:     1852450,
				BalanceUpdatedAt: &now,
			},
		},
		Transactions: []connector.TransactionSnapshot{
			{
				AccountExternalID: accountExternalID,
				ExternalID:        fmt.Sprintf("demo-fints-%d-1", ts),
				BookingDate:       now,
				AmountMinor:       2450,
				Currency:          "EUR",
				CounterpartyName:  "ING Interest Credit",
				RemittanceInfo:    "Simulated FinTS Read-Only Interest Payout",
				Status:            "booked",
			},
			{
				AccountExternalID: accountExternalID,
				ExternalID:        fmt.Sprintf("demo-fints-%d-2", ts),
				BookingDate:       now,
				AmountMinor:       -1200,
				Currency:          "EUR",
				CounterpartyName:  "Baeckerei Kornfeld",
				RemittanceInfo:    "Simulated FinTS Read-Only Debit",
				Status:            "booked",
			},
		},
	}
}

// NewSandboxWebhookTransport returns an http.RoundTripper that intercepts ALL outbound webhook
// requests in sandbox mode to eliminate SSRF/abuse risk while returning realistic 200 OK responses.
func NewSandboxWebhookTransport() http.RoundTripper {
	return roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Body != nil {
			_, _ = io.Copy(io.Discard, io.LimitReader(req.Body, 1<<20))
			_ = req.Body.Close()
		}
		body := []byte(`{"status":"simulated","sandbox":true}`)
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(bytes.NewReader(body)),
			Request:    req,
		}, nil
	})
}

// NewSandboxECBTransport returns an http.RoundTripper that intercepts ECB daily FX XML requests
// in demo/sandbox mode with zero outbound network traffic and deterministic synthetic rates.
func NewSandboxECBTransport() http.RoundTripper {
	return roundTripFunc(func(req *http.Request) (*http.Response, error) {
		today := time.Now().UTC().Format("2006-01-02")
		xmlPayload := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref">
  <Cube>
    <Cube time="%s">
      <Cube currency="USD" rate="1.0850"/>
      <Cube currency="CHF" rate="0.9420"/>
      <Cube currency="GBP" rate="0.8450"/>
      <Cube currency="SEK" rate="11.4200"/>
      <Cube currency="NOK" rate="11.6800"/>
      <Cube currency="PLN" rate="4.2800"/>
      <Cube currency="DKK" rate="7.4580"/>
      <Cube currency="JPY" rate="164.20"/>
    </Cube>
  </Cube>
</gesmes:Envelope>`, today)
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"application/xml"}},
			Body:       io.NopCloser(strings.NewReader(xmlPayload)),
			Request:    req,
		}, nil
	})
}

// NewSandboxAITransport returns an http.RoundTripper that intercepts OpenAI-compatible
// /v1/chat/completions calls in-memory (zero outbound network traffic) after Omerta's
// real PII redaction layer has run, returning realistic deterministic category suggestions.
func NewSandboxAITransport() http.RoundTripper {
	return roundTripFunc(func(req *http.Request) (*http.Response, error) {
		var rawBody []byte
		if req.Body != nil {
			rawBody, _ = io.ReadAll(io.LimitReader(req.Body, 1<<20))
			_ = req.Body.Close()
		}

		var chatReq struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.Unmarshal(rawBody, &chatReq)

		userPayload := ""
		for _, m := range chatReq.Messages {
			if m.Role == "user" {
				userPayload = m.Content
			}
		}

		var innerJSON []byte
		var ask struct {
			Question string `json:"question"`
		}
		if json.Unmarshal([]byte(userPayload), &ask) == nil && ask.Question != "" {
			innerJSON, _ = json.Marshal(planDemoQuestion(ask.Question))
		} else {
			cat, conf, reason := classifyDemoTransaction(userPayload)
			innerJSON, _ = json.Marshal(map[string]any{
				"category_name": cat,
				"confidence":    conf,
				"reason":        reason,
			})
		}
		respPayload, _ := json.Marshal(map[string]any{
			"id":      "chatcmpl-omerta-demo",
			"object":  "chat.completion",
			"choices": []map[string]any{{"index": 0, "message": map[string]string{"role": "assistant", "content": string(innerJSON)}}},
		})
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(bytes.NewReader(respPayload)),
			Request:    req,
		}, nil
	})
}

// planDemoQuestion stands in for a model: it recognizes the usual words of a question.
func planDemoQuestion(question string) map[string]string {
	lower := strings.ToLower(question)
	pick := func(rules ...[2]string) string { // {"word|word", value}, first match wins
		for _, r := range rules {
			for _, w := range strings.Split(r[0], "|") {
				if strings.Contains(lower, w) {
					return r[1]
				}
			}
		}
		return ""
	}
	q := map[string]string{
		"kind": pick([2]string{"wetter|weather|aktie|stock|soll ich|should i|lösch|delete|überweise|kündige", "none"},
			[2]string{"budget", "budget"}, [2]string{"abo|vertrag|verträge|subscription|contract", "contracts"},
			[2]string{"auf meinen konten|kontostand|in my accounts|balance", "balance"},
			[2]string{"verdient|einnahmen|bekommen|earn|income|receive", "income"},
			[2]string{"wie oft|how often|how many", "count"}, [2]string{"größte|teuerste|largest|biggest", "largest"},
			[2]string{"ausgegeben|ausgaben|gebe ich|kostet|gekostet|gezahlt|spend|spent|cost|paid|expenses", "spending"}),
		"period": pick([2]string{"letzten monat|last month", "last_month"}, [2]string{"dieses jahr|this year", "this_year"},
			[2]string{"letztes jahr|last year", "last_year"}, [2]string{"12 monat|12 month", "last_12_months"},
			[2]string{"30 tage|30 days", "last_30_days"}, [2]string{"monat|month", "this_month"}, [2]string{"", "all"}),
		"category": pick([2]string{"lebensmittel|groceries", "Groceries"}, [2]string{"restaurant|essen|dining", "Dining"},
			[2]string{"auto|bahn|tanken|transport", "Transport"}, [2]string{"strom|utilities", "Utilities"},
			[2]string{"shopping|einkaufen", "Shopping"}, [2]string{"gesundheit|health", "Health"}),
		"group_by": pick([2]string{"wofür|what do i spend|nach kategorie|by category", "category"},
			[2]string{"läden|händler|merchants|shops", "merchant"}, [2]string{"pro monat|per month|nach monat|entwickelt", "month"}),
		"merchant": pick([2]string{"rewe", "REWE"}, [2]string{"edeka", "EDEKA"}, [2]string{"ikea", "IKEA"},
			[2]string{"amazon", "Amazon"}, [2]string{"person_1", "PERSON_1"}),
	}
	if q["kind"] == "" {
		q["kind"] = "none"
	}
	if q["kind"] == "budget" {
		q["period"] = "this_month"
	}
	return q
}

func classifyDemoTransaction(payload string) (category string, confidence int, reason string) {
	lower := strings.ToLower(payload)
	rules := []struct {
		keywords []string
		category string
		conf     int
		reason   string
	}{
		{[]string{"rewe", "edeka", "aldi", "dm-drogerie", "biomarkt", "baeckerei", "grocer", "supermarket"}, "Groceries", 96, "Matched grocery/supermarket merchant pattern"},
		{[]string{"shell", "db ", "bahn", "transit", "bike", "fuel", "ticket"}, "Transport", 94, "Matched mobility/transport merchant pattern"},
		{[]string{"cafe", "espresso", "bistro", "trattoria", "ramen", "restaurant", "kino"}, "Dining", 91, "Matched dining/leisure merchant pattern"},
		{[]string{"apotheke", "pharmacy", "fitpulse", "fitness", "health"}, "Health", 95, "Matched pharmacy/health merchant pattern"},
		{[]string{"ikea", "bookshop", "hardware", "apparel", "techdepot", "home goods"}, "Shopping", 92, "Matched retail/shopping merchant pattern"},
		{[]string{"streambox", "musicwave", "vaultcloud", "github", "hetzner", "figma", "subscription"}, "Subscriptions", 95, "Matched recurring SaaS/media subscription"},
		{[]string{"rent", "immobilien", "co-working"}, "Housing", 97, "Matched housing/rent commitment"},
		{[]string{"energie", "strom", "electric"}, "Utilities", 94, "Matched utility provider"},
	}
	for _, r := range rules {
		for _, kw := range r.keywords {
			if strings.Contains(lower, kw) {
				return r.category, r.conf, r.reason
			}
		}
	}
	return "Shopping", 82, "Default simulated demo classification"
}

// StartAutoReset periodically resets and re-seeds the isolated demo database while preserving
// active browser sessions for the demo user so public live-demo visitors stay logged in cleanly.
func StartAutoReset(
	ctx context.Context,
	st *store.Store,
	vault *crypto.Vault,
	dbDSN string,
	interval time.Duration,
	logger *slog.Logger,
) {
	if interval <= 0 {
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			resCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			_, err := Seed(resCtx, st, vault, SeedOptions{
				DBDSN:            dbDSN,
				ForceReset:       false, // Only resets if DB is already marked demo_mode=true!
				PreserveSessions: true,
			})
			cancel()
			if err != nil {
				logger.Warn("scheduled demo auto-reset failed", "error", err)
				continue
			}
			logger.Info("scheduled demo auto-reset completed", "interval", interval.String())
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}
