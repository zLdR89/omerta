# Omerta Phase 3.1 — Zero Lock-In Data Export & OSS Launch Preparation

> Status: Implemented & Verified  
> References: `AGENTS.md`, `SECURITY.md`, `docs/adr/0001-deterministic-demo-parity.md`

---

## 1. Zero Lock-In Data Export

Self-hosted finance users require clean, portable data export without vendor lock-in or secret leakage:

1. **Transactions CSV Export (`GET /api/v1/workspaces/{workspaceId}/export/transactions.csv`):**
   - Scope: `read:transactions` (accessible to sessions and read-only tokens).
   - Supports standard transaction query filters (`account_id`, `category_id`, `contract_id`, `person_id`, `from`, `to`, `search`, `exclude_transfers`) plus optional `delimiter=semicolon|comma`.
   - Formats exact `int64` minor units as decimal strings (zero floating-point arithmetic) + `amount_minor` column for lossless re-import.
   - Neutralizes spreadsheet formula injection (`=`, `+`, `-`, `@`, `\t`, `\r`) on text columns.
   - Outputs masked IBANs only; never includes raw encrypted payloads.

2. **Full Workspace JSON Backup (`GET /api/v1/workspaces/{workspaceId}/export/backup.json`):**
   - Scope: `admin` (session owner only; read-only API/MCP tokens receive `403`).
   - Exports a portable, versioned (`export_version: "1.0"`) workspace snapshot: `workspace`, `persons`, `categories`, `accounts`, `transactions`, `rules`, `contracts`, `budgets`, `securities`, and `holdings`.
   - **Strictly secret-free:** excludes connector credentials, RSA private keys, OAuth tokens, API tokens, notification secrets, password hashes, and raw encrypted payloads.

3. **Web UI & OpenAPI 3.1:**
   - Adds a **Data Export & Backup** panel in `Settings -> Workspaces & Accounts` with 1-click CSV & JSON download buttons (DE/EN i18n).
   - Documents both endpoints in `api/openapi.yaml`.

---

## 2. OSS Launch Documentation & Release `v0.1.0`

1. Update `README.md` to reflect the complete feature set (Web UI/PWA, Enable Banking Wizard, FinTS 3.0, Finanzguru/CSV & IBAN Merge, Budgets, Contracts/Price Alerts, Depot/Net Worth, Multi-Workspace MCP + PII Redaction, Proactive Webhooks, Data Export, Deterministic Demo Mode & Sandbox, Security Gates).
2. Update `docs/quickstart.md` with 1-command Demo (`docker-compose.demo.yml`, `make demo`) and Data Export / Backup workflows.
3. Add `CONTRIBUTING.md` covering AGPL-3.0, `AGENTS.md`, `ADR-0001` demo parity, `make check`, and `make security`.
4. Tag and push `v0.1.0` to produce signed/checksummed static Linux binaries via `.github/workflows/release.yml`.
