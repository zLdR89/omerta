<p align="left">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/wordmark-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset="docs/brand/wordmark-light.svg" />
    <img alt="Omerta" src="docs/wordmark.svg" height="48" />
  </picture>
</p>

> *What happens in your homelab stays in your homelab.*

[![CI](https://github.com/zLdR89/omerta/actions/workflows/ci.yml/badge.svg)](https://github.com/zLdR89/omerta/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/zLdR89/omerta?sort=semver)](https://github.com/zLdR89/omerta/releases)
[![GHCR](https://img.shields.io/badge/ghcr.io-zldr89%2Fomerta-blue?logo=docker)](https://github.com/zLdR89/omerta/pkgs/container/omerta)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue)](LICENSE)
[![Support on Ko-fi](https://img.shields.io/badge/Ko--fi-support-D4AE61?logo=kofi&logoColor=white)](https://ko-fi.com/RedleZ)
[![Sponsor on GitHub](https://img.shields.io/badge/GitHub%20Sponsors-support-D4AE61?logo=githubsponsors&logoColor=white)](https://github.com/sponsors/zLdR89)

**[Website & Live Demo](https://zldr89.github.io/omerta/)** · [Quickstart](docs/quickstart.md) · [Changelog](CHANGELOG.md) · [Support Omerta](#support-omerta)

<picture>
  <source media="(prefers-color-scheme: light)" srcset="site/public/media/dashboard-light-1440.webp" />
  <img alt="Omerta dashboard with free-to-spend forecast, accounts and upcoming contracts (synthetic demo data)" src="site/public/media/dashboard-dark-1440.webp" width="100%" />
</picture>

**Omerta** is a self-hosted, privacy-first Open Banking hub, personal finance engine, and AI-native financial advisor — packaged as a single static Go binary (~22 MB, embedded Web UI/PWA) for Docker and Proxmox VE LXC.

---

## Try the Live Demo in 10 Seconds

Spin up a completely isolated, deterministic demo environment with 2 workspaces (`Personal` EUR + `Nordic Studio UG` EUR/USD), an account shared by a second person, a combined view of all of them, 8 accounts, ~350 synthetic transactions, budgets, recurring contracts with price-increase alerts, depot holdings, and an automatic IBAN merge suggestion:

```bash
docker compose -f docker-compose.demo.yml up
# Open http://127.0.0.1:8081 -> Click "Launch Live Demo"
```

Or run locally from source (strictly isolated from production databases):

```bash
make demo
# Optional clean UI without the top-bar DEMO badge for recordings:
./bin/omerta demo --addr 127.0.0.1:8081 --clean-ui
```

---

## Key Features

- **Strictly Read-Only Open Banking (AIS):**
  - **Enable Banking (EU PSD2 AIS):** Visual in-app wizard with 4096-bit RSA key & X.509 certificate generator, reusable encrypted app credentials, searchable live ASPSP bank picker with DE/EU login guides, 1-click OAuth linking, and 90/180-day consent expiry warnings.
  - **FinTS 3.0 / HBCI (German Banks):** Direct read-only MT940 fetch with interactive SCA/pushTAN support — banking PINs are **never** stored on disk or in the database.
  - **Historical Migration & Deduplication:** Drag-and-drop **Finanzguru `.xlsx`**, generic **Bank CSV**, and **Trade Republic / Brokerage Portfolio CSV** importers with automatic **IBAN-hash Account Merge** and overlap deduplication.
- **Multi-Workspace & Household Attribution:** Separate `personal`, `business`, and `household` workspaces with multi-currency support (e.g., EUR + USD), per-person attribution (`Alex`, `Sam`, `Household`), and 1-click account reassignment with automatic AES-256-GCM AAD re-encryption.
- **Several People, Private by Default:** Everyone has their own workspace. Share a whole one with roles (owner, editor, viewer) or only single accounts, by link or QR code; no mail server needed, SMTP optional.
- **Your Own Sign-In, Optional:** OpenID Connect (Authentik, Authelia, Pocket ID, Keycloak) next to the local password.
- **Everything Together:** An optional combined view adds up the workspaces and shared accounts you pick and nets out transfers between them, without copying or mixing anything.
- **On the Phone:** Native Android/iOS app (Flutter) and the same app in the browser at `/m/`, served by your own server.
- **Personal Finance Intelligence:**
  - **Dashboard & Free-to-Spend Forecast:** Net liquidity, upcoming fixed obligations (7–90 day horizon), total net worth (cash + portfolio).
  - **Contracts & Price Alerts:** Heuristic recurring-bill detector, price-increase alerts, and cancellation-deadline reminders.
  - **Category Budgets & Portfolio (Depot):** Exact `int64` minor-unit budgets (`ok`/`warning`/`exceeded`) and investment holdings using integer micro-shares (`1 share = 1,000,000 micros`) — **zero floating-point arithmetic**.
  - **Proactive Webhook Alerts:** Deduplicated alerts for consent expiry, price hikes, cancellation deadlines, and budget breaches with native presets for **Home Assistant**, **ntfy**, **Matrix**, and custom JSON webhooks.
- **AI-Native & Privacy-First:**
  - Built-in **Read-Only MCP Server** (`/mcp` HTTP JSON-RPC + `omerta mcp stdio`) with single- or multi-workspace scoped tokens (`list_workspaces`, `list_accounts`, `query_transactions`, `spending_summary`, `list_contracts`, `detect_price_increases`, `cashflow_forecast`, `budget_status`, `portfolio_summary`).
  - Optional AI provider, set up in the UI: any OpenAI-compatible URL (Ollama, LM Studio, OpenRouter, ...), OpenAI, Claude or Gemini, with your own prompt, for category suggestions and questions about your bookings ("Ask Omerta": the AI translates the question, Omerta computes), switched per function and workspace, strictly gated behind a configurable **PII Redaction Layer** (`strict`, `balanced`, `full`, or `disabled`).
- **Zero Lock-In & Hardened Security:**
  - 1-click **UTF-8 CSV Transactions Export** (formula-injection sanitized) and **Secret-Free Workspace JSON Backup**.
  - AES-256-GCM encryption at rest (`OMERTA_MASTER_KEY`), Argon2id passwords, `HttpOnly`/`SameSite=Lax` sessions, per-IP auth rate limiting, CSRF `Origin`/`Sec-Fetch-Site` guard, strict `script-src 'self'` CSP, cloud-metadata SSRF protection, and automated CI security gates (`govulncheck`, `gosec`, `npm audit`, `gitleaks`).
- **Dual Database Parity & Lightweight Deployment:** Pure-Go **SQLite (WAL)** default (`CGO_ENABLED=0`) + **PostgreSQL** (`pgx/v5`) parity, non-root Distroless Docker image, and `community-scripts/ProxmoxVE`-compatible LXC installer.

---

## Quick Start (Production)

**Docker (GHCR, multi-arch `amd64`/`arm64`):**

```bash
# Generate the master key once and back it up: without it, encrypted credentials are unrecoverable.
umask 077 && echo "OMERTA_MASTER_KEY=$(openssl rand -base64 32)" > omerta.env
docker run -d --name omerta -p 127.0.0.1:8080:8080 \
  --env-file omerta.env -v omerta-data:/data ghcr.io/zldr89/omerta:latest
```

**From source** (Go, Node.js; Flutter only for the app at `/m/`):

```bash
export OMERTA_MASTER_KEY="$(openssl rand -base64 32)"
make build-static              # or: make web-build app-web-build && go build -o bin/omerta ./cmd/omerta
./bin/omerta serve
# Open http://127.0.0.1:8080
```

See [docs/quickstart.md](docs/quickstart.md) for Docker Compose (SQLite & PostgreSQL), Proxmox VE LXC deployment, reverse-proxy HTTPS setup, historical imports, and backups.

---

## Documentation

- [Quickstart & Deployment Guide](docs/quickstart.md)
- [Enable Banking Setup (EU PSD2 AIS)](docs/enable-banking-setup.md)
- [Read-Only MCP Server Setup](docs/mcp-setup.md)
- [Security & Privacy Model](docs/security-model.md)
- [Security Policy & Guardrails](SECURITY.md)
- [OpenAPI 3.1 Specification](api/openapi.yaml)
- [Architecture & Roadmap](docs/plans/00-architecture-and-roadmap.md)
- [Architecture Decision Records (ADRs)](docs/adr/README.md)
- [Contributing Guide](CONTRIBUTING.md)
- [Code of Conduct](CODE_OF_CONDUCT.md)
- [Changelog](CHANGELOG.md)
- [Public Demo Deployment](deploy/demo/)

---

## Support Omerta

*An offer you can refuse.* Omerta is free software, built in spare time. If it saves you money or nerves, you can support its development:

- **[GitHub Sponsors](https://github.com/sponsors/zLdR89)** if you have a GitHub account
- **[Ko-fi](https://ko-fi.com/RedleZ)** if you do not

Contributions are voluntary and come with no perks or obligations. They are not tax-deductible donations. A star, a bug report or a pull request helps just as much.

---

## License

Licensed under the **GNU Affero General Public License v3.0 (AGPL-3.0)** — see [LICENSE](LICENSE).
