package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/privacy"
	"github.com/zLdR89/omerta/internal/safehttp"
)

// Client sends strictly PII-redacted prompts to the configured provider.
type Client struct {
	cfg        Config
	plain      atomic.Bool // the server refused the optional parameters
	httpClient *http.Client
}

// NewClient constructs a privacy-gated AI client.
func NewClient(cfg Config, httpClient *http.Client) (*Client, error) {
	cfg, err := cfg.Normalize()
	if err != nil {
		return nil, err
	}
	if cfg.PIIMode != privacy.ModeDisabled && cfg.Model == "" {
		return nil, errors.New("AI model is required when AI is enabled")
	}
	if httpClient == nil {
		httpClient = safehttp.NewClient(45 * time.Second)
		if cfg.PIIMode != privacy.ModeStrict && !cfg.OutsideConfirmed {
			httpClient = safehttp.NewOwnNetworkClient(45 * time.Second)
		}
		// A redirect would carry the API key and the payload to another address.
		httpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	return &Client{cfg: cfg, httpClient: httpClient}, nil
}

// Config returns the normalized settings, the API key included: never expose it.
func (c *Client) Config() Config { return c.cfg }

// Model returns the configured model id.
func (c *Client) Model() string { return c.cfg.Model }

// Mode returns the configured PII redaction mode.
func (c *Client) Mode() privacy.Mode {
	return c.cfg.PIIMode
}

// CategorySuggestion represents a structured AI categorization suggestion.
type CategorySuggestion struct {
	CategoryName string `json:"category_name"`
	Confidence   int    `json:"confidence"` // 0..100
	Reason       string `json:"reason"`
}

// ContractVerification represents a structured AI contract verification output.
type ContractVerification struct {
	IsContract     bool   `json:"is_contract"`
	NormalizedName string `json:"normalized_name"`
	Interval       string `json:"interval"`
	Confidence     int    `json:"confidence"`
}

// ErrPossiblePerson is returned in strict mode for names that may be a private person's.
var ErrPossiblePerson = errors.New("this may be a private person, the name is not sent to the AI")

// categoryHints explain the default categories; without them models file furniture or refunds
// under whatever sounds similar. Own categories go by their name.
var categoryHints = map[string]string{
	"Income":        "salary, benefits, refunds and other money received",
	"Housing":       "rent, mortgage, furniture, hardware store, household goods",
	"Utilities":     "electricity, gas, water, heating",
	"Groceries":     "supermarket, drugstore, bakery, food shop",
	"Dining":        "restaurant, cafe, bar, food delivery",
	"Transport":     "fuel, charging, train, bus, taxi, flight, parking, car repair",
	"Subscriptions": "streaming, software, memberships",
	"Insurance":     "all insurances",
	"Telecom":       "internet, phone, web hosting",
	"Health":        "pharmacy, doctor, hospital, optician",
	"Shopping":      "clothes, electronics, online shops, books, toys, pets",
	"Taxes & Fees":  "tax office, public authorities, bank fees",
	"Transfer":      "money moved between own accounts, savings, investments",
}

type categoryQuestion struct {
	Merchant  string `json:"merchant"`
	Direction string `json:"direction"`
	Purpose   string `json:"purpose,omitempty"`
}

func question(name string, moneyIn bool) categoryQuestion {
	if moneyIn {
		return categoryQuestion{Merchant: name, Direction: "money received"}
	}
	return categoryQuestion{Merchant: name, Direction: "money spent"}
}

// SuggestCategory asks for the category of one booking. The model gets the redacted name and
// purpose and whether money came in or went out, but no amount, date, account or id. people are
// the names to hide in strict mode.
func (c *Client) SuggestCategory(ctx context.Context, tx domain.Transaction, categories []domain.Category, people *privacy.Names) (*CategorySuggestion, error) {
	if c.cfg.PIIMode == privacy.ModeDisabled {
		return nil, privacy.ErrAIDisabled
	}
	redacted := privacy.RedactTransaction(c.cfg.PIIMode, tx, "")
	q := question(redacted.CounterpartyLabel, tx.AmountMinor > 0)
	if people.Only(q.Merchant) {
		q.Merchant = people.Hide(c.cfg.PIIMode, q.Merchant, privacy.Hidden{})
	}
	q.Purpose = people.Hide(c.cfg.PIIMode, redacted.RemittanceSanitized, privacy.Hidden{})
	return c.askCategory(ctx, q, categories, people)
}

// Withholds says whether a merchant's name is not sent because it may be a private person's.
func (c *Client) Withholds(name string, people *privacy.Names) bool {
	return c.cfg.PIIMode == privacy.ModeStrict && (privacy.PossiblePerson(name) || people.Only(name))
}

// SuggestMerchantCategory asks for the category of a merchant by its name alone.
func (c *Client) SuggestMerchantCategory(ctx context.Context, name string, moneyIn bool, categories []domain.Category, people *privacy.Names) (*CategorySuggestion, error) {
	if c.cfg.PIIMode == privacy.ModeDisabled {
		return nil, privacy.ErrAIDisabled
	}
	if c.Withholds(name, people) {
		return nil, ErrPossiblePerson
	}
	return c.askCategory(ctx, question(privacy.SanitizeText(c.cfg.PIIMode, name), moneyIn), categories, people)
}

func (c *Client) askCategory(ctx context.Context, q categoryQuestion, categories []domain.Category, people *privacy.Names) (*CategorySuggestion, error) {
	var list strings.Builder
	hidden, sent := privacy.Hidden{}, make([]string, len(categories))
	for i, cat := range categories {
		sent[i] = people.Hide(c.cfg.PIIMode, privacy.SanitizeText(c.cfg.PIIMode, cat.Name), hidden)
		list.WriteString("\n- " + sent[i])
		if hint := categoryHints[cat.Name]; hint != "" {
			list.WriteString(": " + hint)
		}
	}
	payload, _ := json.Marshal(q)
	prompt := c.cfg.CategoryPrompt
	if prompt == "" {
		prompt = DefaultCategoryPrompt
	}
	sysPrompt := privacy.SanitizeText(c.cfg.PIIMode, prompt) + "\n\navailable_categories:" + list.String() + "\n\n" + categoryFormat
	content, err := c.complete(ctx, sysPrompt, string(payload))
	if err != nil {
		return nil, err
	}

	var out CategorySuggestion
	if err := json.Unmarshal([]byte(extractJSON(content)), &out); err != nil {
		return nil, fmt.Errorf("parse AI category suggestion: %w", err)
	}
	// Only categories that exist; anything else counts as no answer.
	name := strings.TrimSpace(out.CategoryName)
	out.CategoryName = ""
	for i, cat := range categories {
		if strings.EqualFold(sent[i], name) {
			out.CategoryName = cat.Name
		}
	}
	return &out, nil
}

// VerifyContract asks the LLM to verify whether a cluster of redacted transactions represents a contract.
func (c *Client) VerifyContract(ctx context.Context, txs []domain.Transaction) (*ContractVerification, error) {
	if c.cfg.PIIMode == privacy.ModeDisabled {
		return nil, privacy.ErrAIDisabled
	}

	redacted := make([]privacy.RedactedTransaction, 0, len(txs))
	for _, tx := range txs {
		redacted = append(redacted, privacy.RedactTransaction(c.cfg.PIIMode, tx, ""))
	}

	payload, _ := json.Marshal(map[string]any{"transactions": redacted})
	sysPrompt := "Determine whether these recurring transactions represent an active contract or subscription. Respond ONLY with valid JSON: {\"is_contract\":true,\"normalized_name\":\"...\",\"interval\":\"monthly|quarterly|yearly|custom\",\"confidence\":0-100}."
	content, err := c.complete(ctx, sysPrompt, string(payload))
	if err != nil {
		return nil, err
	}

	var out ContractVerification
	if err := json.Unmarshal([]byte(extractJSON(content)), &out); err != nil {
		return nil, fmt.Errorf("parse AI contract verification: %w", err)
	}
	return &out, nil
}

func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	start := strings.IndexByte(s, '{')
	end := strings.LastIndexByte(s, '}')
	if start >= 0 && end > start {
		return s[start : end+1]
	}
	return s
}
