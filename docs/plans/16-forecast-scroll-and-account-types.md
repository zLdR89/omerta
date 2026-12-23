# Plan 16: Forecast scrolling and account types

- [x] App: booking list anchored at today again; scrolling up loads forecast months (up to 12). A row
      above "today" always leads there, also when the rest of the month has nothing due.
- [x] Account type derived in one place (`banks.ClassifyAccount`) for all connectors and imports, and
      once on start for existing accounts. Order: wallet provider, specific reported type, masked card
      number, savings product, checking. Accounts sharing an IBAN in several currencies are not savings.
- [x] Migration 0017 `accounts.account_type_locked`: a type set through the API survives syncs.
- [x] Card brand (`banks.CardBrand`) derived from the product name and the merchant catalog; no
      provider-specific rules. Logo order: card brand, bank logo from the provider, catalog logo.
- [x] Contracts without a person count for their payer when a person is selected
      (`intel.ContractsOfPerson`); the derived person is never stored.
- [x] App: compact booking list header that folds away on scroll; quick filters in the filter sheet.
- [x] App: slim pinned bar on all main pages; Analytics wealth card links to the depot; filter dot means "filter on".
- New banks and card brands only need an entry in `internal/merchants/catalog.json`.
