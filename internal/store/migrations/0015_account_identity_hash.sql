-- Omerta Account Identity Hash (non-IBAN account linking, e.g. PayPal e-mail / Enable Banking identification_hash)
-- Compatible with both SQLite (WAL) and PostgreSQL.

ALTER TABLE accounts ADD COLUMN identity_hash TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_accounts_identity_hash ON accounts(workspace_id, identity_hash);
