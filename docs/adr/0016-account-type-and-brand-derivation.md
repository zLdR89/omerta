# ADR-0016: Account Types and Card Brands Are Derived in One Place

- **Status:** Accepted
- **Date:** 2026-12-28 (records decisions in effect since v0.5.0)

## Context

Banks and import files name account types differently or not at all. Rules per provider would drift apart and break the grouping, wealth and forecast that rest on the type.

## Decision

1. Every connector and importer uses `banks.ClassifyAccount`. Order: wallet provider, specific reported type, masked card number, savings product, checking.
2. Accounts that share an IBAN in several currencies are not savings.
3. A type set through the API is locked (`accounts.account_type_locked`) and survives every sync.
4. Card brands come from the product name and the merchant catalog (`banks.CardBrand`), without rules per provider. New banks and brands need only an entry in `internal/merchants/catalog.json`.
5. A person derived for a contract (its payer) is used for filters and never stored.

## Consequences

- **Positive:** One tested function; existing accounts improve on the next start.
- **Trade-off:** A wrong guess has to be corrected once by the user.
