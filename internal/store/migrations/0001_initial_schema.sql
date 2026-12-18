-- Omerta Phase 1 Initial Schema
-- Compatible with both SQLite (WAL) and PostgreSQL.

CREATE TABLE IF NOT EXISTS users (
    id            TEXT PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role          TEXT NOT NULL DEFAULT 'user',
    created_at    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS workspaces (
    id               TEXT PRIMARY KEY,
    name             TEXT NOT NULL,
    default_currency TEXT NOT NULL DEFAULT 'EUR',
    created_at       TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS workspace_members (
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role         TEXT NOT NULL DEFAULT 'owner',
    created_at   TEXT NOT NULL,
    PRIMARY KEY (workspace_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_workspace_members_user_id ON workspace_members(user_id);

CREATE TABLE IF NOT EXISTS connections (
    id                 TEXT PRIMARY KEY,
    workspace_id       TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    provider           TEXT NOT NULL,
    name               TEXT NOT NULL,
    status             TEXT NOT NULL DEFAULT 'pending',
    consent_expires_at TEXT,
    encrypted_config   TEXT NOT NULL DEFAULT '',
    last_sync_at       TEXT,
    created_at         TEXT NOT NULL,
    updated_at         TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_connections_workspace_id ON connections(workspace_id);

CREATE TABLE IF NOT EXISTS accounts (
    id                 TEXT PRIMARY KEY,
    workspace_id       TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    connection_id      TEXT NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
    external_id        TEXT NOT NULL,
    name               TEXT NOT NULL,
    iban_masked        TEXT NOT NULL DEFAULT '',
    iban_hash          TEXT NOT NULL DEFAULT '',
    account_type       TEXT NOT NULL DEFAULT 'checking',
    currency           TEXT NOT NULL DEFAULT 'EUR',
    balance_minor      BIGINT NOT NULL DEFAULT 0,
    balance_updated_at TEXT,
    created_at         TEXT NOT NULL,
    updated_at         TEXT NOT NULL,
    UNIQUE (connection_id, external_id)
);
CREATE INDEX IF NOT EXISTS idx_accounts_workspace_id ON accounts(workspace_id);

CREATE TABLE IF NOT EXISTS categories (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    parent_id    TEXT REFERENCES categories(id) ON DELETE SET NULL,
    name         TEXT NOT NULL,
    icon         TEXT NOT NULL DEFAULT '',
    color        TEXT NOT NULL DEFAULT '',
    is_system    BOOLEAN NOT NULL DEFAULT FALSE,
    created_at   TEXT NOT NULL,
    UNIQUE (workspace_id, name)
);
CREATE INDEX IF NOT EXISTS idx_categories_workspace_id ON categories(workspace_id);

CREATE TABLE IF NOT EXISTS contracts (
    id                       TEXT PRIMARY KEY,
    workspace_id             TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name                     TEXT NOT NULL,
    provider_name            TEXT NOT NULL,
    category_id              TEXT REFERENCES categories(id) ON DELETE SET NULL,
    amount_minor             BIGINT NOT NULL,
    previous_amount_minor    BIGINT,
    currency                 TEXT NOT NULL DEFAULT 'EUR',
    interval                 TEXT NOT NULL DEFAULT 'monthly',
    interval_days            INTEGER NOT NULL DEFAULT 30,
    next_due_date            TEXT,
    cancellation_notice_days INTEGER NOT NULL DEFAULT 0,
    renewal_date             TEXT,
    confidence_score         INTEGER NOT NULL DEFAULT 100,
    detection_source         TEXT NOT NULL DEFAULT 'manual',
    status                   TEXT NOT NULL DEFAULT 'active',
    created_at               TEXT NOT NULL,
    updated_at               TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_contracts_workspace_id ON contracts(workspace_id);

CREATE TABLE IF NOT EXISTS transactions (
    id                       TEXT PRIMARY KEY,
    workspace_id             TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    account_id               TEXT NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    external_id              TEXT NOT NULL DEFAULT '',
    dedup_hash               TEXT NOT NULL,
    booking_date             TEXT NOT NULL,
    value_date               TEXT,
    amount_minor             BIGINT NOT NULL,
    currency                 TEXT NOT NULL DEFAULT 'EUR',
    counterparty_name        TEXT NOT NULL DEFAULT '',
    counterparty_iban_masked TEXT NOT NULL DEFAULT '',
    remittance_info          TEXT NOT NULL DEFAULT '',
    status                   TEXT NOT NULL DEFAULT 'booked',
    category_id              TEXT REFERENCES categories(id) ON DELETE SET NULL,
    contract_id              TEXT REFERENCES contracts(id) ON DELETE SET NULL,
    is_internal_transfer     BOOLEAN NOT NULL DEFAULT FALSE,
    raw_payload_encrypted    TEXT NOT NULL DEFAULT '',
    created_at               TEXT NOT NULL,
    updated_at               TEXT NOT NULL,
    UNIQUE (account_id, dedup_hash)
);
CREATE INDEX IF NOT EXISTS idx_transactions_workspace_date ON transactions(workspace_id, booking_date DESC);
CREATE INDEX IF NOT EXISTS idx_transactions_account_id ON transactions(account_id);
CREATE INDEX IF NOT EXISTS idx_transactions_category_id ON transactions(category_id);
CREATE INDEX IF NOT EXISTS idx_transactions_contract_id ON transactions(contract_id);

CREATE TABLE IF NOT EXISTS rules (
    id               TEXT PRIMARY KEY,
    workspace_id     TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    priority         INTEGER NOT NULL DEFAULT 100,
    enabled          BOOLEAN NOT NULL DEFAULT TRUE,
    match_conditions TEXT NOT NULL DEFAULT '{}',
    actions          TEXT NOT NULL DEFAULT '{}',
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_rules_workspace_priority ON rules(workspace_id, priority ASC);

CREATE TABLE IF NOT EXISTS api_tokens (
    id           TEXT PRIMARY KEY,
    user_id      TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name         TEXT NOT NULL,
    token_hash   TEXT NOT NULL UNIQUE,
    token_prefix TEXT NOT NULL DEFAULT '',
    scopes       TEXT NOT NULL DEFAULT '[]',
    pii_mode     TEXT NOT NULL DEFAULT 'strict',
    expires_at   TEXT,
    last_used_at TEXT,
    revoked_at   TEXT,
    created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_api_tokens_workspace_id ON api_tokens(workspace_id);
CREATE INDEX IF NOT EXISTS idx_api_tokens_user_id ON api_tokens(user_id);

CREATE TABLE IF NOT EXISTS sync_runs (
    id                   TEXT PRIMARY KEY,
    connection_id        TEXT NOT NULL REFERENCES connections(id) ON DELETE CASCADE,
    started_at           TEXT NOT NULL,
    finished_at          TEXT,
    status               TEXT NOT NULL DEFAULT 'running',
    transactions_added   INTEGER NOT NULL DEFAULT 0,
    transactions_updated INTEGER NOT NULL DEFAULT 0,
    error_message        TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_sync_runs_connection_id ON sync_runs(connection_id, started_at DESC);
