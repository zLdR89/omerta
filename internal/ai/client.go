package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/privacy"
	"github.com/zLdR89/omerta/internal/safehttp"
)

// Client sends strictly PII-redacted prompts to the configured provider.
type Client struct {
	cfg        Config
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

// SuggestCategory asks the configured LLM to suggest a category for a transaction.
// The transaction ALWAYS passes through privacy.RedactTransaction before leaving Omerta.
func (c *Client) SuggestCategory(ctx context.Context, tx domain.Transaction, categories []domain.Category) (*CategorySuggestion, error) {
	if c.cfg.PIIMode == privacy.ModeDisabled {
		return nil, privacy.ErrAIDisabled
	}

	redacted := privacy.RedactTransaction(c.cfg.PIIMode, tx, "")
	catNames := make([]string, 0, len(categories))
	for _, cat := range categories {
		catNames = append(catNames, cat.Name)
	}

	payload, _ := json.Marshal(map[string]any{
		"transaction":          redacted,
		"available_categories": catNames,
	})

	prompt := c.cfg.CategoryPrompt
	if prompt == "" {
		prompt = DefaultCategoryPrompt
	}
	sysPrompt := privacy.SanitizeText(c.cfg.PIIMode, prompt) + "\n\n" + categoryFormat
	content, err := c.complete(ctx, sysPrompt, string(payload))
	if err != nil {
		return nil, err
	}

	var out CategorySuggestion
	if err := json.Unmarshal([]byte(extractJSON(content)), &out); err != nil {
		return nil, fmt.Errorf("parse AI category suggestion: %w", err)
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
