---
status: done
---

# Plan 15: Mobile & Web UI Polish, iOS PWA Support, Unread Indicators, and Interactive Landing-Page Demo

> Scope: Pre-`v0.4.0` polish on `feat/account-ux` across Mobile (`mobile/`), Web (`web/`), and Landing Page (`site/`).
> References: `AGENTS.md`, `docs/adr/0001-deterministic-demo-parity.md`, `docs/adr/0003-integer-money-and-quantities.md`, `docs/adr/0005-single-static-binary-embedded-web-ui.md`, `docs/adr/0009-mobile-device-auth-and-elevation.md`

## 1. Flutter Web iOS PWA Support (`mobile/web/`)
- Commit a clean, brandkit-aligned `mobile/web/` target:
  - `index.html` with iOS standalone PWA meta tags (`apple-mobile-web-app-capable`, `mobile-web-app-capable`, `apple-mobile-web-app-status-bar-style`, `apple-mobile-web-app-title`, `theme-color`, `viewport-fit=cover`) and `apple-touch-icon` (`180x180`).
  - `manifest.json` with `display: standalone`, relative `start_url: "."` / `scope: "."` (so builds with `--base-href /m/` or root `/` stay scoped correctly on iOS Homescreen), and brandkit dark background `#0b0e19` / brass accent `#d4ae61`.
  - Generate matching `mobile/web/icons/` PNGs from the existing brand mark script (`mobile/tool/generate_icons.py`).

## 2. Interactive Flutter Web Demo in Mock Phone on Landing Page (`site/`)
- Build an in-memory deterministic demo transport in `mobile/lib/core/demo_transport.dart` powered by the bundled synthetic fixture (`assets/demo/demo_api.json`, synced from `mobile/test/fixtures/demo_api.json` — strictly synthetic per ADR-0001).
  - Handles all read routes + stateful in-memory mutations (categorize, mark transfer, update contract/budget/account, reorder, preferences, sync simulation) in browser RAM with zero network calls, zero cookies, zero external hosts, and zero backend cost.
  - Supports `?demo=1` (and `&embed=1`, `&theme=dark|light`, `&lang=de|en`) query parameters on web: starts straight into the unlocked demo dashboard (skipping setup/lock) and listens to `postMessage` theme changes from the host landing page.
- Build Flutter Web with `--no-web-resources-cdn` (self-hosted CanvasKit, zero external CDN requests) into `site/public/app-demo/` (via build script & `.github/workflows/pages.yml`).
- Update `site/index.html` + `site/src/` with a dedicated interactive phone showcase (390px iPhone frame, auto-loaded right after initial paint via `IntersectionObserver`/idle callback so visitors can use the app directly without an extra click while preserving Lighthouse performance and zero-tracker guarantees).
- Keep the existing `check-privacy.mjs` gate green (zero external sub-resources, zero cookies, zero trackers).

## 3. Unified Amount Colors (Option B) & Pending/Forecast Visual Hierarchy
- **Option B color rules (Mobile + Web parity):**
  - **Flows & results** (transactions, pending, forecast, monthly balance/net, cashflow, portfolio gain/loss): `> 0` positive (`tokens.positive` / `status-positive`), `< 0` critical (`tokens.critical` / `status-critical`), `0` neutral (`onSurface` / `text-foreground` — dark ink on light, light ink on dark).
  - **Balances & holdings** (account balances, account group totals, net worth, depot value, free-to-spend): `>= 0` bold neutral (`onSurface`), `< 0` critical (`tokens.critical`).
- **Pending & forecast visual distinction (keeping existing section/row icons):**
  - **Booked:** full opacity (`1.0`), solid card surface, crisp semibold/bold amounts.
  - **Pending (`status == 'pending'`):** row damped (`opacity 0.72`), lighter amount weight (`w500`), thin `2.5px` left info accent bar (`tokens.info`).
  - **Forecast (`TxSectionKind.forecast`):** dashed border (`hairlineStrong`), translucent recessed surface (`raised` ~40% alpha), damped content (`opacity 0.65`), lighter amount weight (`w500`).

## 4. Bold Numeric Hierarchy & `JetBrainsMono-Bold`
- Add `JetBrainsMono-Bold.ttf` (`weight: 700`) to `mobile/tool/fetch_fonts.sh` (from the already checksum-pinned `JetBrainsMono-2.304.zip`) and register it in `mobile/pubspec.yaml`.
- Apply a clear 5-level tabular-mono hierarchy across Mobile (and aligned on Web):
  1. Hero amounts (`Free to spend`, `Portfolio total`): `34–40px`, `w700` Bold.
  2. KPI cards & card totals (`Accounts` header total, contract summary tiles): `16–20px`, `w700` Bold.
  3. Account group headers (`Everyday`, `Savings`, `Investments`, etc.): `15px`, `w700` Bold, full contrast (not muted grey) with subtle group header tint.
  4. Individual accounts: `15px`, `w700` Bold (currency pockets `13px`, `w500`).
  5. Transaction amounts: `14px`, `w600` (booked) / `w500` (pending/forecast); secondary totals/captions `12px`, `w500`, `onSurfaceVariant`.

## 5. Global Mobile Top Bar Across All 5 Main Tabs
- Extract a shared `MobileTopBar` widget (`[Workspace · Person ▾]` on the left; `[Customize]` on Dashboard only + `[Sync]` + `[Alerts bell with dot]` on the right — max 3 right-side buttons, fits cleanly on 375px phones).
- Render it across all 5 top-level tabs (`Dashboard`, `Transactions`, `Contracts`, `Analytics`, `More`).
- Remove duplicate `ActivePersonChip` badges from sub-tabs (now always visible in the top bar).
- Keep page-specific titles and actions (`Today`, `Filter`, `Mark all read` on Transactions; `Detect`, `+` on Contracts; `Portfolio` on Analytics) in a compact scroll header directly below without duplicating action bars.

## 6. Unread Transaction Dot Indicator (Mobile + Web Parity)
- Track read state per workspace in the existing `user_preferences` JSON (`tx_seen.<workspaceId> = { "before": "<ISO-8601>", "ids": [...] }`) — zero DB migrations, synced automatically across Web and Mobile.
- First-time initialization seeds `before` to the newest currently visible transaction timestamp (or `now`), preventing historical transactions from appearing unread on upgrade.
- **Mark read:**
  - Single transaction: opening detail/expanding row, categorizing, or toggling internal transfer marks it read immediately.
  - Bulk: subtle "Mark all read" button (check-all icon) shown in Transactions header only when unread count > 0.
- **Visuals:** `7px` Vault Brass (`primary`) dot indicator on unread transaction rows + small Vault Brass dot on the `Transactions` navigation item when unread > 0.

## 7. Remove Bottom-Right Search Button in Mobile Shell
- Remove the floating circular search button from the iPhone glass tab bar (giving the 5-tab pill full width), and remove the search button/FAB from the iPad top bar and Android tablet navigation rail.
- Keep inline search on `TransactionsScreen`.

## 8. Verification Gate
- Go: `go test -race ./...`, `go vet ./...`
- Web: `npx tsc --noEmit`, `npm test`, `npm run build`
- Mobile: `tool/fetch_fonts.sh`, `dart run tool/generate_api.dart --check`, `dart format --output=none --set-exit-if-changed lib test tool`, `flutter analyze`, `flutter test` (incl. updated goldens), `flutter build web --no-web-resources-cdn`
- Site: `npx tsc --noEmit`, `npm run build`, `npm run check:privacy`
- Security: `gitleaks detect --source . --config .gitleaks.toml` (0 leaks)
