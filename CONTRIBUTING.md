# Contributing to Omerta

Thank you for contributing to **Omerta**! Because Omerta handles sensitive financial data, every pull request must uphold strict security, privacy, and engineering invariants.

Please read [AGENTS.md](AGENTS.md), [SECURITY.md](SECURITY.md), and active [ADRs](docs/adr/README.md) before opening a PR.

---

## Non-Negotiable Rules

1. **Read-Only Banking (AIS Only):** Never add payment initiation (PIS) or store bank passwords/PINs.
2. **No Floats for Money or Shares:** All monetary values must use `int64` minor units + ISO-4217 currency codes; investment quantities must use `int64` micro-shares (`1 share = 1,000,000 micros`).
3. **Encryption at Rest:** All connector keys, OAuth tokens, webhook credentials, and AI keys must be AES-256-GCM encrypted via `internal/crypto.Vault` with workspace/user AAD binding. Never log or return secrets in API responses.
4. **Database Parity (SQLite + PostgreSQL):** Every SQL migration and repository method must work identically on both SQLite (WAL) and PostgreSQL.
5. **Deterministic Demo Parity ([ADR-0001](docs/adr/0001-deterministic-demo-parity.md)):** Every new migration, domain feature, UI view, or outbound integration must update `Store.ResetAllData` (`internal/store/metadata.go`), synthetic fixtures in `internal/demo/seed.go`, zero-SSRF sandbox mocks in `internal/demo/sandbox.go` (if outbound HTTP is added), and tests in `internal/demo/seed_test.go`.
6. **Synthetic Data Only:** Never commit real bank statements, IBANs, credentials, `.xlsx`, `.pem`, `.key`, `.db`, or `.env` files. Use allowlisted synthetic dummy values (e.g., `DE89370400440532013000`).
7. **English Only:** Keep code, comments, UI keys, docs, and commit messages in English.

---

## Development Setup

Requirements: **Go 1.26+**, **Node.js 22+**, **gitleaks** (recommended).

```bash
# Install frontend dependencies
make web-install

# Run local isolated demo server (http://127.0.0.1:8081)
make demo

# Run full verification suite (frontend typecheck/tests/build + go vet + go test -race + gitleaks)
make check

# Run full security gate (gitleaks + npm audit + govulncheck + gosec)
make security
```

---

## Pull Request Checklist

- [ ] Concise plan in `docs/plans/` for new phases, major features, or schema changes (and ADR in `docs/adr/` for lasting architectural decisions).
- [ ] OpenAPI 3.1 spec (`api/openapi.yaml`) updated for any REST API changes.
- [ ] Unit & regression tests added (including security/authorization checks for new endpoints).
- [ ] `make check` passes with 0 errors and 0 warnings.
- [ ] `make security` passes with 0 vulnerabilities, 0 SAST issues, and 0 secret leaks.

---

## License

By contributing, you agree that your contributions will be licensed under the **GNU Affero General Public License v3.0 (AGPL-3.0)** — see [LICENSE](LICENSE).
