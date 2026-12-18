-- Omerta Phase 3.2 (v0.2.0) Schema Extension:
-- Cached ECB foreign-exchange rates using exact scaled int64 micro-units (1 base = rate_micros / 1_000_000 quote).
-- Compatible with both SQLite (WAL) and PostgreSQL.

CREATE TABLE IF NOT EXISTS fx_rates (
    base_currency  TEXT NOT NULL,
    quote_currency TEXT NOT NULL,
    rate_micros    BIGINT NOT NULL,
    source         TEXT NOT NULL DEFAULT 'ecb',
    as_of_date     TEXT NOT NULL,
    updated_at     TEXT NOT NULL,
    PRIMARY KEY (base_currency, quote_currency)
);
