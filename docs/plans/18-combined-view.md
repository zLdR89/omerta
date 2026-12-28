# Plan 18: Combined view across workspaces

Status: phases 1 to 6 implemented. The decisions are in
[ADR-0013](../adr/0013-combined-view.md). Open: checks on real phones and with real bank data. Builds on [Plan 17](17-multi-user-and-shared-workspaces.md).

## Goal

Workspaces stay separate. One optional entry in the switcher shows several of them together and
answers "what do we have altogether", including transfers between them.

Example with two people, three private or business workspaces and a shared one:

| Workspace | Alex | Sam |
|---|---|---|
| Alex | owner | no access |
| Business | owner | no access |
| Sam | no access, or editor if Alex helps out | owner |
| Home | owner | owner |

Alex can combine Alex, Business and Home; Sam can combine Sam and Home.

## Decisions

1. **An overlay, not a workspace.** Nothing is copied or written to a source. The view is read
   only; editing opens the booking in its own workspace.
2. **The user picks the sources:** any workspace they are a member of and accounts shared with
   them. Selections are stored per user, can be named and can be the start view.
3. **Rights stay with the source.** Every request checks each source again. Lost access removes
   the source. Shares keep their account scope (ADR-0012).
4. **Transfers are computed per view and never stored.** The same booking is spending in one
   workspace, income in the other and a transfer when both are shown.
5. **Matching across workspaces** needs the opposite amount in the same currency, at most 3 days
   apart, and a second sign: the other side's name or matching text. Each booking pairs once.
   Without the second sign it is only a suggestion and keeps counting until the user confirms.
   Confirmed and rejected pairs are stored per user.
6. **A joint workspace counts fully**, so amounts match the account balance.
7. **Categories merge by name**, currencies convert to one target currency.
8. **No budgets and no rules** in the view. Forecast added later, see ADR-0013.

## First step: moving an account keeps its categories

Today a move clears category, person and contract of every booking.

- Categories are matched by name in the target workspace; missing ones are created there.
- Persons and contracts are still cleared, because they belong to the old workspace.
- Transfers whose other side stays behind must count again as income or spending. The flag does
  not say whether a user or the matcher set it, so the move reports how many it changed.
- A preview shows what will be moved, created and cleared before anything happens.

## Phases

1. Move with categories and preview (web and app).
2. Security review of the whole repository, account shares first; fix confirmed findings.
3. Server: saved selections, combined balances, bookings, contracts, income and expenses.
4. Transfer matching across sources with suggestions.
5. Web and app: entry in the switcher, source picker, source mark on each booking.
6. Demo parity (ADR-0001), docs and changelog.

## Tests

- No source without access appears; access removed between two requests takes effect at once.
- A shared account never brings in the rest of its workspace.
- The sum of a view equals its sources minus the matched transfers; single workspaces do not change.
- Equal amounts without a second sign are not netted out.
- SQLite and PostgreSQL parity for all new queries.

## Naming

- The entry is called "Total" (German "Gesamt"), or the name the user gives it.
