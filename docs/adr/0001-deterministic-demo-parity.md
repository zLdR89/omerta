# ADR-0001: Deterministic Demo Mode Parity & Isolation

- **Status:** Accepted
- **Date:** 2026-12-17

## Context

Omerta provides an isolated, deterministic demo environment (`internal/demo/`, `omerta demo`, `docker-compose.demo.yml`) used for product screencasts, screenshots, open-source evaluation, and a public landing-page Web Demo sandbox.

Without an explicit architectural rule, new features (database tables, UI pages, analytics widgets, MCP tools, or outbound integrations) quickly drift out of sync with the demo dataset, resulting in empty screens during recordings or unsafe outbound requests in public sandbox deployments.

## Decision

1. **Strict Isolation (Never Share Production State):**
   - Demo mode must never toggle inside a production instance or share a production database.
   - Demo runs strictly against an isolated database (default `./demo-data/omerta-demo.db`), a dedicated port (default `127.0.0.1:8081`), and an isolated demo master key.
   - The hard safety guard (`demo.CheckSafetyGuard`) refuses to seed or overwrite any non-demo database without `--force-reset` and permanently refuses protected production paths (`/var/lib/omerta`, `/etc/omerta`).

2. **Mandatory Demo Feature Parity:**
   Every new feature, database migration, UI view, MCP tool, or external integration must keep the demo environment complete and realistic in the same PR/commit:
   - **Schema & Reset Parity:** Any new database table added in `internal/store/migrations/` must also be added in foreign-key-safe deletion order to `Store.ResetAllData` (`internal/store/metadata.go`) and the PostgreSQL parity cleanup list (`internal/store/store_test.go`).
   - **Synthetic Seed Coverage:** Any new domain entity, dashboard widget, or page must be populated with 100% synthetic, deterministic, date-relative fixtures in `internal/demo/seed.go` (strictly `int64` minor units / micro-shares, zero floats, zero real PII/IBANs).
   - **Zero-SSRF Sandbox Interception:** Any new outbound network integration (bank API, webhook, LLM, price feed, etc.) must be intercepted in `OMERTA_DEMO_SANDBOX=true` mode (`internal/demo/sandbox.go`) so visitors receive realistic simulated responses with zero outbound traffic.
   - **Automated Verification:** `internal/demo/seed_test.go` must assert the new demo data invariants across both SQLite (WAL) and PostgreSQL parity paths.

## Consequences

- **Positive:** Screencasts, screenshots, and the public live Web Demo stay production-grade automatically as Omerta evolves; public sandboxes remain safe from SSRF and abuse.
- **Trade-off:** Feature PRs carry a small, predictable upkeep step to add synthetic fixtures and sandbox mocks alongside unit tests.
