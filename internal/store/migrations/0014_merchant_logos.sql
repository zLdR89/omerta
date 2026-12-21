-- Website icons of catalog merchants (internal/merchants) that have no embedded brand
-- mark. Only catalog domains are fetched, never anything derived from bookings.
-- content_type is empty when the last attempt found no usable icon (retried later).
-- Compatible with both SQLite (WAL) and PostgreSQL.

CREATE TABLE IF NOT EXISTS merchant_logos (
    merchant_key TEXT PRIMARY KEY,
    content_type TEXT NOT NULL DEFAULT '',
    data_base64  TEXT NOT NULL DEFAULT '',
    source_url   TEXT NOT NULL DEFAULT '',
    fetched_at   TEXT NOT NULL
);
