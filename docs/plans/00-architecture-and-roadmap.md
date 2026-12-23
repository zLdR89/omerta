# Omerta — Architecture & Implementation Roadmap

> **Omerta** — *What happens in your homelab stays in your homelab.*  
> Self-hosted, privacy-first Open Banking hub, personal finance engine, and AI-native financial advisor (AGPL-3.0).

---

## 1. Vision & Positioning

Omerta is a **self-hosted open-source alternative** to cloud-bound European finance apps (such as Finanzguru), designed from day one for:

1. **Privacy & Sovereignty:** Read-only Open Banking directly into your own database. No cloud lock-in, no broker mandate, no data monetization.
2. **Modular Bank Connectivity:** Clean connector abstraction starting with **Enable Banking (EU PSD2)**, extensible to **FinTS/HBCI**, **CSV/Excel migration importers** (including Finanzguru `.xlsx`), and custom adapters.
3. **AI-Native by Design:** Built-in **read-only MCP server** + configurable AI provider layer (OpenAI-compatible `/v1` APIs, local Ollama/llama.cpp, or direct API keys) with strict PII redaction controls.
4. **Modern UX (Phase 2+):** Clean, modern web app / PWA embedded directly into the Go binary (single container / single binary), followed later by a native mobile app (Flutter, Phase 4).
5. **Homelab & Community First:** Lightweight Go binary, zero-config SQLite default + PostgreSQL option, Docker & Proxmox VE LXC (Helper-Scripts compatible) deployment.

> **Non-Goal:** Omerta is **not** a hosted SaaS product. Every user deploys their own instance using their own Open Banking credentials (e.g., Enable Banking free personal tier).

---

## 2. Core Architectural Decisions

| Area | Decision | Rationale |
|---|---|---|
| **License** | **AGPL-3.0** | Protects open-source community against closed-source cloud wrappers (proven by Firefly III, Immich, Sure). |
| **Core Backend** | **Go** | Single static binary, low RAM footprint (<50 MB idle), strong concurrency, ideal for Docker/LXC & OSS contributions. |
| **Database** | **SQLite (default) + PostgreSQL** | Zero-config single-container onboarding via SQLite (WAL mode); seamless scale-up to PostgreSQL via clean repository/migration layer. |
| **Tenancy** | **Multi-User + Workspaces** | Supports clean separation of Personal / Business / Household workspaces (e.g., private accounts vs. Revolut Business) while keeping 1-user onboarding frictionless. |
| **Finance Model** | **Transaction Ledger (`int64` minor units)** | Finanzguru-style pragmatism: accounts, balances, transactions, internal transfer deduplication, categories, detected contracts/schedules. All monetary values stored as `int64` minor units (cents) + ISO-4217 currency code — **never floating point**. |
| **Connectors** | **Modular Plugin Interface** | Decouples bank sync from core storage. Phase 1: Enable Banking (AIS) + Finanzguru `.xlsx`/CSV importer. Extensible to FinTS/HBCI, PDF parsers, brokerage sync. |
| **API & AI** | **OpenAPI 3.1 (REST) + Read-Only MCP + OpenAI `/v1` Client** | First-class API for web/mobile/scripts; native MCP server for external AI agents; configurable LLM backend for categorization, contract detection & financial Q&A. |
| **Frontend (Phase 2)** | **React + Vite + TypeScript + Tailwind** (embedded PWA in Go binary) | Decided in Phase 2; deployed embedded via `embed.FS` (1 binary / 1 container). See [ADR-0005](../adr/0005-single-static-binary-embedded-web-ui.md). |
| **Mobile App (Phase 4)** | **Flutter (planned)** | Built against the stabilized OpenAPI contract once Phase 1 & 2 are mature. |

---

## 3. Security & Privacy Guardrails (Non-Negotiable)

These rules apply across every phase, PR, and deployment:

### 3.1 Banking Scope
- **Strictly Read-Only (AIS only):** No Payment Initiation Services (PIS), no money transfers, no bank credentials/PINs stored.
- Only time-limited OAuth/PSD2 consent session references and user-owned connector keys are stored.

### 3.2 Secrets & Encryption at Rest
- All sensitive connector & AI secrets (Enable Banking RSA private key, session tokens, LLM API keys) are encrypted at rest using **AES-256-GCM** derived from `OMERTA_MASTER_KEY` (32-byte key from env/file, never committed).
- Secrets are **never** logged, returned in API responses (only masked status/fingerprints), or included in error traces.

### 3.3 Authentication & Least Privilege
- **Default bind:** `127.0.0.1:8080` (explicit config required for LAN/reverse-proxy exposure). No unauthenticated endpoints except `/healthz` and `/readyz`.
- **User Auth:** Local auth with **Argon2id** password hashing + HttpOnly/SameSite session cookies. *Planned (not yet implemented):* optional OIDC / Reverse-Proxy Forward-Auth support for homelab SSO (Authentik, Authelia, Pocket ID).
- **Scoped API & MCP Tokens:** Fine-grained scopes (`read:accounts`, `read:transactions`, `read:analytics`, `sync:trigger`, `admin`). MCP / AI tokens default to **strict read-only** and can **never** access connector keys or admin endpoints.

### 3.4 AI Privacy Layer (PII Redaction)
- Configurable per-provider **PII Redaction Mode** applied *before* any payload leaves Omerta:
  - `strict` (default for external/cloud APIs): strips/hashes IBANs, account numbers, BICs, personal names, and street addresses; exposes only date, amount, currency, merchant/counterparty label, category, and sanitized memo.
  - `balanced`: preserves counterparty names, masks IBANs/account numbers.
  - `full` (default for local Ollama/LAN endpoints): sends full transaction context.
- Optional **AI completely disabled** mode (pure deterministic rules & heuristics, zero outbound AI traffic).

### 3.5 Supply Chain, Repo & Container Hygiene
- **Secret scanning:** `.gitleaks.toml` enforced in pre-commit & CI (GitHub Actions) — no real bank exports, IBANs, keys, or tokens may ever enter git history (critical before mirroring to GitHub).
- **Synthetic fixtures only:** All tests and demo seeds use generated fake data.
- **Hardened runtime:** Non-root user (`uid 65532`), minimal Distroless/Scratch container image, pinned base images, explicit TLS verification.
- **No `float64` for money:** Enforced by code review & linter rules.

---

## 4. Target System Architecture

```mermaid
flowchart LR
    subgraph External["External Services (Outbound Only)"]
        EB["Enable Banking (PSD2 AIS)"]
        FINTS["FinTS / HBCI (Phase 1.5)"]
        LLM["LLM Provider (Ollama / OpenAI v1)"]
    end

    subgraph Omerta["Omerta Single Binary (Go)"]
        SCHED["Sync Scheduler / Worker"]
        CONN["Connector Registry\n(Enable Banking, CSV/Finanzguru, FinTS)"]
        INGEST["Deduplication & Normalization"]
        INTEL["Categorization & Contract Engine\n(Rules + Heuristics + Optional AI)"]
        DB[("SQLite / PostgreSQL\n+ AES-256-GCM Secret Vault")]
        API["REST API (OpenAPI 3.1)"]
        MCP["Read-Only MCP Server\n+ PII Redaction Layer"]
        WEB["Embedded Web UI / PWA (Phase 2)"]
    end

    subgraph Clients["Clients (LAN / VPN)"]
        BROWSER["Browser / Mobile PWA"]
        AGENT["AI Agents (Claude / Gemini / OpenCode)"]
        FLUTTER["Flutter App (Phase 4)"]
    end

    SCHED --> CONN
    CONN <--> EB
    CONN <--> FINTS
    CONN --> INGEST --> DB
    DB <--> INTEL
    INTEL -.->|"PII-filtered"| LLM
    DB <--> API
    DB --> MCP
    API --> WEB --> BROWSER
    API <--> FLUTTER
    MCP <--> AGENT
```

---

## 5. High-Level Domain Model (Phase 1)

All tables are workspace-scoped (`workspace_id`) and support both SQLite and PostgreSQL via versioned SQL migrations:

- **`users`** — id, email, password_hash (Argon2id), role, created_at
- **`workspaces`** — id, name (e.g., `Personal`, `Business`), default_currency, created_at
- **`workspace_members`** — workspace_id, user_id, role (`owner`, `editor`, `viewer`)
- **`connections`** — id, workspace_id, provider (`enable_banking`, `fints`, `manual_import`), status, consent_expires_at, encrypted_config, last_sync_at
- **`accounts`** — id, workspace_id, connection_id, external_id, name, iban_masked, iban_hash, account_type (`checking`, `savings`, `card`, `credit_card`, `wallet`, `cash`, `brokerage_cash`), currency, balance_minor (`int64`), balance_updated_at
- **`transactions`** — id, workspace_id, account_id, external_id, dedup_hash, booking_date, value_date, amount_minor (`int64`), currency, counterparty_name, counterparty_iban_masked, remittance_info, status (`booked`, `pending`), category_id, contract_id, is_internal_transfer, raw_payload_encrypted (optional)
- **`categories`** — id, workspace_id, parent_id, name, icon, color, is_system
- **`rules`** — id, workspace_id, priority, match_conditions (JSON), actions (assign category, tag, mark transfer, rename merchant)
- **`contracts`** — id, workspace_id, name, provider_name, category_id, amount_minor (`int64`), currency, interval (`monthly`, `quarterly`, `yearly`, `custom`), next_due_date, cancellation_notice_days, renewal_date, confidence_score, detection_source (`heuristic`, `ai`, `manual`), status (`active`, `paused`, `cancelled`)
- **`api_tokens`** — id, user_id, workspace_id, name, token_hash, scopes (JSON), pii_mode, expires_at, last_used_at
- **`sync_runs`** — id, connection_id, started_at, finished_at, status, transactions_added, transactions_updated, error_message

---

## 6. Phased Roadmap

> Status as of 2026-12-18. Detailed plans per phase live in `docs/plans/NN-*.md`; binding decisions in [`docs/adr/`](../adr/README.md).

### Phase 0 — Foundation & Connectivity Spike ✅
- [x] Repo scaffolding: Go module, Makefile, multi-stage non-root Dockerfile, `docker-compose.yml`, `.gitleaks.toml`, CI (lint, test, gitleaks, build).
- [x] **Enable Banking Spike:** `omerta connector test enable-banking` for live AIS retrieval.

### Phase 1 — Core Engine, Connectors, API & MCP (MVP) ✅ — [Plan 01](01-phase0-and-phase1-mvp.md), [Plan 02](02-proxmox-helper-scripts-and-callback.md)
- [x] Versioned migrations on **SQLite** and **PostgreSQL** ([ADR-0006](../adr/0006-sqlite-postgresql-parity.md)).
- [x] Encrypted secret store (`OMERTA_MASTER_KEY`, AES-256-GCM, [ADR-0004](../adr/0004-encryption-at-rest-with-context-aad.md)).
- [x] Argon2id local auth + scoped API tokens + workspace isolation.
- [x] Modular `Connector` interface ([ADR-0008](../adr/0008-connector-abstraction-and-dedup.md)): `enable_banking` (OAuth consent + callback flow, expiry alerts, incremental sync, dedup), `finanzguru_xlsx` + generic `csv` importers.
- [x] Background scheduler + sync audit log.
- [x] Deterministic rule engine + recurring-contract detector.
- [x] OpenAI `/v1`-compatible AI client + **PII Redaction Layer** ([ADR-0007](../adr/0007-ai-and-mcp-least-privilege-pii-redaction.md)).
- [x] **REST API (OpenAPI 3.1)** + **Read-Only MCP Server**.
- [x] Packaging: Docker image, static binaries (release workflow), **Proxmox VE LXC helper scripts**, English docs.
- [ ] Not pursued: Linux `.deb` package and a self-hosted OCI registry push (superseded by GHCR + static binaries in Phase 3.4).

### Phase 2 — Modern Web App & PWA ✅ — [Plan 03](03-phase2-web-ui-and-pwa.md)
- [x] Frontend stack decided: React + Vite + TypeScript + Tailwind, embedded via `embed.FS` ([ADR-0005](../adr/0005-single-static-binary-embedded-web-ui.md)).
- [x] Multi-workspace (`personal`, `business`, `household`) + person attribution.
- [x] Dashboard with free-to-spend forecast, transactions, contracts & price alerts, analytics, settings incl. visual Enable Banking wizard.
- [x] Installable PWA, mobile-first, dark mode default.

### Phase 2.5 — Feature Expansion & UI Polish ✅ — [Plan 04](04-phase2-5-features-and-ui-polish.md)
- [x] Multi-workspace MCP, webhook alerts (Home Assistant / ntfy / Matrix / custom), category budgets, AI batch categorization.
- [x] **FinTS 3.0/HBCI** read-only connector ([ADR-0002](../adr/0002-read-only-banking-ais-only.md)).
- [x] Depot holdings (integer micro-shares, [ADR-0003](../adr/0003-integer-money-and-quantities.md)) + total net worth.

### Phase 2.6 — Deterministic Demo Mode ✅ — [Plan 05](05-demo-mode-and-mock-data.md), [ADR-0001](../adr/0001-deterministic-demo-parity.md)

### Phase 3.0 – 3.3 — Hardening, Export, v0.2.0, Landing Page ✅
- [x] 3.0 Security audit, regression suite, CI security gates — [Plan 06](06-security-audit-and-ci-gates.md).
- [x] 3.1 Zero lock-in CSV/JSON export, `CONTRIBUTING.md`, `v0.1.0` — [Plan 07](07-data-export-and-oss-launch.md).
- [x] 3.2 `v0.2.0`: backup restore, financial digests, ECB FX net worth — [Plan 08](08-v0-2-restore-digest-fx.md).
- [x] 3.3 Static zero-tracker landing page `site/` — [Plan 09](09-landing-page.md).

### Phase 3.4 — Public Open-Source Launch 🔄 — [Plan 10](10-oss-launch.md)
- [x] Repository prepared locally: governance files, GitHub workflows (CI, release + GHCR + SBOM, Pages), public demo bundle (`deploy/demo/`), ADRs 0002–0008.
- [ ] Public GitHub repository (clean history), first public release, landing page live, sandboxed public demo.
- [ ] Submission to Proxmox VE Helper-Scripts & `awesome-selfhosted`; community feedback triage.

### Phase 4 — Native Mobile App (Flutter) 🔄 — [Plan 11](11-phase4-flutter-mobile-app.md)
- [ ] Native **Flutter** app (iOS/Android) on the stabilized REST API v1 / OpenAPI contract with biometric unlock & push notifications — developed in parallel to Phase 3.4, store release gated on the Plan 10 exit gate.

### Phase 4.1 — Web/App Parity & Account UX 🔄 — [Plan 12](12-account-ux-round-2.md), [Plan 13](13-ui-round-3.md), [ADR-0010](../adr/0010-linked-accounts-and-duplicate-bookings.md)
- [x] Account grouping, dormant accounts, linked accounts and duplicate bookings, merchant logos, quick filters (PR #3).

### Next — More Sources & Pre-v0.4.0 Polish 🔄 — [Plan 14](14-more-sources-paypal-amazon-crypto.md), [Plan 15](15-mobile-polish-and-interactive-demo.md)
- [x] PayPal via Enable Banking (`LU`) with non-IBAN `identity_hash` & ADR-0010 linking + Desktop/Mobile account & connect parity.
- [x] Cross-workspace Enable Banking app reuse (Web & Mobile onboarding).
- [x] Amazon Visa (Openbank Pay / ex-Zinia) via Flutter In-App WebView sync + slim server JSON ingest + optional Playwright sidecar ([ADR-0011](../adr/0011-optional-portal-sync-sidecar.md)).
- [x] Mobile/Web polish: iOS PWA `mobile/web/`, `JetBrainsMono-Bold` numeric hierarchy, Option B amount colors, pending/forecast damping, global mobile top bar, unread transaction dots, and self-hosted interactive Flutter demo on the landing page ([Plan 15](15-mobile-polish-and-interactive-demo.md)).
- [ ] Amazon order matching (GDPR `Retail.OrderHistory` + browser-extension CSV; item display first, booking splits second).
- [ ] Read-only crypto exchanges (Kraken, Coinbase, Bitpanda).

### Several People on One Server 🔄 — [Plan 17](17-multi-user-and-shared-workspaces.md), [ADR-0012](../adr/0012-workspace-membership-shares-and-invites.md)
- [x] Members with roles, invites by link and QR code, shares of single accounts, invite-only registration, user administration, optional SMTP.
- [x] Web and app: members and sharing, one workspace and person switcher, role-aware actions, booking notes; the app for the browser at `/m/`.
- [ ] Checks on real phones and with a real mail server.
- [x] Combined view across workspaces and shares, with transfers between them ([Plan 18](18-combined-view.md), [ADR-0013](../adr/0013-combined-view.md)).
- [ ] Forecast in the combined view.

### AI Provider Settings 🔄 — [Plan 19](19-ai-provider-settings.md), [ADR-0014](../adr/0014-ai-provider-settings.md)
- [x] Provider, model, key and prompt in the web settings; Claude, OpenAI, Gemini and OpenAI-compatible servers.
- [ ] The same form in the mobile app.

### Backlog (unscheduled)
- [ ] Optional OIDC / reverse-proxy forward-auth SSO.
- [ ] `OMERTA_MASTER_KEY` rotation with re-encryption migration.

---

## 7. Open Decisions (Deferred Intentionally)

1. ~~**Frontend framework (Phase 2)**~~ — decided: React + Vite + TypeScript + Tailwind ([ADR-0005](../adr/0005-single-static-binary-embedded-web-ui.md)).
2. ~~**Notification channels**~~ — decided: generic webhook plus presets for Home Assistant, ntfy, Matrix, and custom JSON (Phase 2.5).
3. ~~**Investment / Depot positions**~~ — implemented in Phase 2.5 (holdings with integer micro-shares, portfolio CSV import).
4. **Public repository history:** squashed clean public history vs. mirrored full history (Plan 10, Workstream A decision gate).
5. **Public demo hosting:** which isolated host runs the public sandbox (Plan 10, Workstream C).
