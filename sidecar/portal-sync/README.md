# Omerta Portal-Sync Sidecar (Optional Opt-In)

An optional, strictly read-only companion service for card issuers that offer neither EU PSD2 (Enable Banking) nor FinTS/HBCI — specifically **Amazon Visa (Openbank Pay / formerly Zinia)**.

## Security & Resource Guarantees

- **Opt-in only:** Disabled by default. Omerta Core remains a single static Go binary (`CGO_ENABLED=0`, [ADR-0005](../../docs/adr/0005-single-static-binary-embedded-web-ui.md)) with zero browser dependencies.
- **On-demand Chromium:** The HTTP listener idles at ~20–25 MB RAM. Chromium launches only during an active sync (~15–30 seconds) and closes immediately afterward.
- **Zero credentials on disk:** Portal credentials are stored encrypted at rest inside Omerta using AES-256-GCM (`OMERTA_MASTER_KEY`, [ADR-0004](../../docs/adr/0004-encryption-at-rest-with-context-aad.md)) only when opted in per connection, and passed transiently over loopback (`127.0.0.1`) during login.
- **Zero-retry anti-lockout:** Rejected credentials or SMS 2FA challenges immediately pause automated background sync so an issuer never locks the card.
- **Read-only capture:** Never initiates payments or modifies card settings; captures only JSON responses already loaded by the portal and scrubs token/secret fields before returning them to Omerta.

## Enabling with Docker Compose

```bash
OMERTA_PORTAL_SYNC_URL=http://portal-sync:8089 \
OMERTA_PORTAL_SYNC_SECRET=$(openssl rand -hex 24) \
docker compose --profile portal-sync up -d
```

## Enabling on a Proxmox LXC (Recommended: 1024 MB RAM, 6–8 GB Disk)

1. Ensure the LXC has at least **1024 MB RAM** (for Chromium peak usage during sync) and **6 GB disk**.
2. Install Python 3 + Playwright Chromium in an isolated venv (`/opt/omerta-portal-sync`).
3. Run `server.py` bound strictly to `127.0.0.1:8089` as a dedicated non-root user.
4. Set `OMERTA_PORTAL_SYNC_URL=http://127.0.0.1:8089` and `OMERTA_PORTAL_SYNC_SECRET=<random-hex>` in `/etc/omerta/omerta.env` and restart `omerta.service`.

Without `PORTAL_SYNC_SECRET` the sidecar only starts on a loopback address. Tests: `python3 -m unittest` in this folder.
