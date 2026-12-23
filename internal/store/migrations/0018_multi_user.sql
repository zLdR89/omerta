-- Several people on one server (Plan 17, ADR-0012): invites, members linked to a person,
-- account shares, display names and disabled users.
-- Only the SHA-256 hash of an invite secret is stored. A password reset is an invite of
-- its own kind that names the user it is for.
-- Compatible with both SQLite (WAL) and PostgreSQL.

ALTER TABLE users ADD COLUMN display_name TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN disabled_at TEXT;

ALTER TABLE workspace_members ADD COLUMN person_id TEXT REFERENCES persons(id) ON DELETE SET NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_workspace_members_person ON workspace_members(workspace_id, person_id);

CREATE TABLE IF NOT EXISTS invites (
    id           TEXT PRIMARY KEY,
    kind         TEXT NOT NULL,
    secret_hash  TEXT NOT NULL UNIQUE,
    workspace_id TEXT REFERENCES workspaces(id) ON DELETE CASCADE,
    role         TEXT,
    person_id    TEXT REFERENCES persons(id) ON DELETE SET NULL,
    access       TEXT,
    user_id      TEXT REFERENCES users(id) ON DELETE CASCADE,
    created_by   TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at   TEXT NOT NULL,
    expires_at   TEXT NOT NULL,
    used_at      TEXT,
    used_by      TEXT REFERENCES users(id) ON DELETE SET NULL,
    revoked_at   TEXT
);
CREATE INDEX IF NOT EXISTS idx_invites_workspace_id ON invites(workspace_id);
CREATE INDEX IF NOT EXISTS idx_invites_user_id ON invites(user_id);

CREATE TABLE IF NOT EXISTS invite_accounts (
    invite_id  TEXT NOT NULL REFERENCES invites(id) ON DELETE CASCADE,
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    PRIMARY KEY (invite_id, account_id)
);
CREATE INDEX IF NOT EXISTS idx_invite_accounts_account_id ON invite_accounts(account_id);

CREATE TABLE IF NOT EXISTS account_shares (
    account_id TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    access     TEXT NOT NULL DEFAULT 'view',
    created_by TEXT REFERENCES users(id) ON DELETE SET NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY (account_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_account_shares_user_id ON account_shares(user_id);

-- A note is the user's own text on a booking; syncs never touch it.
ALTER TABLE transactions ADD COLUMN note TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_audit_events_workspace ON audit_events(workspace_id, created_at);
