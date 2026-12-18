# ADR-0006: SQLite (WAL) Default with PostgreSQL Parity

- **Status:** Accepted
- **Date:** 2026-12-18 (records a decision in effect since v0.1.0)

## Context

Most self-hosters want zero-config storage; some run Omerta for households or small businesses on existing PostgreSQL clusters with established backup tooling. Supporting two databases risks drift if only one is tested.

## Decision

1. **SQLite in WAL mode** is the default (`OMERTA_DB_DRIVER=sqlite`); **PostgreSQL** is a first-class alternative (`OMERTA_DB_DRIVER=postgres`).
2. Schema changes are versioned SQL migrations in `internal/store/migrations/` (`NNNN_description.sql`) that must run on both engines.
3. Every repository query and migration is tested against both engines; CI runs the store and demo suites against a PostgreSQL 16 service container (`OMERTA_TEST_POSTGRES_DSN`).
4. Engine-specific SQL is isolated in the store layer; domain and API code never branch on the database driver.

## Consequences

- **Positive:** Zero-config start for most users, scalable option for others, no lock-in to one engine.
- **Trade-off:** Only portable SQL features are used; each schema change costs a second test run.
