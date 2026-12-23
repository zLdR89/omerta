package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/zLdR89/omerta/internal/domain"
)

// ---------------- Cross-Workspace Global Queries (Phase 2.5) ----------------

// ListAllAccountsForUser returns every account across all workspaces the user belongs to.
func (s *Store) ListAllAccountsForUser(ctx context.Context, userID string) ([]domain.Account, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT a.id, a.workspace_id, a.connection_id, a.external_id, a.name,
		       a.iban_masked, a.iban_hash, a.identity_hash, a.account_type, a.currency,
		       a.balance_minor, a.balance_updated_at, a.person_id, a.created_at, a.updated_at,
		       a.bank_name, a.product, a.nickname, a.hidden, a.sort_order, a.group_name,
		       a.linked_account_id, a.link_locked
		FROM accounts a
		INNER JOIN workspace_members m ON m.workspace_id = a.workspace_id
		WHERE m.user_id = ? AND a.linked_account_id IS NULL
		ORDER BY a.workspace_id ASC, a.sort_order ASC, a.created_at ASC
	`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Account
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_ = rows.Close()
	if err := s.fillLastTransactionDates(ctx, out); err != nil {
		return nil, err
	}
	if err := s.fillBankLogos(ctx, out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListAPITokensForUser lists all API/MCP tokens created by userID across all workspaces.
func (s *Store) ListAPITokensForUser(ctx context.Context, userID string) ([]domain.APIToken, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, user_id, workspace_id, workspace_ids, all_workspaces, name, token_hash, token_prefix,
		       scopes, pii_mode, expires_at, last_used_at, revoked_at, created_at
		FROM api_tokens
		WHERE user_id = ?
		ORDER BY created_at DESC
	`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.APIToken
	for rows.Next() {
		tok, err := scanAPIToken(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *tok)
	}
	return out, rows.Err()
}

func (s *Store) RevokeAPITokenForUser(ctx context.Context, userID, tokenID string) error {
	now := time.Now().UTC()
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE api_tokens SET revoked_at = ?
		WHERE user_id = ? AND id = ? AND revoked_at IS NULL
	`), formatTime(now), userID, tokenID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------------- Notification Channels & Deliveries ----------------

func (s *Store) CreateNotificationChannel(ctx context.Context, ch *domain.NotificationChannel) error {
	now := time.Now().UTC()
	if ch.ID == "" {
		ch.ID = uuid.NewString()
	}
	if ch.Preset == "" {
		ch.Preset = "custom"
	}
	if ch.Events == nil {
		ch.Events = []string{}
	}
	if ch.CreatedAt.IsZero() {
		ch.CreatedAt = now
	}
	ch.UpdatedAt = now
	ch.HasConfig = ch.EncryptedConfig != ""

	eventsJSON, err := json.Marshal(ch.Events)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO notification_channels (
			id, user_id, workspace_id, name, preset, encrypted_config,
			events, enabled, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), ch.ID, ch.UserID, nullStringPtr(ch.WorkspaceID), strings.TrimSpace(ch.Name), ch.Preset,
		ch.EncryptedConfig, string(eventsJSON), ch.Enabled, formatTime(ch.CreatedAt), formatTime(ch.UpdatedAt))
	return err
}

func (s *Store) GetNotificationChannel(ctx context.Context, userID, id string) (*domain.NotificationChannel, error) {
	row := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, user_id, workspace_id, name, preset, encrypted_config,
		       events, enabled, created_at, updated_at
		FROM notification_channels
		WHERE user_id = ? AND id = ?
	`), userID, id)
	return scanNotificationChannel(row)
}

func (s *Store) ListNotificationChannelsForUser(ctx context.Context, userID string) ([]domain.NotificationChannel, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, user_id, workspace_id, name, preset, encrypted_config,
		       events, enabled, created_at, updated_at
		FROM notification_channels
		WHERE user_id = ?
		ORDER BY created_at ASC
	`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNotificationChannels(rows)
}

func (s *Store) ListEnabledNotificationChannels(ctx context.Context) ([]domain.NotificationChannel, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_id, workspace_id, name, preset, encrypted_config,
		       events, enabled, created_at, updated_at
		FROM notification_channels
		WHERE enabled = TRUE
		ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanNotificationChannels(rows)
}

func (s *Store) UpdateNotificationChannel(ctx context.Context, ch *domain.NotificationChannel) error {
	ch.UpdatedAt = time.Now().UTC()
	ch.HasConfig = ch.EncryptedConfig != ""
	eventsJSON, err := json.Marshal(ch.Events)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE notification_channels
		SET workspace_id = ?, name = ?, preset = ?, encrypted_config = ?,
		    events = ?, enabled = ?, updated_at = ?
		WHERE user_id = ? AND id = ?
	`), nullStringPtr(ch.WorkspaceID), strings.TrimSpace(ch.Name), ch.Preset, ch.EncryptedConfig,
		string(eventsJSON), ch.Enabled, formatTime(ch.UpdatedAt), ch.UserID, ch.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteNotificationChannel(ctx context.Context, userID, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`
		DELETE FROM notification_channels WHERE user_id = ? AND id = ?
	`), userID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) HasNotificationDelivery(ctx context.Context, channelID, dedupKey string) (bool, error) {
	var id string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id FROM notification_deliveries WHERE channel_id = ? AND dedup_key = ?
	`), channelID, dedupKey).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Store) RecordNotificationDelivery(ctx context.Context, d *domain.NotificationDelivery) error {
	if d.ID == "" {
		d.ID = uuid.NewString()
	}
	if d.SentAt.IsZero() {
		d.SentAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO notification_deliveries (id, channel_id, dedup_key, event_type, status, error_message, sent_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (channel_id, dedup_key) DO UPDATE
		SET status = excluded.status, error_message = excluded.error_message, sent_at = excluded.sent_at
	`), d.ID, d.ChannelID, d.DedupKey, d.EventType, d.Status, d.ErrorMessage, formatTime(d.SentAt))
	return err
}

func (s *Store) ListNotificationDeliveries(ctx context.Context, channelID string, limit int) ([]domain.NotificationDelivery, error) {
	if limit <= 0 || limit > 200 {
		limit = 30
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, channel_id, dedup_key, event_type, status, error_message, sent_at
		FROM notification_deliveries
		WHERE channel_id = ?
		ORDER BY sent_at DESC
		LIMIT ?
	`), channelID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.NotificationDelivery
	for rows.Next() {
		var d domain.NotificationDelivery
		var sentAt string
		if err := rows.Scan(&d.ID, &d.ChannelID, &d.DedupKey, &d.EventType, &d.Status, &d.ErrorMessage, &sentAt); err != nil {
			return nil, err
		}
		if d.SentAt, err = parseTime(sentAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func scanNotificationChannel(sc interface{ Scan(dest ...any) error }) (*domain.NotificationChannel, error) {
	var ch domain.NotificationChannel
	var wsID sql.NullString
	var eventsJSON, createdAt, updatedAt string
	err := sc.Scan(
		&ch.ID, &ch.UserID, &wsID, &ch.Name, &ch.Preset, &ch.EncryptedConfig,
		&eventsJSON, &ch.Enabled, &createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ch.WorkspaceID = stringPtr(wsID)
	ch.HasConfig = ch.EncryptedConfig != ""
	if strings.TrimSpace(eventsJSON) != "" {
		if err := json.Unmarshal([]byte(eventsJSON), &ch.Events); err != nil {
			return nil, fmt.Errorf("decode channel events: %w", err)
		}
	}
	if ch.Events == nil {
		ch.Events = []string{}
	}
	if ch.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	ch.UpdatedAt, err = parseTime(updatedAt)
	return &ch, err
}

func scanNotificationChannels(rows *sql.Rows) ([]domain.NotificationChannel, error) {
	var out []domain.NotificationChannel
	for rows.Next() {
		ch, err := scanNotificationChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *ch)
	}
	return out, rows.Err()
}

// ---------------- Category Budgets ----------------

func (s *Store) CreateBudget(ctx context.Context, b *domain.Budget) error {
	now := time.Now().UTC()
	if b.ID == "" {
		b.ID = uuid.NewString()
	}
	if b.Period == "" {
		b.Period = "monthly"
	}
	if b.Currency == "" {
		b.Currency = "EUR"
	}
	if b.AlertThresholdPct <= 0 {
		b.AlertThresholdPct = 80
	}
	if b.CreatedAt.IsZero() {
		b.CreatedAt = now
	}
	b.UpdatedAt = now

	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO budgets (
			id, workspace_id, category_id, person_id, period, limit_minor,
			currency, alert_threshold_pct, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), b.ID, b.WorkspaceID, b.CategoryID, nullStringPtr(b.PersonID), b.Period, b.LimitMinor,
		b.Currency, b.AlertThresholdPct, formatTime(b.CreatedAt), formatTime(b.UpdatedAt))
	return err
}

func (s *Store) GetBudget(ctx context.Context, workspaceID, id string) (*domain.Budget, error) {
	row := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, workspace_id, category_id, person_id, period, limit_minor,
		       currency, alert_threshold_pct, created_at, updated_at
		FROM budgets
		WHERE workspace_id = ? AND id = ?
	`), workspaceID, id)
	return scanBudget(row)
}

func (s *Store) ListBudgets(ctx context.Context, workspaceID, personID string) ([]domain.Budget, error) {
	if err := outOfScope(ctx); err != nil {
		return nil, err
	}
	var rows *sql.Rows
	var err error
	if strings.TrimSpace(personID) != "" {
		rows, err = s.db.QueryContext(ctx, s.rebind(`
			SELECT id, workspace_id, category_id, person_id, period, limit_minor,
			       currency, alert_threshold_pct, created_at, updated_at
			FROM budgets
			WHERE workspace_id = ? AND (person_id = ? OR person_id IS NULL)
			ORDER BY created_at ASC
		`), workspaceID, strings.TrimSpace(personID))
	} else {
		rows, err = s.db.QueryContext(ctx, s.rebind(`
			SELECT id, workspace_id, category_id, person_id, period, limit_minor,
			       currency, alert_threshold_pct, created_at, updated_at
			FROM budgets
			WHERE workspace_id = ?
			ORDER BY created_at ASC
		`), workspaceID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Budget
	for rows.Next() {
		b, err := scanBudget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, rows.Err()
}

func (s *Store) UpdateBudget(ctx context.Context, b *domain.Budget) error {
	b.UpdatedAt = time.Now().UTC()
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE budgets
		SET category_id = ?, person_id = ?, period = ?, limit_minor = ?,
		    currency = ?, alert_threshold_pct = ?, updated_at = ?
		WHERE workspace_id = ? AND id = ?
	`), b.CategoryID, nullStringPtr(b.PersonID), b.Period, b.LimitMinor,
		b.Currency, b.AlertThresholdPct, formatTime(b.UpdatedAt), b.WorkspaceID, b.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteBudget(ctx context.Context, workspaceID, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM budgets WHERE workspace_id = ? AND id = ?`), workspaceID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func scanBudget(sc interface{ Scan(dest ...any) error }) (*domain.Budget, error) {
	var b domain.Budget
	var personID sql.NullString
	var createdAt, updatedAt string
	err := sc.Scan(
		&b.ID, &b.WorkspaceID, &b.CategoryID, &personID, &b.Period, &b.LimitMinor,
		&b.Currency, &b.AlertThresholdPct, &createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	b.PersonID = stringPtr(personID)
	if b.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	b.UpdatedAt, err = parseTime(updatedAt)
	return &b, err
}

// ---------------- Securities & Investment Holdings ----------------

func (s *Store) UpsertSecurity(ctx context.Context, sec *domain.Security) error {
	now := time.Now().UTC()
	if sec.ID == "" {
		sec.ID = uuid.NewString()
	}
	sec.ISIN = strings.ToUpper(strings.TrimSpace(sec.ISIN))
	sec.Ticker = strings.ToUpper(strings.TrimSpace(sec.Ticker))
	sec.Name = strings.TrimSpace(sec.Name)
	if sec.AssetClass == "" {
		sec.AssetClass = "etf"
	}
	if sec.Currency == "" {
		sec.Currency = "EUR"
	}
	if sec.CreatedAt.IsZero() {
		sec.CreatedAt = now
	}
	sec.UpdatedAt = now
	if sec.PriceUpdatedAt == nil && sec.LastPriceMinor > 0 {
		sec.PriceUpdatedAt = &now
	}

	var existingID string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id FROM securities WHERE workspace_id = ? AND isin = ?
	`), sec.WorkspaceID, sec.ISIN).Scan(&existingID)
	if err == nil {
		sec.ID = existingID
		_, err = s.db.ExecContext(ctx, s.rebind(`
			UPDATE securities
			SET ticker = ?, name = ?, asset_class = ?, currency = ?,
			    last_price_minor = ?, price_updated_at = ?, updated_at = ?
			WHERE workspace_id = ? AND id = ?
		`), sec.Ticker, sec.Name, sec.AssetClass, sec.Currency,
			sec.LastPriceMinor, formatTimePtr(sec.PriceUpdatedAt), formatTime(sec.UpdatedAt),
			sec.WorkspaceID, sec.ID)
		return err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	_, err = s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO securities (
			id, workspace_id, isin, ticker, name, asset_class, currency,
			last_price_minor, price_updated_at, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), sec.ID, sec.WorkspaceID, sec.ISIN, sec.Ticker, sec.Name, sec.AssetClass, sec.Currency,
		sec.LastPriceMinor, formatTimePtr(sec.PriceUpdatedAt), formatTime(sec.CreatedAt), formatTime(sec.UpdatedAt))
	return err
}

func (s *Store) GetSecurity(ctx context.Context, workspaceID, id string) (*domain.Security, error) {
	row := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, workspace_id, isin, ticker, name, asset_class, currency,
		       last_price_minor, price_updated_at, created_at, updated_at
		FROM securities
		WHERE workspace_id = ? AND id = ?
	`), workspaceID, id)
	return scanSecurity(row)
}

func (s *Store) ListSecurities(ctx context.Context, workspaceID string) ([]domain.Security, error) {
	if err := outOfScope(ctx); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, workspace_id, isin, ticker, name, asset_class, currency,
		       last_price_minor, price_updated_at, created_at, updated_at
		FROM securities
		WHERE workspace_id = ?
		ORDER BY name ASC
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Security
	for rows.Next() {
		sec, err := scanSecurity(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *sec)
	}
	return out, rows.Err()
}

func (s *Store) DeleteSecurity(ctx context.Context, workspaceID, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM securities WHERE workspace_id = ? AND id = ?`), workspaceID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func scanSecurity(sc interface{ Scan(dest ...any) error }) (*domain.Security, error) {
	var sec domain.Security
	var priceUpd sql.NullString
	var createdAt, updatedAt string
	err := sc.Scan(
		&sec.ID, &sec.WorkspaceID, &sec.ISIN, &sec.Ticker, &sec.Name, &sec.AssetClass, &sec.Currency,
		&sec.LastPriceMinor, &priceUpd, &createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if sec.PriceUpdatedAt, err = parseTimePtr(priceUpd); err != nil {
		return nil, err
	}
	if sec.CreatedAt, err = parseTime(createdAt); err != nil {
		return nil, err
	}
	sec.UpdatedAt, err = parseTime(updatedAt)
	return &sec, err
}

func (s *Store) CreateHolding(ctx context.Context, h *domain.Holding) error {
	if h.ID == "" {
		h.ID = uuid.NewString()
	}
	if h.Currency == "" {
		h.Currency = "EUR"
	}
	if h.Source == "" {
		h.Source = "manual"
	}
	h.UpdatedAt = time.Now().UTC()

	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO holdings (
			id, workspace_id, account_id, person_id, security_id,
			quantity_micros, avg_cost_minor, market_value_minor, currency, source, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), h.ID, h.WorkspaceID, nullStringPtr(h.AccountID), nullStringPtr(h.PersonID), h.SecurityID,
		h.QuantityMicros, h.AvgCostMinor, h.MarketValueMinor, h.Currency, h.Source, formatTime(h.UpdatedAt))
	return err
}

func (s *Store) UpsertHoldingBySecurity(ctx context.Context, h *domain.Holding) error {
	var existingID string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id FROM holdings WHERE workspace_id = ? AND security_id = ?
	`), h.WorkspaceID, h.SecurityID).Scan(&existingID)
	if err == nil {
		h.ID = existingID
		return s.UpdateHolding(ctx, h)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return s.CreateHolding(ctx, h)
}

func (s *Store) UpdateHolding(ctx context.Context, h *domain.Holding) error {
	h.UpdatedAt = time.Now().UTC()
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE holdings
		SET account_id = ?, person_id = ?, security_id = ?, quantity_micros = ?,
		    avg_cost_minor = ?, market_value_minor = ?, currency = ?, source = ?, updated_at = ?
		WHERE workspace_id = ? AND id = ?
	`), nullStringPtr(h.AccountID), nullStringPtr(h.PersonID), h.SecurityID, h.QuantityMicros,
		h.AvgCostMinor, h.MarketValueMinor, h.Currency, h.Source, formatTime(h.UpdatedAt),
		h.WorkspaceID, h.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DeleteHolding(ctx context.Context, workspaceID, id string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM holdings WHERE workspace_id = ? AND id = ?`), workspaceID, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListHoldingDetails(ctx context.Context, workspaceID, personID string) ([]domain.HoldingDetail, error) {
	if AccountScopeFrom(ctx) != nil {
		return nil, nil // net worth of a share covers account balances only
	}
	var rows *sql.Rows
	var err error
	if strings.TrimSpace(personID) != "" {
		rows, err = s.db.QueryContext(ctx, s.rebind(`
			SELECT h.id, h.workspace_id, h.account_id, h.person_id, h.security_id,
			       h.quantity_micros, h.avg_cost_minor, h.market_value_minor, h.currency, h.source, h.updated_at,
			       sec.isin, sec.ticker, sec.name, sec.asset_class, sec.last_price_minor
			FROM holdings h
			INNER JOIN securities sec ON sec.id = h.security_id AND sec.workspace_id = h.workspace_id
			WHERE h.workspace_id = ? AND h.person_id = ?
			ORDER BY h.market_value_minor DESC, sec.name ASC
		`), workspaceID, strings.TrimSpace(personID))
	} else {
		rows, err = s.db.QueryContext(ctx, s.rebind(`
			SELECT h.id, h.workspace_id, h.account_id, h.person_id, h.security_id,
			       h.quantity_micros, h.avg_cost_minor, h.market_value_minor, h.currency, h.source, h.updated_at,
			       sec.isin, sec.ticker, sec.name, sec.asset_class, sec.last_price_minor
			FROM holdings h
			INNER JOIN securities sec ON sec.id = h.security_id AND sec.workspace_id = h.workspace_id
			WHERE h.workspace_id = ?
			ORDER BY h.market_value_minor DESC, sec.name ASC
		`), workspaceID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.HoldingDetail
	for rows.Next() {
		var hd domain.HoldingDetail
		var acctID, pid sql.NullString
		var updatedAt string
		if err := rows.Scan(
			&hd.ID, &hd.WorkspaceID, &acctID, &pid, &hd.SecurityID,
			&hd.QuantityMicros, &hd.AvgCostMinor, &hd.MarketValueMinor, &hd.Currency, &hd.Source, &updatedAt,
			&hd.ISIN, &hd.Ticker, &hd.SecurityName, &hd.AssetClass, &hd.LastPriceMinor,
		); err != nil {
			return nil, err
		}
		hd.AccountID = stringPtr(acctID)
		hd.PersonID = stringPtr(pid)
		if hd.UpdatedAt, err = parseTime(updatedAt); err != nil {
			return nil, err
		}
		// Compute market value from last_price_minor if market_value_minor was not explicitly supplied.
		if hd.MarketValueMinor == 0 && hd.LastPriceMinor > 0 && hd.QuantityMicros > 0 {
			hd.MarketValueMinor = domain.MultiplyMicrosByMinor(hd.QuantityMicros, hd.LastPriceMinor)
		}
		hd.CostBasisMinor = domain.MultiplyMicrosByMinor(hd.QuantityMicros, hd.AvgCostMinor)
		hd.UnrealizedGainMinor = hd.MarketValueMinor - hd.CostBasisMinor
		if hd.CostBasisMinor > 0 {
			hd.UnrealizedGainBps = (hd.UnrealizedGainMinor * 10000) / hd.CostBasisMinor
		}
		out = append(out, hd)
	}
	return out, rows.Err()
}
