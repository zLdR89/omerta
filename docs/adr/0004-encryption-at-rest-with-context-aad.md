# ADR-0004: AES-256-GCM Encryption at Rest with Context-Bound AAD

- **Status:** Accepted
- **Date:** 2026-12-18 (records a decision in effect since v0.1.0)

## Context

Omerta stores high-value secrets: Enable Banking RSA private keys and app credentials, OAuth/session state, FinTS session state, webhook URLs and auth headers, and AI API keys. A leaked database file or backup must not expose them, and an attacker with database write access must not be able to move a ciphertext from one record or workspace to another.

## Decision

1. All secrets are encrypted with **AES-256-GCM** (`internal/crypto.Vault`) using a 32-byte `OMERTA_MASTER_KEY` supplied via environment, never stored in the database.
2. Every ciphertext is bound to its owning record via **associated data** (e.g. `workspace:<id>:connection:<id>`, `workspace:<id>:account:<id>`). Moving records between workspaces re-encrypts with the new AAD.
3. Secret values use a `SecretString` type that redacts itself in `String`, `GoString`, `slog`, and JSON; API responses never return stored secrets (raw API tokens are shown once at mint time, then only their hash is kept).
4. User passwords use **Argon2id**; API/MCP tokens are stored hashed.
5. Workspace JSON backups are **secret-free** by design; restoring requires re-linking connectors.

## Consequences

- **Positive:** Database files and backups are safe to store off-host; ciphertext swapping between tenants fails authentication.
- **Trade-off:** Losing `OMERTA_MASTER_KEY` makes stored credentials unrecoverable (banks must be re-linked). Master-key rotation requires an explicit re-encryption migration (not yet implemented).
