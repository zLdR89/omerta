# Omerta Phase 4 — Native Mobile App (Flutter)

> Status: In progress — milestones 1-5 done, next is the store release (milestone 6). Since 2026-12-28 no longer gated on Plan 10  
> Prerequisites: REST API v1 + `api/openapi.yaml`, scoped bearer tokens (`omrt_...`), brandkit Flutter target  
> References: `AGENTS.md`, ADR-0002, ADR-0003, ADR-0005, ADR-0007

## 1. Goal
- Flutter app for **Android and iOS from day one** (both in MVP, same release) as a client against a self-hosted Omerta server.
- **Feature parity with the web UI**, redesigned mobile-first (compact, thumb-reachable), not a shrunk desktop.
- Visual quality bar: polished, calm, information-dense but clear; based on brandkit, own mobile patterns where needed.
- No cloud, no tracker, no third-party push by default. Money as `int64` minor units, never `double`.

## 2. Gaps to close first (server side, Go)
- Mobile auth: device pairing (QR/code from web UI) -> per-device bearer token, listed + revocable in Settings.
- Token scopes for the app: read scopes plus the write actions the app needs (categorize, rules, budgets); never `admin`, never connector secrets.
- OpenAPI: audit spec vs. handlers, add `operationId`s, freeze as `v1` contract; CI check spec <-> routes.
- Push: not in MVP (see 6). In-app alerts list from existing notifier data.
- Demo parity (ADR-0001): device tokens covered by `ResetAllData`, seed, sandbox.

## 3. App scope (MVP = web parity)
- Web pages to cover: Dashboard, Transactions, Contracts, Analytics, Portfolio, Import/Merge, Settings (Workspaces/Persons, Connections incl. Enable Banking wizard, Rules/Categories, Notifications, AI/MCP), auth, i18n DE/EN.
- Server setup: URL + pairing, HTTPS only (reachability is the operator's job). One server in MVP; data model keyed by server id so multi-server can follow.
- Biometric / PIN app lock, token in secure storage (Keystore/Keychain).
- Admin actions allowed, hardened: biometric re-auth per admin action, short-lived elevation, device revocable, audit log entry.
- Bank flows: Enable Banking consent + FinTS TAN via in-app browser / system auth session; PIN never stored (ADR-0002).
- Navigation per platform guidelines, same five destinations (Dashboard / Transactions / Contracts / Analytics / More; More = Portfolio, Import, Settings):
  - iPhone: floating glass tab bar (iOS 26 Liquid Glass) + separate search button, collapsing large titles.
  - Android phone: Material 3 Expressive flexible navigation bar, predictive back.
  - iPad: floating tab bar at top (iPadOS 26), convertible to sidebar; list/detail split views.
  - Android tablet: Material 3 navigation rail (expandable) with FAB; list/detail split views.
- Dashboard lists every account of the active workspace with current balance.
- One brand look on both platforms, platform-adaptive behavior: iOS back swipe, sheets with detents, context menus, haptics, collapsing large titles; Android predictive back, Material ripple. Dark + light from day one.
- Adaptive layouts from the start: phone, tablet/iPad, portrait + landscape (window size classes compact/medium/expanded).
- Demo mode: "Try demo" connects to public sandbox demo (also used for App Store review).
- Offline: not required; no local cache in MVP.
- Not in MVP: home widgets, share extension.
- Dark mode default, brandkit tokens (`zldr-brandkit/targets/flutter`, vendored).

## 4. Tech
- Location: monorepo, `mobile/` in this repo.
- Dart client generated from `api/openapi.yaml`; Riverpod, go_router.
- Min OS: iOS 17+, Android 14+ (API 34).
- Toolchain: Android build on Linux/CI; iOS build + signing on maintainer's Mac.
- Accounts: Apple Developer + Google Play Console (maintainer organizes).
- Bundle ID / application ID: `io.github.zldr89.omerta` (permanent after first store upload).

## 5. Milestones
1. Server: device pairing + tokens + OpenAPI audit (Go, tests on SQLite + PostgreSQL).
2. Design: mockups of core screens (phone + iPad + Android tablet, dark/light) — structure approved 2026-12-18; remaining screens (portfolio, import, settings detail, onboarding) designed during build.
3. App skeleton: setup, pairing, lock, navigation, dashboard against demo server (`make demo`).
4. All remaining views, admin actions, bank flows.
5. CI: `flutter analyze`, tests, golden tests, Android build; iOS build on Mac.
6. Release: App Store + Google Play (TestFlight / internal track first).

## 6. Open decisions
- Remote push (post-MVP): APNs/FCM keys belong to the store publisher, so self-hosted servers cannot send directly; needs a publisher-run relay with end-to-end encrypted payloads. Decide later.

Decided 2026-12-18: monorepo `mobile/`; iOS + Android in MVP; full web parity; mockups first; App Store + Play Store; adaptive tablet layouts; one server; no offline; demo mode; dev in parallel, release after Plan 10 gate; implementation as background agent in a git worktree; bundle ID `io.github.zldr89.omerta`; remote push deferred.

## 7. Progress (2026-12-18, branch `feat/mobile-app`)

Milestones 1-5 implemented; milestone 6 (store release) is next.

**1. Server (done).**
- Device pairing via QR deep link (`omerta://pair?url=…&secret=…`) or short code, 5 minutes, single use, rate-limited redeem; per-device `omrd_` tokens (hash stored), list/rename/revoke in API and web settings (Devices tab).
- Device rights: same as the user's browser session (amended 2026-12-18, ADR-0009); only critical actions (bank connections, tokens, backups, pairing/revoking other devices, deleting a workspace) need a 5-minute elevation after the device's biometric-bound key signs a challenge. The app lock is mandatory.
- Audit log for pairing, revocation, elevation and admin actions; Enable Banking consent completed from the app with an OAuth state bound to the initiating device.
- ADR-0009 (device auth). Demo parity (ADR-0001): devices and audit events seeded, covered by reset and sandbox.
- OpenAPI audit: `operationId` and documented responses on every operation, request bodies and query parameters for all writes; CI test checks spec <-> routes.

**2. Design (done).** Approved mockup structure implemented; portfolio, import, settings detail and onboarding designed during the build. Brandkit Flutter target vendored to `mobile/lib/theme/` with the brass accent as override, semantic tokens only, JetBrains Mono tabular numbers, dark (default) and light.

**3. App skeleton (done).** `io.github.zldr89.omerta`, iOS 17+ / Android 14+ (API 34), Riverpod, go_router, Dart client generated from `api/openapi.yaml` (drift check in CI), DE/EN. Platform-adaptive shell: iPhone floating glass tab bar + search button, Android M3 navigation bar, iPad top tab bar convertible to sidebar, Android tablet navigation rail with search FAB, list/detail split from 840 dp. Predictive back, Cupertino transitions, sheets with detents, context menus, haptics, pull-to-refresh = sync. Setup (scan/code/demo), app lock (biometrics or 6-digit PIN, salted hash, back-off), demo mode.

**4. Views (done, web parity).** Dashboard (free to spend, alerts, KPIs, accounts with balance per workspace, upcoming fixed costs); transactions (day groups, filters, search, swipe to categorize / mark transfer, AI suggestions and batch review, detail with rule creation, persons, take-over as contract); contracts (monthly/yearly totals, active/suggestions/ended, price-increase cards, CRUD, detection); analytics (month switcher, savings rate, 6-month chart with table view, budgets with editor, spending by category and person); portfolio (net worth, holdings, FX); import (file picker for bank CSV, Finanzguru, portfolio CSV, backup with dry run), export, account merge; settings: bank connections (Enable Banking in the system browser session, FinTS with PIN/TAN per sync, never stored), workspaces and persons, rules and categories, notifications, AI & MCP tokens, security (lock, devices, audit, unpair), appearance; global search; alerts list. Admin actions go through a confirmation sheet + biometric elevation.

**5. CI (done).** Job `mobile` in CI: fonts (checksum-pinned), generator drift, `dart format`, `flutter analyze`, unit + widget + golden tests (phone/tablet x dark/light, iOS/Android shells), `flutter build apk --debug`. iOS build is documented in `mobile/README.md` and runs on the maintainer's Mac.

**Open points**
- Parity with the web first: AI provider form, merchants without a category, Ask Omerta (Plans 19 to 21).
- iOS: first build, signing (team, provisioning profiles) and a real-device run on the maintainer's Mac; verify Face ID prompt texts and the Secure Enclave key path.
- Store accounts (Apple Developer, Google Play Console) and the Play upload key (`android/key.properties`, not in the repo); store listings, privacy labels, screenshots.
- "Try demo" and App Store review: there is no hosted server demo (Plan 10). Decide between the bundled in-memory demo (`mobile/lib/core/demo_transport.dart`) and a temporary server for the review; builds pass a URL via `--dart-define=OMERTA_DEMO_URL=…`, otherwise the app asks for a URL.
- Real-device checks: biometric elevation end to end on Android (StrongBox/TEE) and iOS, Enable Banking redirect back into the app on both platforms, FinTS decoupled TAN flow against a real bank.
- Android `FLAG_SECURE` blocks screenshots and screen recording; store screenshots need a debug-only switch or emulator captures.
- Brandkit upstream: the vendored files import `package:material_ui` (Flutter 3.50 split Material out of the SDK); fold that change back into the brandkit Flutter target.
- Golden tests are Linux-only by design (font rendering); regenerate on Linux after UI changes.
- Remote push stays deferred (section 6).
