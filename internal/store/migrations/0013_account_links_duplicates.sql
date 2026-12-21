-- Linked accounts and duplicate bookings.
-- An account that holds the same real account's data from another source (an import next
-- to the live bank account, an older connection) points at its primary account via
-- linked_account_id; listings show only the primary, with the history of both. Rows are
-- never moved, so deleting a connection cannot take another source's history with it.
-- link_locked records that the user split a link and auto-linking must leave it alone.
--
-- A booking that another source already holds points at it via duplicate_of and is hidden.
-- duplicate_state: '' (automatic match), 'suspect' (same amount and date but unlike text:
-- stays visible until the user decides), 'confirmed' (user said duplicate), 'kept' (user
-- said not a duplicate; never matched again). batch_id groups rows written by one import
-- run (or one live connection): rows of one batch are never duplicates of each other.
-- Compatible with both SQLite (WAL) and PostgreSQL.

ALTER TABLE accounts ADD COLUMN linked_account_id TEXT REFERENCES accounts(id) ON DELETE SET NULL;
ALTER TABLE accounts ADD COLUMN link_locked BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE transactions ADD COLUMN batch_id TEXT NOT NULL DEFAULT '';
ALTER TABLE transactions ADD COLUMN duplicate_of TEXT REFERENCES transactions(id) ON DELETE SET NULL;
ALTER TABLE transactions ADD COLUMN duplicate_state TEXT NOT NULL DEFAULT '';

UPDATE transactions SET batch_id = COALESCE(
    (SELECT a.connection_id FROM accounts a WHERE a.id = transactions.account_id), '');

CREATE INDEX IF NOT EXISTS idx_accounts_linked_account_id ON accounts(linked_account_id);
CREATE INDEX IF NOT EXISTS idx_transactions_duplicate_of ON transactions(duplicate_of);
