package store

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"time"

	"github.com/zLdR89/omerta/internal/merchants"
)

// MerchantLogoState is the stored state of one merchant's website icon.
type MerchantLogoState struct {
	Key       string
	HasIcon   bool
	FetchedAt time.Time
}

// PutMerchantLogo stores a merchant's website icon; empty data records a failed attempt.
func (s *Store) PutMerchantLogo(ctx context.Context, key, contentType string, data []byte, sourceURL string) error {
	if len(data) == 0 {
		contentType, sourceURL = "", ""
	}
	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO merchant_logos (merchant_key, content_type, data_base64, source_url, fetched_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (merchant_key) DO UPDATE SET content_type = excluded.content_type,
			data_base64 = excluded.data_base64, source_url = excluded.source_url, fetched_at = excluded.fetched_at
	`), key, contentType, base64.StdEncoding.EncodeToString(data), sourceURL, formatTime(time.Now().UTC()))
	if err == nil {
		merchants.SetFetched(key, len(data) > 0)
	}
	return err
}

// GetMerchantLogo returns a stored website icon or ErrNotFound.
func (s *Store) GetMerchantLogo(ctx context.Context, key string) (*BankLogo, error) {
	var l BankLogo
	var enc, fetched string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT merchant_key, content_type, data_base64, fetched_at FROM merchant_logos
		WHERE merchant_key = ? AND content_type <> ''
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

// MerchantLogoStates lists stored website icon states and registers the stored ones
// with the merchants package, so booking listings link them.
func (s *Store) MerchantLogoStates(ctx context.Context) (map[string]MerchantLogoState, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT merchant_key, content_type, fetched_at FROM merchant_logos`)
	if err != nil {
		return nil, err
	}
	out := map[string]MerchantLogoState{}
	for rows.Next() {
		var key, ct, fetched string
		if err := rows.Scan(&key, &ct, &fetched); err != nil {
			_ = rows.Close()
			return nil, err
		}
		at, _ := parseTime(fetched)
		out[key] = MerchantLogoState{Key: key, HasIcon: ct != "", FetchedAt: at}
		merchants.SetFetched(key, ct != "")
	}
	_ = rows.Close()
	return out, rows.Err()
}
