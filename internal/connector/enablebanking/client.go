package enablebanking

import (
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/zLdR89/omerta/internal/connector"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const DefaultBaseURL = "https://api.enablebanking.com"

// Client is a strictly read-only (PSD2 AIS) HTTP client for Enable Banking.
// It intentionally exposes zero payment initiation (PIS) methods.
type Client struct {
	appID      string
	privateKey *rsa.PrivateKey
	baseURL    string
	httpClient *http.Client
	nowFunc    func() time.Time
}

// NewClient creates a read-only Enable Banking AIS client.
func NewClient(appID string, privateKeyPEM []byte, baseURL string, httpClient *http.Client) (*Client, error) {
	if strings.TrimSpace(appID) == "" {
		return nil, errors.New("enable banking app_id is required")
	}
	key, err := ParseRSAPrivateKey(privateKeyPEM)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(baseURL) == "" {
		baseURL = DefaultBaseURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{
		appID:      strings.TrimSpace(appID),
		privateKey: key,
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: httpClient,
		nowFunc:    time.Now,
	}, nil
}

type ASPSP struct {
	Name                   string `json:"name"`
	Country                string `json:"country"`
	BIC                    string `json:"bic,omitempty"`
	MaximumConsentValidity int64  `json:"maximum_consent_validity,omitempty"`
	Logo                   string `json:"logo,omitempty"`
}

type ASPSPListResponse struct {
	ASPSPs []ASPSP `json:"aspsps"`
}

type AuthAccess struct {
	ValidUntil   string `json:"valid_until"`
	Balances     bool   `json:"balances"`
	Transactions bool   `json:"transactions"`
}

type AuthRequest struct {
	Access      AuthAccess `json:"access"`
	ASPSP       ASPSPRef   `json:"aspsp"`
	State       string     `json:"state"`
	RedirectURL string     `json:"redirect_url"`
	PSUType     string     `json:"psu_type,omitempty"` // "personal" or "business"
}

type ASPSPRef struct {
	Name    string `json:"name"`
	Country string `json:"country"`
}

type AuthResponse struct {
	URL             string `json:"url"`
	AuthorizationID string `json:"authorization_id,omitempty"`
}

type GenericAccountID struct {
	Identification string `json:"identification,omitempty"`
	SchemeName     string `json:"scheme_name,omitempty"`
	Issuer         string `json:"issuer,omitempty"`
}

type AccountIDRef struct {
	IBAN  string            `json:"iban,omitempty"`
	Other *GenericAccountID `json:"other,omitempty"`
}

type SessionAccount struct {
	UID                  string       `json:"uid"`
	AccountID            AccountIDRef `json:"account_id"`
	IdentificationHash   string       `json:"identification_hash,omitempty"`
	IdentificationHashes []string     `json:"identification_hashes,omitempty"`
	Name                 string       `json:"name,omitempty"`
	Product              string       `json:"product,omitempty"`
	Currency             string       `json:"currency,omitempty"`
	CashAccountType      string       `json:"cash_account_type,omitempty"`
}

type SessionAccess struct {
	ValidUntil string `json:"valid_until"`
}

type SessionResponse struct {
	SessionID    string           `json:"session_id"`
	Status       string           `json:"status,omitempty"`
	Accounts     []SessionAccount `json:"accounts"`
	AccountsData []SessionAccount `json:"accounts_data,omitempty"`
	Access       SessionAccess    `json:"access"`
	ASPSP        ASPSPRef         `json:"aspsp"`
}

// UnmarshalJSON handles both Enable Banking session response formats:
//   - POST /sessions returns `accounts` as an array of SessionAccount objects.
//   - GET /sessions/{id} returns `accounts` as an array of account UID strings
//     with optional richer metadata in `accounts_data`.
func (r *SessionResponse) UnmarshalJSON(data []byte) error {
	var raw struct {
		SessionID    string            `json:"session_id"`
		Status       string            `json:"status"`
		Accounts     []json.RawMessage `json:"accounts"`
		AccountsData []SessionAccount  `json:"accounts_data"`
		Access       SessionAccess     `json:"access"`
		ASPSP        ASPSPRef          `json:"aspsp"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	r.SessionID = raw.SessionID
	r.Status = raw.Status
	r.AccountsData = raw.AccountsData
	r.Access = raw.Access
	r.ASPSP = raw.ASPSP

	byUID := make(map[string]SessionAccount, len(raw.AccountsData))
	for _, ad := range raw.AccountsData {
		if uid := strings.TrimSpace(ad.UID); uid != "" {
			ad.UID = uid
			byUID[uid] = ad
		}
	}

	var accounts []SessionAccount
	seen := make(map[string]bool, len(raw.Accounts))
	for _, elem := range raw.Accounts {
		trimmed := bytes.TrimSpace(elem)
		if len(trimmed) == 0 {
			continue
		}
		if trimmed[0] == '"' {
			var uid string
			if err := json.Unmarshal(trimmed, &uid); err != nil {
				return err
			}
			uid = strings.TrimSpace(uid)
			if uid == "" || seen[uid] {
				continue
			}
			seen[uid] = true
			if rich, ok := byUID[uid]; ok {
				accounts = append(accounts, rich)
			} else {
				accounts = append(accounts, SessionAccount{UID: uid})
			}
			continue
		}
		var acc SessionAccount
		if err := json.Unmarshal(trimmed, &acc); err != nil {
			return err
		}
		acc.UID = strings.TrimSpace(acc.UID)
		if acc.UID != "" {
			if seen[acc.UID] {
				continue
			}
			seen[acc.UID] = true
		}
		accounts = append(accounts, acc)
	}

	for _, ad := range raw.AccountsData {
		uid := strings.TrimSpace(ad.UID)
		if uid != "" && !seen[uid] {
			seen[uid] = true
			ad.UID = uid
			accounts = append(accounts, ad)
		}
	}

	r.Accounts = accounts
	return nil
}

type Amount struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type Balance struct {
	BalanceAmount Amount `json:"balance_amount"`
	BalanceType   string `json:"balance_type"`
	ReferenceDate string `json:"reference_date,omitempty"`
}

type BalancesResponse struct {
	Balances []Balance `json:"balances"`
}

type Party struct {
	Name string `json:"name,omitempty"`
}

type RawTransaction struct {
	EntryReference        string        `json:"entry_reference,omitempty"`
	TransactionID         string        `json:"transaction_id,omitempty"`
	BookingDate           string        `json:"booking_date,omitempty"`
	ValueDate             string        `json:"value_date,omitempty"`
	TransactionAmount     Amount        `json:"transaction_amount"`
	CreditDebitIndicator  string        `json:"credit_debit_indicator,omitempty"` // "DBIT" or "CRDT"
	Creditor              *Party        `json:"creditor,omitempty"`
	CreditorAccount       *AccountIDRef `json:"creditor_account,omitempty"`
	Debtor                *Party        `json:"debtor,omitempty"`
	DebtorAccount         *AccountIDRef `json:"debtor_account,omitempty"`
	RemittanceInformation []string      `json:"remittance_information,omitempty"`
	Status                string        `json:"status,omitempty"` // "BOOK" or "PDNG"
}

type TransactionsResponse struct {
	Transactions    []RawTransaction `json:"transactions"`
	ContinuationKey string           `json:"continuation_key,omitempty"`
}

// ListASPSPs fetches supported European banks (optionally filtered by ISO-3166 country code, e.g. "DE").
func (c *Client) ListASPSPs(ctx context.Context, country string) ([]ASPSP, error) {
	path := "/aspsps"
	if strings.TrimSpace(country) != "" {
		path += "?country=" + url.QueryEscape(strings.ToUpper(strings.TrimSpace(country)))
	}
	var resp ASPSPListResponse
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &resp); err != nil {
		return nil, err
	}
	return resp.ASPSPs, nil
}

// StartAuthorization initiates a strictly read-only AIS OAuth consent flow and returns the bank redirect URL.
func (c *Client) StartAuthorization(ctx context.Context, req AuthRequest) (*AuthResponse, error) {
	if req.ASPSP.Name == "" || req.ASPSP.Country == "" {
		return nil, errors.New("aspsp name and country are required")
	}
	if req.RedirectURL == "" {
		return nil, errors.New("redirect_url is required")
	}
	if req.Access.ValidUntil == "" {
		req.Access.ValidUntil = c.nowFunc().UTC().Add(90 * 24 * time.Hour).Format(time.RFC3339)
	}
	// Strictly AIS read-only flags.
	req.Access.Balances = true
	req.Access.Transactions = true
	if req.PSUType == "" {
		req.PSUType = "personal"
	}

	var resp AuthResponse
	if err := c.doJSON(ctx, http.MethodPost, "/auth", req, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// CreateSession exchanges the OAuth callback authorization code for a read-only AIS session.
func (c *Client) CreateSession(ctx context.Context, code string) (*SessionResponse, error) {
	if strings.TrimSpace(code) == "" {
		return nil, errors.New("authorization code is required")
	}
	var resp SessionResponse
	if err := c.doJSON(ctx, http.MethodPost, "/sessions", map[string]string{"code": code}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetSession retrieves current session details including consent expiration.
func (c *Client) GetSession(ctx context.Context, sessionID string) (*SessionResponse, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, errors.New("session_id is required")
	}
	var resp SessionResponse
	if err := c.doJSON(ctx, http.MethodGet, "/sessions/"+url.PathEscape(sessionID), nil, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// GetBalances retrieves read-only account balances for a linked account UID.
func (c *Client) GetBalances(ctx context.Context, accountUID string) ([]Balance, error) {
	var resp BalancesResponse
	if err := c.doJSON(ctx, http.MethodGet, "/accounts/"+url.PathEscape(accountUID)+"/balances", nil, &resp); err != nil {
		return nil, err
	}
	return resp.Balances, nil
}

// GetTransactions retrieves all paginated transactions for an account UID since dateFrom (optional).
func (c *Client) GetTransactions(ctx context.Context, accountUID string, dateFrom *time.Time) ([]RawTransaction, error) {
	var all []RawTransaction
	continuation := ""
	const maxPages = 100

	for page := 0; page < maxPages; page++ {
		q := url.Values{}
		if dateFrom != nil {
			q.Set("date_from", dateFrom.UTC().Format("2006-01-02"))
		}
		if continuation != "" {
			q.Set("continuation_key", continuation)
		}
		path := "/accounts/" + url.PathEscape(accountUID) + "/transactions"
		if encoded := q.Encode(); encoded != "" {
			path += "?" + encoded
		}

		var resp TransactionsResponse
		if err := c.doJSON(ctx, http.MethodGet, path, nil, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Transactions...)
		if resp.ContinuationKey == "" {
			break
		}
		continuation = resp.ContinuationKey
	}

	return all, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, out any) error {
	jwtToken, err := SignJWT(c.appID, c.privateKey, c.nowFunc(), time.Hour)
	if err != nil {
		return fmt.Errorf("sign enable banking jwt: %w", err)
	}

	var reqBody io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		reqBody = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reqBody)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("enable banking HTTP %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Never echo sensitive request headers; truncate error body cleanly.
		msg := strings.TrimSpace(string(respBytes))
		if len(msg) > 256 {
			msg = msg[:256]
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			return fmt.Errorf("%w: enable banking %s %s returned status %d: %s", connector.ErrRateLimited, method, path, resp.StatusCode, msg)
		}
		return fmt.Errorf("enable banking %s %s returned status %d: %s", method, path, resp.StatusCode, msg)
	}

	if out != nil && len(respBytes) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return fmt.Errorf("decode enable banking response: %w", err)
		}
	}
	return nil
}
