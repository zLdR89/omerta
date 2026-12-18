-- Omerta Phase 2.5 Schema Extensions:
-- Multi-workspace API/MCP tokens, proactive webhook notifications, category budgets, and investment holdings.
-- Compatible with both SQLite (WAL) and PostgreSQL.

ALTER TABLE api_tokens ADD COLUMN workspace_ids TEXT NOT NULL DEFAULT '[]';
ALTER TABLE api_tokens ADD COLUMN all_workspaces BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE IF NOT EXISTS notification_channels (
    id               TEXT PRIMARY KEY,
    user_id          TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workspace_id     TEXT REFERENCES workspaces(id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    preset           TEXT NOT NULL DEFAULT 'custom',
    encrypted_config TEXT NOT NULL DEFAULT '',
    events           TEXT NOT NULL DEFAULT '[]',
    enabled          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_notification_channels_user_id ON notification_channels(user_id);

CREATE TABLE IF NOT EXISTS notification_deliveries (
    id            TEXT PRIMARY KEY,
    channel_id    TEXT NOT NULL REFERENCES notification_channels(id) ON DELETE CASCADE,
    dedup_key     TEXT NOT NULL,
    event_type    TEXT NOT NULL,
    status        TEXT NOT NULL DEFAULT 'sent',
    error_message TEXT NOT NULL DEFAULT '',
    sent_at       TEXT NOT NULL,
    UNIQUE (channel_id, dedup_key)
);
CREATE INDEX IF NOT EXISTS idx_notification_deliveries_channel_id ON notification_deliveries(channel_id, sent_at DESC);

CREATE TABLE IF NOT EXISTS budgets (
    id                  TEXT PRIMARY KEY,
    workspace_id        TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    category_id         TEXT NOT NULL REFERENCES categories(id) ON DELETE CASCADE,
    person_id           TEXT REFERENCES persons(id) ON DELETE SET NULL,
    period              TEXT NOT NULL DEFAULT 'monthly',
    limit_minor         BIGINT NOT NULL,
    currency            TEXT NOT NULL DEFAULT 'EUR',
    alert_threshold_pct INTEGER NOT NULL DEFAULT 80,
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_budgets_workspace_id ON budgets(workspace_id);

CREATE TABLE IF NOT EXISTS securities (
    id               TEXT PRIMARY KEY,
    workspace_id     TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    isin             TEXT NOT NULL,
    ticker           TEXT NOT NULL DEFAULT '',
    name             TEXT NOT NULL,
    asset_class      TEXT NOT NULL DEFAULT 'etf',
    currency         TEXT NOT NULL DEFAULT 'EUR',
    last_price_minor BIGINT NOT NULL DEFAULT 0,
    price_updated_at TEXT,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    UNIQUE (workspace_id, isin)
);
CREATE INDEX IF NOT EXISTS idx_securities_workspace_id ON securities(workspace_id);

CREATE TABLE IF NOT EXISTS holdings (
    id                 TEXT PRIMARY KEY,
    workspace_id       TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    account_id         TEXT REFERENCES accounts(id) ON DELETE SET NULL,
    person_id          TEXT REFERENCES persons(id) ON DELETE SET NULL,
    security_id        TEXT NOT NULL REFERENCES securities(id) ON DELETE CASCADE,
    quantity_micros    BIGINT NOT NULL DEFAULT 0,
    avg_cost_minor     BIGINT NOT NULL DEFAULT 0,
    market_value_minor BIGINT NOT NULL DEFAULT 0,
    currency           TEXT NOT NULL DEFAULT 'EUR',
    source             TEXT NOT NULL DEFAULT 'manual',
    updated_at         TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_holdings_workspace_id ON holdings(workspace_id);
CREATE INDEX IF NOT EXISTS idx_holdings_security_id ON holdings(security_id);
