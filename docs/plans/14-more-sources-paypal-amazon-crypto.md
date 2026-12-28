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

## 4. Articles behind an Amazon booking (after v1.0, automatic only)

Goal: an "Amazon −84.97 €" booking shows the purchased articles without the person having to do
anything each time.

**Decided 2026-12-28:** no import of order files. A file import was built and removed before any
release: requesting and uploading a file again and again is not a solution.

**Sources looked at**
- Amazon has no order API for customers.
- Order confirmation mails: reported to leave out article names since mid-2026, so reading a
  mailbox does not help.
- Reading the order page inside the person's own signed-in session. This is what comparable open
  source projects do. Two candidates: a browser extension that sends new orders to Omerta in the
  background, or the session inside the native app, like the Amazon Visa portal (section 3).
- Signing in from the server with a stored Amazon password: ruled out
  ([ADR-0002](../adr/0002-read-only-banking-ais-only.md)).

**First step:** try on a real amazon.de account whether the order page gives article, amount and
shipment reliably, how long a session lasts, and what Amazon's terms say about it. Only then build.

**Rules that stay:** link only when exactly one booking fits, otherwise suggest; articles are
encrypted and never reach API tokens, MCP, the AI or account shares.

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
5. Articles behind an Amazon booking: check of the automatic way, see section 4.
6. Booking splits.
7. Read-only crypto exchanges.
