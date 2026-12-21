# ADR-0010: Linked Accounts and Duplicate Bookings Across Sources

- **Status:** Accepted
- **Date:** 2026-12-19
- **Amends:** ADR-0008 (connector dedup)

## Context

One real bank account often reaches Omerta through several sources: a historical Finanzguru
or CSV import next to the live bank connection, several imports taken at different times
with overlapping periods, or a bank that hands out new account IDs with every renewed
consent. Before this decision every source created its own account, a second import of the
same export duplicated every booking, and the manual merge moved rows into the live
account and deleted the source. Removing the bank connection then deleted the imported
history as well (accounts cascade with their connection).

## Decision

1. **Link, never move.** An account that is the same real account as another points at its
   primary via `accounts.linked_account_id`. Listings show only the primary; its bookings
   include those of its linked sources (`account_id` is presented as the primary). Rows stay
   with their source, so deleting a connection cannot take another source's history along;
   foreign keys reset the link and the duplicate marks, and the remaining source stands
   alone again.
2. **Automatic linking** joins accounts of one workspace with the same IBAN hash and
   currency. The live account is primary (the most recently refreshed one if there are
   several), otherwise the oldest. Currency pockets sharing an IBAN are not linked but
   grouped for display (`currency_parent_id`). A link the user splits
   (`POST .../accounts/{id}/unlink`) is locked and never re-linked or suggested again.
   Manual linking (`POST .../accounts/merge`, kept for compatibility) covers accounts without
   an IBAN.
3. **Account identity across consents:** when a live connection reports a new account ID,
   an account of that connection with the same IBAN and currency whose old ID is no longer
   reported takes the new ID.
4. **Import identity:** imports of one kind reuse one import connection per workspace, so
   the same account label or IBAN finds the same account again. Equal bookings within one
   delivery (two identical coffees on one day) get an occurrence counter in their dedup
   hash; the first keeps the plain hash so earlier imports still match.
5. **Duplicate matching.** Every row carries `batch_id` (the live connection, or one import
   run). Within a primary and its sources, batches are processed by authority (live first,
   then imports by age). A row of a later batch matches at most one earlier row and every
   earlier row absorbs at most one row per later batch: same currency and amount, booking
   dates at most 3 days apart, similar text as tie-breaker (missing text never argues
   against a match). Matched rows get `duplicate_of` and are hidden from listings, totals
   and analytics. Same amount within a day but clearly different text marks a
   `suspect`, which stays visible until the user confirms (`confirmed`, hidden) or keeps it
   (`kept`, never matched again) via `POST .../transactions/{id}/duplicate`. User decisions
   are never recomputed; automatic marks are recomputed after every sync, import, link
   change and at start-up. Classification of a hidden copy moves to the visible booking
   when that one has none.
6. **Demo parity (ADR-0001):** the demo's historical import is linked at seed time (5 hidden
   duplicates) and the business account has an empty currency pocket.

## Consequences

- Repeated, overlapping and late imports converge to one set of bookings without user work;
  only genuine doubts surface as suspects.
- Nothing is deleted: hidden duplicates are listable (`?duplicates=only`) and restorable,
  links can be split.
- Backups export the user-visible view (primary accounts, visible bookings).
- Two different payments of the same amount within three days whose texts look alike (or
  lack text) can be paired across sources; clearly different texts are never hidden
  automatically, only flagged when the dates are at most a day apart.
