---
status: done
---

# Plan 12: account UX, round 2 (feedback on the account-ux test deploy)

Web (desktop, tablet, phone) and app. Each block ships with tests and is deployed to the
test instance; a demo instance with synthetic data runs next to it for comparison.

## A. Fixes
- [x] Analytics failed in the app with real data: fields the server omits (person of an
  unassigned account, category of uncategorised spending, contract of a forecast item,
  account external id) were required in the OpenAPI schema. Schema fixed; the contract
  test now unassigns an account and uncategorises an expense before validating.
- [x] Remove the "read-only AIS" badge everywhere.
- [x] "pending" shown untranslated in the desktop transaction table.
- [x] Free to spend: month-based only, no 7/30-day switch.

## B. Overview
- [x] KPI cards link to where the number comes from (balance -> analytics, wealth ->
  analytics, contracts -> contracts, free to spend -> transactions).
- [x] Wealth vs liquidity: without securities both are equal. Show "Wealth" (accounts +
  depot, split in the subtitle) and replace "Liquidity" by "Emergency fund" = liquid money
  in months of average spending; with a depot the wealth card shows the depot share.
- [x] Account groups by purpose: everyday (current accounts, cards), savings, investments,
  other, plus user-defined groups (server field `group_name`, migration 0010). Grouping by
  bank/person/type stays as an option.
- [x] Accounts draggable within and across groups (drop into a group sets it), web + app.

## C. Transactions (app; the web phone list keeps date rows for now)
- [x] Sections: "Forecast" (upcoming contract payments), "Pending", then one per date.
- [x] Each section header shows the balance at that point (end of day; after pending; after
  forecast); headers stick to the top while scrolling. Only without search/category
  filters and with one currency in scope.

## D. Contracts
- [x] Income contracts (salary) detected and shown in their own section next to expenses.
- [x] Yearly/quarterly detection checked against real gaps (insurance etc.). Detection now
  refreshes known contracts; overdue ones are flagged "lapsed" and leave the forecast.
- [x] Create a contract from one or more transactions (interval from their gaps; links them).
- [x] Header: average per month first, then the per-interval breakdown and the yearly sum.
- [x] Show and assign the contract's category (insurance, streaming, rent, ...).
- [x] App: contract suggestions as cards with a menu (accept / dismiss).

## E. Analytics
- [x] Wealth over time (month-end balances worked back from bookings + today's depot).
  Statement-only accounts at zero without recent bookings are left out.
- [x] Wealth split (everyday, savings, investments, other).
- [x] Emergency fund (months covered, target 3-6).
- [x] Spending by category (share) and per-category trend bars (default housing)
  with average-per-month cards.
