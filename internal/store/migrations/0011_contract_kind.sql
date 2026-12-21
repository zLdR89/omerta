-- Recurring income (salary, pension, rent received) next to recurring costs.
-- Amounts stay positive; kind says which way the money flows.
-- Compatible with both SQLite (WAL) and PostgreSQL.

ALTER TABLE contracts ADD COLUMN kind TEXT NOT NULL DEFAULT 'expense';
