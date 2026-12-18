# Phase 0 & Phase 1 (Core MVP) Implementation Plan

> Reference: `docs/plans/00-architecture-and-roadmap.md`, `AGENTS.md`, `SECURITY.md`

## Objective

Deliver a production-quality, verified **Phase 0 + Phase 1 Core MVP** of Omerta as a single static Go binary (`CGO_ENABLED=0`) supporting SQLite (WAL) and PostgreSQL, AES-256-GCM secret encryption, Argon2id + scoped token auth, modular read-only banking connectors (`enable_banking` AIS + `finanzguru_xlsx` + generic `csv`), deterministic rules + contract/price-hike detection, PII-redacted AI integration, OpenAPI 3.1 REST API, built-in read-only MCP server, container/LXC packaging, and English documentation.

## Package Layout

```text
cmd/omerta/                  # CLI entrypoint (serve, migrate, connector test, mcp stdio, version)
internal/
  config/                    # Environment-driven config (127.0.0.1:8080 default, DB, AI, master key)
  domain/                    # Core domain models (int64 minor units + ISO-4217 currency, zero floats)
  crypto/                    # AES-256-GCM vault (OMERTA_MASTER_KEY), IBAN masking & salted/keyed hashing
  store/                     # DB abstraction (SQLite WAL + PostgreSQL), versioned migrations, repos
  auth/                      # Argon2id password hashing, HttpOnly session cookies, scoped API/MCP tokens
  connector/                 # Connector interface, registry, dedup_hash, sync worker/scheduler
    enablebanking/           # Strictly read-only Enable Banking PSD2 AIS connector + RS256 JWT auth
    importer/                # Finanzguru .xlsx & generic CSV importers
  intel/                     # Deterministic rule engine, recurring contract & price-hike detector, cashflow forecast
  privacy/                   # Outbound PII redaction layer (strict, balanced, full, disabled)
  ai/                        # OpenAI-compatible /v1 client (Ollama & cloud) strictly gated by privacy layer
  api/                       # REST API HTTP server & middleware (OpenAPI 3.1)
  mcp/                       # Read-only MCP server (HTTP JSON-RPC + stdio) with scope & PII enforcement
api/
  openapi.yaml               # OpenAPI 3.1 specification synced with REST handlers
docs/                        # English documentation (quickstart, Enable Banking, MCP, security model)
scripts/
  install-lxc.sh             # Proxmox VE LXC install script (Helper-Scripts compatible)
```

## Database Schema (Versioned Migrations — SQLite WAL & PostgreSQL Parity)

Migration `0001_initial_schema.sql` creates all Phase 1 tables with workspace scoping and indexes:
- `users`, `sessions`, `workspaces`, `workspace_members`
- `connections`, `accounts`, `transactions` (with unique `(account_id, dedup_hash)`)
- `categories`, `rules`, `contracts`
- `api_tokens`, `sync_runs`

SQL dialect compatibility is achieved via standard ANSI SQL types (`TEXT`, `BIGINT`/`INTEGER`, `BOOLEAN`) with clean driver-aware migration execution and `?` -> `$N` placeholder rewriting for PostgreSQL.

## Security & Verification Gates

1. Zero `float32`/`float64` for monetary amounts (`int64` minor units + ISO-4217 currency).
2. Read-only banking only (AIS); zero payment initiation or bank password storage.
3. All connector secrets, OAuth tokens, and AI API keys encrypted at rest with AES-256-GCM; never logged or returned in API responses.
4. Default HTTP bind `127.0.0.1:8080`; all endpoints except `/healthz` and `/readyz` require auth; MCP tokens strictly read-only.
5. All outbound AI and MCP payloads pass through the PII redaction layer.
6. Synthetic data only in tests (runtime-generated keys/XLSX, allowlisted synthetic IBANs).
7. Verification after every milestone: `go vet ./...`, `go test -race ./...`, `gitleaks detect --source . --config .gitleaks.toml`.
