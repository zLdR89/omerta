# ADR-0005: Single Static Go Binary with Embedded Web UI

- **Status:** Accepted
- **Date:** 2026-12-18 (records a decision in effect since v0.1.0)

## Context

Omerta targets homelab users on Docker, Proxmox VE LXC, and bare metal, including `arm64` boards. Multi-service deployments (separate frontend server, Node runtime, CGO toolchains) raise the barrier to entry and the attack surface.

## Decision

1. The backend is a single Go binary built with `CGO_ENABLED=0` for `linux/amd64` and `linux/arm64`.
2. SQLite uses the pure-Go driver `modernc.org/sqlite`; PostgreSQL uses `pgx/v5`.
3. The Web UI/PWA (React + Vite + TypeScript + Tailwind) is built to `web/dist` and embedded via `embed.FS`; the binary serves UI, REST API, and MCP (`/mcp`) on one port.
4. The container image is distroless (`static-debian12:nonroot`), running as UID 65532 with zero-config SQLite under `/data`.
5. The PWA service worker caches only the static app shell and bypasses `/api/*`, `/mcp`, `/healthz`, and `/readyz`, so financial payloads never land in browser cache storage.

## Consequences

- **Positive:** One artifact to download, verify (`SHA256SUMS`), and run; trivial LXC installs and upgrades; small attack surface.
- **Extended by [ADR-0012](./0012-workspace-membership-shares-and-invites.md):** the Flutter app for the browser is embedded the same way and served at `/m/`.
- **Trade-off:** The frontend must be built before `go build` (handled by `make build`, Dockerfile, and CI); UI and backend are released in lockstep.
