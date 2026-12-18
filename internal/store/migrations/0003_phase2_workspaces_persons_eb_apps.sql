-- Omerta Phase 2 Schema Extensions: Workspace kinds, Persons, and Reusable Enable Banking Apps
-- Compatible with both SQLite (WAL) and PostgreSQL.

ALTER TABLE workspaces ADD COLUMN kind TEXT NOT NULL DEFAULT 'personal';

CREATE TABLE IF NOT EXISTS persons (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    color        TEXT NOT NULL DEFAULT '',
    is_shared    BOOLEAN NOT NULL DEFAULT FALSE,
    created_at   TEXT NOT NULL,
    UNIQUE (workspace_id, name)
);
CREATE INDEX IF NOT EXISTS idx_persons_workspace_id ON persons(workspace_id);

ALTER TABLE accounts ADD COLUMN person_id TEXT REFERENCES persons(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_accounts_person_id ON accounts(person_id);
CREATE INDEX IF NOT EXISTS idx_accounts_iban_hash ON accounts(workspace_id, iban_hash);

ALTER TABLE contracts ADD COLUMN person_id TEXT REFERENCES persons(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_contracts_person_id ON contracts(person_id);

ALTER TABLE transactions ADD COLUMN person_id TEXT REFERENCES persons(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_transactions_person_id ON transactions(person_id);

CREATE TABLE IF NOT EXISTS enable_banking_apps (
    id                    TEXT PRIMARY KEY,
    workspace_id          TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name                  TEXT NOT NULL DEFAULT '',
    app_id                TEXT NOT NULL DEFAULT '',
    certificate_pem       TEXT NOT NULL DEFAULT '',
    encrypted_private_key TEXT NOT NULL,
    redirect_url          TEXT NOT NULL DEFAULT '',
    created_at            TEXT NOT NULL,
    updated_at            TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_enable_banking_apps_workspace_id ON enable_banking_apps(workspace_id);
