# Architecture Decision Records (ADRs)

Concise records of binding architectural decisions in the Omerta repository.
Every contributor and AI coding agent must respect active ADRs alongside [AGENTS.md](../../AGENTS.md).

| ID | Title | Status | Date |
|----|-------|--------|------|
| [ADR-0001](./0001-deterministic-demo-parity.md) | Deterministic Demo Mode Parity & Isolation | Accepted | 2026-12-17 |
| [ADR-0002](./0002-read-only-banking-ais-only.md) | Read-Only Banking (AIS Only) | Accepted | 2026-12-18 |
| [ADR-0003](./0003-integer-money-and-quantities.md) | Integer Minor Units for Money, Micros for Quantities and Rates | Accepted | 2026-12-18 |
| [ADR-0004](./0004-encryption-at-rest-with-context-aad.md) | AES-256-GCM Encryption at Rest with Context-Bound AAD | Accepted | 2026-12-18 |
| [ADR-0005](./0005-single-static-binary-embedded-web-ui.md) | Single Static Go Binary with Embedded Web UI | Accepted | 2026-12-18 |
| [ADR-0006](./0006-sqlite-postgresql-parity.md) | SQLite (WAL) Default with PostgreSQL Parity | Accepted | 2026-12-18 |
| [ADR-0007](./0007-ai-and-mcp-least-privilege-pii-redaction.md) | AI & MCP Access — Read-Only Scoped Tokens and Mandatory PII Redaction | Accepted | 2026-12-18 |
| [ADR-0008](./0008-connector-abstraction-and-dedup.md) | Provider-Agnostic Connector Interface with Deterministic Deduplication | Accepted | 2026-12-18 |
| [ADR-0009](./0009-mobile-device-auth-and-elevation.md) | Mobile Device Pairing, Per-Device Tokens, and Biometric Admin Elevation | Accepted | 2026-12-18 |
| [ADR-0010](./0010-linked-accounts-and-duplicate-bookings.md) | Linked Accounts and Duplicate Bookings Across Sources | Accepted | 2026-12-19 |
| [ADR-0011](./0011-optional-portal-sync-sidecar.md) | Optional Portal-Sync Sidecar for Non-PSD2 Card Issuers | Accepted | 2026-12-20 |
| [ADR-0012](./0012-workspace-membership-shares-and-invites.md) | Workspace Membership, Account Shares and Invites | Accepted | 2026-12-22 |
| [ADR-0013](./0013-combined-view.md) | Combined View Across Workspaces | Accepted | 2026-12-22 |
| [ADR-0014](./0014-ai-provider-settings.md) | Instance-Wide AI Provider Settings | Accepted | 2026-12-23 |
| [ADR-0015](./0015-amount-and-booking-display.md) | How Amounts and Bookings Are Displayed | Accepted | 2026-12-28 |
| [ADR-0016](./0016-account-type-and-brand-derivation.md) | Account Types and Card Brands Are Derived in One Place | Accepted | 2026-12-28 |
| [ADR-0017](./0017-optional-oidc-sign-in.md) | Optional Sign-In With an Identity Provider (OIDC) | Accepted | 2026-12-28 |

ADRs 0002–0008 record decisions that were already in effect since `v0.1.0`; they were written down retroactively before the public launch.
