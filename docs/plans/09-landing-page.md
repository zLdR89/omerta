# Omerta Phase 3.3 — Static Landing Page (`site/`)

> Status: Implemented & Verified (2026-12-17)  
> Prerequisite: `v0.2.0` (Backup Restore, Financial Digests, ECB FX Net Worth)  
> References: `AGENTS.md`, `SECURITY.md`, `docs/adr/0001-deterministic-demo-parity.md`

---

## 1. Objective

Build a fast, privacy-respecting, zero-tracker static landing page in `site/` prior to the public open-source launch (and before native mobile app development).

The landing page bridges the gap between first discovery and self-hosting by combining:
- Clear positioning (*Local-First, Read-Only AIS Open Banking, AI-Safe PII Redaction, Zero Lock-In*).
- A prominent **1-Click "Launch Live Demo"** CTA pointing to the public sandboxed `OMERTA_DEMO_SANDBOX=true` instance.
- Reproducible dark/light screenshots and a short silent screencast captured directly from deterministic `v0.2.0` demo mode (`--clean-ui`).
- Copy-paste 60-second quickstart snippets (Local Demo, Docker/GHCR, Static Binary / Proxmox LXC).

---

## 2. Technical Architecture & Design Guardrails

- **Repository Location:** `site/` inside the main `omerta` repository so copy, screenshots, and release snippets stay versioned alongside the application.
- **Stack:** Vite + TypeScript + Tailwind CSS v4 producing a pure static bundle (`site/dist/`). Zero backend runtime required.
- **Design System & Brand Parity:**
  - Reuses the exact vendored design tokens (`tokens.css`, `utilities.css`, `tailwind-v4.css`) and Omerta Vault Brass overrides (`#D4AE61` Dark / `#8A651C` Light, WCAG AA contrast verified).
  - Self-hosted typography (`Plus Jakarta Sans` UI + `JetBrains Mono` for code, IBAN/currency examples, and CLI snippets) via `@fontsource/*` packages.
  - Full Dark & Light mode parity (Vault Brass Dark default, header toggle, respects `prefers-color-scheme`).
- **Strict Privacy & OSS Hygiene:**
  - **Zero third-party network calls:** no Google Fonts, no external CDNs, no analytics scripts, no cookie banners, no telemetry pixels.
  - **Zero internal artifacts:** no private hostnames, personal IBANs, real financial screenshots, or internal documentation paths.
  - **Configurable external links via build env:** `VITE_DEMO_URL`, `VITE_REPO_URL`, `VITE_GHCR_IMAGE`, `VITE_DOCS_URL` with clean defaults so forks and mirrors work out of the box.

---

## 3. Page Structure & Information Architecture

1. **Sticky Header**
   - Omerta wordmark + version pill (`v0.2.0`).
   - Anchor links: Features, Security, Quickstart, Roadmap.
   - Theme toggle (Dark / Light), GitHub link, and primary **Live Demo** button.
2. **Hero Section**
   - Headline & concise subheadline emphasizing local-first ownership, strictly read-only bank sync, and privacy-safe AI/MCP queries.
   - CTAs: **Launch Live Demo** (primary), **Self-Host in 60s** (secondary), **View on GitHub**.
   - Visual centerpiece: high-DPI Dashboard mockup frame (Dark/Light aware, switching with theme toggle) with optional play/loop toggle for a short `--clean-ui` screencast clip.
3. **Core Trust Pillars (4 Cards)**
   - **Read-Only Banking (AIS Only):** No payment initiation (PIS), no stored bank PINs.
   - **Encrypted & Exact:** AES-256-GCM secrets at rest, `int64` minor units (zero floating-point drift), single static Go binary (`SQLite WAL` or `PostgreSQL`).
   - **AI-Safe MCP Server:** Read-only Model Context Protocol server with `strict` PII redaction (pseudonymized IBANs, names, and notes) for local LLMs or desktop AI clients.
   - **Zero Lock-In:** 1-click CSV export, full secret-free JSON workspace backups, and idempotent restore.
4. **Interactive Feature Showcase (Tabbed Preview + Screenshots)**
   - **Bank Sync & CSV Merge:** Enable Banking (PSD2), FinTS 3.0, Finanzguru/Bank CSV import with automatic IBAN merging.
   - **Multi-Workspace & FX Net Worth:** Personal, Shared Household, and Business workspaces with optional ECB daily integer FX consolidation.
   - **Contracts & Forecast:** Recurring obligation detection, price-increase radar, budget envelopes, and 30/60/90-day cashflow projection.
   - **Proactive Digests & Alerts:** Encrypted webhooks (Home Assistant, ntfy, Matrix, custom) + PII-free weekly/monthly digests.
   - **AI / MCP Privacy Layer:** Side-by-side "Raw Bank Record vs. Redacted MCP Payload" visual comparison.
5. **Security & Architecture Overview**
   - Clean inline SVG data-flow diagram (`Banks / CSV` -> `Local Omerta Binary` -> `Web PWA / Read-Only MCP / Encrypted Webhooks`).
   - Security gates badge strip (`go test -race`, `gosec`, `govulncheck`, `gitleaks`, non-root distroless image, AGPL-3.0) linking to `SECURITY.md` and `api/openapi.yaml`.
6. **60-Second Quickstart (Tabbed Copy-Paste Blocks)**
   - **Live Sandbox Locally:** `docker compose -f docker-compose.demo.yml up`
   - **Docker (GHCR):** `docker run` with `OMERTA_MASTER_KEY` and `/data` volume
   - **Static Binary / LXC:** Download release binary + `SHA256SUMS` check + `./omerta serve`
7. **Transparent Roadmap Strip**
   - **Now (`v0.2.0`):** Multi-Bank Hub, Web PWA, MCP + PII Redaction, Digests, ECB FX, Backup & Restore.
   - **Next (OSS Launch):** Public GitHub mirror, multi-arch GHCR images, public sandboxed demo, community CSV/connector templates.
   - **Planned (Phase 4):** Native Mobile App (iOS & Android) built against the stabilized v1 API.
8. **Footer**
   - AGPL-3.0 license notice, Repository, Quickstart Docs, OpenAPI Spec, Security Policy, Changelog.

---

## 4. Reproducible Visual Asset Pipeline

All visuals are generated strictly from deterministic synthetic demo data ([ADR-0001](../adr/0001-deterministic-demo-parity.md)):

1. Start clean demo instance:
   ```bash
   ./bin/omerta demo --addr 127.0.0.1:8081 --db ./demo-data/omerta-demo.db --reset --sandbox --clean-ui
   ```
2. Capture desktop (`1440x900`, Dark & Light) and mobile (`390x844`, Dark) screenshots for:
   - Dashboard (Multi-Currency Net Worth + ECB FX consolidated card)
   - Transactions & Smart Search / Categories
   - Contracts, Price Alerts & Budgets
   - Notifications & Weekly/Monthly Digest Preview
   - AI / MCP Settings & Redaction Mode
3. Record a 20–30 second silent screencast (compressed H.264 MP4 + WebM fallback, < 3 MB) walking through workspace switch -> FX net worth -> digest preview -> CSV/JSON export.
4. Store optimized WebP/AVIF images and media in `site/public/media/` (verified synthetic-only).

---

## 5. Hosting, Build & CI Integration

- **Local Development & Build:**
  - `make site-build` -> builds `site/dist/` (`npm ci && npx tsc --noEmit && npm run build`).
- **Hosting Targets (Zero Lock-In):**
  - Primary: GitHub Pages via `.github/workflows/pages.yml` on `main` / tag releases (supports custom domain via `CNAME`).
  - Portable alternative: Cloudflare Pages or any static Nginx/Caddy server serving `site/dist/`.
- **CI Checks:**
  - `npm audit --audit-level=moderate` (0 vulnerabilities).
  - `npx tsc --noEmit` & production Vite build (0 chunk warnings).
  - Automated assertion that `site/dist/` contains zero external font/tracker URLs (`fonts.googleapis.com`, `googletagmanager`, etc.).
  - `gitleaks` scan reports 0 leaks.

---

## 6. Verification & Acceptance Criteria

- [x] `site/` builds cleanly into standalone static files (`site/dist/`) with 0 errors and 0 warnings (`npm audit --audit-level=moderate`: 0 vulnerabilities, `tsc --noEmit`: 0 errors, `vite build`: 0 warnings).
- [x] Zero third-party runtime requests verified in headless Chromium (`npm run verify:dom` fails on any non-local request or cookie) and statically on `site/dist/` (`npm run check:privacy`).
- [x] Dark and Light themes match the Omerta web app tokens with WCAG AA contrast (tokens imported 1:1 from `web/src/styles/`; Lighthouse color-contrast audit passes in both builds).
- [x] Responsive layout verified at `375px`, `768px`, `1280px`, and `1440px` in Dark and Light mode (0 console errors, 0 broken images, 0 horizontal overflow).
- [x] All screenshots use synthetic `--clean-ui` demo data only (captured from an isolated `v0.2.0` demo on `127.0.0.1:8082` with a throwaway database via `site/scripts/capture-screenshots.mjs`).
- [x] Lighthouse scores >= 95 across Performance, Accessibility, Best Practices, and SEO (local `vite preview`, Lighthouse 12: mobile 98 / 100 / 100 / 100, desktop 100 / 100 / 100 / 100).

---

## 7. Implementation Notes

- **Layout:** `site/index.html` (static markup, readable without JavaScript), `site/src/` (theme toggle, accessible tabs, copy-to-clipboard), `site/scripts/` (capture, privacy gate, DOM verification). See `site/README.md`.
- **Icons:** Lucide icons are rendered to inline SVG at build time by a small Vite plugin; build-time env links are injected the same way (`VITE_DEMO_URL`, `VITE_REPO_URL`, `VITE_GHCR_IMAGE`, `VITE_DOCS_URL`, optional `VITE_SITE_URL`).
- **Theme-aware media:** the hero uses a `<picture>` source switched by the theme toggle; feature screenshots swap via CSS with lazy loading so the inactive theme is never downloaded. Responsive `srcset` serves 1440w / 2880w WebP variants.
- **Motion (`site/src/motion.ts`):** every animation demonstrates real behaviour, without libraries: a hero card plays the strict redactor's actual output, data-flow packets turn from raw (brass) to redacted/encrypted (green), the FX example counts up in integer minor units, the hero headline decrypts once, and a pinned "Life of one transaction" section (replacing the four uniform pillar cards) morphs one payment through read-only sync, AES-256-GCM sealing, `int64` minor units and MCP redaction. Everything pauses off-screen and is disabled for `prefers-reduced-motion`; without JavaScript the page renders statically.
- **Build & CI:** `make site-install`, `make site-check`, `make site-build` (+ `make site-verify` with a local Chromium); `.github/workflows/ci.yml` runs `npm ci`, `npm audit --audit-level=moderate`, `tsc`, a warning-free `vite build`, and `check:privacy` for `site/`.
- **Deferred:**
  - The 20–30 s silent screencast (§4.3) and the optional hero play/loop toggle are deferred until the public demo exists; the asset pipeline is ready to add them.
  - GitHub Pages deployment (`.github/workflows/pages.yml`) ships with the public GitHub mirror ([10-oss-launch.md](10-oss-launch.md), Workstream B).
  - The `v0.2.0` Web UI header overflows narrow viewports (390px), so the mobile screenshot frames the KPI area below the app header. Fixing that is a Web UI follow-up.
  - **Revisit after the native mobile app (Phase 4):** add the mobile app to the page (screenshots, store links, roadmap status), recapture the phone mockup from the real app, and update the copy and roadmap. The current page content stays as-is for v0.2.0.
