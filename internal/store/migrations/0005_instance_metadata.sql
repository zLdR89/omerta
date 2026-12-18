-- Omerta Phase 2.6 Schema Extension:
-- Instance-level metadata (used e.g. for deterministic demo database safety marker).
-- Compatible with both SQLite (WAL) and PostgreSQL.

CREATE TABLE IF NOT EXISTS instance_metadata (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
