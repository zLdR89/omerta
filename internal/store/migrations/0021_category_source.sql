-- Who set a booking's category: 'user', 'import' (source file), 'rule', 'merchant' (derived from
-- earlier bookings of the same merchant) or '' (before this migration). Plan 20.
-- Compatible with both SQLite (WAL) and PostgreSQL.

ALTER TABLE transactions ADD COLUMN category_source TEXT NOT NULL DEFAULT '';
ALTER TABLE transactions ADD COLUMN category_set_at TEXT NOT NULL DEFAULT '';
