# Omerta Phase 2.5 — Full Feature Expansion, Connectors & UI/UX Polish Plan

> Status: Implemented & Verified  
> Scope: Multi-Workspace MCP, Proactive Webhook Alerts (Home Assistant / ntfy / Matrix / Custom), Category Budgets, Contract & AI Batch Tuning, FinTS 3.0/HBCI Read-Only Connector, Investment/Depot Tracking & Total Net Worth, plus full UI/UX Polish, Global vs. Workspace Settings Architecture, and Contextual Info Popovers.

---

## 1. Non-Negotiable Security & Engineering Invariants

1. **Strictly Read-Only Banking (AIS / FinTS Read-Only):** Zero payment initiation (no PSD2 PIS, no FinTS SEPA transfer/standing-order segments). Never store bank passwords or PINs in plaintext.
2. **Encryption at Rest:** All connector configs, webhook URLs & auth headers, FinTS session state, and AI keys are encrypted with **AES-256-GCM** using `OMERTA_MASTER_KEY` + context-bound AAD. Never log secrets or return them in API responses.
3. **Zero Floating Point for Money & Quantities:**
   - All monetary values strictly `int64` minor units + ISO-4217 currency code.
   - All investment share quantities strictly `int64` micro-units (`quantity_micros`, scale `10^6`, supporting fractional ETF/stock savings plans cleanly).
   - All percentages/rates strictly integer basis points (`bps`) or integer percentages.
4. **100% Database Parity:** Migration `0004` and all queries pass automated tests on both **SQLite (WAL)** and **PostgreSQL**.
5. **Open-Source & Brandkit Hygiene:** Semantic Brandkit tokens only, zero OS emojis (Lucide SVGs only), zero private hostnames/IPs/IBANs/personal data in code, tests, docs, or commits; `gitleaks` 0 leaks.

---

## 2. Database Schema — Migration `0004` (`SQLite WAL` + `PostgreSQL` Parity)

File: `internal/store/migrations/0004_phase25_mcp_alerts_budgets_depot.sql`

1. **Multi-Workspace API/MCP Tokens (`api_tokens`):**
   - `ALTER TABLE api_tokens ADD COLUMN workspace_ids TEXT NOT NULL DEFAULT '[]';`
   - `ALTER TABLE api_tokens ADD COLUMN all_workspaces BOOLEAN NOT NULL DEFAULT FALSE;`
   - Semantics: When `all_workspaces = FALSE` and `workspace_ids = '[]'`, token remains strictly pinned to `workspace_id` (100% backward-compatible least-privilege default). When `workspace_ids` contains UUIDs (or `all_workspaces = TRUE`), the token may access those owned workspaces only, still strictly enforcing scopes and `pii_mode`.
2. **Proactive Webhook Notification Channels & Delivery Log:**
   - `notification_channels` (`id`, `user_id`, `workspace_id` nullable for global channels, `name`, `preset` [`home_assistant` | `ntfy` | `matrix` | `custom`], `encrypted_config` [AES-256-GCM AAD `user:<uid>:notif:<id>` holding URL, bearer/auth token, room/topic, template options], `events` [JSON array: `consent_expiring`, `price_increase`, `cancellation_deadline`, `budget_exceeded`], `enabled`, `created_at`, `updated_at`).
   - `notification_deliveries` (`id`, `channel_id`, `dedup_key` UNIQUE per channel, `event_type`, `status` [`sent` | `error`], `error_message`, `sent_at`).
3. **Category Budgets:**
   - `budgets` (`id`, `workspace_id`, `category_id`, `person_id` nullable, `period` [`monthly` | `yearly`], `limit_minor BIGINT`, `currency`, `alert_threshold_pct INTEGER DEFAULT 80`, `created_at`, `updated_at`).
4. **Investment / Depot Holdings (`securities`, `holdings`, `holding_snapshots`):**
   - `securities` (`id`, `workspace_id`, `isin`, `ticker`, `name`, `asset_class` [`etf` | `stock` | `bond` | `crypto` | `fund` | `other`], `currency`, `last_price_minor BIGINT`, `price_updated_at`, `created_at`, `updated_at`, `UNIQUE (workspace_id, isin)`).
   - `holdings` (`id`, `workspace_id`, `account_id` nullable, `person_id` nullable, `security_id`, `quantity_micros BIGINT`, `avg_cost_minor BIGINT`, `market_value_minor BIGINT`, `currency`, `source` [`manual` | `csv` | `trade_republic_csv`], `updated_at`).

---

## 3. Backend Implementation Scope

### 3.1 Multi-Workspace Read-Only MCP (`internal/auth/`, `internal/mcp/`, `internal/api/`)
- Extend token creation (`POST /api/v1/workspaces/{workspaceId}/tokens` + global `GET/POST/DELETE /api/v1/tokens`) to support single-workspace (default), explicit `workspace_ids` allowlist, or `all_workspaces: true`.
- Update `AuthorizeWorkspace` for token principals: check pinned `workspace_id`, explicit `workspace_ids`, or `all_workspaces` (still requiring user membership in target workspace!).
- Add read-only MCP tools:
  - `list_workspaces` (returns accessible workspaces with `id`, `name`, `kind`, `default_currency`).
  - `budget_status` (returns monthly/yearly budget vs. spent in exact `int64` minor units).
  - `portfolio_summary` (returns depot holdings & total net worth in exact `int64` minor units).
- Add optional `workspace_id` argument to all existing MCP tools (`list_accounts`, `query_transactions`, `spending_summary`, `list_contracts`, `detect_price_increases`, `cashflow_forecast`), defaulting to the token's primary `workspace_id`.

### 3.2 Proactive Alert Engine & Webhook Presets (`internal/notify/`)
- Clean `Notifier` service with first-class payload builders for:
  - **Home Assistant:** `POST <base_url>/api/services/notify/<service>` (or webhook URL `/api/webhook/<id>`) with Bearer token + structured title/message payload.
  - **ntfy:** `POST <server>/<topic>` with `Title`, `Priority`, `Tags`, optional `Authorization: Bearer ...` / Basic auth.
  - **Matrix:** `PUT <homeserver>/_matrix/client/v3/rooms/<roomId>/send/m.room.message/<txnId>` with `Authorization: Bearer ...` + formatted `m.text` / `org.matrix.custom.html`.
  - **Custom Webhook:** Configurable JSON payload (`event`, `severity`, `title`, `message`, `workspace_name`, `timestamp`) + optional custom header.
- Security: Secret URLs/tokens encrypted at rest with AES-256-GCM (never returned in API responses; only masked status/preset). Strict SSRF/scheme validation (`http`/`https` only) and PII-safe alert messages (never include raw IBANs or keys).
- Alert evaluator runs post-sync and on a daily background check (deduplicated via `notification_deliveries.dedup_key`):
  - PSD2 consent expiry (`<= 14d`, `<= 3d`, `expired`)
  - Contract price increases (`delta_minor > 0`)
  - Contract cancellation deadlines (`renewal_date - cancellation_notice_days` within 14 days)
  - Budget threshold crossed (`>= alert_threshold_pct` / `>= 100%`)
- REST CRUD + 1-click `POST /api/v1/notifications/channels/{id}/test`.

### 3.3 Category Budgets & Contract/AI Tuning (`internal/intel/`, `internal/api/`)
- Budgets CRUD (`GET/POST/PUT/DELETE /api/v1/workspaces/{workspaceId}/budgets`) + computed status endpoint (`GET .../budgets/status?period=monthly&month=YYYY-MM&person_id=...`).
- Improved German SEPA counterparty normalization in `intel/contracts.go` (strips SEPA mandate IDs, `EREF+`, `MREF+`, `KREF+`, trailing digits/dates) + links matched transactions to `contract_id` on detect/refresh so contract history is browsable in `/transactions?contract_id=...`.
- Optional AI batch suggestion endpoint `POST /api/v1/workspaces/{workspaceId}/transactions/suggest-categories` (proposes categories for up to 50 uncategorized transactions via PII-redacted LLM, never mutating DB until user confirms).

### 3.4 FinTS 3.0 / HBCI Read-Only Connector (`internal/connector/fints/`)
- Modular read-only FinTS 3.0 client implementing `connector.Connector` (`provider: "fints"`):
  - Clean FinTS message framing, dialog initialization, anonymous/authenticated bank parameter data (BPD/UPD), read-only account balance (`HKSAL`) and statement retrieval (`HKKAZ` MT940 / `HKCAZ` CAMT.052/053) with built-in MT940 parser (`int64` minor units!).
  - **Strictly Read-Only:** Zero payment initiation segments (`HKCCS`, `HKDSE`, `HKCDL`, etc. never implemented).
  - **No Persistent PIN Storage:** User supplies banking login (`blz`, `fints_url`, `user_id`, optional `customer_id`, `product_id`); PIN is only passed ephemerally during interactive on-demand sync/SCA challenge (`POST .../connections/fints/sync`) and never written to DB or logs!
  - Guided SCA flow supporting decoupled pushTAN / TAN challenge response (`POST .../connections/fints/tan-submit`) + curated German bank FinTS endpoint directory (ING, DKB, Sparkasse, Volksbank/Atruvia, Comdirect, Postbank, GLS, etc.).

### 3.5 Investment / Depot Tracking & Total Net Worth (`internal/api/`, `internal/connector/importer/`)
- Depot endpoints:
  - `GET/POST/PUT/DELETE /api/v1/workspaces/{workspaceId}/securities`
  - `GET/POST/PUT/DELETE /api/v1/workspaces/{workspaceId}/holdings`
  - `POST /api/v1/workspaces/{workspaceId}/imports/portfolio-csv` (imports Trade Republic / generic brokerage CSV with ISIN, name, shares, buy-in/cost basis, current price/value — all parsed cleanly without floats!).
  - `GET /api/v1/workspaces/{workspaceId}/analytics/net-worth` (returns Cash Liquidity + Portfolio Market Value + Cost Basis + Unrealized Gain/Loss in `int64` minor units & basis points).
- Cross-workspace global overview endpoint: `GET /api/v1/accounts` (returns all accounts across all workspaces owned by the authenticated session user, enabling the unified Global Workspaces & Account Assignment view!).

### 3.6 OpenAPI 3.1 (`api/openapi.yaml`)
- Keep `api/openapi.yaml` 100% synchronized with every new schema and endpoint (bump to `0.3.0`).

---

## 4. Frontend & UI/UX Polish Implementation Scope (`web/`)

### 4.1 Core UI/UX Fixes (Included Directly!)
1. **Clean Select Component (`web/src/components/ui.tsx`):**
   - Replace raw browser-styled `<select>` with a wrapper using `appearance-none`, generous right padding (`pr-9`), crisp theme-aware Lucide `ChevronDown`, and styled `<option>` background/foreground tokens so Dark & Light modes render cleanly without overlapping arrows.
2. **Contextual Info Icon + Popover Component (`InfoTip` in `web/src/components/ui.tsx`):**
   - Accessible button with Lucide `Info` icon that opens a crisp Brandkit glass popover (click/tap friendly for mobile PWA + hover/Escape dismiss + keyboard focusable).
   - Placed at all high-value concepts:
     - **MCP / API Tokens:** Scope explanations (read-only vs. write), `pii_mode` (`strict` vs `balanced` vs `full`), and single-workspace vs. multi-workspace token access.
     - **Workspaces & Move:** `personal` / `business` / `household` meaning + AES-256-GCM AAD re-encryption note.
     - **Enable Banking & FinTS:** Read-only AIS guarantees, `psu_type` (`personal` vs `business`), "Activate by linking accounts" vs. commercial activation, FinTS ephemeral PIN / no-storage guarantee.
     - **Account Merge & Budgets:** Overlap deduplication logic, live balance preservation, budget alert thresholds.
     - **Depot / Net Worth:** Cash vs. Depot valuation and integer micro-share precision.
3. **Uniform Row Actions (`⋯` Overflow Action Menu in `TransactionsPage.tsx` & lists):**
   - Replace inconsistent text+icon (`Rule`) vs. icon-only (`Transfer`) action buttons with a clean, uniform `⋯` (`MoreHorizontal`) dropdown menu containing labeled icon actions (`Create Rule`, `Toggle Internal Transfer`, `AI Suggest Category`, `View Details`).
4. **Informative Account Labels Everywhere:**
   - Standardize account formatting helper `formatAccountOption(account, connectionProvider?)` → `<Name> · ···<Last4> (<Currency>)` across Transaction filters, Import/Merge selectors, Dashboard, and Global Workspace Assignment.
5. **Localized System Categories (DE & EN):**
   - Add `translateCategory(cat, locale)` mapping all seeded `is_system` categories to crisp German/English labels (`Income` ↔ `Einnahmen`, `Housing` ↔ `Wohnen`, `Utilities` ↔ `Nebenkosten`, `Groceries` ↔ `Lebensmittel`, `Dining` ↔ `Gastronomie`, `Transport` ↔ `Mobilität`, `Subscriptions` ↔ `Abos & Verträge`, `Insurance` ↔ `Versicherungen`, `Telecom` ↔ `Internet & Mobilfunk`, `Health` ↔ `Gesundheit`, `Shopping` ↔ `Einkaufen`, `Taxes & Fees` ↔ `Steuern & Gebühren`, `Transfer` ↔ `Umbuchung`), keeping user-created custom categories untouched.

### 4.2 Clear Global vs. Workspace Settings Architecture (`/settings/*`)
Split Settings navigation into two explicitly labeled groups so users always know whether a setting affects the whole instance/user or only the active workspace:

- **Global Settings (cross-workspace):**
  - **`/settings/workspaces` (Workspaces & All Accounts):**
    - Manage workspaces (create, rename, change `kind`, currency, delete).
    - **Unified All-Accounts Table:** Shows *every* account across *all* workspaces in one view with a **single inline Workspace `<Select>`** per account/connection — changing it confirms and moves the account/connection with automatic AAD re-encryption, without needing to switch the top header workspace.
  - **`/settings/notifications` (Alerts & Webhooks):**
    - Configure Home Assistant, ntfy, Matrix, or Custom webhook channels with guided templates, event checkboxes, delivery history log, and **"Send Test Notification"** button.
  - **`/settings/ai` (AI Privacy & API / MCP Tokens):**
    - Global AI/PII redaction status + Registration Lock status.
    - **Unified API & MCP Token Manager:** Clear workspace-scope picker (Single Workspace vs. Multi-Workspace allowlist vs. All Workspaces) with `InfoTip` popovers explaining scopes & `pii_mode`, one-time token reveal, and copyable MCP config.
- **Active Workspace Settings (badged with active workspace name & kind):**
  - **`/settings/connections`:** Enable Banking 5-Step Wizard + FinTS/HBCI Read-Only setup & interactive TAN/SCA sync dialog + sync audit logs.
  - **`/settings/persons`:** Workspace persons/household member attribution.
  - **`/settings/rules`:** Deterministic rules, categories (with DE/EN labels), and **Budgets** manager.

### 4.3 New & Enhanced Views
- **Dashboard (`/`):** Total Net Worth card (Cash + Depot when holdings exist), Category Budget progress strip, Free-to-Spend forecast, Consent & Price-Hike alerts.
- **Portfolio / Depot (`/portfolio`):** Holdings table (ISIN, asset class, shares, avg cost, market value, unrealized P&L in exact minor units & bps), manual add/edit + CSV/Trade Republic portfolio import, person filter.
- **Contracts (`/contracts`):** Clickable linked transactions drawer/link per contract.
- **Transactions (`/transactions`):** Clean `⋯` action menu, informative account filter labels, localized category names, optional "AI Batch Suggest" review modal when AI is enabled.

---

## 5. Verification Gate & Deployment Plan

1. **Frontend:** `npm ci`, `npx tsc --noEmit`, Vitest tests (covering `InfoTip`, localized categories, account formatting, micro-share/money math, budget/portfolio helpers), `npm run build` (0 errors/warnings).
2. **Backend:** `go vet ./...`, `go test -race -count=1 ./...` covering:
   - Migration `0004` SQLite WAL + PostgreSQL parity
   - Multi-workspace API/MCP tokens (`list_workspaces`, cross-workspace isolation, read-only enforcement)
   - Webhook presets (Home Assistant, ntfy, Matrix, Custom) with mocked HTTP server + delivery dedup + encrypted config
   - Budgets & Net Worth integer-only calculations (zero floats)
   - FinTS 3.0 read-only MT940 parser & mocked dialog/SCA flow (verifying zero PIN persistence & zero PIS segments)
   - Portfolio CSV importer & holdings CRUD
3. **Static Builds:** `CGO_ENABLED=0` `amd64` & `arm64` with embedded Web UI.
4. **Secret Scan & Hygiene:** `gitleaks detect` (git history & `--no-git`: 0 leaks), zero private references.
5. **Deployment Smoke Test:** Deploy the static `amd64` build to a test instance, restart the service, verify `/readyz`, Web UI, migration `0004`, and that existing data is preserved.
