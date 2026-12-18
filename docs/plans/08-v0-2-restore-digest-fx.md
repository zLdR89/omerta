# Omerta Phase 3.2 (v0.2.0) — Backup Restore, Financial Digest & ECB FX Net Worth

> Status: Implemented & Verified  
> References: `AGENTS.md`, `SECURITY.md`, `docs/adr/0001-deterministic-demo-parity.md`

---

## 1. Scope

1. **Idempotent Workspace Backup Restore (`POST /api/v1/workspaces/{workspaceId}/import/backup.json`):**
   - Companion to `GET .../export/backup.json` (`export_version: "1.0"`).
   - Session `admin` only (read-only tokens & cross-user callers receive `403`).
   - Supports `?dry_run=true` preview.
   - Remaps foreign/old IDs cleanly to the target workspace and deduplicates persons, categories, accounts, contracts, rules, budgets, securities, holdings, and transactions (`dedup_hash`).
2. **Proactive Weekly & Monthly Financial Digest (`weekly_digest`, `monthly_digest`):**
   - Pure integer (`int64` minor units) digest summary engine (`internal/intel/digest.go`) computing inflow, outflow, net cashflow, top spending category, upcoming fixed obligations, budget warnings, and expiring bank consents — strictly PII-free.
   - Dispatched via existing AES-256-GCM encrypted notification channels (Home Assistant, ntfy, Matrix, Custom) with deduplication (`digest:<period>:<workspaceId>:<bucket>`).
   - On-demand preview & send endpoint (`POST /api/v1/workspaces/{workspaceId}/notifications/digest`) plus automatic evaluation alongside workspace alert checks.
3. **Optional ECB Daily FX Rates & Consolidated Net Worth (`internal/fx/`, migration `0006_fx_rates.sql`):**
   - Stores exact integer scaled rates (`rate_micros`: `1 EUR = rate_micros / 1_000_000 quote`, zero floats) in `fx_rates` (SQLite WAL + PostgreSQL parity).
   - Fetches official ECB daily XML (`eurofxref-daily.xml`) parsed strictly without floats; intercepted in-memory in `OMERTA_DEMO_MODE` / `OMERTA_DEMO_SANDBOX` (zero SSRF / zero outbound traffic).
   - `GET /api/v1/fx/rates`, `POST /api/v1/fx/refresh`, and optional `?target_currency=EUR` on `GET /api/v1/workspaces/{workspaceId}/analytics/net-worth` returning a `consolidated` multi-currency total using `math/big.Int` integer arithmetic.
4. **ADR-0001 Demo Parity, Web UI & OpenAPI 3.1:**
   - Update `Store.ResetAllData` (`internal/store/metadata.go`), PostgreSQL cleanup list (`internal/store/store_test.go`), deterministic FX rates & digest subscriptions in `internal/demo/seed.go`, sandbox mocks in `internal/demo/sandbox.go`, and verification assertions in `internal/demo/seed_test.go`.
   - Web UI: Restore button in `WorkspacesPersonsTab`, Digest event checkboxes & Send/Preview action in `NotificationsTab`, Consolidated FX Net Worth summary & Refresh button in `DashboardPage`.
