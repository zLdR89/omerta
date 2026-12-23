package fints

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/connector"
	"github.com/zLdR89/omerta/internal/safehttp"
)

const ProviderName = "fints"

// Config holds non-PIN FinTS 3.0 connection configuration encrypted at rest via AES-256-GCM.
// Security invariant: Bank PIN is NEVER included in Config and NEVER persisted to disk or database.
type Config struct {
	BLZ         string `json:"blz"`
	FinTSURL    string `json:"fints_url"`
	UserID      string `json:"user_id"`
	CustomerID  string `json:"customer_id,omitempty"`
	ProductID   string `json:"product_id,omitempty"`
	TANMedium   string `json:"tan_medium,omitempty"`
	AccountIBAN string `json:"account_iban,omitempty"`
	AccountName string `json:"account_name,omitempty"`
}

// SyncOutcome returns either a completed read-only SyncResult or an interactive SCA/TAN challenge.
type SyncOutcome struct {
	ChallengeRequired bool                  `json:"challenge_required"`
	DialogID          string                `json:"dialog_id,omitempty"`
	OrderRef          string                `json:"order_ref,omitempty"`
	ChallengeText     string                `json:"challenge_text,omitempty"`
	Result            *connector.SyncResult `json:"-"`
}

// Client executes strictly read-only FinTS 3.0 HTTP dialogs (balance HKSAL & MT940 statement HKKAZ).
// It intentionally implements zero payment initiation (PIS) segments.
type Client struct {
	httpClient *http.Client
}

func NewClient(httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = safehttp.NewClient(30 * time.Second)
	}
	return &Client{httpClient: httpClient}
}

// ValidateConfig checks required read-only FinTS parameters and URL safety.
func ValidateConfig(cfg Config) error {
	if len(strings.TrimSpace(cfg.BLZ)) != 8 {
		return errors.New("blz must be an 8-digit German bank routing code")
	}
	u, err := url.Parse(strings.TrimSpace(cfg.FinTSURL))
	if err != nil || u == nil || strings.TrimSpace(u.Host) == "" {
		return errors.New("fints_url must be a valid https URL")
	}
	// The dialog carries the PIN: plain http only reaches a gateway on this machine.
	if ip := net.ParseIP(u.Hostname()); u.Scheme != "https" && (u.Scheme != "http" || ip == nil || !ip.IsLoopback()) {
		return errors.New("fints_url must be a valid https URL")
	}
	if safehttp.BlockedHost(u.Hostname()) {
		return errors.New("fints_url targets a blocked address")
	}
	if strings.TrimSpace(cfg.UserID) == "" {
		return errors.New("user_id is required")
	}
	return nil
}

// FetchReadOnly initiates a strictly read-only FinTS 3.0 dialog (HKIDN + HKVVB + HKKAZ) using an
// ephemeral PIN (never persisted). If the bank requests Strong Customer Authentication (3955/0030/HITAN),
// returns SyncOutcome{ChallengeRequired: true, ...} for interactive completion via SubmitTAN.
func (c *Client) FetchReadOnly(ctx context.Context, cfg Config, ephemeralPIN string, since *time.Time) (*SyncOutcome, error) {
	if err := ValidateConfig(cfg); err != nil {
		return nil, err
	}
	if strings.TrimSpace(ephemeralPIN) == "" {
		return nil, errors.New("ephemeral PIN is required for on-demand FinTS read-only sync (never stored)")
	}
	prodID := strings.TrimSpace(cfg.ProductID)
	if prodID == "" {
		prodID = "OMERTA-READONLY-AIS"
	}
	custID := strings.TrimSpace(cfg.CustomerID)
	if custID == "" {
		custID = strings.TrimSpace(cfg.UserID)
	}
	fromStr := time.Now().UTC().AddDate(0, -3, 0).Format("20060102")
	if since != nil && !since.IsZero() {
		fromStr = since.UTC().Format("20060102")
	}

	// Strictly read-only FinTS 3.0 message framing (HKIDN + HKVVB + HKKAZ only — zero payment segments).
	msg := buildReadOnlyMessage(cfg, custID, prodID, ephemeralPIN, fromStr, "", "")
	respBody, err := c.sendFinTSMessage(ctx, cfg.FinTSURL, msg)
	if err != nil {
		return nil, err
	}
	return parseFinTSResponse(cfg, respBody)
}

// SubmitTAN completes an interactive decoupled/pushTAN or manual TAN challenge for a pending read-only FinTS dialog.
func (c *Client) SubmitTAN(ctx context.Context, cfg Config, ephemeralPIN, dialogID, orderRef, tan string) (*SyncOutcome, error) {
	if err := ValidateConfig(cfg); err != nil {
		return nil, err
	}
	if strings.TrimSpace(dialogID) == "" {
		return nil, errors.New("dialog_id is required to complete FinTS SCA")
	}
	prodID := strings.TrimSpace(cfg.ProductID)
	if prodID == "" {
		prodID = "OMERTA-READONLY-AIS"
	}
	custID := strings.TrimSpace(cfg.CustomerID)
	if custID == "" {
		custID = strings.TrimSpace(cfg.UserID)
	}
	msg := buildReadOnlyMessage(cfg, custID, prodID, ephemeralPIN, "", dialogID, strings.TrimSpace(orderRef)+":"+strings.TrimSpace(tan))
	respBody, err := c.sendFinTSMessage(ctx, cfg.FinTSURL, msg)
	if err != nil {
		return nil, err
	}
	return parseFinTSResponse(cfg, respBody)
}

func buildReadOnlyMessage(cfg Config, custID, prodID, pin, fromDate, dialogID, tanToken string) string {
	if dialogID == "" {
		dialogID = "0"
	}
	var segs []string
	segs = append(segs, fmt.Sprintf("HNHBK:1:3+000000000000+300+%s+1'", dialogID))
	segs = append(segs, fmt.Sprintf("HKIDN:2:2+280:%s+%s+0+1'", cfg.BLZ, escapeFinTS(custID)))
	segs = append(segs, fmt.Sprintf("HKVVB:3:3+0+0+0+%s+0.3'", escapeFinTS(prodID)))
	if tanToken != "" {
		segs = append(segs, fmt.Sprintf("HKTAN:4:6+2++++%s+N'", escapeFinTS(tanToken)))
	} else {
		segs = append(segs, fmt.Sprintf("HKKAZ:4:6+%s::280:%s+N+%s+'", escapeFinTS(cfg.AccountIBAN), cfg.BLZ, fromDate))
	}
	// Ephemeral PIN auth segment — never logged or stored.
	segs = append(segs, fmt.Sprintf("HNSHA:5:2+1++%s'", escapeFinTS(pin)))
	segs = append(segs, "HNHBS:6:1+1'")
	return strings.Join(segs, "")
}

func escapeFinTS(s string) string {
	r := strings.NewReplacer("?", "??", "+", "?+", ":", "?:", "'", "?'", "@", "?@")
	return r.Replace(strings.TrimSpace(s))
}

func (c *Client) sendFinTSMessage(ctx context.Context, endpoint, rawMsg string) (string, error) {
	encoded := base64.StdEncoding.EncodeToString([]byte(rawMsg))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSpace(endpoint), bytes.NewBufferString(encoded))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "text/plain; charset=ISO-8859-1")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("fints HTTP POST failed: %w", err)
	}
	defer resp.Body.Close()

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return "", fmt.Errorf("read fints response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("fints endpoint returned HTTP %d", resp.StatusCode)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(rawResp)))
	if err != nil {
		// Some test/bank gateways return plain text FinTS segments directly.
		return string(rawResp), nil
	}
	return string(decoded), nil
}

var (
	reDialogID  = regexp.MustCompile(`HNHBK:\d+:\d+\+\d+\+300\+([^+']+)`)
	reHITAN     = regexp.MustCompile(`HITAN:\d+:\d+\+[^+]*\+[^+]*\+([^+']*)\+([^+']*)`)
	reHIKAZData = regexp.MustCompile(`HIKAZ:\d+:\d+\+@\d+@([\s\S]*?)'(?:H[A-Z]{4}:|$)`)
)

func parseFinTSResponse(cfg Config, body string) (*SyncOutcome, error) {
	dialogID := ""
	if m := reDialogID.FindStringSubmatch(body); len(m) >= 2 {
		dialogID = strings.TrimSpace(m[1])
	}

	// Check for FinTS 3.0 SCA/TAN challenge (code 3955 decoupled or 0030 TAN required + HITAN segment).
	if strings.Contains(body, "HITAN:") && (strings.Contains(body, "+3955::") || strings.Contains(body, "+0030::") || !strings.Contains(body, "HIKAZ:")) {
		orderRef := ""
		challenge := "Please approve the read-only FinTS login in your banking app (pushTAN / decoupled SCA)."
		if m := reHITAN.FindStringSubmatch(body); len(m) >= 3 {
			orderRef = strings.TrimSpace(m[1])
			if strings.TrimSpace(m[2]) != "" {
				challenge = strings.TrimSpace(m[2])
			}
		}
		return &SyncOutcome{
			ChallengeRequired: true,
			DialogID:          dialogID,
			OrderRef:          orderRef,
			ChallengeText:     challenge,
		}, nil
	}

	// Extract MT940 payload from HIKAZ segment (or raw MT940 fallback).
	mt940Payload := ""
	if m := reHIKAZData.FindStringSubmatch(body); len(m) >= 2 {
		mt940Payload = m[1]
	} else if strings.Contains(body, ":20:") && strings.Contains(body, ":60F:") {
		mt940Payload = body
	}
	if mt940Payload == "" {
		return nil, errors.New("fints response contained neither an SCA challenge nor an MT940 (HIKAZ) statement")
	}

	acctExtID := strings.TrimSpace(cfg.AccountIBAN)
	if acctExtID == "" {
		acctExtID = "fints:" + cfg.BLZ + ":" + cfg.UserID
	}
	stmt, err := ParseMT940(mt940Payload, acctExtID)
	if err != nil {
		return nil, err
	}

	name := strings.TrimSpace(cfg.AccountName)
	if name == "" {
		name = "FinTS Account " + cfg.BLZ
	}
	res := &connector.SyncResult{
		Accounts: []connector.AccountSnapshot{{
			ExternalID:       stmt.AccountID,
			Name:             name,
			IBAN:             cfg.AccountIBAN,
			AccountType:      "checking",
			Currency:         stmt.Currency,
			BalanceMinor:     stmt.ClosingBalance,
			BalanceUpdatedAt: stmt.ClosingDate,
		}},
		Transactions: stmt.Transactions,
	}
	return &SyncOutcome{
		ChallengeRequired: false,
		DialogID:          dialogID,
		Result:            res,
	}, nil
}

// Connector adapts FinTS read-only metadata into the registry (requires on-demand ephemeral PIN sync).
type Connector struct{}

func NewConnector() *Connector { return &Connector{} }

func (c *Connector) Provider() string { return ProviderName }

func (c *Connector) Sync(_ context.Context, cfgJSON []byte, _ *time.Time) (*connector.SyncResult, error) {
	var cfg Config
	if err := json.Unmarshal(cfgJSON, &cfg); err != nil {
		return nil, fmt.Errorf("decode fints config: %w", err)
	}
	return nil, errors.New("FinTS requires interactive on-demand sync with ephemeral PIN (PINs are never stored at rest)")
}
