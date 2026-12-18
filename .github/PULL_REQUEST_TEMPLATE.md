## Summary

<!-- What does this PR change and why? Link related issues. -->

## Checklist

- [ ] `make check` passes (Web UI typecheck/tests/build, `go vet`, `go test -race`, `gitleaks`)
- [ ] Code, comments, docs, and commit messages are in English
- [ ] No real financial data, IBANs, credentials, `.env`, `.pem`, `.db`, `.xlsx`, or real `.csv` files committed
- [ ] Money uses `int64` minor units + ISO-4217; quantities use `int64` micros (no floats)
- [ ] Secrets are AES-256-GCM encrypted and never logged or returned by the API
- [ ] Banking stays strictly read-only (no payment initiation)
- [ ] OpenAPI spec (`api/openapi.yaml`) updated for any REST change

### Database & demo parity ([ADR-0001](../docs/adr/0001-deterministic-demo-parity.md))

- [ ] New migrations tested on SQLite (WAL) **and** PostgreSQL
- [ ] New tables added to `Store.ResetAllData` (`internal/store/metadata.go`) and the PostgreSQL cleanup list
- [ ] New entities/views covered by synthetic fixtures in `internal/demo/seed.go` and asserted in `internal/demo/seed_test.go`
- [ ] New outbound HTTP integrations intercepted in `internal/demo/sandbox.go` (`OMERTA_DEMO_SANDBOX=true`)
- [ ] Not applicable (no schema, feature, or outbound change)
