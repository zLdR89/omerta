# Plan 13: UI round 3 (web/app parity)

Feedback round 3 on desktop (web) and mobile (Flutter app). Decisions taken with the user
(proposal E1–E8, all as recommended; analytics default period = 1 month).

## Server
- [x] `user_preferences` table (migration 0012), `GET/PUT /api/v1/auth/me/preferences`
      (opaque JSON object per user, 32 KiB cap, sessions and devices only).
- [x] Forecast returns `upcoming_income` (income contracts) next to `upcoming_obligations`;
      free-to-spend unchanged.

## E1 Person filter (global)
- [x] Web: one person select next to the workspace select; active filter chip on every page;
      page-level person dropdowns removed; dashboard chips drive the same filter.
- [x] App: header shows `Workspace · Person ▾`, one sheet for both; active chip on other tabs;
      contracts, portfolio and analytics respect the filter.

## E2 Portfolio in the app
- [x] Net-worth card opens the portfolio; the "invest" account group shows a portfolio row.

## E3 Analytics
- [x] Period control 1M/3M/6M/12M + previous/next on web and app, default 1M, persisted.
- [x] Income/expenses/net for exactly the window; averages over complete months (1M: last 6).
- [x] Same section order; income green / expenses red; budgets on web; persons in the app.

## E4 Desktop dashboard
- [x] Header actions in one row; "Freigabe erneuern" wording; calm button.
- [x] Free-to-spend hero (2 columns) + 2×2 KPI cards; budgets next to upcoming costs.
- [x] Customise: hide and reorder KPI cards (stored in preferences).
- [x] App: KPI card icons, same five cards.

## E5 Sidebar
- [x] Collapsible to an icon rail, auto-collapsed below 1280 px, stored in preferences.

## E6 Bookings
- [x] Web: forecast / pending / day sections with running balance; infinite loading.
- [x] App: list anchored at today; older bookings load on scroll down, forecast months on
      scroll up (up to 12 months, includes expected income).

## E7 Alerts and contracts
- [x] One amber alert card with actions (cancellation period, ignore, menu) at the top of
      the contracts page on web and app; same contract rows and summary tiles.

## E8 Portfolio holdings
- [x] Header buttons in one row; row menu (edit, delete) with confirmation naming value and source.

## Preferences
- [x] Web and app read/write the shared preference document (sidebar, dashboard layout,
      analytics period, person filter, folded groups).

## Notes
- The shared demo account keeps preferences on the device/browser only (no server writes).
- Dismissed price alerts use one key on web and app: `<contract id or provider>@<current amount>`,
  so a further increase shows up again.
- Running balances are hidden while a person filter is active (bookings and account owners differ).
- Not done on purpose: automatic portfolio import from several sources (FinTS depot statement,
  broker APIs, a watched CSV folder) stays a later option.
