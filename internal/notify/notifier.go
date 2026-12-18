package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zLdR89/omerta/internal/crypto"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/intel"
	"github.com/zLdR89/omerta/internal/store"
)

const (
	PresetHomeAssistant = "home_assistant"
	PresetNtfy          = "ntfy"
	PresetMatrix        = "matrix"
	PresetCustom        = "custom"

	EventConsentExpiring      = "consent_expiring"
	EventPriceIncrease        = "price_increase"
	EventCancellationDeadline = "cancellation_deadline"
	EventBudgetExceeded       = "budget_exceeded"
	EventWeeklyDigest         = "weekly_digest"
	EventMonthlyDigest        = "monthly_digest"
)

// ChannelConfig holds the encrypted destination configuration for a notification channel.
// Never returned in API responses or logs.
type ChannelConfig struct {
	URL          string `json:"url"`
	Token        string `json:"token,omitempty"`
	Topic        string `json:"topic,omitempty"`          // ntfy topic
	RoomID       string `json:"room_id,omitempty"`        // Matrix room ID (!room:server)
	Service      string `json:"service,omitempty"`        // Home Assistant notify service (e.g. "notify.mobile_app_phone")
	HeaderName   string `json:"header_name,omitempty"`    // custom webhook auth header
	HeaderValue  string `json:"header_value,omitempty"`   // custom webhook auth header value
}

// AlertEvent represents a single PII-safe alert message ready for delivery.
type AlertEvent struct {
	DedupKey      string
	EventType     string
	Severity      string // "info", "warning", "critical"
	Title         string
	Message       string
	WorkspaceName string
}

// ChannelAAD returns the AES-256-GCM AAD binding a notification channel config to user & channel ID.
func ChannelAAD(userID, channelID string) string {
	return fmt.Sprintf("user:%s:notif:%s", userID, channelID)
}

// ValidatePreset ensures preset is one of the supported presets.
func ValidatePreset(raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	if p == "" {
		return PresetCustom, nil
	}
	switch p {
	case PresetHomeAssistant, PresetNtfy, PresetMatrix, PresetCustom:
		return p, nil
	default:
		return "", fmt.Errorf("unsupported notification preset %q", raw)
	}
}

// ValidateChannelConfig validates URL scheme and preset-specific required fields.
func ValidateChannelConfig(preset string, cfg ChannelConfig) error {
	rawURL := strings.TrimSpace(cfg.URL)
	if rawURL == "" {
		return errors.New("webhook/server url is required")
	}
	u, err := url.Parse(rawURL)
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || strings.TrimSpace(u.Host) == "" {
		return errors.New("url must be a valid http(s) URL with host")
	}
	if isBlockedMetadataHost(u.Hostname()) {
		return errors.New("url host targets a blocked link-local or cloud metadata endpoint")
	}
	switch preset {
	case PresetMatrix:
		if strings.TrimSpace(cfg.RoomID) == "" || strings.TrimSpace(cfg.Token) == "" {
			return errors.New("matrix preset requires room_id and access token")
		}
	case PresetNtfy:
		if strings.TrimSpace(cfg.Topic) == "" && (u.Path == "" || u.Path == "/") {
			return errors.New("ntfy preset requires a topic (either in topic field or URL path)")
		}
	}
	return nil
}

// isBlockedMetadataHost blocks cloud instance metadata and link-local addresses
// while intentionally permitting homelab LAN targets (e.g. Home Assistant, ntfy, Matrix).
func isBlockedMetadataHost(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if h == "" {
		return true
	}
	switch h {
	case "metadata.google.internal", "metadata.goog", "metadata.azure.com", "instance-data":
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return true
		}
		// AWS IMDSv2 IPv6 endpoint (fd00:ec2::254)
		if ip.Equal(net.ParseIP("fd00:ec2::254")) {
			return true
		}
	}
	return false
}

// Service evaluates workspace alerts and dispatches deduplicated webhook notifications.
type Service struct {
	store      *store.Store
	vault      *crypto.Vault
	httpClient *http.Client
	logger     *slog.Logger
}

// NewService constructs a Notifier Service.
func NewService(st *store.Store, vault *crypto.Vault, httpClient *http.Client, logger *slog.Logger) *Service {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		store:      st,
		vault:      vault,
		httpClient: httpClient,
		logger:     logger,
	}
}

// SendTest dispatches a non-deduplicated test alert to verify channel connectivity.
func (s *Service) SendTest(ctx context.Context, ch *domain.NotificationChannel) error {
	ev := AlertEvent{
		DedupKey:      "test:" + uuid.NewString(),
		EventType:     "test",
		Severity:      "info",
		Title:         "Omerta Test Notification",
		Message:       fmt.Sprintf("Channel %q (%s) is connected and ready for read-only finance alerts.", ch.Name, ch.Preset),
		WorkspaceName: "Omerta",
	}
	err := s.dispatch(ctx, ch, ev)
	status := "sent"
	errMsg := ""
	if err != nil {
		status = "error"
		errMsg = err.Error()
	}
	_ = s.store.RecordNotificationDelivery(ctx, &domain.NotificationDelivery{
		ChannelID:    ch.ID,
		DedupKey:     ev.DedupKey,
		EventType:    ev.EventType,
		Status:       status,
		ErrorMessage: errMsg,
	})
	return err
}

// EvaluateWorkspace inspects a workspace for consent expiries, price hikes, cancellation deadlines,
// and budget breaches, dispatching deduplicated alerts to matching enabled channels.
func (s *Service) EvaluateWorkspace(ctx context.Context, workspaceID string, now time.Time) (sent int, err error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	ws, err := s.store.GetWorkspace(ctx, workspaceID)
	if err != nil {
		return 0, err
	}
	channels, err := s.store.ListEnabledNotificationChannels(ctx)
	if err != nil {
		return 0, err
	}
	if len(channels) == 0 {
		return 0, nil
	}

	var matched []domain.NotificationChannel
	for _, ch := range channels {
		if ch.WorkspaceID != nil && *ch.WorkspaceID != "" && *ch.WorkspaceID != workspaceID {
			continue
		}
		// Ensure channel owner has membership in this workspace.
		if _, mErr := s.store.GetWorkspaceMembership(ctx, workspaceID, ch.UserID); mErr != nil {
			continue
		}
		matched = append(matched, ch)
	}
	if len(matched) == 0 {
		return 0, nil
	}

	events := s.collectWorkspaceEvents(ctx, ws, now)
	for _, ev := range events {
		for i := range matched {
			ch := &matched[i]
			if !channelSubscribes(ch, ev.EventType) {
				continue
			}
			already, _ := s.store.HasNotificationDelivery(ctx, ch.ID, ev.DedupKey)
			if already {
				continue
			}
			dispErr := s.dispatch(ctx, ch, ev)
			status := "sent"
			errMsg := ""
			if dispErr != nil {
				status = "error"
				errMsg = dispErr.Error()
				s.logger.Warn("notification delivery failed", "channel_id", ch.ID, "preset", ch.Preset, "event", ev.EventType)
			} else {
				sent++
			}
			_ = s.store.RecordNotificationDelivery(ctx, &domain.NotificationDelivery{
				ChannelID:    ch.ID,
				DedupKey:     ev.DedupKey,
				EventType:    ev.EventType,
				Status:       status,
				ErrorMessage: errMsg,
				SentAt:       now,
			})
		}
	}
	return sent, nil
}

func (s *Service) collectWorkspaceEvents(ctx context.Context, ws *domain.Workspace, now time.Time) []AlertEvent {
	var events []AlertEvent

	// 1. PSD2 Consent expiry alerts (14d, 3d, expired)
	if conns, err := s.store.ListConnections(ctx, ws.ID); err == nil {
		for _, c := range conns {
			if c.ConsentExpiresAt == nil {
				continue
			}
			days := int(c.ConsentExpiresAt.UTC().Sub(now).Hours() / 24)
			bucket := ""
			sev := "warning"
			switch {
			case c.Status == "expired" || days <= 0:
				bucket = "expired"
				sev = "critical"
			case days <= 3:
				bucket = "3d"
				sev = "critical"
			case days <= 14:
				bucket = "14d"
				sev = "warning"
			}
			if bucket != "" {
				expStr := c.ConsentExpiresAt.UTC().Format("2006-01-02")
				events = append(events, AlertEvent{
					DedupKey:      fmt.Sprintf("consent:%s:%s:%s", c.ID, expStr, bucket),
					EventType:     EventConsentExpiring,
					Severity:      sev,
					Title:         fmt.Sprintf("Bank consent %s: %s", bucket, c.Name),
					Message:       fmt.Sprintf("Read-only AIS consent for %q (%s) expires on %s. Renew in Omerta Settings.", c.Name, ws.Name, expStr),
					WorkspaceName: ws.Name,
				})
			}
		}
	}

	// 2. Contract price increases & cancellation deadlines
	contracts, _ := s.store.ListContracts(ctx, ws.ID)
	txs, _ := s.store.ListTransactions(ctx, domain.TransactionFilter{
		WorkspaceID:             ws.ID,
		ExcludeInternalTransfer: true,
		Unlimited:               true,
	})
	for _, alert := range intel.DetectPriceIncreasesFromContracts(ws.ID, contracts, txs) {
		events = append(events, AlertEvent{
			DedupKey:      fmt.Sprintf("price:%s:%d:%d", strings.ToLower(alert.ProviderName), alert.PreviousAmountMinor, alert.CurrentAmountMinor),
			EventType:     EventPriceIncrease,
			Severity:      "warning",
			Title:         fmt.Sprintf("Price increase detected: %s", alert.ProviderName),
			Message:       fmt.Sprintf("%s increased from %s to %s (+%s) in workspace %s.", alert.ProviderName, domain.FormatMinor(alert.PreviousAmountMinor, alert.Currency), domain.FormatMinor(alert.CurrentAmountMinor, alert.Currency), domain.FormatMinor(alert.DeltaMinor, alert.Currency), ws.Name),
			WorkspaceName: ws.Name,
		})
	}
	for _, c := range contracts {
		if c.Status != "active" || c.RenewalDate == nil || c.CancellationNoticeDays <= 0 {
			continue
		}
		deadline := c.RenewalDate.UTC().AddDate(0, 0, -c.CancellationNoticeDays)
		daysLeft := int(deadline.Sub(now).Hours() / 24)
		if daysLeft >= 0 && daysLeft <= 14 {
			events = append(events, AlertEvent{
				DedupKey:      fmt.Sprintf("cancel:%s:%s", c.ID, deadline.Format("2006-01-02")),
				EventType:     EventCancellationDeadline,
				Severity:      "warning",
				Title:         fmt.Sprintf("Cancellation deadline approaching: %s", c.Name),
				Message:       fmt.Sprintf("Contract %q (%s) must be cancelled by %s (%d days notice before renewal %s).", c.Name, ws.Name, deadline.Format("2006-01-02"), c.CancellationNoticeDays, c.RenewalDate.UTC().Format("2006-01-02")),
				WorkspaceName: ws.Name,
			})
		}
	}

	// 3. Budget thresholds
	if budgets, err := s.store.ListBudgets(ctx, ws.ID, ""); err == nil && len(budgets) > 0 {
		cats, _ := s.store.ListCategories(ctx, ws.ID)
		accts, _ := s.store.ListAccounts(ctx, ws.ID)
		for _, bs := range intel.ComputeBudgetStatuses(budgets, cats, accts, txs, now) {
			if bs.Status == "ok" {
				continue
			}
			sev := "warning"
			if bs.Status == "exceeded" {
				sev = "critical"
			}
			events = append(events, AlertEvent{
				DedupKey:      fmt.Sprintf("budget:%s:%s:%s", bs.BudgetID, bs.PeriodLabel, bs.Status),
				EventType:     EventBudgetExceeded,
				Severity:      sev,
				Title:         fmt.Sprintf("Budget %s: %s (%d%%)", bs.Status, bs.CategoryName, bs.PercentUsed),
				Message:       fmt.Sprintf("Category %q in %s spent %s of %s (%s).", bs.CategoryName, ws.Name, domain.FormatMinor(bs.SpentMinor, bs.Currency), domain.FormatMinor(bs.LimitMinor, bs.Currency), bs.PeriodLabel),
				WorkspaceName: ws.Name,
			})
		}
	}

	// 4. Periodic digests (Mondays for weekly_digest, 1st of month for monthly_digest; deduplicated per bucket).
	if now.UTC().Weekday() == time.Monday {
		if d, err := s.BuildDigest(ctx, ws.ID, "weekly", now); err == nil {
			events = append(events, AlertEvent{
				DedupKey:      fmt.Sprintf("digest:weekly:%s:%s", ws.ID, d.PeriodLabel),
				EventType:     EventWeeklyDigest,
				Severity:      "info",
				Title:         d.Title,
				Message:       d.Message,
				WorkspaceName: ws.Name,
			})
		}
	}
	if now.UTC().Day() == 1 {
		if d, err := s.BuildDigest(ctx, ws.ID, "monthly", now); err == nil {
			events = append(events, AlertEvent{
				DedupKey:      fmt.Sprintf("digest:monthly:%s:%s", ws.ID, d.PeriodLabel),
				EventType:     EventMonthlyDigest,
				Severity:      "info",
				Title:         d.Title,
				Message:       d.Message,
				WorkspaceName: ws.Name,
			})
		}
	}

	return events
}

// BuildDigest constructs a strictly PII-free weekly or monthly financial summary for workspaceID.
func (s *Service) BuildDigest(ctx context.Context, workspaceID, period string, now time.Time) (*intel.FinancialDigest, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	ws, err := s.store.GetWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	accts, _ := s.store.ListAccounts(ctx, workspaceID)
	txs, _ := s.store.ListTransactions(ctx, domain.TransactionFilter{
		WorkspaceID:             workspaceID,
		ExcludeInternalTransfer: true,
		Unlimited:               true,
	})
	cats, _ := s.store.ListCategories(ctx, workspaceID)
	contracts, _ := s.store.ListContracts(ctx, workspaceID)
	budgets, _ := s.store.ListBudgets(ctx, workspaceID, "")
	conns, _ := s.store.ListConnections(ctx, workspaceID)

	digest := intel.ComputeFinancialDigest(*ws, period, accts, txs, cats, contracts, budgets, conns, now)
	return &digest, nil
}

// SendDigest builds and optionally dispatches an on-demand weekly or monthly financial digest
// to all matching enabled notification channels owned by userID.
func (s *Service) SendDigest(ctx context.Context, userID, workspaceID, period string, now time.Time) (*intel.FinancialDigest, int, error) {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	digest, err := s.BuildDigest(ctx, workspaceID, period, now)
	if err != nil {
		return nil, 0, err
	}

	evType := EventWeeklyDigest
	if digest.Period == "monthly" {
		evType = EventMonthlyDigest
	}
	channels, err := s.store.ListNotificationChannelsForUser(ctx, userID)
	if err != nil {
		return digest, 0, err
	}

	sent := 0
	for i := range channels {
		ch := &channels[i]
		if !ch.Enabled {
			continue
		}
		if ch.WorkspaceID != nil && *ch.WorkspaceID != "" && *ch.WorkspaceID != workspaceID {
			continue
		}
		if !channelSubscribes(ch, evType) {
			continue
		}
		ev := AlertEvent{
			DedupKey:      fmt.Sprintf("digest:manual:%s:%s:%s", digest.Period, workspaceID, uuid.NewString()),
			EventType:     evType,
			Severity:      "info",
			Title:         digest.Title,
			Message:       digest.Message,
			WorkspaceName: digest.WorkspaceName,
		}
		dispErr := s.dispatch(ctx, ch, ev)
		status := "sent"
		errMsg := ""
		if dispErr != nil {
			status = "error"
			errMsg = dispErr.Error()
		} else {
			sent++
		}
		_ = s.store.RecordNotificationDelivery(ctx, &domain.NotificationDelivery{
			ChannelID:    ch.ID,
			DedupKey:     ev.DedupKey,
			EventType:    ev.EventType,
			Status:       status,
			ErrorMessage: errMsg,
			SentAt:       now,
		})
	}
	return digest, sent, nil
}

func channelSubscribes(ch *domain.NotificationChannel, eventType string) bool {
	if len(ch.Events) == 0 {
		return true
	}
	for _, ev := range ch.Events {
		if ev == eventType || ev == "*" {
			return true
		}
	}
	return false
}

func (s *Service) dispatch(ctx context.Context, ch *domain.NotificationChannel, ev AlertEvent) error {
	if s.vault == nil {
		return errors.New("secret vault not configured")
	}
	plain, err := s.vault.DecryptString(ch.EncryptedConfig, ChannelAAD(ch.UserID, ch.ID))
	if err != nil {
		return fmt.Errorf("decrypt channel config: %w", err)
	}
	var cfg ChannelConfig
	if err := json.Unmarshal([]byte(plain), &cfg); err != nil {
		return fmt.Errorf("decode channel config: %w", err)
	}
	if err := ValidateChannelConfig(ch.Preset, cfg); err != nil {
		return err
	}

	var req *http.Request
	switch ch.Preset {
	case PresetHomeAssistant:
		req, err = buildHomeAssistantRequest(ctx, cfg, ev)
	case PresetNtfy:
		req, err = buildNtfyRequest(ctx, cfg, ev)
	case PresetMatrix:
		req, err = buildMatrixRequest(ctx, cfg, ev)
	default:
		req, err = buildCustomRequest(ctx, cfg, ev)
	}
	if err != nil {
		return err
	}

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("webhook request failed: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func buildHomeAssistantRequest(ctx context.Context, cfg ChannelConfig, ev AlertEvent) (*http.Request, error) {
	target := strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	if svc := strings.TrimSpace(cfg.Service); svc != "" && !strings.Contains(target, "/api/") {
		svcPath := strings.Replace(strings.TrimPrefix(svc, "notify."), ".", "/", 1)
		if !strings.Contains(svc, "/") && !strings.HasPrefix(svc, "notify.") {
			target = target + "/api/services/notify/" + url.PathEscape(svc)
		} else {
			target = target + "/api/services/notify/" + url.PathEscape(svcPath)
		}
	}
	payload := map[string]any{
		"title":   ev.Title,
		"message": ev.Message,
		"data": map[string]any{
			"event_type": ev.EventType,
			"severity":   ev.Severity,
			"workspace":  ev.WorkspaceName,
		},
	}
	buf, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if tok := strings.TrimSpace(cfg.Token); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	return req, nil
}

func buildNtfyRequest(ctx context.Context, cfg ChannelConfig, ev AlertEvent) (*http.Request, error) {
	target := strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	if topic := strings.Trim(strings.TrimSpace(cfg.Topic), "/"); topic != "" {
		target = target + "/" + url.PathEscape(topic)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(ev.Message))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Title", ev.Title)
	prio := "default"
	tags := "bank"
	if ev.Severity == "critical" {
		prio = "high"
		tags = "warning,bank"
	}
	req.Header.Set("Priority", prio)
	req.Header.Set("Tags", tags)
	if tok := strings.TrimSpace(cfg.Token); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	return req, nil
}

func buildMatrixRequest(ctx context.Context, cfg ChannelConfig, ev AlertEvent) (*http.Request, error) {
	base := strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	txnID := uuid.NewString()
	target := fmt.Sprintf("%s/_matrix/client/v3/rooms/%s/send/m.room.message/%s", base, url.PathEscape(strings.TrimSpace(cfg.RoomID)), url.PathEscape(txnID))
	bodyText := fmt.Sprintf("[%s] %s\n%s", strings.ToUpper(ev.Severity), ev.Title, ev.Message)
	payload := map[string]any{
		"msgtype": "m.text",
		"body":    bodyText,
	}
	buf, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(cfg.Token))
	return req, nil
}

func buildCustomRequest(ctx context.Context, cfg ChannelConfig, ev AlertEvent) (*http.Request, error) {
	payload := map[string]any{
		"event":          ev.EventType,
		"severity":       ev.Severity,
		"title":          ev.Title,
		"message":        ev.Message,
		"workspace_name": ev.WorkspaceName,
		"timestamp":      time.Now().UTC().Format(time.RFC3339),
	}
	buf, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSpace(cfg.URL), bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if tok := strings.TrimSpace(cfg.Token); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	if hn := strings.TrimSpace(cfg.HeaderName); hn != "" && cfg.HeaderValue != "" {
		req.Header.Set(hn, cfg.HeaderValue)
	}
	return req, nil
}
