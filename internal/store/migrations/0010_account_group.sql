-- User-defined account group (e.g. "Urlaub", "Kinder"); empty means the group is derived
-- from the account type (everyday, savings, investments, other).
-- Compatible with both SQLite (WAL) and PostgreSQL.

ALTER TABLE accounts ADD COLUMN group_name TEXT NOT NULL DEFAULT '';
