# ADR-0008: Provider-Agnostic Connector Interface with Deterministic Deduplication

- **Status:** Accepted
- **Date:** 2026-12-18 (records a decision in effect since v0.1.0)

## Context

Bank data arrives from heterogeneous sources (Enable Banking PSD2, FinTS MT940, CSV dialects, Finanzguru exports, brokerage CSVs), often overlapping in time (historical import + live sync). Core logic must not depend on any provider's payload format, and repeated syncs must be idempotent.

## Decision

1. Live providers implement `connector.Connector` (`Provider()`, `Sync(ctx, cfgJSON, since)`) and return provider-agnostic `AccountSnapshot`/`TransactionSnapshot` values in minor units. Importers produce the same snapshots.
2. A single ingestion path (`SyncService`) persists snapshots, applies rules, and writes a sync audit log for both live syncs and file imports.
3. Every transaction gets a deterministic, account-scoped SHA-256 `dedup_hash` (`connector.ComputeDedupHash`); inserts are idempotent on that hash. Accounts from different sources are matched via HMAC IBAN hashes (account merge suggestions).
4. Provider configs (keys, consents, session state) are stored encrypted per ADR-0004 and decrypted only inside the sync worker.

## Consequences

- **Positive:** New banks or file formats are added without touching domain, analytics, API, or UI code; re-running imports or syncs never duplicates data.
- **Trade-off:** Provider-specific metadata not mapped to snapshots is discarded; dedup quality depends on stable provider fields (booking date, amount, reference).
