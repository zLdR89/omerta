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
- **Zero Unauthenticated Data Endpoints:** Only `/healthz`, `/readyz`, `/api/v1/auth/register`, and `/api/v1/auth/login` accept unauthenticated traffic.
- **Password Hashing:** Local passwords are hashed with **Argon2id** (`m=64 MiB, t=2, p=4`, 16-byte random salt) and verified in constant time.
- **Session Cookies:** Issued with `HttpOnly=true`, `SameSite=Lax`, and configurable `Secure=true` behind HTTPS. Only the SHA-256 hash of session tokens is stored in the database.
- **Scoped API / MCP Tokens:** Tokens are prefixed (`omrt_`), stored exclusively as SHA-256 hashes, pinned to a single `workspace_id`, revocable immediately, and constrained to explicit scopes (`read:*`, `sync:trigger`, `admin`).

## 4. Outbound AI & MCP Privacy Layer

- Every outbound LLM call (`internal/ai`) and MCP response (`internal/mcp`) passes through `internal/privacy`.
- When `OMERTA_AI_PII_MODE=disabled` (default), Omerta refuses all outbound LLM requests with zero network traffic.
- In `strict` mode, IBANs, BIC/SWIFT codes, email addresses, phone numbers, street addresses, and 8+ digit account/reference numbers are scrubbed, account IBANs are omitted, and personal names are deterministically pseudonymized (`PERSON_<hash>`).

## 5. Exact Monetary Arithmetic

- Monetary amounts are stored and computed strictly as **`int64` minor units** (e.g., euro cents) paired with normalized **ISO-4217** currency codes.
- Floating-point (`float32`/`float64`) is never used for monetary parsing, storage, contract detection, price-hike deltas, or cashflow forecasting.

## 6. Container, Host & Repository Hygiene

- **Static Binary:** Built with `CGO_ENABLED=0` and pure-Go SQLite (`modernc.org/sqlite`).
- **Hardened Container:** Distroless non-root image (`uid 65532`), `read_only: true`, `no-new-privileges`, `cap_drop: [ALL]`.
- **Secret Scanning:** `.gitleaks.toml` (enforced locally and in CI) blocks accidental commits of IBANs, `OMERTA_MASTER_KEY` values, private keys, or real financial exports.
