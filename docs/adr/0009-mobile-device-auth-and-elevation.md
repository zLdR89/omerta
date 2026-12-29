# ADR-0009: Mobile Device Pairing, Per-Device Tokens, and Biometric Admin Elevation

- **Status:** Accepted
- **Date:** 2026-12-18

## Context

The native mobile app (Plan 11) needs long-lived credentials on a phone. Browser session cookies do not fit native clients, and handing a phone a full `admin` API token would let anyone holding the unlocked device change connections, mint tokens, or delete workspaces. Users must be able to see and revoke every phone, and admin actions from a phone must require a fresh, local proof of presence.

## Decision

1. **Pairing:** a signed-in user (web session, or an already elevated device) creates a pairing offer: a high-entropy QR secret plus an 8-character short code (Crockford base32, `XXXX-XXXX`). Offers live **5 minutes** and are **single use** (code and secret die together). Only hashes are stored. Redemption (`POST /api/v1/devices/pair`) is the only new unauthenticated endpoint and shares the auth rate limiter.
2. **Per-device token:** redemption returns one `omrd_...` bearer token exactly once; only its SHA-256 hash is stored in `devices`. Devices are listed, renamed and revoked in Settings (web + API). A device may always unpair itself; revoking another device is an admin action.
3. **Scopes:** a device acts as its user within the user's workspace role, with the same rights as a browser session of that user (amended 2026-12-18, see below). The device-only write scopes `write:transactions`, `write:rules`, `write:budgets` stay non-grantable to API/MCP tokens. Device tokens are rejected by the MCP server.
4. **Admin elevation:** at pairing the app may register the public half (SPKI, ECDSA P-256 or RSA >= 2048) of a hardware-backed key that requires biometric/device-credential authentication for every use (Secure Enclave / Android Keystore). For a **critical** action the app fetches a one-time challenge (2 min), signs `omerta-elevate:v1:<device_id>:<challenge>` with SHA-256 after biometric confirmation, and receives an **elevation window of 5 minutes**. Critical routes (scope `admin:critical`) return `403 {"error":"elevation_required"}` otherwise. Devices without a registered key can never elevate.
5. **Audit log:** pairing offers, pairings, renames, revocations, elevations, failed elevations, and every state-changing admin request by an elevated device are written to the append-only `audit_events` table (no secrets), visible to the user via `GET /api/v1/audit-events`.
6. **Bank consent from the app:** when an elevated device starts an Enable Banking consent, the OAuth state is bound to that device. The browser callback then redirects to `omerta://enable-banking/callback` without consuming the state, and only the initiating device token can complete it (`POST .../enable-banking/complete`). This keeps the login-CSRF protection that browser callbacks get from the session cookie.
7. **Demo parity (ADR-0001):** the demo seeds one showcase device (no key, so it cannot elevate) and an audit trail; visitor-paired devices survive scheduled demo resets like sessions.

## Consequences

- **Positive:** the app is usable like the web UI; actions that create credentials, move data off the server or destroy it still need the owner's biometrics; every phone is individually revocable and every sensitive step is auditable.
- **Trade-off:** editors gain the device write scopes on the categorize/rules/budget routes (previously `admin`-only) — the same routes now accept editor sessions. The server cannot attest that the key is truly hardware-bound; it relies on the official app creating it that way.

## Amendment (2026-12-18): device rights equal the web session

Read-mostly devices made the app feel crippled: editing a contract, a person or an import needed a
biometric prompt every five minutes. The app itself cannot be opened without biometrics (or the app
PIN as fallback), so the remaining risk is an unlocked app in someone else's hands.

- A paired device now has the rights of its user's browser session (the workspace role still applies:
  editors cannot do owner actions, viewers only read). Ordinary admin actions by devices are audited
  as `admin.action`.
- A fresh elevation is required only for **critical** actions, marked with the internal scope
  `admin:critical` (never grantable to tokens): creating or deleting bank connections, Enable Banking
  apps, keys and consent starts, FinTS connections; creating or revoking API/MCP tokens; exporting or
  restoring a backup; creating a pairing offer and revoking another device; deleting a workspace.
- The app lock is mandatory while a device is paired.

## Amendment (2026-12-28): choice of the app lock, key after pairing

- The app asks whether to use biometrics. There is always a second way: the phone's own code (checked
  by the system) or a 6-digit PIN of the app. The system never offers its code without biometrics, so
  someone who declines biometrics gets the PIN. Changing the lock requires opening it first.
- The biometric key can be added or replaced later with `PUT /api/v1/devices/current/key`. The device
  token is not enough, the user's password is required: a stolen token could otherwise register a key
  of its own and elevate itself. Users without a local password pair the device again.
- Critical actions still need biometrics. Neither the phone's code nor the PIN confirms them.
