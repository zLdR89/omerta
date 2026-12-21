-- Omerta Person Short Name / Initials Override (e.g. "A", "Sam", "HO")
-- Compatible with both SQLite (WAL) and PostgreSQL.

ALTER TABLE persons ADD COLUMN short_name TEXT NOT NULL DEFAULT '';
