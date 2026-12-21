-- Per-user UI preferences shared by the web UI and the mobile app
-- (sidebar state, dashboard layout, analytics period, person filter, folded groups).
-- Stored as one opaque JSON object per user; the server never interprets it.
-- Compatible with both SQLite (WAL) and PostgreSQL.

CREATE TABLE IF NOT EXISTS user_preferences (
    user_id    TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    data       TEXT NOT NULL DEFAULT '{}',
    updated_at TEXT NOT NULL
);
