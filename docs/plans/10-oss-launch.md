# Omerta Phase 3.4 — Public Open-Source Launch (Pre-Mobile App Milestone)

> Status: In Progress — repository, CI, release v0.3.0, GHCR image and landing page are public (2026-12-18); public demo hosting open  
> Prerequisites: `v0.2.0` (done), Static Landing Page ([09-landing-page.md](09-landing-page.md))  
> Sequencing: **Must be completed before Phase 4 (Native Mobile App)** so the public repository, container distribution, live demo, and v1 API contract are battle-tested first.  
> References: `AGENTS.md`, `SECURITY.md`, `CONTRIBUTING.md`, `docs/adr/0001-deterministic-demo-parity.md`

---

## 1. Objective

Transition Omerta from a private pre-release project into a polished, secure, community-ready open-source release:
1. Public GitHub repository with audited, leak-free history and clear governance/contribution workflows.
2. Automated multi-arch container images (`ghcr.io`) and signed/checksummed static Linux binaries (`amd64` + `arm64`).
3. Publicly accessible, zero-SSRF sandboxed Live Demo (`OMERTA_DEMO_SANDBOX=true`) linked directly from the landing page and `README.md`.
4. Clean launch materials and initial community feedback loop before locking in the v1 API for native mobile clients.

---

## Progress (2026-12-18)

**Live:** repository `github.com/zLdR89/omerta` (CI green), release [`v0.3.0`](https://github.com/zLdR89/omerta/releases/tag/v0.3.0) (static binaries amd64/arm64, `SHA256SUMS`, CycloneDX SBOM; checksum + `version` verified), public multi-arch image `ghcr.io/zldr89/omerta:0.3.0` / `:latest` with provenance, landing page `https://zldr89.github.io/omerta/`, Private Vulnerability Reporting and Discussions enabled.

**CI fixes found on first GitHub run:** `setup-go` needs `check-latest: true` (cached go1.26.11 failed govulncheck); PostgreSQL parity tests must run with `-p 1` (store and demo packages share one database).

**Still open:** public demo host + `OMERTA_DEMO_URL` repo variable, README/quickstart end-to-end check on a clean machine, Proxmox helper-scripts & `awesome-selfhosted` submissions, announcement posts, community triage, then exit gate (section 6).

| Workstream | Local (done) | Pending (external, needs maintainer) |
|---|---|---|
| A | gitleaks full history: **0 leaks** (20 commits). `CODE_OF_CONDUCT.md`, `CHANGELOG.md`, issue/PR templates, `SECURITY.md` disclosure process, neutral `AGENTS.md`. | History decision (see below), create GitHub repo, enable Private Vulnerability Reporting + Discussions. |
| B | `.github/workflows/ci.yml`, `release.yml` (binaries, SBOM, multi-arch GHCR, provenance), `pages.yml`; `.dockerignore`. | First run on GitHub; set repo variables `OMERTA_DEMO_URL`, `OMERTA_SITE_URL`; enable Pages (source: GitHub Actions). |
| C | `deploy/demo/` (Compose + Caddy TLS/headers/body limits, resource limits, tmpfs); `OMERTA_TRUSTED_PROXIES` so per-IP auth limiting works behind the proxy. | Pick isolated host + DNS, deploy, run demo checklist. |
| D | README badges/hero/GHCR quickstart, quickstart GHCR + public demo section, OpenAPI securities endpoints added. | Public release tag, announcement posts, triage. |

**History decision (2026-12-18):** the public repository starts from a single squashed initial commit of the audited tree; release `v0.3.0` is tagged on it.

**Public demo hosting options:** (a) small always-on VPS behind Caddy under a subdomain. (b) Render free web service from the GHCR image: separate, free `*.onrender.com` TLS subdomain, but sleeps after ~15 min idle (cold start ~30–60 s). (c) Oracle Cloud Always Free ARM VM: isolated and always on, but needs a new account and credit card.

## 2. Workstream A — Repository Hygiene & Pre-Flight Security Audit

Before pushing a single commit to a public GitHub remote:

1. **Full Git History Audit:**
   - Run `gitleaks detect --source . --config .gitleaks.toml` across all commits and branches (must report **0 leaks**).
   - Scan commit messages, diffs, docs, and tests for internal hostnames, LAN IP addresses, personal names, real bank account numbers/IBANs, or private repository references.
   - Decision gate: if full history is 100% clean -> mirror `main` + tags directly; if any early commit message/diff contains an internal reference -> prepare a clean public release branch or rewrite/squash history prior to initial GitHub push.
2. **Public Governance & Community Files:**
   - Verify `LICENSE` (`AGPL-3.0-only`), `SECURITY.md` (enable GitHub Private Vulnerability Reporting and specify public security contact), and `CONTRIBUTING.md`.
   - Add `CODE_OF_CONDUCT.md` (Contributor Covenant).
   - Add `CHANGELOG.md` covering `v0.1.0` and `v0.2.0`.
   - Add `.github/ISSUE_TEMPLATE/` (`bug_report.yml`, `feature_request.yml`, `bank_connector_or_csv.yml`) and `.github/PULL_REQUEST_TEMPLATE.md` (including `ADR-0001` demo parity checklist).

---

## 3. Workstream B — GitHub CI/CD, Multi-Arch GHCR & Release Pipeline

Set up `.github/workflows/`:

1. **`.github/workflows/ci.yml` (on PR & push to `main`):**
   - Go verification: `go vet ./...`, `go test -race -count=1 ./...` against both SQLite WAL and a PostgreSQL 16 service container.
   - Web & Site verification: `npm ci`, `npm audit --audit-level=moderate`, `tsc --noEmit`, `vitest`, `vite build` for both `web/` and `site/`.
   - Security gates: `gosec`, `govulncheck`, `gitleaks`.
   - Docker build smoke test (`docker build`).
2. **`.github/workflows/release.yml` (on `v*` tag push):**
   - Static Linux binaries (`omerta-linux-amd64`, `omerta-linux-arm64`) with embedded Web UI/PWA + `SHA256SUMS`.
   - Multi-arch OCI container image (`linux/amd64`, `linux/arm64`) pushed to `ghcr.io/<owner>/omerta:<tag>`, `:<major>.<minor>`, and `:latest` via `docker/build-push-action`.
   - Generate CycloneDX SBOM artifact (`syft`) and attach binaries, checksums, and SBOM to the GitHub Release with auto-generated release notes.
3. **`.github/workflows/pages.yml`:**
   - Build `site/` with production `VITE_DEMO_URL` & `VITE_REPO_URL` and deploy `site/dist/` to GitHub Pages (optional custom domain).

---

## 4. Workstream C — Public Sandboxed Live Demo

Host a dedicated, network-isolated public demo instance linked from the landing page and README:

1. **Isolation & Hardening:**
   - Run on an isolated public host / DMZ VPS (strictly separated from private homelab networks and production databases).
   - Use `docker-compose.demo.yml` with:
     - `OMERTA_DEMO_MODE=true`
     - `OMERTA_DEMO_SANDBOX=true` (blocks all outbound HTTP to banks, AI providers, webhooks, and ECB — zero SSRF surface)
     - `OMERTA_DEMO_RESET_INTERVAL=60m` (automatic hourly wipe & deterministic re-seed)
     - `OMERTA_COOKIE_SECURE=true` (behind TLS reverse proxy)
     - `read_only: true`, `cap_drop: [ALL]`, `no-new-privileges:true`, `user: 65532:65532`, `tmpfs` `/data` (64 MB), memory limit (`256m`), CPU limit (`0.5`).
2. **Reverse Proxy & Abuse Protection:**
   - TLS 1.3 via Caddy/Nginx with HSTS, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, and per-IP rate limiting on `/api/v1/auth/*` and `/api/v1/import/*`.
   - Public uptime check on `/healthz`.
3. **Demo Verification Checklist:**
   - [ ] 1-click **"Launch Live Demo"** logs in cleanly over HTTPS with Secure cookies.
   - [ ] Multi-workspace switch (*Personal*, *Shared Household*, *Nordic Studio UG*), ECB FX consolidation, Digest Preview, CSV Export, and JSON Backup/Restore all work end-to-end.
   - [ ] Outbound webhook test & ECB refresh remain strictly sandboxed (zero external egress).
   - [ ] Hourly auto-reset wipes mutations and restores deterministic dates relative to today.

---

## 5. Workstream D — Documentation Polish & Public Launch Execution

1. **README & Docs Final Pass:**
   - Add shields/badges (CI, Latest Release, GHCR, AGPL-3.0), Landing Page link, Live Demo button, and dark/light hero screenshots from `site/public/media/`.
   - Verify `docs/quickstart.md` end-to-end on a clean environment (Docker Compose, GHCR single container, static binary, Proxmox LXC script).
   - Confirm `api/openapi.yaml` matches all `v0.2.x` endpoints cleanly.
2. **Public Release (`v0.2.1` or `v0.3.0`):**
   - Publish initial public GitHub Release with multi-arch binaries, `SHA256SUMS`, SBOM, and verified `ghcr.io` image.
   - Verify GitHub Pages landing page is live and all CTAs resolve cleanly.
3. **Community Announcement:**
   - Publish concise, technical Show-and-Tell posts (e.g. `r/selfhosted`, Hacker News *Show HN*, Fediverse/Mastodon) focusing on real engineering choices: single static Go binary, Read-Only AIS, `int64` minor units, PII-redacted MCP server, and 1-click sandboxed live demo.
   - Triage early issues (bank CSV dialects, FinTS/Enable Banking quirks, Postgres deployments) for 1–2 weeks.

---

## 6. Exit Gate to Phase 4 (Native Mobile App)

Start native mobile app work only after all launch milestones are green:
- [ ] Public GitHub repository live with passing CI (SQLite + PostgreSQL + Security Gates).
- [ ] Multi-arch `ghcr.io` Docker images and checksummed static binaries published and verified.
- [ ] Static Landing Page live on GitHub Pages with clean `v0.2.x` visuals and zero trackers.
- [ ] Public sandboxed Live Demo running stably with hourly auto-reset.
- [ ] Initial community feedback triaged and REST API v1 / OpenAPI 3.1 contract stabilized for mobile clients.
