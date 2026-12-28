# ADR-0013: Combined View Across Workspaces

- **Status:** Accepted
- **Date:** 2026-12-22

## Context

ADR-0012 keeps workspaces and shares strictly apart. People still ask "what do we have altogether", and money moving between two workspaces looks like spending in one and income in the other. Merging workspaces or copying bookings would break the privacy boundary.

## Decision

1. **A view is a saved selection, not a workspace.** It stores a name, a target currency, whether it opens first and the ids of its sources (`combined_views`, `combined_view_sources`), per user. Nothing is copied and no source is written to. Editing opens the booking in its own workspace.
2. **Rights stay with the source.** Every request resolves each source again: membership or an account share, with the share's account scope (ADR-0012). A source without access is left out at once, without an error and without its name. It returns if access does.
3. **Only people see views.** Browser sessions and paired devices can use `/api/v1/views`; API tokens and MCP cannot, because a view crosses the workspaces a token is limited to.
4. **Transfers between sources are computed per request and never stored on bookings.** A pair needs the opposite amount in the same currency, at most 3 days apart, and a second sign: the other side's IBAN or name, or matching text. Each booking pairs once. Without a second sign, or with several equal candidates, it is only a suggestion and keeps counting.
5. **The user has the last word.** Confirmed and rejected pairs are stored per user (`view_transfer_decisions`) and apply in all of that user's views, never for anyone else.
6. **Sums.** A view is the sum of its sources minus the recognised transfers. A joint workspace counts fully. Categories merge by name; other currencies are converted at today's cached ECB rate, past months included.
7. **No budgets and no rules** in the view. The forecast (since v1.0) converts balances and contracts to the target currency and leaves out contracts that only move money between sources.

## Consequences

- **Positive:** Totals across workspaces without weakening the boundary; ending a share or membership needs no clean-up in views.
- **Trade-off:** Matching runs on every request over the bookings of all sources. Views are limited to 20 per user and 50 sources each.
- **Trade-off:** The same real account connected in two sources counts twice, because ADR-0010 links accounts only within a workspace. Leave one of them out.
- **Trade-off:** Past months in a foreign currency move with today's rate.
