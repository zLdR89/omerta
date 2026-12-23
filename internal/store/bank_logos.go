package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"time"

	"github.com/zLdR89/omerta/internal/banks"
	"github.com/zLdR89/omerta/internal/domain"
	"github.com/zLdR89/omerta/internal/merchants"
)

// BankLogo is a stored logo image.
type BankLogo struct {
	Key         string
	ContentType string
	Data        []byte
	FetchedAt   time.Time
}

// HasBankLogo reports whether a logo is stored for key.
func (s *Store) HasBankLogo(ctx context.Context, key string) (bool, error) {
	var k string
	err := s.db.QueryRowContext(ctx, s.rebind(`SELECT logo_key FROM bank_logos WHERE logo_key = ?`), key).Scan(&k)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// PutBankLogo stores or replaces the logo for key.
func (s *Store) PutBankLogo(ctx context.Context, key, contentType string, data []byte, sourceURL string) error {
	enc := base64.StdEncoding.EncodeToString(data)
	now := formatTime(time.Now().UTC())
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO bank_logos (logo_key, content_type, data_base64, source_url, fetched_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (logo_key) DO UPDATE SET content_type = excluded.content_type,
			data_base64 = excluded.data_base64, source_url = excluded.source_url, fetched_at = excluded.fetched_at
	`), key, contentType, enc, sourceURL, now)
	return err
}

// GetBankLogo returns the stored logo for key or ErrNotFound.
func (s *Store) GetBankLogo(ctx context.Context, key string) (*BankLogo, error) {
	var l BankLogo
	var enc, fetched string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT logo_key, content_type, data_base64, fetched_at FROM bank_logos WHERE logo_key = ?
	`), key).Scan(&l.Key, &l.ContentType, &enc, &fetched)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if l.Data, err = base64.StdEncoding.DecodeString(enc); err != nil {
		return nil, err
	}
	l.FetchedAt, err = parseTime(fetched)
	return &l, err
}

// fillBankLogos sets BankLogo on each account: the co-brand's logo for co-branded cards,
// else the bank's stored logo, else the catalog's logo for the bank's name (banks the
// connection provider has no logo for).
func (s *Store) fillBankLogos(ctx context.Context, accounts []domain.Account) error {
	if len(accounts) == 0 {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT logo_key FROM bank_logos`)
	if err != nil {
		return err
	}
	keys := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			_ = rows.Close()
			return err
		}
		keys[k] = true
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range accounts {
		a := &accounts[i]
		if a.Brand != "" {
			if a.BankLogo = merchants.LogoURL(a.Brand); a.BankLogo != "" {
				continue
			}
		}
		if k := banks.LogoKey(a.BankName); k != "" && keys[k] {
			a.BankLogo = "/api/v1/bank-logos/" + k
			continue
		}
		a.BankLogo = merchants.LogoURL(a.BankName)
	}
	return nil
}

// BankNamesWithoutLogo returns the distinct bank names of accounts whose bank has no
// stored logo yet.
func (s *Store) BankNamesWithoutLogo(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT bank_name FROM accounts WHERE bank_name <> ''`)
	if err != nil {
		return nil, err
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			_ = rows.Close()
			return nil, err
		}
		names = append(names, n)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var missing []string
	for _, n := range names {
		k := banks.LogoKey(n)
		if k == "" {
			continue
		}
		if has, err := s.HasBankLogo(ctx, k); err != nil {
			return nil, err
		} else if !has {
			missing = append(missing, n)
		}
	}
	return missing, nil
}
