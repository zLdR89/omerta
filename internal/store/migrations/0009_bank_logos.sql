-- Bank logos, downloaded once from the open banking provider and served by Omerta
-- itself, so clients never contact third parties. Keyed by a normalised bank name.
-- Compatible with both SQLite (WAL) and PostgreSQL.

CREATE TABLE IF NOT EXISTS bank_logos (
    logo_key     TEXT PRIMARY KEY,
    content_type TEXT NOT NULL,
    data_base64  TEXT NOT NULL,
    source_url   TEXT NOT NULL DEFAULT '',
    fetched_at   TEXT NOT NULL
);
