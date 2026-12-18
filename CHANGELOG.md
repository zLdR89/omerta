# Changelog

All notable changes to Omerta are documented in this file.
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Until `v1.0.0`, minor versions may contain breaking changes; the REST API v1 / OpenAPI 3.1 contract is stabilized before the native mobile app.

## [Unreleased]

### Added
- German landing page (`/de/`) with EN/DE language switch and `hreflang` alternates, generated at build time from the English page; build fails on stale translations.

### Changed
- Landing page quickstart stores the master key in `omerta.env` instead of an ephemeral shell variable; version references updated to v0.3.0.

## [0.3.0] - 2026-12-18

### Fixed
- OpenAPI spec now documents the securities endpoints (`/api/v1/workspaces/{workspaceId}/securities`).

### Added
- Static zero-tracker landing page (`site/`) with deterministic demo screenshots, pinned transaction journey, and reduced-motion support.
- GitHub community files: `CODE_OF_CONDUCT.md`, issue templates, pull request template (including ADR-0001 demo parity checklist).
- GitHub Actions workflows: CI (Go + SQLite/PostgreSQL parity, Web UI, site, security gates, Docker smoke build), release (static binaries, multi-arch GHCR image, SBOM), and GitHub Pages deployment for the landing page.
- First public GitHub release.
- Hardened public demo deployment bundle (`deploy/demo/`: Compose + Caddy reverse proxy with TLS, security headers, and auth rate limiting).
- `OMERTA_TRUSTED_PROXIES`: honor `X-Forwarded-For` from configured reverse proxies (right-to-left, spoof-resistant) so per-IP auth rate limiting works behind TLS proxies.
- `.dockerignore` keeping `node_modules`, local databases, `.env`, and keys out of the Docker build context.
- Architecture Decision Records ADR-0002 to ADR-0008 documenting existing core decisions.

## [0.2.0] - 2026-12-17

### Added
- Idempotent workspace backup restore (`POST /api/v1/workspaces/{workspaceId}/import/backup.json`, `?dry_run=true` preview) with ID remapping and deduplication.
- Weekly and monthly PII-free financial digests (`weekly_digest`, `monthly_digest`) via encrypted notification channels, plus on-demand preview/send endpoint.
- Optional ECB daily FX rates (`internal/fx/`, migration `0006_fx_rates.sql`) with integer `rate_micros` and consolidated multi-currency net worth.
- Demo parity: synthetic FX rates, digest fixtures, and sandboxed ECB refresh.

## [0.1.0] - 2026-12-17

### Added
- Core engine: single static Go binary (`CGO_ENABLED=0`) with SQLite (WAL) and PostgreSQL parity, versioned migrations, AES-256-GCM secret vault (`OMERTA_MASTER_KEY`), Argon2id auth, and scoped read-only API/MCP tokens.
- Read-only connectors: Enable Banking (PSD2 AIS) with OAuth callback flow and visual setup wizard, FinTS 3.0/HBCI (read-only, PINs never stored), Finanzguru `.xlsx`, generic bank CSV, and brokerage portfolio CSV importers with IBAN-hash account merge and deduplication.
- Embedded React/Vite Web UI & PWA: multi-workspace (personal/business/household), person attribution, dashboard with free-to-spend forecast, transactions, contracts & price-increase alerts, category budgets, portfolio/net worth, settings.
- Proactive webhook alerts (Home Assistant, ntfy, Matrix, custom JSON).
- Read-only MCP server (`/mcp` and `omerta mcp stdio`) and OpenAI-compatible AI client behind a PII redaction layer.
- Zero lock-in export: transactions CSV (formula-injection safe) and secret-free workspace JSON backup.
- Deterministic demo mode (`omerta demo`, `docker-compose.demo.yml`) with zero-SSRF sandbox and hourly auto-reset.
- Proxmox VE helper-scripts (`deploy/proxmox/`) and static release workflow.

### Security
- Per-IP auth rate limiting, CSRF `Origin`/`Sec-Fetch-Site` guard, strict CSP, cloud-metadata SSRF protection, IDOR fixes, and automated security regression suite.
- CI security gates: `govulncheck`, `gosec`, `npm audit`, `gitleaks`.

[Unreleased]: https://github.com/zLdR89/omerta/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/zLdR89/omerta/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/zLdR89/omerta/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/zLdR89/omerta/releases/tag/v0.1.0
