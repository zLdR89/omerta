package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/zLdR89/omerta/internal/domain"
)

// ErrPairingInvalid is returned when a pairing code/secret is unknown, expired, or already used.
var ErrPairingInvalid = errors.New("pairing code is invalid, expired, or already used")

const deviceColumns = `id, user_id, name, platform, model, app_version, token_hash, token_prefix, public_key,
	challenge_hash, challenge_expires_at, elevated_until, last_seen_at, revoked_at, created_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanDevice(row rowScanner) (*domain.Device, error) {
	var d domain.Device
	var challengeHash, challengeExp, elevated, lastSeen, revoked sql.NullString
	var created string
	if err := row.Scan(&d.ID, &d.UserID, &d.Name, &d.Platform, &d.Model, &d.AppVersion, &d.TokenHash, &d.TokenPrefix,
		&d.PublicKey, &challengeHash, &challengeExp, &elevated, &lastSeen, &revoked, &created); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var err error
	d.ChallengeHash = challengeHash.String
	if d.ChallengeExpiresAt, err = parseTimePtr(challengeExp); err != nil {
		return nil, err
	}
	if d.ElevatedUntil, err = parseTimePtr(elevated); err != nil {
		return nil, err
	}
	if d.LastSeenAt, err = parseTimePtr(lastSeen); err != nil {
		return nil, err
	}
	if d.RevokedAt, err = parseTimePtr(revoked); err != nil {
		return nil, err
	}
	if d.CreatedAt, err = parseTime(created); err != nil {
		return nil, err
	}
	d.HasBiometricKey = strings.TrimSpace(d.PublicKey) != ""
	return &d, nil
}

func insertDevice(ctx context.Context, ex execer, driver string, d *domain.Device) error {
	if d.ID == "" {
		d.ID = uuid.NewString()
	}
	if d.CreatedAt.IsZero() {
		d.CreatedAt = time.Now().UTC()
	}
	if d.Platform == "" {
		d.Platform = "other"
	}
	_, err := ex.ExecContext(ctx, RebindQuery(driver, `
		INSERT INTO devices (`+deviceColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), d.ID, d.UserID, d.Name, d.Platform, d.Model, d.AppVersion, d.TokenHash, d.TokenPrefix, d.PublicKey,
		nullString(d.ChallengeHash), formatTimePtr(d.ChallengeExpiresAt), formatTimePtr(d.ElevatedUntil),
		formatTimePtr(d.LastSeenAt), formatTimePtr(d.RevokedAt), formatTime(d.CreatedAt))
	d.HasBiometricKey = strings.TrimSpace(d.PublicKey) != ""
	return err
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func nullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

// CreateDevice inserts a device row verbatim (used by demo seeding and session-preserving demo resets).
func (s *Store) CreateDevice(ctx context.Context, d *domain.Device) error {
	return insertDevice(ctx, s.db, s.driver, d)
}

// GetDeviceByTokenHash looks up a device by the SHA-256 hash of its bearer token.
func (s *Store) GetDeviceByTokenHash(ctx context.Context, tokenHash string) (*domain.Device, error) {
	return scanDevice(s.db.QueryRowContext(ctx, s.rebind(`SELECT `+deviceColumns+` FROM devices WHERE token_hash = ?`), tokenHash))
}

// GetDeviceForUser returns a device owned by userID (including revoked ones).
func (s *Store) GetDeviceForUser(ctx context.Context, userID, deviceID string) (*domain.Device, error) {
	return scanDevice(s.db.QueryRowContext(ctx, s.rebind(`SELECT `+deviceColumns+` FROM devices WHERE id = ? AND user_id = ?`), deviceID, userID))
}

// ListDevicesForUser returns all non-revoked devices of a user, newest first.
func (s *Store) ListDevicesForUser(ctx context.Context, userID string) ([]domain.Device, error) {
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT `+deviceColumns+` FROM devices
		WHERE user_id = ? AND revoked_at IS NULL
		ORDER BY created_at DESC, id
	`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Device{}
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// RenameDevice updates the display name of a non-revoked device owned by userID.
func (s *Store) RenameDevice(ctx context.Context, userID, deviceID, name string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE devices SET name = ? WHERE id = ? AND user_id = ? AND revoked_at IS NULL
	`), name, deviceID, userID)
	return requireOneRow(res, err)
}

// RevokeDevice revokes a device token and drops any elevation or pending challenge.
func (s *Store) RevokeDevice(ctx context.Context, userID, deviceID string, now time.Time) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE devices
		SET revoked_at = ?, elevated_until = NULL, challenge_hash = NULL, challenge_expires_at = NULL
		WHERE id = ? AND user_id = ? AND revoked_at IS NULL
	`), formatTime(now), deviceID, userID)
	return requireOneRow(res, err)
}

// TouchDevice records the last time a device token was used.
func (s *Store) TouchDevice(ctx context.Context, deviceID string, now time.Time) error {
	_, err := s.db.ExecContext(ctx, s.rebind(`UPDATE devices SET last_seen_at = ? WHERE id = ?`), formatTime(now), deviceID)
	return err
}

// SetDeviceChallenge stores the hash of a pending elevation challenge (one outstanding challenge per device).
func (s *Store) SetDeviceChallenge(ctx context.Context, deviceID, challengeHash string, expiresAt time.Time) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE devices SET challenge_hash = ?, challenge_expires_at = ? WHERE id = ? AND revoked_at IS NULL
	`), challengeHash, formatTime(expiresAt), deviceID)
	return requireOneRow(res, err)
}

// ConsumeDeviceChallenge atomically clears a pending challenge if it matches; it returns false when
// the challenge is unknown, already consumed, or expired.
func (s *Store) ConsumeDeviceChallenge(ctx context.Context, deviceID, challengeHash string, now time.Time) (bool, error) {
	var storedHash, storedExp sql.NullString
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT challenge_hash, challenge_expires_at FROM devices WHERE id = ? AND revoked_at IS NULL
	`), deviceID).Scan(&storedHash, &storedExp)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !storedHash.Valid || storedHash.String != challengeHash {
		return false, nil
	}
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE devices SET challenge_hash = NULL, challenge_expires_at = NULL WHERE id = ? AND challenge_hash = ?
	`), deviceID, challengeHash)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return false, nil
	}
	exp, err := parseTimePtr(storedExp)
	if err != nil || exp == nil || !now.Before(*exp) {
		return false, err
	}
	return true, nil
}

// SetDevicePublicKey stores a new biometric key. Whatever the old key confirmed ends with it.
func (s *Store) SetDevicePublicKey(ctx context.Context, deviceID, publicKey string) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE devices SET public_key = ?, elevated_until = NULL, challenge_hash = NULL, challenge_expires_at = NULL
		WHERE id = ? AND revoked_at IS NULL
	`), publicKey, deviceID)
	return requireOneRow(res, err)
}

// SetDeviceElevation sets (or clears with nil) the admin elevation window of a device.
func (s *Store) SetDeviceElevation(ctx context.Context, deviceID string, until *time.Time) error {
	res, err := s.db.ExecContext(ctx, s.rebind(`
		UPDATE devices SET elevated_until = ? WHERE id = ? AND revoked_at IS NULL
	`), formatTimePtr(until), deviceID)
	return requireOneRow(res, err)
}

// CreateDevicePairing stores a new pairing offer (only hashes of the code and QR secret).
func (s *Store) CreateDevicePairing(ctx context.Context, p *domain.DevicePairing) error {
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO device_pairings (id, user_id, code_hash, secret_hash, device_id, expires_at, used_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`), p.ID, p.UserID, p.CodeHash, p.SecretHash, nullStringPtr(p.DeviceID), formatTime(p.ExpiresAt),
		formatTimePtr(p.UsedAt), formatTime(p.CreatedAt))
	return err
}

// GetDevicePairing returns a pairing offer owned by userID.
func (s *Store) GetDevicePairing(ctx context.Context, userID, pairingID string) (*domain.DevicePairing, error) {
	row := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT id, user_id, code_hash, secret_hash, device_id, expires_at, used_at, created_at
		FROM device_pairings WHERE id = ? AND user_id = ?
	`), pairingID, userID)
	return scanPairing(row)
}

func scanPairing(row rowScanner) (*domain.DevicePairing, error) {
	var p domain.DevicePairing
	var deviceID, usedAt sql.NullString
	var expires, created string
	if err := row.Scan(&p.ID, &p.UserID, &p.CodeHash, &p.SecretHash, &deviceID, &expires, &usedAt, &created); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	var err error
	p.DeviceID = stringPtr(deviceID)
	if p.ExpiresAt, err = parseTime(expires); err != nil {
		return nil, err
	}
	if p.UsedAt, err = parseTimePtr(usedAt); err != nil {
		return nil, err
	}
	if p.CreatedAt, err = parseTime(created); err != nil {
		return nil, err
	}
	return &p, nil
}

// RedeemDevicePairing atomically consumes an unused, unexpired pairing offer identified by the hash of
// either its short code or its QR secret, creates the device, and links it to the pairing.
// The device's UserID is taken from the pairing.
func (s *Store) RedeemDevicePairing(ctx context.Context, lookupHash string, d *domain.Device, now time.Time) (*domain.DevicePairing, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	p, err := scanPairing(tx.QueryRowContext(ctx, s.rebind(`
		SELECT id, user_id, code_hash, secret_hash, device_id, expires_at, used_at, created_at
		FROM device_pairings WHERE code_hash = ? OR secret_hash = ?
	`), lookupHash, lookupHash))
	if errors.Is(err, ErrNotFound) {
		return nil, ErrPairingInvalid
	}
	if err != nil {
		return nil, err
	}
	if p.UsedAt != nil || !now.Before(p.ExpiresAt) {
		return nil, ErrPairingInvalid
	}
	res, err := tx.ExecContext(ctx, s.rebind(`
		UPDATE device_pairings SET used_at = ? WHERE id = ? AND used_at IS NULL
	`), formatTime(now), p.ID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return nil, ErrPairingInvalid
	}
	d.UserID = p.UserID
	if d.CreatedAt.IsZero() {
		d.CreatedAt = now
	}
	if err := insertDevice(ctx, tx, s.driver, d); err != nil {
		return nil, fmt.Errorf("create device: %w", err)
	}
	if _, err := tx.ExecContext(ctx, s.rebind(`UPDATE device_pairings SET device_id = ? WHERE id = ?`), d.ID, p.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	p.UsedAt = &now
	p.DeviceID = &d.ID
	return p, nil
}

// CreateAuditEvent appends a security audit record.
func (s *Store) CreateAuditEvent(ctx context.Context, e *domain.AuditEvent) error {
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO audit_events (id, user_id, actor_kind, device_id, workspace_id, action, detail, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`), e.ID, e.UserID, e.ActorKind, nullStringPtr(e.DeviceID), nullStringPtr(e.WorkspaceID), e.Action, e.Detail, formatTime(e.CreatedAt))
	return err
}

// ListAuditEvents returns the most recent audit events of a user, newest first.
func (s *Store) ListAuditEvents(ctx context.Context, userID string, limit int) ([]domain.AuditEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.QueryContext(ctx, s.rebind(`
		SELECT id, user_id, actor_kind, device_id, workspace_id, action, detail, created_at
		FROM audit_events WHERE user_id = ?
		ORDER BY created_at DESC, id DESC
		LIMIT ?
	`), userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.AuditEvent{}
	for rows.Next() {
		var e domain.AuditEvent
		var deviceID, wsID sql.NullString
		var created string
		if err := rows.Scan(&e.ID, &e.UserID, &e.ActorKind, &deviceID, &wsID, &e.Action, &e.Detail, &created); err != nil {
			return nil, err
		}
		e.DeviceID = stringPtr(deviceID)
		e.WorkspaceID = stringPtr(wsID)
		if e.CreatedAt, err = parseTime(created); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func requireOneRow(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
