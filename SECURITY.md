# Security Policy & Guardrails

Omerta handles sensitive financial data. Security and privacy are architectural invariants, not afterthoughts.

## Core Security Invariants

1. **Read-Only Banking Only (AIS):** Omerta never initiates payments (no PSD2 PIS) and never stores bank passwords or PINs.
2. **Encryption at Rest:** All connector private keys, OAuth/session tokens, and AI API keys are encrypted at rest with **AES-256-GCM** using `OMERTA_MASTER_KEY`.
3. **Least Privilege & Scoped Tokens:** External AI agents and MCP clients receive dedicated **read-only** scoped tokens with zero access to connector secrets or admin endpoints.
4. **AI PII Redaction:** Outbound requests to external LLM providers pass through a configurable PII redaction layer (`strict` by default for cloud providers; `full` optional for local Ollama/LAN models).
5. **Network Posture:** Omerta binds to `127.0.0.1` by default and is designed for LAN / VPN access (WireGuard / Tailscale) rather than direct public internet exposure.
6. **Repository Hygiene:** No real bank statements, IBANs, tokens, or private keys may ever be committed. `.gitleaks.toml` is enforced in pre-commit hooks and CI.

## Reporting a Vulnerability

Please do **not** open a public issue for security vulnerabilities.

Report privately via **GitHub Private Vulnerability Reporting**: repository **Security** tab → **Report a vulnerability** (`https://github.com/zLdR89/omerta/security/advisories/new`).

Please include affected version, deployment type, reproduction steps, and impact. Never include real financial data or credentials; reproduce with the demo dataset where possible.

- **Acknowledgement:** within 72 hours.
- **Initial assessment:** within 7 days.
- **Fix & coordinated disclosure:** typically within 30 days for high/critical issues; reporters are credited in the advisory unless they prefer otherwise.

## Supported Versions

Until `v1.0.0`, only the latest released minor version receives security fixes.
