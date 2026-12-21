-- Omerta Phase 4 Schema Extension (Plan 11, ADR-0009):
-- Paired mobile devices with per-device bearer tokens, one-time pairing codes,
-- and an append-only security audit log.
-- Compatible with both SQLite (WAL) and PostgreSQL.

CREATE TABLE IF NOT EXISTS devices (
    id                   TEXT PRIMARY KEY,
    user_id              TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name                 TEXT NOT NULL,
    platform             TEXT NOT NULL DEFAULT 'other',
    model                TEXT NOT NULL DEFAULT '',
    app_version          TEXT NOT NULL DEFAULT '',
    token_hash           TEXT NOT NULL UNIQUE,
    token_prefix         TEXT NOT NULL DEFAULT '',
    public_key           TEXT NOT NULL DEFAULT '',
    challenge_hash       TEXT,
    challenge_expires_at TEXT,
    elevated_until       TEXT,
    last_seen_at         TEXT,
    revoked_at           TEXT,
    created_at           TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_devices_user_id ON devices(user_id);

CREATE TABLE IF NOT EXISTS device_pairings (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code_hash   TEXT NOT NULL UNIQUE,
    secret_hash TEXT NOT NULL UNIQUE,
    device_id   TEXT REFERENCES devices(id) ON DELETE SET NULL,
    expires_at  TEXT NOT NULL,
    used_at     TEXT,
    created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_device_pairings_user_id ON device_pairings(user_id);

CREATE TABLE IF NOT EXISTS audit_events (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    actor_kind   TEXT NOT NULL,
    device_id    TEXT,
    workspace_id TEXT,
    action       TEXT NOT NULL,
    detail       TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_audit_events_user_created ON audit_events(user_id, created_at);

-- Enable Banking consents started from a paired device complete via the app (no browser session cookie).
ALTER TABLE oauth_states ADD COLUMN device_id TEXT;
