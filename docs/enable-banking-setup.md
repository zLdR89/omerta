# Enable Banking Setup (EU PSD2 Read-Only AIS)

Omerta integrates with European banks via **Enable Banking** in strictly **read-only Account Information Services (AIS)** mode. Omerta never initiates payments (no PIS) and never stores bank passwords or PINs.

## 1. Create an Enable Banking Personal Application

1. Sign in to the [Enable Banking Control Panel](https://enablebanking.com/cp/) (free personal tier available).
2. Create a new **Production** (or Sandbox) application under **API Applications**.
3. Configure a redirect URL pointing to your Omerta instance:
   - **Browser OAuth callback (recommended for LXC / Docker behind HTTPS reverse proxy):** `https://<your-omerta-host>/api/v1/connections/enable-banking/callback`
   - **CLI testing only:** `http://127.0.0.1:8080/callback` (you copy the `code` query parameter from the browser address bar after consenting).
4. Set up the RSA key pair (either let Enable Banking generate it in the browser and save the `.pem` private key with `chmod 600`, **or** generate a 4096-bit RSA key + self-signed X.509 certificate in PEM format via `openssl req -new -x509 -days 365 ...` and paste the `-----BEGIN CERTIFICATE-----` PEM under **Provide Key**).
5. For **Production** on the free personal tier, click **Activate by linking accounts** (Restricted / Personal Mode) — **do not** click *Request activation* (which is for commercial contracts). Whitelist your own bank accounts there so your Production app transitions to active.
6. Note your **Application ID** (UUID used as the JWT `kid`).

## 2. Option A — Browser OAuth2 Callback Flow (Recommended for LXC / Docker)

When Omerta is reachable over your LAN or WireGuard/Tailscale VPN via an HTTPS reverse proxy (with `OMERTA_COOKIE_SECURE=true` set in `/etc/omerta/omerta.env`), you can link banks directly through your browser without manually copying OAuth codes.

> **Security Invariants:**
> - Always operates in strictly read-only AIS mode (`balances: true`, `transactions: true`).
> - Your `app_id`, `private_key_pem`, and resulting `session_id` are encrypted at rest with **AES-256-GCM** (AAD-bound to workspace & connection).
> - Each OAuth `state` is single-use, expires after 15 minutes, and the callback endpoint requires an active `HttpOnly` Omerta session cookie with workspace `admin` permissions to prevent login-CSRF.
> - The callback confirmation page never renders raw IBANs, private keys, or session tokens.

### Step 1 — Log in to Omerta in the Same Browser

Ensure you have an active `omerta_session` cookie (via `POST /api/v1/auth/login`) in the browser that will complete bank SCA.

### Step 2 — Start Read-Only AIS Authorization

```bash
curl -s -b cookies.txt \
  -X POST "https://<your-omerta-host>/api/v1/workspaces/<WORKSPACE_ID>/connections/enable-banking/authorize" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "My Primary Bank",
    "app_id": "your-application-id",
    "private_key_pem": "<PEM_CONTENTS>",
    "aspsp_name": "ING",
    "country": "DE",
    "psu_type": "personal",
    "redirect_url": "https://<your-omerta-host>/api/v1/connections/enable-banking/callback"
  }'
```

Omerta creates a `pending` connection, stores the encrypted credentials, and returns:

```json
{
  "connection_id": "<CONNECTION_ID>",
  "authorization_url": "https://...",
  "state": "<SINGLE_USE_STATE>"
}
```

### Step 3 — Complete Bank Consent in Your Browser

Open `authorization_url` in your authenticated browser and approve read-only access with your bank. Your bank redirects back to:

```text
https://<your-omerta-host>/api/v1/connections/enable-banking/callback?code=...&state=...
```

Omerta validates your session cookie and single-use `state`, exchanges `code` for an AIS session, encrypts and activates the connection, triggers an initial read-only sync, and displays a clean HTML confirmation page.

## 3. Option B — Verify Connectivity with the CLI Spike Command

Never commit `.pem` files or real IBANs into git. Run the built-in CLI verification command locally for headless testing:

### Step A — Verify JWT Auth & List Supported Banks

```bash
omerta connector test enable-banking \
  --app-id "your-application-id" \
  --key /secure/path/enable-banking.pem \
  --country DE
```

### Step B — Generate a Read-Only AIS Consent URL

Replace `--aspsp` with the exact bank name returned in Step A (e.g., `ING`, `C24 Bank`, `Trade Republic`, `Revolut`, `AirPlus`). Use `--psu-type business` for business accounts (such as Revolut Business).

```bash
omerta connector test enable-banking \
  --app-id "your-application-id" \
  --key /secure/path/enable-banking.pem \
  --country DE \
  --aspsp "ING" \
  --psu-type personal \
  --redirect-url "http://127.0.0.1:8080/callback"
```

Open the printed URL in your browser and complete Strong Customer Authentication (SCA) with your bank.

### Step C — Exchange OAuth `code` & Verify Masked Sync

After consenting, your browser redirects to `http://127.0.0.1:8080/callback?code=...&state=...`. Copy the `code` value and run:

```bash
omerta connector test enable-banking \
  --app-id "your-application-id" \
  --key /secure/path/enable-banking.pem \
  --code "<OAUTH_CALLBACK_CODE>"
```

The CLI exchanges the code for an AIS `session_id`, fetches balances and the last 30 days of transactions, and prints **masked IBANs only** (e.g., `DE89 **** **** **** 3000`) with exact formatted balances.

## 4. Persist a CLI-Verified Connection Encrypted in Omerta

Once verified, create the connection via the REST API (the `config` JSON is encrypted with AES-256-GCM using `OMERTA_MASTER_KEY` and is never returned by any endpoint):

```bash
curl -s -b cookies.txt -X POST "http://127.0.0.1:8080/api/v1/workspaces/<WORKSPACE_ID>/connections" \
  -H "Content-Type: application/json" \
  -d '{
    "provider": "enable_banking",
    "name": "My Primary Bank",
    "config": {
      "app_id": "your-application-id",
      "private_key_pem": "<PEM_CONTENTS>",
      "session_id": "<SESSION_ID>"
    }
  }'
```

Trigger an immediate sync:

```bash
curl -s -b cookies.txt \
  -X POST "http://127.0.0.1:8080/api/v1/workspaces/<WORKSPACE_ID>/connections/<CONNECTION_ID>/sync"
```

## 5. PSD2 Consent Expiry & Renewal

EU PSD2 AIS consents expire periodically (typically 90 or 180 days depending on the bank). Omerta stores `consent_expires_at` on every connection and automatically transitions expired connections to `status: "expired"` when a session expires. Re-run the OAuth consent flow to obtain a fresh `session_id` without losing historical transactions (deduplication via `dedup_hash` guarantees seamless continuity).
