# Plan 02 — Proxmox VE Helper-Scripts Packaging & Enable Banking OAuth Callback

> References:
> - `docs/plans/00-architecture-and-roadmap.md`
> - `AGENTS.md` & `SECURITY.md`
> - Upstream convention: `https://github.com/community-scripts/ProxmoxVE` and `https://community-scripts.org/generator`

## Objective

1. Provide **Proxmox VE Helper-Scripts compliant** LXC creation, installation, update, and catalog metadata files so Omerta can be deployed in one command on any Proxmox VE host today (and submitted cleanly upstream to `community-scripts/ProxmoxVE` in Phase 3).
2. Add a browser-friendly **Enable Banking OAuth2 AIS authorization & callback flow** to the REST API so LXC instances behind a LAN/VPN HTTPS reverse proxy can link banks directly without manual CLI code copy/paste.
3. Add a tagged static-binary release workflow so the LXC installer downloads verified static binaries (`linux/amd64`, `linux/arm64`) in seconds without needing Go installed inside the container.

---

## Milestone 1 — `community-scripts/ProxmoxVE` Compliant Scripts & Metadata

Mirror the exact upstream directory structure under `deploy/proxmox/`:

### 1.1 Host-Side Container Script (`deploy/proxmox/ct/omerta.sh`)
- Follow `community-scripts/ProxmoxVE` `ct/*.sh` structure:
  - Source `core/build.func` from `community-scripts/core`; the engine resolves `install/omerta-install.sh` from a local copy or from `COMMUNITY_SCRIPTS_URL` (self-hosted use before upstream submission).
  - Standard metadata & defaults:
    - `APP="Omerta"`
    - `var_tags="${var_tags:-finance;banking}"`
    - `var_cpu="${var_cpu:-1}"`
    - `var_ram="${var_ram:-512}"`
    - `var_disk="${var_disk:-4}"`
    - `var_os="${var_os:-debian}"`
    - `var_version="${var_version:-12}"`
    - `var_unprivileged="${var_unprivileged:-1}"`
  - Standard lifecycle calls: `header_info "$APP"`, `variables`, `color`, `catch_errors`, `start`, `build_container`, `description`.
  - Implement `update_script()` for in-place container updates:
    - Checks current vs. latest release version (using `check_for_gh_release` / `fetch_and_deploy_gh_release` or release URL fallback).
    - Stops `omerta.service`, replaces `/usr/local/bin/omerta`, preserves `/etc/omerta/omerta.env` (never overwrites `OMERTA_MASTER_KEY`) and `/var/lib/omerta`, restarts `omerta.service`, and verifies `/readyz`.
  - Clear final output showing the LXC IP, default listen posture (`127.0.0.1:8080` or LAN override), and reminder to place Omerta behind an HTTPS reverse proxy or WireGuard/Tailscale VPN.

### 1.2 Container-Side Install Script (`deploy/proxmox/install/omerta-install.sh`)
- Follow `community-scripts/ProxmoxVE` `install/*-install.sh` conventions:
  - Header: `source /dev/stdin <<<"$FUNCTIONS_FILE_PATH"`
  - Standard lifecycle: `color`, `verb_ip6`, `catch_errors`, `setting_up_container`, `network_check`, `update_os`.
  - Install minimal packages (`ca-certificates`, `curl`, `openssl`).
  - Create dedicated non-root system user `omerta` (`--system --shell /usr/sbin/nologin`), data dir `/var/lib/omerta` (`0750 omerta:omerta`), config dir `/etc/omerta` (`0750 root:omerta`).
  - Deploy static binary:
    - Primary path: download prebuilt static `CGO_ENABLED=0` binary + verify SHA-256 checksum (via `fetch_and_deploy_gh_release` or `OMERTA_RELEASE_URL`).
    - Fallback path: `setup_go` + `CGO_ENABLED=0 GOOS=linux go build -trimpath` from source when no release asset is published yet.
  - Generate `OMERTA_MASTER_KEY` via `openssl rand -base64 32` into `/etc/omerta/omerta.env` (`chmod 0640 root:omerta`, preserved on re-runs).
  - Support optional reverse-proxy bind override (`OMERTA_LISTEN_ADDR`, default `127.0.0.1:8080`, optionally `0.0.0.0:8080` for reverse proxy on a separate host/LXC with `OMERTA_COOKIE_SECURE=true`).
  - Install hardened `systemd` unit (`/etc/systemd/system/omerta.service`) with `User=omerta`, `NoNewPrivileges=true`, `PrivateTmp=true`, `ProtectSystem=strict`, `ProtectHome=true`, `ReadWritePaths=/var/lib/omerta`, `MemoryDenyWriteExecute=true`.
  - Finish with `motd_ssh`, `customize`, `cleanup_lxc`.

### 1.3 Catalog & Generator Metadata (`deploy/proxmox/json/omerta.json`)
- Provide valid `community-scripts/ProxmoxVE` `frontend/public/json/omerta.json` schema (`name`, `slug`, `categories`, `type: "ct"`, `updateable: true`, `privileged: false`, `interface_port: 8080`, `default_credentials`, `install_methods` with `ct/omerta.sh` + resource defaults, `notes` highlighting `OMERTA_MASTER_KEY` backup and LAN/VPN HTTPS reverse-proxy posture).
- Keep `scripts/install-lxc.sh` updated or pointing cleanly to `deploy/proxmox/` so there is no drift.

---

## Milestone 2 — Enable Banking OAuth2 Browser Callback Flow

Enable one-click bank linking when Omerta is reachable via LAN/VPN HTTPS reverse proxy (e.g., `https://<your-omerta-host>/api/v1/connections/enable-banking/callback`):

1. **Pending OAuth State Store:**
   - Add a lightweight migration `0002_oauth_states.sql` (SQLite WAL & PostgreSQL parity) storing ephemeral OAuth state records (`state` PK, `workspace_id`, `connection_id`, `expires_at`, `created_at`) with short TTL (15 minutes) and single-use consumption.
2. **REST Endpoints (`internal/api` + `api/openapi.yaml`):**
   - `POST /api/v1/workspaces/{workspaceId}/connections/enable-banking/authorize` (`admin` scope):
     - Accepts `{name, app_id, private_key_pem, aspsp_name, country, psu_type, redirect_url}`.
     - Creates a `pending` connection with AES-256-GCM encrypted `{app_id, private_key_pem}` (AAD-bound to workspace & connection).
     - Calls `enablebanking.Client.StartAuthorization(...)` (strictly read-only AIS: `balances: true, transactions: true`).
     - Persists single-use `state` with 15-minute expiry and returns `{connection_id, authorization_url, state}`.
   - `GET /api/v1/connections/enable-banking/callback`:
     - Validates `state` against stored pending state (rejects missing/expired/replayed `state`; requires active user session cookie to prevent login-CSRF).
     - Exchanges `code` via `enablebanking.Client.CreateSession(ctx, code)`.
     - Updates the connection's AES-256-GCM encrypted config with `session_id` + `accounts`, sets `consent_expires_at` and `status = "active"`, deletes consumed `state`.
     - Triggers an initial read-only sync and returns a clean HTML confirmation page (never displaying raw IBANs, keys, or tokens).
3. **Tests:**
   - Full mocked HTTP integration test covering `authorize` -> `callback` -> session exchange -> encrypted persistence -> initial sync -> replay rejection on reused `state`.
   - SQLite & PostgreSQL parity coverage for `oauth_states`.

---

## Milestone 3 — Release Workflow & Docs

1. Add `.github/workflows/release.yml` triggered on `v*` tags to build static `CGO_ENABLED=0` binaries (`omerta-linux-amd64`, `omerta-linux-arm64`) with `SHA256SUMS` for instant LXC installs and `update_script()`.
2. Update `docs/quickstart.md` and `docs/enable-banking-setup.md` with:
   - Proxmox VE one-liner deployment instructions (`deploy/proxmox/ct/omerta.sh`) and generator parameter overrides (`var_cpu`, `var_ram`, `var_disk`).
   - Reverse-proxy setup notes (`OMERTA_LISTEN_ADDR`, `OMERTA_COOKIE_SECURE=true`) and browser OAuth callback setup.

---

## Verification Gate (Before Commit)

1. `bash -n deploy/proxmox/ct/omerta.sh deploy/proxmox/install/omerta-install.sh scripts/install-lxc.sh` (and `shellcheck` if installed)
2. JSON validation of `deploy/proxmox/json/omerta.json`
3. `go vet ./...`
4. `go test -race -count=1 ./...`
5. `CGO_ENABLED=0 GOOS=linux go build -trimpath ./cmd/omerta`
6. `gitleaks detect --source . --config .gitleaks.toml` (0 leaks; zero private hostnames/IPs/IBANs)
