# ADR-0011: Optional Portal-Sync Sidecar for Non-PSD2 Card Issuers

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

Some widely used co-branded credit cards in Germany — notably the **Amazon Visa** issued by **Openbank Pay by Santander** (formerly Zinia, `kunden.openbankpay.com`) — provide neither EU PSD2 XS2A (Enable Banking) nor FinTS/HBCI access, and protect their web portal behind AWS WAF + SMS 2FA.

Bundling a ~500 MB Chromium/Playwright runtime into the Go core binary would violate [ADR-0005](./0005-single-static-binary-embedded-web-ui.md) (single static binary) and inflate baseline RAM for all users who do not need portal sync. At the same time, requiring users to manually copy browser JSON on every sync is too high-friction for ongoing daily tracking.

## Decision

1. **Strictly Opt-In Companion Sidecar:** Automated portal sync runs as an **optional, separate local companion service** (`sidecar/portal-sync`, `omerta-portal-sync`, bound to `127.0.0.1:8089`). It is **disabled by default** (`OMERTA_PORTAL_SYNC_URL` unset). Omerta Core remains a single static `CGO_ENABLED=0` binary with zero browser dependencies.
2. **On-Demand Browser Execution:** The sidecar idles as a minimal HTTP listener (~20–25 MB RAM) and launches Chromium **only** for the duration of an active sync (~15–30 seconds), closing it immediately afterward. Persistent per-connection browser profile directories retain device-trust cookies to minimize repeated SMS 2FA prompts.
3. **Scoped Extension to ADR-0002 (Opt-In Encrypted Portal Credentials Only):**
   - Payment initiation remains strictly prohibited across all components.
   - Standard bank connectors (Enable Banking OAuth, FinTS ephemeral PIN/TAN) continue to never store bank passwords or PINs.
   - **Exception strictly scoped to opted-in portal connections:** When an administrator explicitly enables automated background sync on a portal connection (`auto_sync_enabled: true`), Omerta encrypts the portal login (e-mail + 4-digit passcode) at rest using **AES-256-GCM with workspace/connection AAD** (`OMERTA_MASTER_KEY`, [ADR-0004](./0004-encryption-at-rest-with-context-aad.md)). Credentials are never logged, never returned by any API, never written to disk by the sidecar, and immediately wiped from the database when toggled off.
4. **Hard Anti-Lockout & Rate-Limit Guarantees:**
   - The smart scheduler caps automated portal syncs at **max 2 runs per 24 hours** (minimum **12-hour cooldown** + jitter), and caps PSD2 syncs at **max 3 runs per 24 hours** (minimum **6-hour cooldown** + jitter, reserving at least 1 daily slot for manual syncs under the EU PSD2 RTS 4×/24h cap).
   - **Zero-retry circuit breaker:** On `invalid_credentials`, `2fa_required`, or `waf_blocked`, Omerta executes **0 automatic retries** and pauses automated sync until the user intervenes interactively, preventing card/account lockouts.
5. **No CAPTCHA Bypass:** The sidecar never attempts to solve or bypass CAPTCHAs or anti-bot gates; if AWS WAF challenges a session, it aborts cleanly with `waf_blocked` and the user can fall back to manual capture or native mobile WebView sync.

## Consequences

- **Positive:** Automated background sync for Amazon Visa works reliably on self-hosted instances without compromising the slim Go binary for users who do not need it, and without external vault dependencies (100 % self-contained OSS).
- **Trade-off:** Hosts enabling the optional `portal-sync` profile need ~1024 MB RAM (for Chromium peak during sync) and ~6–8 GB disk (vs. 512 MB RAM / 4 GB disk for Omerta Core alone).
