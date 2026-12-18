# Omerta Phase 2 — Embedded Web UI / PWA & Backend Extensions

> Status: Implemented & Verified  
> Scope: Embedded Brandkit Web App / PWA (`embed.FS`), Multi-Workspace & Person Attribution, Account Merge (IBAN Match), Visual Enable Banking Wizard Backend, Registration Lock, OpenAPI 3.1 Parity.  
> Deferred intentionally to Phase 2.5: FinTS/HBCI connector and Trade Republic brokerage depot positions.

---

## 1. Objectives & Security Invariants

1. **Read-Only Banking Only (AIS):** Zero payment initiation (PIS); never store bank passwords or PINs.
2. **Encryption at Rest:** All connector configs, Enable Banking RSA private keys, OAuth sessions, and AI keys remain AES-256-GCM encrypted with `OMERTA_MASTER_KEY` and context-bound AAD. Private keys and raw tokens are never logged or returned in API responses (except raw API tokens returned once at mint time).
3. **Exact Monetary Arithmetic:** Strictly `int64` minor units + ISO-4217 currency codes across database, Go domain/analytics, JSON API, and frontend formatting (no floating-point arithmetic on money).
4. **Database Parity:** Migration `0003` and all repository queries pass automated tests on both **SQLite (WAL)** and **PostgreSQL**.
5. **Single-Binary Delivery:** React + Vite + TypeScript + Tailwind CSS frontend compiles to `web/dist` and embeds directly into the static `CGO_ENABLED=0` Go binary via `embed.FS`.
6. **PWA Cache Safety:** Service worker caches only static app-shell assets and strictly bypasses `/api/*`, `/mcp`, `/healthz`, and `/readyz` so sensitive financial payloads are never written to browser cache storage.
7. **Open-Source Hygiene:** Vendor only neutral generated design-system CSS tokens (`web/src/styles/brandkit/`) and project-owned SVG/PNG brand assets. Zero private hostnames, IPs, IBANs, or personal data in code, tests, docs, or commits.

---

## 2. Backend Extensions & Migration `0003`

### 2.1 Database Schema (`internal/store/migrations/0003_phase2_workspaces_persons_eb_apps.sql`)

SQLite (WAL) and PostgreSQL compatible statements:

- `ALTER TABLE workspaces ADD COLUMN kind TEXT NOT NULL DEFAULT 'personal';` (`personal`, `business`, `household`)
- `CREATE TABLE IF NOT EXISTS persons`:
  - `id TEXT PRIMARY KEY`
  - `workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE`
  - `name TEXT NOT NULL`
  - `color TEXT NOT NULL DEFAULT ''`
  - `is_shared BOOLEAN NOT NULL DEFAULT FALSE`
  - `created_at TEXT NOT NULL`
  - `UNIQUE (workspace_id, name)`
- Optional `person_id TEXT REFERENCES persons(id) ON DELETE SET NULL` columns + indexes on:
  - `accounts`
  - `contracts`
  - `transactions`
- `CREATE TABLE IF NOT EXISTS enable_banking_apps`:
  - `id TEXT PRIMARY KEY`
  - `workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE`
  - `name TEXT NOT NULL DEFAULT ''`
  - `app_id TEXT NOT NULL DEFAULT ''`
  - `certificate_pem TEXT NOT NULL DEFAULT ''`
  - `encrypted_private_key TEXT NOT NULL` (AES-256-GCM with AAD `workspace:<ws>:eb_app:<id>`)
  - `redirect_url TEXT NOT NULL DEFAULT ''`
  - `created_at TEXT NOT NULL`
  - `updated_at TEXT NOT NULL`

### 2.2 New & Extended REST API Endpoints (synced to `api/openapi.yaml`)

1. **Auth Status & Registration Lock:**
   - Config: `OMERTA_DISABLE_REGISTRATION` (default `false`). When `true` and `CountUsers() > 0`, `POST /api/v1/auth/register` returns `403 Forbidden`.
   - `GET /api/v1/auth/status` (unauthenticated): returns `{initialized, registration_enabled}` only (zero user metadata).
   - `GET /api/v1/system/status` (authenticated): returns `{version, db_driver, ai_enabled, ai_pii_mode, ai_model, registration_enabled}` (never secrets).
2. **Workspaces & Persons:**
   - `POST /api/v1/workspaces`: accepts `name`, `kind` (`personal` | `business` | `household`), `default_currency`.
   - `PUT /api/v1/workspaces/{workspaceId}` (session owner): rename, update `kind`, `default_currency`.
   - `GET / POST /api/v1/workspaces/{workspaceId}/persons`, `PUT / DELETE /api/v1/workspaces/{workspaceId}/persons/{personId}`.
   - `PATCH /api/v1/workspaces/{workspaceId}/accounts/{accountId}`: update account `name`, `account_type`, `person_id`.
   - `PATCH /api/v1/workspaces/{workspaceId}/transactions/{transactionId}`: adds `person_id` assignment/clearing alongside `category_id`, `contract_id`, `counterparty_name`, `is_internal_transfer`.
   - `person_id` filter support on `GET /accounts`, `GET /contracts`, `GET /transactions` (matches transaction `person_id` or inherited account `person_id`), `GET /analytics/spending`, `GET /analytics/forecast`, and `GET /analytics/cashflow`.
   - `GET /transactions` also returns `total`, `limit`, and `offset` for full pagination across large ledgers.
   - `GET /api/v1/workspaces/{workspaceId}/analytics/cashflow`: monthly inflows/outflows/net series + per-person breakdown (strictly `int64` minor units).
3. **Workspace Transfer (with AAD Re-Encryption):**
   - `POST /api/v1/workspaces/{workspaceId}/connections/{connectionId}/move`: requires session auth + `admin` on both source and target workspaces. Decrypts `connections.encrypted_config` with old AAD `workspace:<src>:connection:<id>`, re-encrypts with new AAD `workspace:<dst>:connection:<id>`, re-encrypts any `transactions.raw_payload_encrypted` AADs, and atomically moves the connection, accounts, and transactions (clearing workspace-scoped `category_id`/`contract_id`/`person_id`).
   - `POST /api/v1/workspaces/{workspaceId}/accounts/{accountId}/move`: moves an account (and its transactions; moves whole connection if sole account, or attaches to a target import connection when moving an individual imported account).
4. **Account Merge & IBAN Matching:**
   - `GET /api/v1/workspaces/{workspaceId}/accounts/merge-suggestions`: suggests `(source, target)` pairs sharing a non-empty `iban_hash` (preferring `manual_import` source into live bank target) with transaction counts.
   - `POST /api/v1/workspaces/{workspaceId}/accounts/merge`: supports `dry_run` preview and atomic merge execution. Deduplicates by `dedup_hash` and overlap matching (booking date + exact `amount_minor` + currency + normalized counterparty), moves non-duplicate transactions into `target_account_id` (re-encrypting `raw_payload_encrypted` AAD if present), preserves live target balance, and atomically removes the emptied source account (and empty `manual_import` connection).
5. **Enable Banking UI Wizard Backend:**
   - `POST /api/v1/workspaces/{workspaceId}/connections/enable-banking/generate-key`: generates 4096-bit RSA keypair + self-signed 365-day X.509 PEM certificate, persists encrypted private key in `enable_banking_apps`, returns `{id, name, certificate_pem, callback_url, has_private_key, created_at}` (never the private key).
   - `GET / POST /api/v1/workspaces/{workspaceId}/connections/enable-banking/apps`, `PUT / DELETE .../apps/{appRef}`: manage reusable encrypted Enable Banking app credentials (`app_id` + private key).
   - `GET /api/v1/workspaces/{workspaceId}/connections/enable-banking/aspsps?country=DE&app_ref=...`: queries live searchable ASPSP bank list from Enable Banking.
   - `POST /api/v1/workspaces/{workspaceId}/connections/enable-banking/authorize`: supports `app_ref` (reusable stored credentials), raw `app_id` + `private_key_pem`, and optional `renew_connection_id` for 90/180-day consent renewal.
   - `GET /api/v1/connections/enable-banking/callback`: redirects (`303 See Other`) to `/settings/connections?linked=1&connection=<id>` after activation & initial sync, with a clean, secret-free HTML fallback body.

---

## 3. Embedded Web UI & PWA (`web/`)

### 3.1 Stack & Design System
- **Stack:** React + Vite + TypeScript + Tailwind CSS v4 + `lucide-react` + self-hosted `@fontsource/plus-jakarta-sans` & `@fontsource/jetbrains-mono`.
- **Design System:** Vendored semantic tokens (`web/src/styles/brandkit/tokens.css`, `tailwind-v4.css`, `utilities.css`) + Omerta Vault Brass overrides (`web/src/styles/brand-overrides.css`). Dark Mode default with 1:1 Light Mode toggle persisted locally without FOUC.
- **Brand & PWA Assets:** Uses `docs/brand/` icons (`favicon.svg`, `apple-touch-icon-180.png`, `icon-192.png`, `icon-512.png`, `icon-maskable-192.png`, `icon-maskable-512.png`, dark/light marks and wordmarks), `manifest.webmanifest`, and app-shell-only `sw.js`.
- **i18n:** German (`de`) and English (`en`) translation catalogs with automatic browser language detection and persistent switcher.

### 3.2 Core Views & Responsive Shell
- Responsive AppShell: sticky glass header, desktop sidebar (`lg+`), mobile bottom navigation with `>= 44px` touch targets and safe-area padding.
- **Auth / Onboarding:** Login & first-user registration (respects `/api/v1/auth/status` registration lock).
- **Dashboard:** Multi-currency net liquidity, free-to-spend forecast (horizon selector), upcoming fixed costs, consent-expiry & price-hike banners, accounts filtered by workspace (`Personal` / `Business` / `Household`) and person.
- **Transactions:** Debounced search, filters (account, category, person, date range, exclude internal transfers), inline category/person/transfer updates, 1-click "Create Rule from Transaction", pagination.
- **Contracts & Subscriptions:** Prominent price-increase alerts, 1-click "Detect Contracts", CRUD & status toggle, cancellation notice & due-date tracking.
- **Analytics:** Monthly cashflow bar chart, category spending breakdown, Personal vs. Business workspace overview, and person breakdown.
- **Import & Account Merge:** Drag-&-drop Finanzguru `.xlsx` and Bank `.csv` importer + visual Account-Merge Assistant with automatic IBAN matches and dry-run preview.
- **Settings:**
  - **Connections & Enable Banking Wizard:** 5-step guided flow (in-app 4096-bit RSA/X.509 generator or `.pem` upload -> *Activate by linking accounts* Personal Mode guide -> save/reuse App ID -> searchable live ASPSP bank picker with integrated DE/EU SCA guides for C24, ING, DKB, Revolut Personal/Business, Sparkasse, Volksbank, Trade Republic -> 1-click OAuth link, renewal & sync audit log).
  - **Workspaces & Persons:** Workspace CRUD, person management, and cross-workspace connection/account move.
  - **Rules & Categories:** Rule CRUD + "Apply Rules Now", category management.
  - **AI & MCP Tokens:** Live AI & PII-redaction status + Read-Only MCP token manager (mint with scope/PII selection, one-time reveal, revoke).

### 3.3 Build, Container & CI Integration
- `web/embed.go` embeds `all:dist` with committed `web/dist/.gitkeep` so Go packages remain compilable before frontend builds while production builds embed the full Vite output.
- Updated `Makefile`, multi-stage `Dockerfile` (Node 22 -> Go 1.26 -> Distroless nonroot), CI and release workflows.

---

## 4. Verification Plan
1. Frontend: `npm ci`, `npx tsc --noEmit`, Vitest unit tests, `npm run build` (0 errors/warnings).
2. Backend: `go vet ./...`, `go test -race -count=1 ./...` covering migration `0003` parity, persons & filtering, account merge + deduplication, workspace move with AAD re-encryption, 4096-bit RSA/X.509 generator, reusable Enable Banking apps, ASPSP proxy, OAuth callback redirect, `OMERTA_DISABLE_REGISTRATION`, and embedded SPA routing.
3. Static binaries: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64` and `arm64` with embedded Web UI.
4. Secret scan: `gitleaks detect --source . --config .gitleaks.toml` (git history & `--no-git`, 0 leaks).
