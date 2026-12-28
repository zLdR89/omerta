# ADR-0015: How Amounts and Bookings Are Displayed

- **Status:** Accepted
- **Date:** 2026-12-28 (records decisions in effect since v0.4.0)

## Context

Web and app show the same figures. Without shared rules the same amount looks different on two screens, and planned money is mistaken for booked money.

## Decision

1. **Flows and results** (bookings, forecast, monthly net, gains) are green above zero, red below, neutral at zero.
2. **Balances and holdings** (accounts, totals, net worth, free to spend) are neutral, and red only below zero.
3. **Booked, pending and forecast** are visually distinct: booked at full strength, pending damped with an accent bar, forecast damped further with a dashed border.
4. **Read state** of bookings lives in the user's preferences per workspace (`tx_seen`), not in the ledger. It follows the user across devices and never touches shared data.
5. **Running balances** are hidden while a filter makes them meaningless (search, category, person, several currencies).

## Consequences

- **Positive:** Same meaning of colour on every screen; no schema or access rules for read state.
- **Trade-off:** New views in web and app must follow these rules by hand; only golden tests catch deviations in the app.
