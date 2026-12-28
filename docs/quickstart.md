# Omerta Quickstart Guide

Omerta runs as a single static Go binary with zero-config SQLite (WAL) by default, or PostgreSQL when scaling up.

## 1. Prerequisites

- **Option A (Binary):** Go 1.26+ (or prebuilt static Linux binary from tagged releases)
- **Option B (Docker):** Docker Engine + Docker Compose
- **Option C (Proxmox VE):** Unprivileged Debian 12 LXC via Helper-Scripts ([deploy/proxmox/ct/omerta.sh](../deploy/proxmox/ct/omerta.sh)) or standalone script ([scripts/install-lxc.sh](../scripts/install-lxc.sh))

## 2. Generate a Master Encryption Key

All connector keys, OAuth sessions, and optional AI API keys are encrypted at rest with **AES-256-GCM** using `OMERTA_MASTER_KEY`.

```bash
export OMERTA_MASTER_KEY="$(openssl rand -base64 32)"
```

> Store this key safely (e.g., password manager or Docker/systemd secret). Never commit it to git.

## 3. Run Locally (SQLite Default)

```bash
make build-static
./bin/omerta serve
```

Omerta binds to `127.0.0.1:8080` by default and automatically creates `./data/omerta.db` in WAL mode and runs all versioned migrations.

Verify health:

```bash
curl -s http://127.0.0.1:8080/healthz
curl -s http://127.0.0.1:8080/readyz
```

## 4. Run with Docker

### Prebuilt Image (GHCR, `linux/amd64` + `linux/arm64`)

```bash
umask 077 && echo "OMERTA_MASTER_KEY=$(openssl rand -base64 32)" > omerta.env   # back this file up
docker run -d --name omerta --restart unless-stopped \
  -p 127.0.0.1:8080:8080 --env-file omerta.env \
  -v omerta-data:/data ghcr.io/zldr89/omerta:latest
```

Release binaries (`omerta-linux-amd64`, `omerta-linux-arm64`), `SHA256SUMS`, and a CycloneDX SBOM are attached to every [GitHub Release](https://github.com/zLdR89/omerta/releases). Verify downloads with `sha256sum -c SHA256SUMS --ignore-missing`.

### Docker Compose

### SQLite (Default)

```bash
cp .env.example .env
# Edit .env and set OMERTA_MASTER_KEY to output of `openssl rand -base64 32`
docker compose up -d
```

### PostgreSQL Profile

```bash
OMERTA_DB_DRIVER=postgres \
OMERTA_DB_DSN="postgres://omerta:changeme@postgres:5432/omerta?sslmode=disable" \
docker compose --profile postgres up -d
```

## 4.1 Deploy on Proxmox VE (Helper-Scripts LXC)

Omerta ships with `community-scripts/ProxmoxVE`-compliant LXC scripts under `deploy/proxmox/` (`ct/omerta.sh`, `install/omerta-install.sh`, and `json/omerta.json`).

### One-Liner on the Proxmox VE Host

Run in the Proxmox VE node shell (creates an unprivileged Debian 12 LXC with 1 vCPU, 512 MiB RAM, 4 GiB disk, non-root `omerta` user, hardened systemd unit, and an auto-generated `OMERTA_MASTER_KEY` in `/etc/omerta/omerta.env`):

```bash
bash -c "$(curl -fsSL https://raw.githubusercontent.com/zLdR89/omerta/main/deploy/proxmox/ct/omerta.sh)"
```

The one-liner needs a publicly readable repository and a published release. Without them, copy `deploy/proxmox/` to the host and run the script from disk; keep `ct/` and `install/` side by side so the engine finds the installer locally:

```bash
OMERTA_RELEASE_URL="http://<file-host>/omerta-linux-amd64" \
OMERTA_SHA256SUMS_URL="http://<file-host>/SHA256SUMS" \
  bash proxmox/ct/omerta.sh
```

> Forks and mirrors: set `COMMUNITY_SCRIPTS_URL` to the URL of the directory that contains `ct/` and `install/`.

### Generator / Resource Overrides

Override container resources using standard Proxmox Helper-Scripts variables:

```bash
var_cpu=2 var_ram=1024 var_disk=8 var_unprivileged=1 \
  bash -c "$(curl -fsSL https://raw.githubusercontent.com/zLdR89/omerta/main/deploy/proxmox/ct/omerta.sh)"
```

### In-Place LXC Updates

Running `deploy/proxmox/ct/omerta.sh` **inside** the existing Omerta LXC invokes `update_script()`, which downloads and SHA-256 verifies the latest static release binary (`omerta-linux-amd64` / `omerta-linux-arm64`), restarts `omerta.service`, verifies `/readyz`, and preserves `/etc/omerta/omerta.env` (never overwriting `OMERTA_MASTER_KEY`) and `/var/lib/omerta`.

### Reverse Proxy & HTTPS Setup (LAN / VPN)

By default, Omerta binds strictly to `127.0.0.1:8080`. To access Omerta from a browser on your LAN or WireGuard/Tailscale VPN (required for the Enable Banking browser OAuth callback flow):

1. Edit `/etc/omerta/omerta.env` inside the LXC:
   ```ini
   # Only bind 0.0.0.0 when protected by a LAN/VPN firewall and HTTPS reverse proxy
   OMERTA_LISTEN_ADDR=0.0.0.0:8080
   OMERTA_COOKIE_SECURE=true
   # IP of your reverse proxy, so per-IP login rate limiting sees real client IPs
   OMERTA_TRUSTED_PROXIES=<proxy-ip>
   ```
2. Restart the service: `systemctl restart omerta.service`
   > `0.0.0.0` also accepts IPv6 connections. If the LXC has a public IPv6 address, disable IPv6 in the container or block port 8080 in the firewall.
3. Terminate TLS in your reverse proxy (e.g. Caddy, Nginx, or Traefik) forwarding `https://<your-omerta-host>` to `http://<LXC_IP>:8080`.
4. **Back up `/etc/omerta/omerta.env` and `/var/lib/omerta`** securely — losing `OMERTA_MASTER_KEY` makes stored connector credentials unrecoverable.

## 5. Create Your First User & Workspace

The first registered user is automatically assigned the `admin` role and receives a default workspace seeded with standard categories.

```bash
curl -s -X POST http://127.0.0.1:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{
    "email": "admin@example.local",
    "password": "replace-with-a-strong-passphrase",
    "workspace_name": "Personal",
    "default_currency": "EUR"
  }'
```

Log in to receive an `HttpOnly` session cookie:

```bash
curl -i -c cookies.txt -X POST http://127.0.0.1:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{
    "email": "admin@example.local",
    "password": "replace-with-a-strong-passphrase"
  }'
```

### More People

Registration is invite-only once the first user exists (`OMERTA_REGISTRATION=invite`; `open` lets anyone register who can reach the server).

- **Share a workspace:** **Settings -> Members -> Invite**, choose the role (owner, editor, viewer) and send the link or show the QR code. It works once and for 7 days.
- **Share single accounts:** the same dialog, "Share accounts". The other person sees them as a separate entry; the rest of your workspace stays private.
- **Give someone their own space:** as admin under **Settings -> Users**, invite to the server. There you can also disable people and create a password reset link.

- **See everything together:** the switcher offers **Total** once you have more than one workspace or shared account. Pick what belongs to it. It is read only, and other people never see your selection.

Phones open the link in the native app or, without it, in the browser at `https://<your-omerta-host>/m/`. That version can be added to the home screen. It needs HTTPS, like the native app.

**Optional mail.** With an SMTP server Omerta also sends invites, "forgot password" links and security notices:

```ini
OMERTA_PUBLIC_URL=https://<your-omerta-host>
OMERTA_SMTP_HOST=smtp.example.com
OMERTA_SMTP_PORT=587
OMERTA_SMTP_USERNAME=omerta@example.com
OMERTA_SMTP_PASSWORD_FILE=/run/secrets/omerta_smtp_password
OMERTA_SMTP_FROM=Omerta <omerta@example.com>
```

TLS is required (port 465, or STARTTLS on any other port). **Settings -> Users** has a button for a test mail.

**Optional single sign-on (OpenID Connect).** Works next to the local passwords, for example with Authentik, Authelia, Pocket ID or Keycloak. Create a confidential client at your provider with the redirect address `https://<your-omerta-host>/api/v1/auth/oidc/callback`, then set:

```ini
OMERTA_PUBLIC_URL=https://<your-omerta-host>
OMERTA_OIDC_ISSUER=https://id.example.com/application/o/omerta/
OMERTA_OIDC_CLIENT_ID=omerta
OMERTA_OIDC_CLIENT_SECRET_FILE=/run/secrets/omerta_oidc_secret
OMERTA_OIDC_NAME=Home ID
```

The issuer has to match the provider's `issuer` exactly, including a trailing slash. Everyone connects it once under **Settings -> My account**. With `OMERTA_OIDC_AUTO_REGISTER=true` people without an Omerta user get one at their first sign-in; the provider then decides who may use your server. Removing someone at the provider does not end their sessions here: disable them under **Settings -> Users**.

## 6. Historical Migration (Finanzguru `.xlsx`, Bank CSV & Portfolio CSV)

Import historical transactions or brokerage holdings via the Web UI (`/import` and `/portfolio`) or REST API:

```bash
# Generic bank CSV (German ';' or English ',' auto-detected)
curl -s -b cookies.txt \
  -X POST "http://127.0.0.1:8080/api/v1/workspaces/<WORKSPACE_ID>/imports/csv?account_name=Checking&currency=EUR" \
  --data-binary @export.csv

# Finanzguru .xlsx export
curl -s -b cookies.txt \
  -X POST "http://127.0.0.1:8080/api/v1/workspaces/<WORKSPACE_ID>/imports/finanzguru-xlsx?currency=EUR" \
  --data-binary @finanzguru-export.xlsx

# Trade Republic / brokerage portfolio CSV
curl -s -b cookies.txt \
  -X POST "http://127.0.0.1:8080/api/v1/workspaces/<WORKSPACE_ID>/imports/portfolio-csv?currency=EUR" \
  --data-binary @portfolio.csv
```

Run heuristic recurring-contract & price-hike detection:

```bash
curl -s -b cookies.txt \
  -X POST "http://127.0.0.1:8080/api/v1/workspaces/<WORKSPACE_ID>/contracts/detect"
```

## 7. Data Export & Backup (Zero Lock-In)

Export your data anytime via **Settings -> Workspaces & Accounts -> Data Export & Backup**, or via REST API:

```bash
# UTF-8 Transactions CSV (supports ?delimiter=semicolon|comma and transaction filters)
curl -s -b cookies.txt \
  "http://127.0.0.1:8080/api/v1/workspaces/<WORKSPACE_ID>/export/transactions.csv" \
  -o omerta-transactions.csv

# Full secret-free Workspace JSON backup (session owner only)
curl -s -b cookies.txt \
  "http://127.0.0.1:8080/api/v1/workspaces/<WORKSPACE_ID>/export/backup.json" \
  -o omerta-backup.json
```

> Exports never include connector credentials, RSA keys, API tokens, or password hashes. For disaster recovery of live bank connections, also back up `/etc/omerta/omerta.env` (`OMERTA_MASTER_KEY`) and `/var/lib/omerta/omerta.db` securely.

## 8. Isolated Demo Mode & Public Sandbox

Evaluate Omerta with 100% synthetic multi-workspace data without touching any production database:

```bash
# Docker sandbox (RAM tmpfs, zero outbound network, hourly auto-reset)
docker compose -f docker-compose.demo.yml up

# Local binary demo (port 8081, ./demo-data/omerta-demo.db)
make demo
make demo-reset
```

To host a **public** sandboxed demo (TLS via Caddy, security headers, upload limits, per-IP auth rate limiting behind the proxy), use the bundle in [`deploy/demo/`](../deploy/demo/) on an isolated host with no access to private networks.

Open `http://127.0.0.1:8081` and click **Launch Live Demo** (or sign in with `demo@omerta.local` / `omerta-demo-2026`). Sample import files for live walkthroughs are available in `docs/demo/sample-bank.csv` and `docs/demo/sample-portfolio.csv`.

## Next Steps

- [Enable Banking Setup (EU PSD2 AIS)](enable-banking-setup.md)
- [Read-Only MCP Server Setup](mcp-setup.md)
- [Security & Privacy Model](security-model.md)
- [OpenAPI 3.1 Specification](../api/openapi.yaml)
