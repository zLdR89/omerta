---
status: in_progress
---

# Plan 20: Automatic categories

## Goal

New bookings get their category without work. Everything but the last step works without AI, and
AI may run on a local model. AI never calculates: balances, forecasts and budgets stay plain code.

## Order for a booking

1. Category of the source file, if it has one
2. Rules of the workspace
3. What earlier bookings say about the merchant
4. The category of the brand catalog, for money spent there
5. AI suggestions a person confirms, only for what is left

## Decisions

- **The memory is derived, not stored.** `transactions.category_source` says who set a category
  (`user`, `import`, `rule`, `merchant`). The merchant's category is the most frequent choice of a
  user, else of an import; the latest wins among equals. Backup and account moves need nothing extra.
- Only derived categories are ever changed again. A category the user removed stays removed.
- Payment services without a merchant name ("PayPal") teach nothing. Money in and out are separate.
- A choice made through an account share does not reach other accounts of the workspace.
- Finanzguru names without a clear counterpart stay uncategorized instead of being guessed.
- **AI starts with suggestions per merchant** that a person confirms. In a first comparison on common
  merchants small models agreed with each other in about 60 % of the cases at most, while calling
  themselves sure most of the time. The confidence is therefore no filter.

## Steps

- [x] Finanzguru categories, also for bookings that exist already
- [x] Memory per merchant after every sync, import and category change
- [x] Categories in the brand catalog
- [x] Measure the hit rate of local models against known categories
- [x] Suggestions per merchant, most frequent first (web)
- [x] The same list in the app
- Dropped: automatic AI categories after a sync, the hit rate is too low
- [x] Clean merchant names (rules in `internal/merchants/display.go`)
- [ ] Check detected contracts

## Measured hit rates

Against imported categories of one real workspace (aggregates only). The imported category counts
as the truth, although some of it is coarse.

| Source | Answered | Right |
|---|---|---|
| Brand catalog | 47 merchants | 46 |
| OpenStreetMap name suggestion index, merchants the catalog lacks | 22 merchants | 19, but only 80 of their 200 bookings |
| Qwen 3.5 4B, 80 merchants the catalog lacks | 61 | 38 |
| Gemma 4 E2B, same merchants | 71 | 30 |
| Qwen 3.5 9B, same merchants (5 requests failed) | 46 | 34 |

- The OpenStreetMap list is not used: it adds little and confuses brands with infrastructure.
- Models see the name and the direction only. Their own confidence does not separate right from wrong.
- Two models agreeing are right in 64 to 76 % of the cases, not enough to skip the confirmation.
