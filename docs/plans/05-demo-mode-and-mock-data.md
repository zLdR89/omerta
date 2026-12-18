# Omerta Phase 2.6 — Deterministic Demo Mode & Mock Data Setup Plan

> Status: Implemented & Verified  
> Goal: Provide a zero-risk, isolated, deterministic mock-data environment for product videos, screenshots, live demos, and open-source contributors — strictly separated from production data.

---

## 1. Core Isolation Principle (Separate SQLite DB)

**Yes — strictly use a separate SQLite database, separate master key, and separate port.** Production (`/var/lib/omerta/omerta.db`, `/etc/omerta/omerta.env`) is never touched.

- **Local Recording / Development:** Runs on `http://127.0.0.1:8081` using `./demo-data/omerta-demo.db` and an ephemeral/demo `OMERTA_MASTER_KEY`.
- **Optional Homelab Preview / Docker:** Dedicated `docker-compose.demo.yml` using a temporary volume or tmpfs — resettable in 1 second between video takes.
- **Hard Safety Guard:** The `omerta seed-demo` command checks for an explicit marker (or empty DB) and **refuses to run** against any non-demo database unless `--force-reset` is passed on a non-production path.

---

## 2. Deterministic Demo Dataset (`internal/demo/seed.go`)

All data is **100% synthetic** (valid-checksum dummy IBANs, fictional names/merchants, zero PII) and generated with a **fixed PRNG seed** + **dates anchored relative to `today`** so dashboards, forecasts, and expiry warnings always look fresh regardless of when a video is recorded.

### A. Demo Login & Workspaces
- **Credentials:** `demo@omerta.local` / `omerta-demo-2026` (auto-created, `registration_enabled=false` optional).
- **Workspace 1 — `Personal` (`kind: personal`, `EUR`):**
  - **Persons:** `Alex` (primary), `Sam` (partner), `Household` (`is_shared: true`).
  - **Connections (3):**
    1. `C24 Bank` (`enable_banking`, `status: active`, consent expires in **11 days** -> triggers Consent Expiry Warning banner).
    2. `ING (DE)` (`fints`, `status: active`, zero PIN stored -> demonstrates FinTS card).
    3. `Finanzguru Historical Import` (`finanzguru_xlsx`, linked to a mergeable account).
  - **Accounts (5):**
    - `C24 Smart Giro` (`DE89370400440532013000`, Checking, assigned to `Alex`).
    - `C24 Household Pocket` (masked synthetic IBAN `•••• 4931`, Checking, assigned to `Household`).
    - `ING Extra-Konto` (masked synthetic IBAN `•••• 2051`, Savings, assigned to `Alex`).
    - `Visa Everyday Card` (`•••• 4821`, Credit Card, negative balance).
    - `C24 Giro (XLSX Import)` — **same `iban_hash` as `C24 Smart Giro`** with 40 older transactions + 5 overlapping ones -> immediately shows an **automatic IBAN Merge Suggestion** in `/import`!
  - **Transactions (~260 over 6 months):**
    - Monthly salary inflows, rent, utilities, groceries (REWE, EDEKA, dm, Aldi), mobility (DB Bahn, Shell), dining, streaming/SaaS, internal checking↔savings transfers (to demo "Hide Internal Transfers"), plus **12 uncategorized transactions** (to demo **1-Click Rule Creation** and **AI Batch Suggest**).
  - **Contracts & Price Alerts (9):**
    - Rent, Electricity, Fiber Internet, Mobile, Cloud Storage, Streaming (with **+15% price increase alert**), Fitness Studio (with **+12% price increase alert** + **cancellation deadline in 12 days**), Car Insurance (yearly).
    - Transactions linked via `contract_id` so "View linked transactions" works out of the box.
  - **Category Budgets (5):**
    - `Groceries`: ~72% used (green `ok`)
    - `Dining & Cafes`: ~88% used (amber `warning`)
    - `Shopping`: ~112% used (red `exceeded`)
    - `Transport`: ~54% used (green `ok`)
    - `Subscriptions`: ~95% used (amber `warning`)
  - **Portfolio / Depot (5 Holdings, exact `int64` micro-shares):**
    - `IE00B4L5Y983` — Core MSCI World UCITS ETF (positive P&L)
    - `IE00B5BMR087` — Core S&P 500 UCITS ETF (positive P&L)
    - `DE0007164600` — SAP SE (positive P&L)
    - `US0378331005` — Apple Inc. (slight negative P&L for visual contrast)
    - `IE00B3RBWM25` — FTSE All-World High Dividend ETF (positive P&L)
    - Plus a ready-to-upload sample CSV (`docs/demo/sample-portfolio.csv`) for live Trade Republic CSV import demonstrations!

- **Workspace 2 — `Nordic Studio UG` (`kind: business`, `EUR` + `USD`):**
  - **Accounts (3):** `Revolut Business EUR`, `Revolut Business USD` (multi-currency demo!), `Tax Reserve Vault`.
  - **Transactions (~80 over 6 months):** Client retainers/invoices, Hetzner Cloud, GitHub, Figma, accounting software, tax prepayments.
  - **Contracts (3):** Hetzner, GitHub Team, Business Liability Insurance.
  - Makes Cross-Workspace Analytics comparison, Account Reassignment (`Settings -> Workspaces & Accounts`), and Multi-Workspace MCP (`list_workspaces`) immediately rich and meaningful.

### B. Global Settings Showcase
- **API / MCP Tokens (2):**
  - `Claude / Gemini Global Agent` (`all_workspaces: true`, `pii_mode: strict`, `read:*` scopes).
  - `Personal Budget Script` (single workspace `Personal`, `pii_mode: balanced`).
- **Notification Channels (2) + Delivery Log:**
  - `Home Assistant Push` (`home_assistant` preset) with 3 realistic logged deliveries (`sent`).
  - `ntfy Homelab Alerts` (`ntfy` preset) with 2 logged deliveries.
  - Optional local webhook sink (`omerta demo-webhook-sink`) that listens on `127.0.0.1:8099` and pretty-prints test/alert payloads in the terminal during video recording!

---

## 3. CLI, Public Web Demo Sandbox & Recording Workflow

1. **CLI Subcommands (`cmd/omerta/main.go`):**
   - `omerta seed-demo --db ./demo-data/omerta-demo.db [--force-reset]` — creates/resets the deterministic demo DB.
   - `omerta demo [--addr 127.0.0.1:8081] [--db ./demo-data/omerta-demo.db] [--reset] [--clean-ui]` — seeds (if missing or `--reset`) and immediately launches Omerta in isolated demo mode.
2. **Public Landing-Page Web Demo Mode (`OMERTA_DEMO_SANDBOX=true`):**
   - Designed so the exact same static Go binary (~25 MB RAM) can host a public live Web Demo linked directly from a future landing page:
     - **1-Click Guest Entry:** On `/api/v1/auth/status`, `demo_mode: true` lets the Login screen show a prominent **"Launch Live Demo"** button (or auto-login via `POST /api/v1/auth/demo-login`) with zero signup friction.
     - **Zero-Abuse / Zero-SSRF Guard:** In sandbox mode, outbound network actions (live bank OAuth/FinTS sync, real HTTP webhook delivery, external AI API calls) are intercepted and return realistic **simulated responses** (e.g., simulated sync "+2 transactions", simulated webhook test delivery) — visitors get the full interactive UX without any outbound traffic or SSRF risk.
     - **Scheduled Auto-Reset (`OMERTA_DEMO_RESET_INTERVAL=60m`):** Background ticker cleanly resets the SQLite demo DB back to the pristine deterministic state every hour so visitors can freely test rules, budgets, account merge, and portfolio CSV upload without polluting the demo permanently.
     - **Video Recording Clean Flag (`--clean-ui` / `OMERTA_DEMO_HIDE_BADGE=true`):** Hides the subtle top-bar "DEMO" badge so screen recordings and screenshots look 100% production-grade.
3. **Makefile & Docker Compose:**
   - `make demo`: builds (if needed) and runs `omerta demo --addr 127.0.0.1:8081`.
   - `make demo-reset`: wipes `./demo-data/omerta-demo.db` and re-seeds fresh relative to today (perfect between video takes!).
   - `docker-compose.demo.yml`: zero-config container demo (`docker compose -f docker-compose.demo.yml up`) for OSS README visitors and hosted Web Demo deployment.
4. **Sample Import Files (`docs/demo/`):**
   - `docs/demo/sample-bank.csv` (synthetic bank CSV for live import take)
   - `docs/demo/sample-portfolio.csv` (synthetic Trade Republic / brokerage CSV for live depot import take)

---

## 4. Verification Plan

1. Unit test (`internal/demo/seed_test.go`): verifies deterministic seeding against both SQLite WAL and PostgreSQL, zero floats, valid IBAN hashes, exact merge-suggestion detection, price-increase detection, budget statuses (`ok`/`warning`/`exceeded`), and safety guard refusing to overwrite non-demo DBs.
2. `gitleaks` & OSS hygiene check (zero real names, IBANs, or private hosts in demo fixtures).
3. Smoke test `omerta demo --addr 127.0.0.1:18081` -> login as `demo@omerta.local` -> verify Dashboard, Portfolio, Analytics, Budgets, Merge Suggestion, and MCP `list_workspaces` all populate richly.
