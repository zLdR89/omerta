# ADR-0007: AI & MCP Access — Read-Only Scoped Tokens and Mandatory PII Redaction

- **Status:** Accepted
- **Date:** 2026-12-18 (records a decision in effect since v0.1.0)

## Context

Omerta exposes financial data to AI agents (built-in MCP server) and can call external LLMs (OpenAI-compatible `/v1`, local Ollama). LLM providers are third parties, and agents can be prompt-injected. Financial records contain IBANs, names, addresses, and account numbers.

## Decision

1. MCP and AI clients authenticate with **scoped tokens** (`read:accounts`, `read:transactions`, `read:analytics`, `read:contracts`, `read:rules`, `read:connections`, `read:*`), bound to one or more explicit workspaces. Read-only tokens can never reach connector secrets or `admin` routes.
2. The MCP server exposes **read-only tools only** (accounts, transactions, summaries, contracts, price increases, forecasts, budgets, portfolio, workspaces).
3. All outbound AI payloads pass through `internal/privacy` redaction with modes `disabled` (default: no outbound AI at all), `strict` (default when enabled; recommended for cloud providers), `balanced`, and `full` (only for trusted local models). Redaction removes IBANs, BICs, emails, phone numbers, long digit sequences, and street addresses while keeping merchant signals.
4. No code path may bypass redaction silently; unknown modes are rejected at startup.

## Consequences

- **Positive:** Users can connect AI assistants without handing over credentials or raw PII; the blast radius of a leaked MCP token is bounded to read access in named workspaces.
- **Trade-off:** Redaction reduces AI categorization accuracy for some counterparties; agents cannot perform write actions (e.g. creating rules) via MCP.
