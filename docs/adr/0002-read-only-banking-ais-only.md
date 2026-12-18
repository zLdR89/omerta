# ADR-0002: Read-Only Banking (AIS Only)

- **Status:** Accepted
- **Date:** 2026-12-18 (records a decision in effect since v0.1.0)

## Context

Omerta aggregates bank data for personal finance analysis. Payment initiation (PSD2 PIS, FinTS transfer segments) would turn a compromised instance, a malicious AI agent, or a bug into a direct financial loss, and would require far stricter regulatory, SCA, and audit handling than a self-hosted homelab tool can offer.

## Decision

1. Omerta implements **account information only**: PSD2 AIS via Enable Banking, read-only FinTS 3.0/HBCI (balances, MT940 statements), and file importers (CSV, Finanzguru `.xlsx`, portfolio CSV).
2. No code path may initiate payments, standing orders, or any other write operation at a bank. FinTS segments for transfers are never implemented.
3. Bank passwords and PINs are **never persisted**. FinTS PINs/TANs are requested interactively per session; Enable Banking uses OAuth consents with expiry tracking (90/180 days).
4. Raw IBANs from providers are masked for display and HMAC-hashed for matching (`crypto.HashIBAN`) before storage.

## Consequences

- **Positive:** The worst case of a compromise is data disclosure, not money movement. API, MCP, and AI integrations can be reasoned about as read-only.
- **Trade-off:** Users cannot pay bills or move money from Omerta; feature requests for payments are out of scope by design.
