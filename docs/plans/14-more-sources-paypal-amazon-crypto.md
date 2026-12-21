---
status: in_progress
---

# Plan 14: More sources: PayPal, Amazon Visa, Amazon orders, crypto exchanges

Each part ships on its own, with demo parity ([ADR-0001](../adr/0001-deterministic-demo-parity.md)),
read-only / zero-stored-bank-passwords ([ADR-0002](../adr/0002-read-only-banking-ais-only.md)),
single static Go binary ([ADR-0005](../adr/0005-single-static-binary-embedded-web-ui.md)),
SQLite/PostgreSQL parity ([ADR-0006](../adr/0006-sqlite-postgresql-parity.md)), and
non-destructive linked accounts ([ADR-0010](../adr/0010-linked-accounts-and-duplicate-bookings.md)).

## 1. PayPal (shipped via Enable Banking) ✅

Goal: PayPal bookings arrive automatically and link with earlier PayPal imports without an IBAN.

**Completed:**
- **Enable Banking (`LU`) coverage confirmed:** PayPal Europe is listed under Luxembourg (`LU`)
  and connects through the standard PSD2 OAuth flow on both Web and Mobile.
- **Non-IBAN `identity_hash` & ADR-0010 auto-linking (migration `0015_account_identity_hash.sql`):**
  - Enable Banking client & connector parse `account_id.other.identification` (e-mail / generic ID)
    and `identification_hash` / `identification_hashes`, preserving them across session refreshes.
  - Keyed HMAC-SHA256 `Vault.HashIdentity` hashes e-mail / non-IBAN identities (`accounts.identity_hash`,
    never exposed in JSON responses or backups).
  - CSV and Finanzguru `.xlsx` importers extract e-mail identities from account labels or IBAN columns;
    startup backfill (`BackfillAccountIdentities`) upgrades existing PayPal accounts automatically
    before `RefreshAllLinks`.
  - Consent renewals rotating Enable Banking account UIDs adopt the existing PayPal account via
    `AdoptAccountByIdentity`.
  - `AutoLinkAccounts` ([ADR-0010](../adr/0010-linked-accounts-and-duplicate-bookings.md)) links
    non-IBAN accounts sharing `identity_hash + currency` automatically; `ListAccountMergeSuggestions`
    also emits a `paypal_provider` fallback suggestion when one unmatched PayPal import and one live
    PayPal account exist in the same currency.

**Not needed / optional later:**
- A dedicated PayPal REST Transaction Search connector (`/v1/reporting/transactions`, business accounts
  only) is no longer needed because Enable Banking covers EU personal & business PayPal accounts.
- Optional fallback if ever requested: a PayPal CSV ("Activity download") importer reusing the same
  `identity_hash` linking rules.

## 2. Mobile account onboarding & cross-workspace Enable Banking reuse ✅

Goal: Connecting new bank accounts (Enable Banking & FinTS) and organizing them across workspaces
and persons works completely from the Flutter mobile app.

**Completed:**
- Mobile `ConnectionsScreen` supports the full Enable Banking country list (including `LU` for PayPal),
  `psu_type` (`personal` / `business`, defaulting to workspace kind), and in-app Enable Banking app
  setup (RSA keypair generation, copyable callback URL & X.509 certificate, App UUID save).
- Desktop `WorkspacesPersonsTab` and Mobile `WorkspacesScreen` + Dashboard account sheet support
  changing both **workspace** and **person** for every account.
- **Cross-workspace Enable Banking app reuse & startup recovery:** Existing Enable Banking `app_id`
  + `private_key_pem` credentials are automatically recovered on startup into `enable_banking_apps`
  and reusable across every workspace the user belongs to on both Web and Mobile.

## 3. Amazon Visa (Openbank Pay / formerly Zinia) ✅

**Why standard Open Banking does not work (verified):**
- Enable Banking's "Openbank" ASPSP targets **Openbank S.A. retail banking (`openbank.de`/`openbank.es`)**
  only. The German **Amazon Visa** runs on a completely separate platform: **Openbank Pay by Santander**
  (formerly *Zinia*, portal `kunden.openbankpay.com/amazon/login`).
- There is **no FinTS/HBCI** and **no PSD2 XS2A** interface (co-branded credit card without a payment
  account). Commercial apps (Finanzguru, Outbank, Banking4, WISO Mein Geld) and OSS tools
  (`hibiscus.syncNorthTommy`, `GiroCrab`) all read directly from `kunden.openbankpay.com`.
- The portal is protected by **AWS WAF**; plain Go `net/http` requests are blocked without a real
  browser session. Bundling Playwright/Chromium (~500 MB) into the Go server binary violates
  [ADR-0005](../adr/0005-single-static-binary-embedded-web-ui.md).

**Shipped architecture (Mobile In-App WebView + Browser Capture Companion + Slim Go JSON Ingest):**
1. **Server JSON Ingest Endpoint (`POST /api/v1/workspaces/{workspaceId}/imports/openbankpay-json`):**
   - Pure-Go schema-agnostic parser in `internal/connector/importer/openbankpay.go` converting portal
     JSON captures into `connector.SyncResult` using strictly `int64` minor units (zero floats,
     ignoring historical `composeData` balances, distinguishing `AUTHORIZED` pending vs `LIQUIDATED`
     booked rows, skipping declined/cancelled rows, masking card PAN to last-4 `identity_hash`,
     preserving confirmed balance on transaction-only syncs, failing loudly with `422 portal_schema_changed`).
   - Dedicated live `openbankpay` connection with SyncRun audit history, `SyncService.IngestResult`
     deduplication, ADR-0010 linking, `amazon_visa_provider` merge suggestion for historical imports,
     and internal-transfer pairing with the monthly bank direct debit.
   - Demo parity: synthetic fixture `docs/demo/sample-openbankpay.json` + unit/API/demo tests.
2. **Flutter Mobile In-App WebView Sync + Flutter Web Fallback:**
   - Marked explicitly as *Experimental (Portal Sync)* in Mobile `ConnectionsScreen`.
   - On Android/iOS: opens a native `webview_flutter` session on `kunden.openbankpay.com/amazon/login`
     with a read-only `fetch`/`XMLHttpRequest` bridge (scrubbing any token/password/secret keys) and
     1-tap **Sync to Omerta** — zero passwords or 2FA codes stored ([ADR-0002](../adr/0002-read-only-banking-ais-only.md)).
   - On Flutter Web (`/m/`): sheet with portal link, read-only browser capture snippet, JSON paste,
     and `.json` file picker.
3. **Desktop Web Companion (`ConnectionsTab` + `ImportMergePage`):**
   - Guided 3-step `OpenbankPayCard` with portal link, copyable read-only browser capture snippet
     (floating Copy/Download bar inside `kunden.openbankpay.com`), JSON paste, and `.json` file upload.

**Optional later:**
- Monthly Openbank Pay PDF statement importer (*Meine Karte → Kartenabrechnungen*) as an offline fallback.

## 4. Amazon order matching (nice to have)

Goal: An "Amazon −84,97 €" booking shows the purchased items behind it and can later be split by
category.

**Sources (support both — Amazon has no official consumer order API):**
1. **Amazon Privacy Central ("Request your data" GDPR export):** `Retail.OrderHistory.*.csv`
   (order ID, date, item title, quantity, unit price, shipment total, currency, refunds). Official
   and complete; best for initial historical backfill (takes hours to days).
2. **Open-source browser-extension export** (*Order History Exporter for Amazon* / *Amazon Order
   History Reporter*, Chrome/Firefox): runs locally on `amazon.de`, exports CSV/JSON immediately
   including **actual per-shipment charge amounts** — ideal for ongoing weekly/monthly sync.
- No scraping and no Amazon login inside Omerta; the user uploads the file. Store item titles
  encrypted at rest (personal data).

**Model**
- `orders` (`id`, `workspace_id`, `source`, `external_order_id`, `order_date`, `total_minor`, `currency`).
- `order_items` (`id`, `order_id`, `title_encrypted`, `quantity`, `amount_minor`, `category_suggestion`).
- `transactions.order_id` (nullable link).

**Matching**
- Match one booking to one order or one shipment (Amazon frequently charges per shipment or combines
  shipments, and gift-card/points redemptions can adjust the billed amount): same amount (or shipment
  sum), booking date 0 to 10 days after order/shipment date, and an Amazon merchant.
- Refunds match negative rows.
- Ambiguous matches are suggestions only, never auto-linked.

**Phased UI (decoupled from booking splits):**
- **Phase A (no splits required):** Booking detail view shows linked order items immediately.
- **Phase B (after booking splits):** "Split by items" creates per-category transaction splits.

## 5. Crypto exchanges (plan only)

Goal: Balances and trades of crypto exchanges appear in the depot.

**Access.** Read-only API keys only.
- Kraken: "Query Funds" + "Query Ledger" permissions.
- Coinbase: Advanced Trade API key with view permission.
- Bitpanda: API key with read scope.
- Keys are stored encrypted. The connector rejects keys that can trade or withdraw, where
  the exchange lets us check.

**Model**
- Holdings use the existing securities/holdings tables (asset class `crypto`, symbol, quantity
  as `int64` with the asset's precision, [ADR-0003](../adr/0003-integer-money-and-quantities.md)).
- Prices come from the exchange's public ticker, in EUR.
- Fiat deposits and withdrawals become bookings of an exchange cash account, so they link
  as internal transfers with the bank account.

**Open questions**
- Tax-lot tracking is out of scope.
- Should staking rewards be income bookings?

## Order

1. ~~PayPal via Enable Banking (`LU`) + non-IBAN `identity_hash` & ADR-0010 linking~~ ✅
2. ~~Desktop & Mobile account assignment (workspace + person) + Mobile Enable Banking setup~~ ✅
3. ~~Cross-workspace Enable Banking app reuse & startup recovery (Web + Mobile)~~ ✅
4. ~~Amazon Visa (Openbank Pay) — server JSON ingest + Flutter In-App WebView + Desktop/Web capture sync~~ ✅
5. Amazon order matching Phase A (GDPR + browser-extension CSV, item display without splits).
6. Booking splits + Amazon order matching Phase B ("Split by items").
7. Read-only crypto exchanges.
