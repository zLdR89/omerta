# Changelog

All notable changes to Omerta are documented in this file.
Each release starts with **Highlights**: at most six short lines, which are also its GitHub release notes (`scripts/release-notes.sh`).
The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Since `v1.0.0` the REST API v1 only gets additions.

## [Unreleased]

## [1.0.1] - 2026-12-29

> **Upgrade note:** no manual steps and no database migration. Back up the database before updating, as always.

### Highlights
- **App lock your way:** fingerprint or face first, with the phone's own code or a separate PIN as the second way. You can change it any time under Security.
- **Admin actions on a connected phone:** set them up later with your password, without pairing again.
- **Repaired:** the app no longer locks again right after unlocking, and "Change PIN" works.
- **Repaired:** refused `.xlsx` files no longer leave data in the temporary directory.

### Changed
- App lock: the app asks whether to use fingerprint or face, and always sets a second way: the phone's own code or a separate PIN for Omerta. All of it can be changed later under Security, not only when connecting.
- App: admin actions can be set up on a phone that is connected already (`PUT /api/v1/devices/current/key`, confirmed with the password). Before, a phone paired without a fingerprint had to be paired again.

### Fixed
- App: with "Lock after: Immediately" the app locked again right after unlocking with fingerprint or face.
- App: "Change PIN" led back to the overview.
- App: a PIN left from an earlier connection is deleted instead of being used for the next one.
- Import: an `.xlsx` file refused for its unpacked size left up to 256 MB in the temporary directory on every attempt.

## [1.0.0] - 2026-12-28

> **Upgrade note:** no manual steps, except if you run Docker Compose with a copy of `.env.example`: delete the line `OMERTA_DB_DSN=file:./data/...` from your `.env`. Back up the database before updating, as always.

### Highlights
- **Stable API:** from now on the REST API v1 only gets additions, and every change is checked against the last release.
- **Your own sign-in:** optionally sign in with Authentik, Authelia, Pocket ID or Keycloak (OpenID Connect) next to the local password.
- **Readable merchant names:** "Cafe Espresso Bar" instead of "SumUp  *CAFE ESPRESSO BAR 0123", without AI.
- **What is left:** the combined view now has a 30-day forecast across all your workspaces.
- **App in the browser catches up:** Ask Omerta, merchants without a category and the AI settings are now at `/m/` too.
- **Repaired:** Docker Compose starts with a copy of the example settings, and the Proxmox script knows its installed version.

### Added
- **App and `/m/`:** Ask Omerta, the list of merchants without a category, the AI functions per workspace and the form for the AI provider, like in the web UI. The demo answers the example questions.
- **Single sign-on (optional):** sign in with your own OpenID Connect provider (Authentik, Authelia, Pocket ID, Keycloak) next to the local password. Set `OMERTA_OIDC_*` and connect it under Settings -> My account.
- **Forecast in the combined view:** what is left after the contracts due in the next 30 days, across all sources (web and app, `GET /api/v1/views/{viewId}/forecast`).
- App: "Try the demo" works without a server.
- Android app: the QR scanner library no longer uploads device diagnostics to Google.
- **Readable merchant names:** "SumUp  *CAFE ESPRESSO BAR 0123" is shown as "Cafe Espresso Bar". Fixed rules, no AI. The bank's text stays stored, is shown in the details, and rules and search keep using it.
- CI refuses changes that break clients of the last release's REST API (`scripts/api-compat.sh`).

### Changed
- App: opening a booking no longer asks the AI. A suggestion is requested by a tap on "AI suggestion".

### Fixed
- Docker Compose started with a copy of `.env.example` failed with "read-only file system": the example overrode the database path of the volume. If you copied it, delete the line `OMERTA_DB_DSN=file:./data/...` from your `.env`.
- Proxmox script: the first `update` after an installation reported "not installed" and downloaded the same version again. The installer now records the version.
- The OpenAPI document referred to a schema that does not exist (`Error`, now `ErrorResponse`).

## [0.6.0] - 2026-12-28

> **Upgrade note:** AI settings with the privacy mode `balanced` or `full` for a server outside your own network switch to `strict`. An admin can confirm such a server again under Settings -> AI & MCP. Back up the database before updating, as always.

### Highlights
- **Categories that learn:** categorize one booking and the others of that merchant follow, without any AI.
- **Less to sort by hand:** about 100 known brands and Finanzguru files bring their category, the rest waits in one list of merchants.
- **Ask Omerta:** ask about your money in your own words. The AI only translates the question, Omerta computes the answer.
- **AI only where you want it:** switch it per function and workspace. Without AI everything else works as before.
- **More privacy:** outside your own network the AI gets the strict mode, and names of known people are hidden in more places.
- **Repaired:** rules apply to all bookings, not only the latest 1000.

### Added
- **Categories are remembered per merchant:** categorize one booking and the others of that merchant follow, earlier and future ones, without any AI. Your own choice wins over imported ones, the most frequent choice wins, and correcting a booking corrects the derived ones too. PayPal and similar services are left out, because they do not say what was bought.
- **Finanzguru import takes over categories.** Import the same file again to add them to bookings you already have, including those delivered by the bank. A preview shows first what is new and what exists already, and a file whose accounts were imported in another of your workspaces is refused there, so nothing ends up twice.
- **Known brands bring their category.** Spending at about 100 brands (supermarkets, fuel, telecom, streaming, ...) is categorized without AI, unless your own bookings say something else.
- **Merchants without a category** in one list, most bookings first (web, Bookings). One choice covers all bookings of the merchant. With AI switched on it can suggest categories there; you confirm each one.
- **Ask Omerta** (web, needs an AI provider): ask in your own words, for example "What did I spend on groceries last month?". The AI only translates the question into a query; Omerta computes the answer and shows how it understood the question and which bookings are behind it. Before sending you see exactly what the AI gets.
- **AI per function and workspace** (Settings -> AI & MCP): category suggestions off, on click or automatically after a sync (at most 20 new merchants per run), questions off or on click. Automatic suggestions wait in the list of merchants without a category; nothing is saved without a confirmation.
- **Support Omerta** voluntarily through GitHub Sponsors or Ko-fi: links in the README, on the landing page and behind the repository's Sponsor button. A small link at the end of the settings (web) and of "More" (browser app) leads there; there are no reminders. Native app builds show it only with `--dart-define=OMERTA_SUPPORT_LINK=true`.

### Changed
- AI category requests contain less: name, purpose and whether money came in or went out for a single booking, only name and direction for merchants. Amount, date, account and ids are no longer sent.
- Local models answer faster, because Omerta asks them not to think first.

### Security
- **Outside your own network the AI gets the strict privacy mode.** The built-in cloud providers always use `strict`. For another server on a public address, `balanced` and `full` need a confirmation by the admin after a warning; without it every connection is checked. Existing settings that break this rule switch to `strict`.
- Strict mode also replaces names of known people in the purpose of a booking, in category names and in questions.
- Strict AI privacy mode no longer mistakes people for companies: names containing letters like "co" or "ag" (Nicole, Agnes) were sent in clear text to the configured AI and to MCP clients.

### Fixed
- Rules now apply to all bookings of a workspace, not only the latest 1000.
- The dashboard no longer runs over the edge on narrow phones.

## [0.5.0] - 2026-12-23

> **Upgrade note:** the optional portal-sync sidecar needs `OMERTA_PORTAL_SYNC_SECRET` when it runs in Docker or on another host. Registration is now invite-only once the first user exists. Servers that relied on open registration set `OMERTA_REGISTRATION=open`. `OMERTA_DISABLE_REGISTRATION=true` keeps working and means `invite`.

### Highlights
- **Share with others:** invite people to a workspace as owner, editor or viewer, or share single accounts. By link or QR code, without a mail server.
- **Everything together:** the combined view adds up several workspaces and shared accounts and nets out transfers between them.
- **Your own AI model:** connect Ollama, OpenAI, Claude, Gemini or any OpenAI-compatible server in the settings to suggest categories.
- **App in the browser:** your server delivers the mobile app at `/m/`, nothing to install.
- **Safer:** fixes from a security review of the whole code, among them stricter workspace isolation and API token limits.
- **Repaired:** the interactive demo on the landing page shows bookings again.

### Added
- **AI provider in the settings ([ADR-0014](docs/adr/0014-ai-provider-settings.md)):** the instance admin connects an OpenAI-compatible server (Ollama, LM Studio, OpenRouter, ...), OpenAI, Claude or Gemini under **Settings -> AI & MCP**, with model list, connection test and an own prompt for category suggestions. Active without a restart; the key is stored encrypted. New `OMERTA_AI_PROVIDER`.
- **Members and roles ([ADR-0012](docs/adr/0012-workspace-membership-shares-and-invites.md)):** invite people to a workspace as owner, editor or viewer with a single-use link or QR code. Members can be linked to a person and then start with their own figures ("Me").
- **Account shares:** share single accounts for viewing or editing. The other person sees them as a separate entry "Shared by ..."; the rest of the workspace stays private.
- **User administration:** the admin can invite people to the server, disable or delete them and create a password reset link. Everyone can change their name and password.
- **Optional mail (SMTP):** invites, "forgot password" and security notices (`OMERTA_SMTP_*`, `OMERTA_PUBLIC_URL`). Never financial data, TLS only.
- **App in the browser at `/m/`:** the mobile app is part of the server build, so phones without the native app can join with an invite. The binary grows to about 46 MB.
- **Invites in the app:** scan the QR code or open the link; a new phone registers and is paired in one step. New page "Members & sharing".
- **Notes on bookings** in web and app.
- **Combined view ([ADR-0013](docs/adr/0013-combined-view.md)):** "Total" in the switcher shows several workspaces and shared accounts together, in web and app: wealth, income and spending, bookings and contracts, each marked with its source. It is read only and always follows your current access. Transfers between the sources are recognised and left out of income and spending; uncertain ones are suggestions you confirm or reject. A view can have a name and open first.
- **Preview before moving an account:** web and app show what a move to another workspace changes (categories, contracts, persons, transfers, shares) before anything happens (`POST .../move/preview`).
- **Account type detection for every source:** savings products ("Pocket", "Tagesgeld", "Savings Vault", ...) count as savings, payment services such as PayPal get the new type `wallet`, and imported masked card numbers become cards. Existing accounts are updated on start; currency pockets stay everyday accounts.
- **Card brands and logo fallback:** co-branded cards are titled by their product ("Amazon Visa") and show the brand's logo (`brand` on accounts). Banks without a logo from the connection provider use the brand catalog, now with more banks and card brands. Brand sites that only offer a `favicon.ico` are supported.

### Changed
- **Roles:** editors can now maintain contracts, persons and account names and start any sync; connections, imports, exports and API tokens belong to owners. API tokens work only in workspaces their user owns. Clients show only what the role allows.
- **Desktop switcher:** one button for workspace, shared accounts and person replaces the two dropdowns.
- **Moving an account keeps its categories:** they are matched by name in the target workspace, missing ones are created there. Internal transfers whose other side stays behind count as income or spending again. A bank connection that lives in a third workspace stays there.
- **Limits:** a manual sync runs at most 4 times in 24 hours per bank connection; after 5 failed sign-ins a user account answers with a short, growing delay.
- **Mobile pages:** once the header has scrolled away, a slim bar stays at the top with the workspace mark (person initial when filtered), the page title, sync and the bell; the booking list shows search, filter and the bell there.
- **Mobile workspace switcher:** the header shows the workspace kind's icon and the person filter (the name only where two workspaces share a kind); the switcher lists workspaces as cards with kind, number of accounts and cash balance, and persons as avatars.
- **Mobile header when alone:** with one workspace and no persons the header shows the Omerta mark; a tap offers to add a workspace or a person.
- **Mobile analytics:** the wealth card links to the depot page (as on the desktop) instead of a portfolio icon in the header.
- **Mobile filter:** the filter icon shows a dot while a filter is on (no longer the uncategorised count).
- **Mobile booking list:** compact header with search behind an icon, the quick filters in the filter sheet and active filters as removable chips; it folds away while scrolling into older days and returns on scrolling back.

### Security
Findings of a review of the whole repository, each with a regression test:
- **Account shares:** merging another account by hand into a shared one ends the share, instead of showing its bookings to the other person. Share it again if that is what you want.
- **Workspace isolation:** categories, contracts, budgets, holdings, rules and portfolio imports refuse ids of another workspace; holdings never show a security of another workspace.
- **API tokens with the `admin` scope** no longer reach critical actions (connections, tokens, invites, members, backups, deleting a workspace), as ADR-0009 always said. Use a browser session or a paired phone for these.
- **Outgoing requests to addresses you enter** (webhooks, FinTS) check the address they really connect to, never reach link-local or cloud metadata services and do not follow redirects to another server. FinTS servers need `https`.
- **Sign-in:** an unknown email takes as long as a wrong password, floods no longer reset the attempt limits, IPv6 clients are limited per /64, and only one user can become the first admin.
- **XLSX import** refuses files that unpack to more than 256 MB. Editors can no longer create a bank connection through the Openbank Pay code step.
- **Portal-sync sidecar:** refuses to start without `PORTAL_SYNC_SECRET` when it listens on a network address.

### Fixed
- **Interactive demo on the landing page:** the booking list loads again, and sync, sorting accounts and AI suggestions answer. The phone preview now shows the real app, with merchant logos and without any network request.
- **App in English:** "Free to spend until" shows the whole date.
- `docker-compose.yml` passes `OMERTA_AI_BASE_URL`, `OMERTA_AI_MODEL` and `OMERTA_AI_API_KEY` to the container, so AI works there.
- AI batch suggestions report a provider error instead of an empty list.
- **Contracts with a person filter:** contracts without a person of their own now count for whoever pays them (the person of the latest booking or its account), so contracts, forecast, free-to-spend and price alerts are no longer empty.
- A forecast that is loading or failed is shown as such in the app instead of "0".
- **Mobile forecast:** scrolling up from "today" loads forecast months again, also when nothing is due for the rest of the month. Pull-to-refresh syncs once all 12 months are loaded; the sync button always works.
- An account type set through the API is no longer overwritten by the next sync.

## [0.4.0] - 2026-12-21

### Highlights
- **Mobile app** for iOS and Android: pair by QR code, app lock, biometric confirmation for critical actions.
- **Linked accounts:** the same account from two sources counts once, duplicate bookings are found and hidden.
- **New sources:** PayPal, and Amazon Visa through Openbank Pay (experimental).
- **Try it first:** the landing page runs the real app in your browser with synthetic data. It is also available in German.
- **Clearer overview:** adjustable dashboard, person filter everywhere and markers for unread bookings.

### Added
- **Flutter Mobile App (`mobile/`, Phase 4 MVP):** Native iOS/Android & PWA client on the stabilized OpenAPI 3.1 contract with device pairing (QR / short code), mandatory app lock, biometric elevation for critical actions ([ADR-0009](docs/adr/0009-mobile-device-auth-and-elevation.md)), global top bar across all five tabs, counter-rotating vault-dial `BrandSpinner` & splash screens, and iOS standalone PWA support (`mobile/web/`).
- **Interactive Mobile Demo on Landing Page (`site/`):** Self-hosted Flutter Web app running directly in a mock iPhone frame on deterministic synthetic demo data (zero server calls, zero cookies, zero third-party requests, live Dark/Light & DE/EN sync).
- **Account UX, Linked Accounts & Duplicate Bookings ([ADR-0010](docs/adr/0010-linked-accounts-and-duplicate-bookings.md)):** Non-destructive account linking across live & imported sources, automatic duplicate hiding/suspect triage, purpose-based account groups with drag-and-drop, currency pockets, dormant account folding, bank & merchant logos, and custom person short badges.
- **PayPal & Openbank Pay (Amazon Visa):** Non-IBAN `identity_hash` matching for PayPal via Enable Banking (`LU`), cross-workspace Enable Banking app reuse, and experimental Openbank Pay portal JSON ingest + optional Playwright sidecar ([ADR-0011](docs/adr/0011-optional-portal-sync-sidecar.md)).
- **Shared User Preferences & Unread Transaction Indicators:** Cross-device `user_preferences` (`GET/PUT /api/v1/auth/me/preferences`), global person filter, persistent 1M/3M/6M/12M analytics windows, customizable dashboard layout, and Vault Brass unread transaction dots with mark-all-read on both Web and Mobile.
- **German Landing Page (`/de/`):** Built-time EN/DE translation with language switch and `hreflang` alternates.

### Changed
- **Unified Numeric Hierarchy & Status Colors (Web + Mobile):** Bundled `JetBrainsMono-Bold` (`w700`) for hero KPIs, account totals, and group headers; Option B color rules (`+` green, `-` red, `0` neutral on flows/results; bold neutral `>= 0` and red `< 0` on balances); damped styling for pending bookings and dashed translucent cards for forecasts.
- **Smart Sync Scheduling:** Rate-limit (`429`) handling without false error states and adaptive retry backoff.
- Landing page quickstart stores the master key in `omerta.env` instead of an ephemeral shell variable; version references updated to v0.4.0.

## [0.3.0] - 2026-12-18

### Highlights
- **First public release** on GitHub, with static binaries, container images for amd64 and arm64, checksums and SBOM.
- **Landing page** without trackers or cookies.
- **Public demo setup** with Docker Compose, Caddy and TLS in `deploy/demo/`.
- **Behind a reverse proxy:** `OMERTA_TRUSTED_PROXIES` makes sign-in limits work per visitor.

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

### Highlights
- **Restore backups:** import a workspace backup with a preview and without duplicates.
- **Weekly and monthly digests** through your notification channels, without personal data.
- **Several currencies:** net worth in one currency with daily ECB rates.

### Added
- Idempotent workspace backup restore (`POST /api/v1/workspaces/{workspaceId}/import/backup.json`, `?dry_run=true` preview) with ID remapping and deduplication.
- Weekly and monthly PII-free financial digests (`weekly_digest`, `monthly_digest`) via encrypted notification channels, plus on-demand preview/send endpoint.
- Optional ECB daily FX rates (`internal/fx/`, migration `0006_fx_rates.sql`) with integer `rate_micros` and consolidated multi-currency net worth.
- Demo parity: synthetic FX rates, digest fixtures, and sandboxed ECB refresh.

## [0.1.0] - 2026-12-17

### Highlights
- **All banks in one place, read only:** Enable Banking (PSD2), FinTS, Finanzguru, CSV and portfolio imports.
- **One small program:** a single binary with SQLite or PostgreSQL, secrets encrypted.
- **Know where you stand:** free to spend, contracts, price increases, budgets and net worth.
- **Alerts** through Home Assistant, ntfy, Matrix or a webhook.
- **AI on your terms:** read-only MCP server with redaction of personal data.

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

[Unreleased]: https://github.com/zLdR89/omerta/compare/v1.0.1...HEAD
[1.0.1]: https://github.com/zLdR89/omerta/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/zLdR89/omerta/compare/v0.6.0...v1.0.0
[0.6.0]: https://github.com/zLdR89/omerta/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/zLdR89/omerta/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/zLdR89/omerta/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/zLdR89/omerta/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/zLdR89/omerta/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/zLdR89/omerta/releases/tag/v0.1.0
