# Omerta Security & Privacy Model

Omerta is designed from first principles for homelab self-hosting of sensitive financial records. Security and privacy are enforced in code as architectural invariants.

## 1. Strictly Read-Only Banking (AIS Only)

- Omerta implements **Account Information Services (AIS)** exclusively.
- Payment Initiation Services (PIS), bank transfer APIs, and bank credential/PIN storage do not exist in the codebase.
- Only user-owned connector credentials (e.g., Enable Banking RSA key) and time-limited PSD2 OAuth session references are persisted.

## 2. Encryption at Rest (AES-256-GCM)

- All sensitive connector configurations, OAuth session payloads, and optional raw transaction payloads are encrypted at rest with **AES-256-GCM** using a 32-byte `OMERTA_MASTER_KEY` (loaded from env or `OMERTA_MASTER_KEY_FILE`).
- Each encryption operation uses a fresh 96-bit cryptographic nonce from `crypto/rand` and binds **Associated Authenticated Data (AAD)** (`workspace:<id>:connection:<id>`) so ciphertexts cannot be transplanted across workspaces or connections.
- Secret types implement `SecretString` redaction (`[REDACTED]`) for `fmt`, `slog`, and `encoding/json`.
- API responses never return `encrypted_config`, `password_hash`, `token_hash`, or `iban_hash`.

## 3. Authentication, Sessions & Least Privilege

- **Default Bind:** `127.0.0.1:8080`. Exposing Omerta beyond localhost requires explicit configuration and should sit behind a TLS reverse proxy or WireGuard/Tailscale VPN.
- **Zero Unauthenticated Data Endpoints:** Without a session or token only these answer: `/healthz`, `/readyz`, `/api/v1/auth/status`, sign-in and registration (`/api/v1/auth/login`, `/api/v1/auth/register`, invite-only by default, and with an identity provider `/api/v1/auth/oidc/login` and `callback`), and the rate-limited redemption of single-use secrets: device pairing (`/api/v1/devices/pair`), invites (`/api/v1/invites/lookup`, `accept`, `pair`) and password resets (`/api/v1/auth/password-reset`, `/api/v1/auth/password-reset/redeem`). Demo servers add `/api/v1/auth/demo-login`. None of them returns financial data.
- **Password Hashing:** Local passwords are hashed with **Argon2id** (`m=64 MiB, t=2, p=4`, 16-byte random salt) and verified in constant time.
- **Session Cookies:** Issued with `HttpOnly=true`, `SameSite=Lax`, and configurable `Secure=true` behind HTTPS. Only the SHA-256 hash of session tokens is stored in the database.
- **Scoped API / MCP Tokens:** Tokens are prefixed (`omrt_`), stored exclusively as SHA-256 hashes, limited to the chosen workspaces, revocable immediately, and constrained to explicit scopes. They work only in workspaces their user owns, which is checked on every request, and never reach accounts someone else shares. The critical actions of [ADR-0009](adr/0009-mobile-device-auth-and-elevation.md) are closed to every token, `admin` included.
- **Sign-in Limits:** Per IP, and per user account as a growing delay of at most 30 seconds after 5 failures, never as a lock. IPv6 clients count per /64. Unknown emails take as long as wrong passwords.
- **Single Sign-On** (optional, [ADR-0017](adr/0017-optional-oidc-sign-in.md)): OpenID Connect with PKCE, state and nonce. Users are found by the provider's subject, never by email, and connect it with their password. Unknown identities are refused unless the operator allows them.
- **Password Changes:** End all other sessions. Reset links are single-use, live 24 hours and are stored as SHA-256 hashes.

### Several People on One Server ([ADR-0012](adr/0012-workspace-membership-shares-and-invites.md))

- **Workspaces are the boundary.** Members see the whole workspace with the rights of their role (`owner`, `editor`, `viewer`); nobody else sees anything of it, the instance admin included.
- **Account shares** expose exactly the listed accounts. Only an allowlist of routes accepts them, the store filters by account, and queries without such a filter refuse. Connections, budgets, rules, exports, tokens and MCP stay closed.
- **Combined views** ([ADR-0013](adr/0013-combined-view.md)) hold only a selection. Each request checks every source again, so removed access takes effect at once, and a share brings in only its accounts. Tokens and MCP cannot open them.
- **Invites** are single-use, expire after 7 days and can be revoked. The secret is in the URL fragment and never reaches server or proxy logs.
- **Mail** (optional) carries links and security notices, never financial data, and only over TLS.
- **Limits of this model:** whoever runs the server can read its database and master key, so people sharing a server trust its operator.

### Addresses a User Enters

- Webhooks and FinTS servers may be on the LAN, but link-local and cloud metadata addresses are refused when connecting (after name resolution), and redirects to another server are not followed (`internal/safehttp`). FinTS needs `https`, because the dialog carries the PIN.
- Every id a request stores (category, contract, person, account, security) must belong to the workspace of the route.

## 4. Outbound AI & MCP Privacy Layer

- Every outbound LLM call (`internal/ai`) and MCP response (`internal/mcp`) passes through `internal/privacy`.
- AI is off by default: without a provider in **Settings -> AI & MCP** or `OMERTA_AI_*`, or with the mode `disabled`, Omerta sends no LLM requests at all.
- `balanced` and `full` work with a server in the own network (loopback, private or VPN overlay address), checked on every connection. The built-in cloud providers always get `strict`. For any other address the admin is warned and has to confirm; the confirmation is audited, counts for that address and mode only, and turns the check on connecting off.
- Omerta cannot see whether a server in the own network forwards to a cloud model. Use `strict` with such a gateway.
- In `strict` mode counterparties that may be private persons are withheld or replaced by a pseudonym, and names known from the bookings are replaced in purposes, category names and questions. Limits: merchant names stay readable, and a name Omerta has never seen in a booking stays in a question. The web shows the exact text before a question is sent.
- Ask Omerta sends the question, the category names and the current month, never bookings, balances or results. The model's answer is only a query from a fixed, read-only list.
- Each workspace switches the AI functions on its own; automatic category suggestions are off unless an owner turns them on.
- Provider settings belong to the instance admin and are stored encrypted. The API key is never returned, never sent to a different address than the one it was saved for, and redirects are not followed ([ADR-0014](adr/0014-ai-provider-settings.md)).
- A custom prompt passes the redaction too. `full` mode is refused for the built-in cloud providers.
- In `strict` mode, IBANs, BIC/SWIFT codes, email addresses, phone numbers, street addresses, and 8+ digit account/reference numbers are scrubbed, account IBANs are omitted, and personal names are deterministically pseudonymized (`PERSON_<hash>`).

## 5. Exact Monetary Arithmetic

- Monetary amounts are stored and computed strictly as **`int64` minor units** (e.g., euro cents) paired with normalized **ISO-4217** currency codes.
- Floating-point (`float32`/`float64`) is never used for monetary parsing, storage, contract detection, price-hike deltas, or cashflow forecasting.

## 6. Container, Host & Repository Hygiene

- **Static Binary:** Built with `CGO_ENABLED=0` and pure-Go SQLite (`modernc.org/sqlite`).
- **Hardened Container:** Distroless non-root image (`uid 65532`), `read_only: true`, `no-new-privileges`, `cap_drop: [ALL]`.
- **Secret Scanning:** `.gitleaks.toml` (enforced locally and in CI) blocks accidental commits of IBANs, `OMERTA_MASTER_KEY` values, private keys, or real financial exports.
