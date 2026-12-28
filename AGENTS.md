# Omerta — Repository Agent Rules & Guardrails

These rules apply to all AI coding agents and contributors working in the `omerta` repository.
Maintainer-specific local policies may apply in addition.

## 1. Architecture & Planning
- Source of truth: `docs/plans/00-architecture-and-roadmap.md` and `docs/adr/`.
- Any new phase, major feature, or schema change gets a concise plan in `docs/plans/` before implementation; lasting architectural decisions are recorded as ADRs in `docs/adr/`.
- Keep docs, comments, code, and commit messages in **English** (repository is prepared for future public open-source mirroring).
- Never embed private hostnames, personal IBANs, real bank credentials, or personal account exports in code, tests, docs, or commit messages.

## 2. Non-Negotiable Security & Privacy Guardrails
1. **Read-Only Banking (AIS only):** Never implement payment initiation (PIS) or store bank passwords/PINs.
2. **Encryption at Rest:** All connector keys, OAuth/session tokens, and AI API keys must be encrypted with **AES-256-GCM** via `OMERTA_MASTER_KEY`. Never log secrets or return them in API responses.
3. **Money Types:** Never use `float32`/`float64` for monetary amounts. Always use `int64` minor units (e.g., cents) paired with ISO-4217 currency codes.
4. **Scoped Auth & Least Privilege:** Default HTTP bind is `127.0.0.1:8080`. All endpoints except `/healthz`, `/readyz`, `/api/v1/auth/status`, rate-limited device pairing redemption `/api/v1/devices/pair` ([ADR-0009](docs/adr/0009-mobile-device-auth-and-elevation.md)), demo-only `/api/v1/auth/demo-login`, sign-in `/api/v1/auth/login` and `/api/v1/auth/register` (invite-only by default), and the rate-limited invite and reset redemption `/api/v1/invites/lookup|accept|pair` and `/api/v1/auth/password-reset`, `/api/v1/auth/password-reset/redeem` ([ADR-0012](docs/adr/0012-workspace-membership-shares-and-invites.md)) require authentication. The Enable Banking callback checks the session itself. Every route has an entry in the scope table test (`internal/api/access_test.go`); routes open to account shares must filter by account and have a leak test. MCP/AI tokens are strictly **read-only** and cannot access connector secrets or admin routes.
5. **AI PII Redaction:** All outbound LLM/MCP payloads must pass through the PII redaction layer (`strict` default for external providers, `full` optional for local endpoints). Never bypass redaction silently.
6. **Synthetic Data Only:** Tests and fixtures must use synthetic dummy data only (e.g. `DE89370400440532013000`). Never commit `.xlsx`, `.pem`, `.db`, `.env`, or real `.csv` files (only allowlisted synthetic fixtures under `docs/demo/` and `testdata/fixtures/`).

## 3. Engineering Standards (Go Core)
- **Database Parity:** Every migration and repository query must pass automated tests against **both SQLite (WAL) and PostgreSQL**.
- **Demo Parity ([ADR-0001](docs/adr/0001-deterministic-demo-parity.md)):** Every new migration, domain feature, UI view, or outbound integration must update `Store.ResetAllData` (`internal/store/metadata.go`), deterministic synthetic fixtures in `internal/demo/seed.go`, zero-SSRF sandbox interception in `internal/demo/sandbox.go` (if outbound HTTP is added), and verification assertions in `internal/demo/seed_test.go`.
- **Connector Isolation:** External bank providers live behind the clean `Connector` interface (`internal/connector/`). Core domain logic must not depend on provider-specific payloads.
- **API-First:** Keep OpenAPI 3.1 spec in sync with REST handlers.
- **Container & LXC Readiness:** Produce a single static Go binary (`CGO_ENABLED=0` preferred with pure-Go SQLite driver such as `modernc.org/sqlite`), non-root container image, zero-config SQLite startup.

## 4. Demo Mode & Screencast Workflow
- Always run demos strictly isolated from production databases and ports (default `./demo-data/omerta-demo.db`, port `8081`).
- **Start local demo:** `make demo` or `./bin/omerta demo --addr 127.0.0.1:8081 --db ./demo-data/omerta-demo.db`
- **Temporary LAN demo / screencast:** pass `--addr <host-lan-ip>:8081 --sandbox` (and `--clean-ui` to hide the top-bar `DEMO` badge for clean recordings; `--reset` to wipe & re-seed fresh relative to today).
- **Reset between takes:** `make demo-reset` or `./bin/omerta seed-demo --db ./demo-data/omerta-demo.db`
- **Local webhook terminal sink (for alert demos):** `./bin/omerta demo-webhook-sink` (listens on `127.0.0.1:8099`)
- **Sample import files for live demos:** `docs/demo/sample-bank.csv` and `docs/demo/sample-portfolio.csv`
- **Demo credentials:** 1-click **"Launch Live Demo"** button (`POST /api/v1/auth/demo-login`) or `demo@omerta.local` / `omerta-demo-2026`.

## 5. Verification Gate Before Every Commit
Run and verify all checks before proposing a commit:
1. `go test -race ./...`
2. `go vet ./...` (and `golangci-lint run` if installed)
3. `scripts/api-compat.sh` (no breaking change to the API of the last release)
4. `gitleaks detect --source . --config .gitleaks.toml` (must report 0 leaks)

Every release section in `CHANGELOG.md` starts with an optional upgrade note and `### Highlights` (at most six short lines about what users notice). `scripts/release-notes.sh` turns them into the GitHub release notes; without highlights the release fails. Each release also copies `api/openapi.yaml` to `api/openapi.released.yaml`, the base of the compatibility check.
