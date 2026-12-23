-- A type the user set by hand (PATCH account_type) wins over the synced or derived one.
-- Compatible with both SQLite (WAL) and PostgreSQL.

ALTER TABLE accounts ADD COLUMN account_type_locked BOOLEAN NOT NULL DEFAULT FALSE;
