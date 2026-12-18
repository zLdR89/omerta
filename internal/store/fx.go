package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/zLdR89/omerta/internal/domain"
)

// UpsertFXRate stores or updates an exact int64 micro-scaled FX exchange rate.
func (s *Store) UpsertFXRate(ctx context.Context, r *domain.FXRate) error {
	base := strings.ToUpper(strings.TrimSpace(r.BaseCurrency))
	quote := strings.ToUpper(strings.TrimSpace(r.QuoteCurrency))
	if base == "" {
		base = "EUR"
	}
	if r.Source == "" {
		r.Source = "ecb"
	}
	if r.UpdatedAt.IsZero() {
		r.UpdatedAt = time.Now().UTC()
	}
	r.BaseCurrency = base
	r.QuoteCurrency = quote

	_, err := s.db.ExecContext(ctx, s.rebind(`
		INSERT INTO fx_rates (base_currency, quote_currency, rate_micros, source, as_of_date, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (base_currency, quote_currency) DO UPDATE
		SET rate_micros = excluded.rate_micros,
		    source      = excluded.source,
		    as_of_date  = excluded.as_of_date,
		    updated_at  = excluded.updated_at
	`), r.BaseCurrency, r.QuoteCurrency, r.RateMicros, r.Source, r.AsOfDate, formatTime(r.UpdatedAt))
	return err
}

// GetFXRate retrieves a cached exchange rate for a base/quote currency pair.
func (s *Store) GetFXRate(ctx context.Context, baseCurrency, quoteCurrency string) (*domain.FXRate, error) {
	var r domain.FXRate
	var updatedAt string
	err := s.db.QueryRowContext(ctx, s.rebind(`
		SELECT base_currency, quote_currency, rate_micros, source, as_of_date, updated_at
		FROM fx_rates
		WHERE base_currency = ? AND quote_currency = ?
	`), strings.ToUpper(strings.TrimSpace(baseCurrency)), strings.ToUpper(strings.TrimSpace(quoteCurrency))).Scan(
		&r.BaseCurrency, &r.QuoteCurrency, &r.RateMicros, &r.Source, &r.AsOfDate, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.UpdatedAt, err = parseTime(updatedAt)
	return &r, err
}

// ListFXRates returns all cached exchange rates ordered by base and quote currency.
func (s *Store) ListFXRates(ctx context.Context) ([]domain.FXRate, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT base_currency, quote_currency, rate_micros, source, as_of_date, updated_at
		FROM fx_rates
		ORDER BY base_currency ASC, quote_currency ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.FXRate
	for rows.Next() {
		var r domain.FXRate
		var updatedAt string
		if err := rows.Scan(&r.BaseCurrency, &r.QuoteCurrency, &r.RateMicros, &r.Source, &r.AsOfDate, &updatedAt); err != nil {
			return nil, err
		}
		if r.UpdatedAt, err = parseTime(updatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
