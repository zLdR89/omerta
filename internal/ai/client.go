package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/privacy"
)

// Config configures the OpenAI-compatible /v1 AI client (works with Ollama & cloud APIs).
type Config struct {
	BaseURL string       // e.g., http://127.0.0.1:11434/v1 or https://api.openai.com/v1
	Model   string       // e.g., llama3.1:8b or gpt-4o-mini
	APIKey  string       `json:"-"` // optional for local Ollama
	PIIMode privacy.Mode // disabled, strict, balanced, full
}

// Client sends strictly PII-redacted prompts to any OpenAI-compatible /v1 endpoint.
type Client struct {
	cfg        Config
	httpClient *http.Client
}

// NewClient constructs a privacy-gated AI client.
func NewClient(cfg Config, httpClient *http.Client) (*Client, error) {
	if cfg.PIIMode == "" {
		cfg.PIIMode = privacy.ModeStrict
	}
	if cfg.PIIMode != privacy.ModeDisabled {
		if strings.TrimSpace(cfg.BaseURL) == "" {
			return nil, errors.New("AI base URL is required when AI is enabled")
		}
		if strings.TrimSpace(cfg.Model) == "" {
			return nil, errors.New("AI model is required when AI is enabled")
		}
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 45 * time.Second}
	}
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	return &Client{cfg: cfg, httpClient: httpClient}, nil
}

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

	sysPrompt := "You are a personal finance categorization engine. Choose the single best category from available_categories for the provided transaction. Respond ONLY with valid JSON: {\"category_name\":\"...\",\"confidence\":0-100,\"reason\":\"...\"}."
	content, err := c.chatCompletion(ctx, sysPrompt, string(payload))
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
	content, err := c.chatCompletion(ctx, sysPrompt, string(payload))
	if err != nil {
		return nil, err
	}

	var out ContractVerification
	if err := json.Unmarshal([]byte(extractJSON(content)), &out); err != nil {
		return nil, fmt.Errorf("parse AI contract verification: %w", err)
	}
	return &out, nil
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}

func (c *Client) chatCompletion(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	reqPayload := chatRequest{
		Model: c.cfg.Model,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
	}
	bodyBytes, err := json.Marshal(reqPayload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/chat/completions", bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("AI provider request failed: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(respBytes))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return "", fmt.Errorf("AI provider returned status %d: %s", resp.StatusCode, msg)
	}

	var parsed chatResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", fmt.Errorf("decode AI response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("AI provider returned no choices")
	}
	return parsed.Choices[0].Message.Content, nil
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
