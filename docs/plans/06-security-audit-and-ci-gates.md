# Omerta Phase 3.0 — Security Audit, Hardening & CI Security Gates

> Status: Implemented & Verified  
> References: `AGENTS.md`, `SECURITY.md`, `docs/adr/0001-deterministic-demo-parity.md`, `.github/workflows/ci.yml`

---

## 1. Objective

Harden Omerta before public open-source mirroring by auditing the backend, frontend, and dependencies, fixing all identified security gaps, adding an automated security regression suite, and enforcing automated vulnerability/SAST gates in CI.

---

## 2. Audit Findings & Remediation Scope

| # | Area | Finding | Remediation |
|---|------|---------|-------------|
| 1 | Auth / DoS | No rate limiting on `/api/v1/auth/login`, `/register`, `/demo-login` (Argon2id CPU exhaustion + brute-force risk). | Add bounded per-IP rate limiter (`internal/api/security.go`) returning `429 Too Many Requests` + `Retry-After`. |
| 2 | CSRF | Cookie-authenticated mutations rely solely on `SameSite=Lax`. | Enforce `Origin` / `Sec-Fetch-Site` validation on cookie-authenticated `POST`/`PUT`/`PATCH`/`DELETE` requests (`403 Forbidden` on cross-site mismatch; Bearer tokens unaffected). |
| 3 | Authorization (IDOR) | `PUT /api/v1/notifications/channels/{id}` did not re-verify admin membership on updated `workspace_id`; budget/holding/contract handlers did not verify `person_id` belongs to workspace. | Enforce workspace admin/ownership checks on all cross-entity references. |
| 4 | SSRF | Webhook URL validation allowed cloud metadata endpoints (`169.254.169.254`, `metadata.google.internal`, link-local IPv4/IPv6 metadata). | Block cloud metadata hosts/IPs in `notify.ValidateChannelConfig` while preserving homelab LAN targets (Home Assistant, ntfy, Matrix, Ollama). |
| 5 | CSP & Headers | `web/index.html` used an inline theme bootstrap `<script>`, requiring `'unsafe-inline'` in `script-src`; API routes lacked `Permissions-Policy` and `Content-Security-Policy`. | Move theme bootstrap to `/theme-init.js`, drop `'unsafe-inline'` from `script-src` (`script-src 'self'`), add `Permissions-Policy` and strict API CSP (`default-src 'none'; frame-ancestors 'none'`). |
| 6 | Frontend Deps | `npm audit` flagged 2 critical (`tinypool`) + 1 moderate (`@vitest/mocker`) devDependency CVEs. | Upgrade `vitest` / lockfile so `npm audit --audit-level=moderate` reports 0 vulnerabilities. |
| 7 | CI Security Gates | `.github/workflows/ci.yml` lacked Go CVE scanning (`govulncheck`), Go SAST (`gosec`), `npm audit`, and PostgreSQL parity for `internal/demo`. | Add `govulncheck`, `gosec`, `npm audit --audit-level=high`, and extend `postgres-parity` to `./internal/store/... ./internal/demo/...`. |

---

## 3. Automated Security Regression Suite (`internal/api/security_test.go`)

1. Cross-user / cross-workspace IDOR isolation across accounts, transactions, contracts, budgets, holdings, persons, connections, tokens, and notification channels.
2. Read-only MCP / API token privilege escalation rejection on all admin/write/secret routes.
3. Secret non-disclosure verification (`EncryptedConfig`, `PasswordHash`, `TokenHash`, `EncryptedPrivateKey` never serialized in JSON).
4. Login rate-limiting enforcement (`429` + `Retry-After`).
5. CSRF cross-origin rejection (`403` for mismatched `Origin` or `Sec-Fetch-Site: cross-site` on cookie mutations; same-origin and Bearer-token calls permitted).
6. Security headers (`Content-Security-Policy` without `unsafe-inline` scripts, `Permissions-Policy`, `X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`, `Cache-Control: no-store`).
7. Cloud metadata SSRF rejection on notification channels (with homelab LAN URLs still allowed).
8. SPA path traversal resistance (`/../etc/passwd`, `%2e%2e`).

---

## 4. Verification Gate

1. `cd web && npm audit --audit-level=moderate && npx tsc --noEmit && npm test && npm run build` (0 vulnerabilities, 0 errors/warnings).
2. `go vet ./... && go test -race -count=1 ./...` (all packages pass).
3. `govulncheck ./...` (0 reachable vulnerabilities).
4. `gosec -exclude-generated ./...` (0 issues).
5. `gitleaks detect --source . --config .gitleaks.toml` + `--no-git` (0 leaks).
