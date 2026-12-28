package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/privacy"
	"github.com/zLdR89/omerta/internal/safehttp"
)

// Provider selects the address and wire format of the AI API.
type Provider string

const (
	ProviderCompatible Provider = "openai_compatible" // any /v1 URL: Ollama, LM Studio, vLLM, OpenRouter, ...
	ProviderOpenAI     Provider = "openai"
	ProviderAnthropic  Provider = "anthropic"
	ProviderGemini     Provider = "gemini"
)

// cloudBaseURLs are the fixed addresses of the built-in cloud providers. Gemini is used
// through Google's OpenAI-compatible endpoint.
var cloudBaseURLs = map[Provider]string{
	ProviderOpenAI:    "https://api.openai.com/v1",
	ProviderAnthropic: "https://api.anthropic.com/v1",
	ProviderGemini:    "https://generativelanguage.googleapis.com/v1beta/openai",
}

const (
	anthropicVersion = "2026-10-21"
	// Thinking counts towards the limit, so it is far above the short JSON answer.
	anthropicMaxTokens = 4096
	maxPromptLength    = 8000
)

// DefaultCategoryPrompt is the replaceable part of the categorization prompt.
const DefaultCategoryPrompt = "You are a personal finance categorization engine. You get the name of a merchant from a bank statement, often German, and whether money was spent or received. Work out what kind of business it is, then choose the single best category from available_categories."

// categoryFormat is always appended: the parser depends on it, whatever the prompt says.
const categoryFormat = `Use a category_name exactly as written in available_categories, without its description. If the name does not tell what kind of business it is, answer with an empty category_name instead of guessing. Respond ONLY with valid JSON: {"category_name":"...","confidence":0-100,"reason":"..."}. The confidence is an integer.`

// Config configures the AI client.
type Config struct {
	Provider       Provider     // empty means openai_compatible
	BaseURL        string       // only for openai_compatible, e.g. http://127.0.0.1:11434/v1
	Model          string       // e.g. llama3.1:8b
	APIKey         string       `json:"-"` // optional for local servers
	PIIMode        privacy.Mode // disabled, strict, balanced, full
	CategoryPrompt string       // empty means DefaultCategoryPrompt
	// OutsideConfirmed: the admin was warned that the address may be outside the own network and
	// wants another mode than strict all the same. Never honoured for the built-in cloud providers.
	OutsideConfirmed bool
}

// Normalize fills defaults, sets the address of cloud providers and validates everything but
// the model, which is still unknown while the available models are being listed.
func (c Config) Normalize() (Config, error) {
	c.BaseURL = strings.TrimSpace(c.BaseURL)
	c.Model = strings.TrimSpace(c.Model)
	c.APIKey = strings.TrimSpace(c.APIKey)
	c.CategoryPrompt = strings.TrimSpace(c.CategoryPrompt)
	if c.Provider == "" {
		c.Provider = ProviderCompatible
	}
	if c.PIIMode == "" {
		c.PIIMode = privacy.ModeStrict
	}
	if len(c.CategoryPrompt) > maxPromptLength {
		return c, fmt.Errorf("the prompt is longer than %d bytes", maxPromptLength)
	}
	if strings.ContainsAny(c.APIKey, "\r\n") {
		return c, errors.New("the API key contains a line break")
	}
	enabled := c.PIIMode != privacy.ModeDisabled
	if c.Provider != ProviderCompatible || !enabled || c.PIIMode == privacy.ModeStrict {
		c.OutsideConfirmed = false // nothing to confirm
	}
	if fixed, ok := cloudBaseURLs[c.Provider]; ok {
		c.BaseURL = fixed
		if enabled && c.APIKey == "" {
			return c, errors.New("an API key is required for this provider")
		}
		if enabled && c.PIIMode != privacy.ModeStrict {
			return c, ErrCloudStrictOnly
		}
		return c, nil
	}
	if c.Provider != ProviderCompatible {
		return c, fmt.Errorf("unknown AI provider %q", c.Provider)
	}
	if c.BaseURL == "" {
		if enabled {
			return c, errors.New("AI base URL is required when AI is enabled")
		}
		return c, nil
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return c, errors.New("the AI base URL must look like http://host:port/v1")
	}
	if safehttp.BlockedHost(u.Hostname()) {
		return c, errors.New("this AI base URL is not allowed")
	}
	if ip := net.ParseIP(u.Hostname()); ip != nil && enabled && c.PIIMode != privacy.ModeStrict && !c.OutsideConfirmed && !safehttp.OwnNetworkIP(ip) {
		return c, ErrMaybeOutside
	}
	// People often paste the full endpoint.
	c.BaseURL = strings.TrimRight(strings.TrimSuffix(strings.TrimRight(c.BaseURL, "/"), "/chat/completions"), "/")
	return c, nil
}

var (
	// ErrCloudStrictOnly is returned for other privacy modes than strict with a built-in cloud provider.
	ErrCloudStrictOnly = errors.New("cloud providers only work with the strict privacy mode")
	// ErrMaybeOutside asks for a confirmation (OutsideConfirmed): a public address may still
	// belong to an own server, for example with IPv6.
	ErrMaybeOutside = errors.New("this address is also public, so the server may be outside your own network: use the strict privacy mode or confirm it")
)

// CheckNetwork resolves the host name of an own server, so a public one needs a
// confirmation when the settings are saved. A name that does not resolve passes: the client checks every connection.
func (c Config) CheckNetwork(ctx context.Context) error {
	if c.PIIMode == privacy.ModeStrict || c.PIIMode == privacy.ModeDisabled || c.OutsideConfirmed {
		return nil
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ips, _ := net.DefaultResolver.LookupIP(ctx, "ip", u.Hostname())
	for _, ip := range ips {
		if !safehttp.OwnNetworkIP(ip) {
			return ErrMaybeOutside
		}
	}
	return nil
}

// OrStrict falls back to strict where nothing else is allowed (any more), so settings from an
// older version keep working and send less.
func (c Config) OrStrict() Config {
	if _, err := c.Normalize(); errors.Is(err, ErrCloudStrictOnly) || errors.Is(err, ErrMaybeOutside) {
		c.PIIMode = privacy.ModeStrict
	}
	return c
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (c *Client) complete(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	if c.cfg.Provider == ProviderAnthropic {
		return c.anthropicMessage(ctx, systemPrompt, userPrompt)
	}
	var out struct {
		Choices []struct {
			Message chatMessage `json:"message"`
		} `json:"choices"`
	}
	body := map[string]any{
		"model": c.cfg.Model,
		"messages": []chatMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
	}
	// Local models think for a minute before a one-line answer unless told not to. Servers that
	// do not know the parameters get the plain request.
	tuned := c.cfg.Provider == ProviderCompatible && !c.plain.Load()
	if tuned {
		body["reasoning_effort"], body["temperature"] = "none", 0
		body["response_format"] = map[string]string{"type": "json_object"}
	}
	err := c.call(ctx, http.MethodPost, "/chat/completions", body, &out)
	var status *statusError
	if tuned && errors.As(err, &status) && (status.code == http.StatusBadRequest || status.code == http.StatusUnprocessableEntity) {
		delete(body, "reasoning_effort")
		delete(body, "temperature")
		delete(body, "response_format")
		if err = c.call(ctx, http.MethodPost, "/chat/completions", body, &out); err == nil {
			c.plain.Store(true)
		}
	}
	if err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", errors.New("AI provider returned no choices")
	}
	return out.Choices[0].Message.Content, nil
}

func (c *Client) anthropicMessage(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	var out struct {
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	err := c.call(ctx, http.MethodPost, "/messages", map[string]any{
		"model":      c.cfg.Model,
		"max_tokens": anthropicMaxTokens,
		"system":     systemPrompt,
		"messages":   []chatMessage{{Role: "user", Content: userPrompt}},
	}, &out)
	if err != nil {
		return "", err
	}
	if out.StopReason == "refusal" {
		return "", errors.New("the model declined to answer")
	}
	var text strings.Builder
	for _, b := range out.Content { // thinking blocks may come first
		if b.Type == "text" {
			text.WriteString(b.Text)
		}
	}
	if text.Len() == 0 {
		return "", fmt.Errorf("AI provider returned no text (stop reason %q)", out.StopReason)
	}
	return text.String(), nil
}

// ListModels asks the provider for its model ids. The config needs no model yet.
func ListModels(ctx context.Context, cfg Config, httpClient *http.Client) ([]string, error) {
	if cfg.PIIMode == privacy.ModeDisabled {
		return nil, privacy.ErrAIDisabled
	}
	cfg.Model = "-"
	c, err := NewClient(cfg, httpClient)
	if err != nil {
		return nil, err
	}
	path := "/models"
	if c.cfg.Provider == ProviderAnthropic {
		path += "?limit=1000"
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.call(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(out.Data))
	for _, m := range out.Data {
		if id := strings.TrimPrefix(m.ID, "models/"); id != "" { // Gemini prefixes its ids
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids, nil
}

type statusError struct {
	code int
	msg  string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("AI provider returned status %d: %s", e.code, e.msg)
}

func (c *Client) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	switch {
	case c.cfg.Provider == ProviderAnthropic:
		req.Header.Set("x-api-key", c.cfg.APIKey)
		req.Header.Set("anthropic-version", anthropicVersion)
	case c.cfg.APIKey != "":
		req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("AI provider request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if c.cfg.APIKey != "" {
			msg = strings.ReplaceAll(msg, c.cfg.APIKey, "[REDACTED]")
		}
		if len(msg) > 200 {
			msg = strings.ToValidUTF8(msg[:200], "")
		}
		return &statusError{resp.StatusCode, msg}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode AI response: %w", err)
	}
	return nil
}
