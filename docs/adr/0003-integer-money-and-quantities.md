# ADR-0003: Integer Minor Units for Money, Micros for Quantities and Rates

- **Status:** Accepted
- **Date:** 2026-12-18 (records a decision in effect since v0.1.0)

## Context

Floating-point arithmetic (`float32`/`float64`, JavaScript `number` math on decimals) silently introduces rounding errors in sums, budgets, forecasts, and currency conversion. Financial totals must be exact and identical across Go, SQLite, PostgreSQL, JSON, and the Web UI.

## Decision

1. All monetary amounts are `int64` **minor units** (e.g. cents) paired with an ISO-4217 currency code (`amount_minor`, `balance_minor`, `last_price_minor`, …), in the database, the Go domain, the REST/MCP JSON, and exports.
2. Investment quantities are `int64` **micro-shares** (`quantity_micros`, `1 share = 1,000,000 micros`), supporting fractional savings plans.
3. FX rates are stored as `int64` `rate_micros` (`1 EUR = rate_micros / 1,000,000 quote`); percentages and rates use integer basis points.
4. Conversions to decimal strings happen only at the presentation edge (UI formatting, CSV export); parsing of imports converts directly to minor units without floats.

## Consequences

- **Positive:** Deterministic, exact totals; database parity without `NUMERIC` dialect differences; lossless export/re-import (`amount_minor` column).
- **Trade-off:** Rounding rules (e.g. FX conversion, P&L) must be explicit integer operations; contributors must use the domain helpers rather than ad-hoc arithmetic.
