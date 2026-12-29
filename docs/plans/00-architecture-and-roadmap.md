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
- **User Auth:** Local auth with **Argon2id** password hashing + HttpOnly/SameSite session cookies. Optional OIDC sign-in next to it ([ADR-0017](../adr/0017-optional-oidc-sign-in.md)); no forward-auth headers.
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

## 6. Roadmap

> Status as of 2026-12-28. Details of finished work are in [`CHANGELOG.md`](../../CHANGELOG.md), binding decisions in [`docs/adr/`](../adr/README.md). Plans of finished phases are removed; git history keeps them.

### Shipped

| Release | Scope |
|---|---|
| v0.1.0 | Core engine, SQLite and PostgreSQL, Enable Banking, FinTS, CSV and Finanzguru import, REST API, read-only MCP, web app and PWA, budgets, depot, alerts, demo mode, export, Proxmox scripts |
| v0.2.0 | Backup restore, digests, ECB exchange rates |
| v0.3.0 | Public repository, GHCR images, static binaries with SBOM, landing page |
| v0.4.0 | Device pairing and app code base, linked accounts, PayPal, Amazon Visa, interactive demo on the landing page |
| v0.5.0 | Shared workspaces and account shares ([Plan 17](17-multi-user-and-shared-workspaces.md)), combined view ([Plan 18](18-combined-view.md)), AI provider settings ([Plan 19](19-ai-provider-settings.md)), app in the browser at `/m/` |
| v0.6.0 | Categories per merchant ([Plan 20](20-automatic-categories.md)), AI per function and Ask Omerta ([Plan 21](21-optional-ai.md)) |
| v1.0.0 | Frozen REST API v1, optional OpenID Connect, readable merchant names, forecast in the combined view, app parity |
| v1.0.1 | Choice of the app lock, key for admin actions after pairing |

### v1.0 — server, web and the app in the browser

The native store app is not part of v1.0; it has its own beta and release.

- [x] App parity: AI provider form, merchants without a category, Ask Omerta (Plans 19 to 21). The app and `/m/` share one code base.
- [x] Freeze the REST API v1: from v1.0 on only additions; `scripts/api-compat.sh` compares `api/openapi.yaml` with the last release (`api/openapi.released.yaml`, copied at each release) in CI and refuses breaking changes. The audit on 2026-12-28 found nothing that has to change first.
- [x] Test the Docker quickstart (SQLite, PostgreSQL) and the update from v0.5.0 to v0.6.0 with data.
- [x] Test a fresh installation and an update with the Proxmox scripts of this repository ([Plan 10](10-oss-launch.md)).
- [ ] Announcement and triage of the first feedback ([Plan 10](10-oss-launch.md)).

### Native app — [Plan 11](11-phase4-flutter-mobile-app.md)

- [ ] iOS build and signing, checks on real devices, TestFlight and Play internal track, store listings.

### After v1.0

- [ ] Listings: `awesome-selfhosted` from 2027-04-18 on, Proxmox VE Helper-Scripts once their age and popularity rules are met ([Plan 10](10-oss-launch.md)).
- [x] Optional OIDC sign-in (Authentik, Authelia, Pocket ID) next to the local one.
- [ ] Articles behind an Amazon booking (automatic, no file import), booking splits, read-only crypto exchanges ([Plan 14](14-more-sources-paypal-amazon-crypto.md)).
- [x] Forecast in the combined view.
- [x] Clean merchant names.
- [ ] Hint for doubtful contracts; monthly review in words.
- [ ] Depot import from more sources (FinTS depot statement, broker APIs).
- [ ] Rotation of `OMERTA_MASTER_KEY`. Not only re-encryption: hashes of IBANs and identities are keyed with it and have to be rebuilt too, but the plain IBAN is not stored.
- [ ] Short screencast on the landing page.

---

## 7. Settled Questions

- **Public history:** starts from one squashed commit; releases are published as squashed commits.
- **Public demo:** the interactive demo on the landing page is enough. A hosted server demo is not planned; `deploy/demo/` stays for people who want one.
- **Notifications:** generic webhook plus presets for Home Assistant, ntfy, Matrix and custom JSON.
