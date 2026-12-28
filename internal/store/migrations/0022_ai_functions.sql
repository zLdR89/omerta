-- Plan 21: AI per function and workspace ('off', 'click'; categories also 'auto'), and the
-- category suggestions of automatic runs. A suggestion counts only after a person confirmed it.
-- Compatible with both SQLite (WAL) and PostgreSQL.

ALTER TABLE workspaces ADD COLUMN ai_categories TEXT NOT NULL DEFAULT 'click';
ALTER TABLE workspaces ADD COLUMN ai_questions TEXT NOT NULL DEFAULT 'click';

CREATE TABLE IF NOT EXISTS ai_suggestions (
    workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    merchant_key TEXT NOT NULL,
    category_id  TEXT REFERENCES categories(id) ON DELETE CASCADE, -- NULL: asked, no clear answer
    created_at   TEXT NOT NULL,
    PRIMARY KEY (workspace_id, merchant_key)
);
