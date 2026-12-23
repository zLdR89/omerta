-- Combined views (Plan 18, ADR-0013): a user's saved selection of workspaces and shares.
-- A view holds no financial data and grants nothing; access to each source is checked on
-- every request.
-- Compatible with both SQLite (WAL) and PostgreSQL.

CREATE TABLE IF NOT EXISTS combined_views (
    id              TEXT PRIMARY KEY,
    user_id         TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            TEXT NOT NULL DEFAULT '',
    target_currency TEXT NOT NULL DEFAULT 'EUR',
    is_start        BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_combined_views_user_id ON combined_views(user_id);

CREATE TABLE IF NOT EXISTS combined_view_sources (
    view_id      TEXT NOT NULL REFERENCES combined_views(id) ON DELETE CASCADE,
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    sort_order   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (view_id, workspace_id)
);
CREATE INDEX IF NOT EXISTS idx_combined_view_sources_workspace_id ON combined_view_sources(workspace_id);
