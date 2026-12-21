package openbankpay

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

	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/connector/importer"
)

const ProviderName = "openbankpay"

// Config holds optional opted-in portal credentials encrypted at rest in connections.encrypted_config
// with AES-256-GCM and workspace/connection AAD (ADR-0004, ADR-0011).
type Config struct {
	ConnectionID    string `json:"connection_id,omitempty"`
	Email           string `json:"email,omitempty"`
	Passcode        string `json:"passcode,omitempty"`
	CardLast4       string `json:"card_last4,omitempty"`
	AccountName     string `json:"account_name,omitempty"`
	DefaultCurrency string `json:"default_currency,omitempty"`
	AutoSyncEnabled bool   `json:"auto_sync_enabled"`
}

// SidecarResponse is the structured payload returned by the optional omerta-portal-sync sidecar.
type SidecarResponse struct {
	Status        string            `json:"status"`
	ChallengeID   string            `json:"challenge_id,omitempty"`
	ChallengeText string            `json:"challenge_text,omitempty"`
	Source        string            `json:"source,omitempty"`
	Responses     []json.RawMessage `json:"responses,omitempty"`
	Error         string            `json:"error,omitempty"`
}

// Client communicates with the optional local omerta-portal-sync companion service.
type Client struct {
	baseURL string
	secret  string
	http    *http.Client
}

// NewClient creates a client for the optional omerta-portal-sync sidecar.
func NewClient(baseURL, secret string, hc *http.Client) *Client {
	if hc == nil {
		hc = &http.Client{Timeout: 90 * time.Second}
	}
	return &Client{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		secret:  strings.TrimSpace(secret),
		http:    hc,
	}
}

// Healthy checks whether the local portal-sync sidecar responds on /healthz.
func (c *Client) Healthy(ctx context.Context) bool {
	if c == nil || c.baseURL == "" {
		return false
	}
	hctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(hctx, http.MethodGet, c.baseURL+"/healthz", nil)
	if err != nil {
		return false
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode == http.StatusOK
}

// Sync invokes the sidecar to capture live Openbank Pay balance and transaction JSON responses.
func (c *Client) Sync(ctx context.Context, connectionID, email, passcode string, interactive bool) (*SidecarResponse, error) {
	return c.postJSON(ctx, "/openbankpay/sync", map[string]any{
		"connection_id": connectionID,
		"email":         email,
		"passcode":      passcode,
		"interactive":   interactive,
	})
}

// Submit2FA completes a pending interactive SMS 2FA challenge inside the sidecar.
func (c *Client) Submit2FA(ctx context.Context, challengeID, code string) (*SidecarResponse, error) {
	return c.postJSON(ctx, "/openbankpay/2fa", map[string]any{
		"challenge_id": challengeID,
		"code":         code,
	})
}

// ClearSession removes the persistent browser profile cookies for a connection.
func (c *Client) ClearSession(ctx context.Context, connectionID string) error {
	_, err := c.postJSON(ctx, "/openbankpay/clear-session", map[string]any{
		"connection_id": connectionID,
	})
	return err
}

func (c *Client) postJSON(ctx context.Context, path string, body map[string]any) (*SidecarResponse, error) {
	if c == nil || c.baseURL == "" {
		return nil, errors.New("portal-sync sidecar is not configured")
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.secret != "" {
		req.Header.Set("X-Portal-Sync-Secret", c.secret)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("portal-sync sidecar unreachable: %w", err)
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 25<<20))
	if err != nil {
		return nil, fmt.Errorf("read portal-sync response: %w", err)
	}
	var out SidecarResponse
	if err := json.Unmarshal(respBytes, &out); err != nil {
		return nil, fmt.Errorf("decode portal-sync response (HTTP %d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, errors.New("portal-sync sidecar rejected shared secret")
	}
	return &out, nil
}

// Connector implements connector.Connector for automated background syncs when the
// operator enables OMERTA_PORTAL_SYNC_URL and opts in per connection.
type Connector struct {
	client *Client
}

// NewConnector constructs the automated Openbank Pay sidecar connector.
func NewConnector(client *Client) *Connector {
	return &Connector{client: client}
}

func (c *Connector) Provider() string { return ProviderName }

// Sync executes an unattended background sync (interactive=false) with strict zero-retry
// sentinel errors on invalid credentials, SMS 2FA prompts, or WAF challenges.
func (c *Connector) Sync(ctx context.Context, cfgJSON []byte, _ *time.Time) (*connector.SyncResult, error) {
	if c.client == nil {
		return nil, errors.New("portal-sync sidecar is not configured")
	}
	var cfg Config
	if len(cfgJSON) > 0 {
		if err := json.Unmarshal(cfgJSON, &cfg); err != nil {
			return nil, fmt.Errorf("decode openbankpay config: %w", err)
		}
	}
	if !cfg.AutoSyncEnabled || strings.TrimSpace(cfg.Email) == "" || strings.TrimSpace(cfg.Passcode) == "" {
		return nil, fmt.Errorf("%w: automated portal sync is not opted in for this connection", connector.ErrAuthRequired)
	}

	resp, err := c.client.Sync(ctx, cfg.ConnectionID, cfg.Email, cfg.Passcode, false)
	if err != nil {
		return nil, err
	}
	switch resp.Status {
	case "ok":
		envelope, err := json.Marshal(map[string]any{
			"source":    "openbankpay-portal-sidecar",
			"responses": resp.Responses,
		})
		if err != nil {
			return nil, err
		}
		parsed, err := importer.ParseOpenbankPayJSON(bytes.NewReader(envelope), importer.OpenbankPayOptions{
			AccountName:     cfg.AccountName,
			CardLast4:       cfg.CardLast4,
			DefaultCurrency: cfg.DefaultCurrency,
		})
		if err != nil {
			return nil, err
		}
		return parsed.SyncResult, nil
	case "invalid_credentials":
		return nil, fmt.Errorf("%w: %s", connector.ErrInvalidCredentials, resp.Error)
	case "2fa_required":
		return nil, fmt.Errorf("%w: %s", connector.ErrAuthRequired, resp.Error)
	case "waf_blocked":
		return nil, fmt.Errorf("%w: %s", connector.ErrAuthRequired, resp.Error)
	case "portal_schema_changed":
		return nil, fmt.Errorf("%w: %s", importer.ErrPortalSchemaChanged, resp.Error)
	default:
		if resp.Error != "" {
			return nil, errors.New(resp.Error)
		}
		return nil, fmt.Errorf("unexpected portal-sync status %q", resp.Status)
	}
}
