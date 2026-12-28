package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

// UserByIdentity returns the user an identity provider's subject is connected to.
func (s *Store) UserByIdentity(ctx context.Context, issuer, subject string) (*domain.User, error) {
	var id string
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT user_id FROM user_identities WHERE issuer = ? AND subject = ?`),
		issuer, subject).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.GetUserByID(ctx, id)
}

// HasIdentity reports whether the user is connected to the provider.
func (s *Store) HasIdentity(ctx context.Context, userID, issuer string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT COUNT(*) FROM user_identities WHERE user_id = ? AND issuer = ?`),
		userID, issuer).Scan(&n)
	return n > 0, err
}

// AddIdentity connects a user. It fails when the subject or the user is already connected.
func (s *Store) AddIdentity(ctx context.Context, issuer, subject, userID string) error {
	return addIdentity(ctx, s.db, s.driver, issuer, subject, userID)
}

func addIdentity(ctx context.Context, ex execer, driver, issuer, subject, userID string) error {
	_, err := ex.ExecContext(ctx, RebindQuery(driver, `
		INSERT INTO user_identities (issuer, subject, user_id, created_at) VALUES (?, ?, ?, ?)
	`), issuer, subject, userID, formatTime(time.Now().UTC()))
	return err
}

// CreateUserWithIdentity adds a user who signs in with the provider only.
func (s *Store) CreateUserWithIdentity(ctx context.Context, u *domain.User, issuer, subject string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := insertUser(ctx, tx, s.driver, u); err != nil {
		return err
	}
	if err := addIdentity(ctx, tx, s.driver, issuer, subject, u.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteIdentity disconnects the user from the provider.
func (s *Store) DeleteIdentity(ctx context.Context, userID, issuer string) error {
	_, err := s.db.ExecContext(ctx, s.rebind(`DELETE FROM user_identities WHERE user_id = ? AND issuer = ?`), userID, issuer)
	return err
}
