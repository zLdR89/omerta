-- Account presentation (account UX follow-up to Plan 11):
-- bank_name and product describe the account for display (derived at sync/import),
-- nickname is the user's own label and is never overwritten by a sync,
-- hidden and sort_order let the user tidy the account list across devices.
-- Compatible with both SQLite (WAL) and PostgreSQL.

ALTER TABLE accounts ADD COLUMN bank_name TEXT NOT NULL DEFAULT '';
ALTER TABLE accounts ADD COLUMN product TEXT NOT NULL DEFAULT '';
ALTER TABLE accounts ADD COLUMN nickname TEXT NOT NULL DEFAULT '';
ALTER TABLE accounts ADD COLUMN hidden BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE accounts ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0;
