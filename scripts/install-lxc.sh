#!/usr/bin/env bash
# Omerta Standalone LXC Installation Script
# License: AGPL-3.0
#
# NOTE: For Proxmox VE host-side one-command LXC creation & Helper-Scripts integration,
# use deploy/proxmox/ct/omerta.sh (which pairs with deploy/proxmox/install/omerta-install.sh).
#
# Run this standalone script inside an existing Debian 12/13 or Ubuntu 24.04 LXC container as root:
#   bash scripts/install-lxc.sh
#
# Security defaults:
#   - Dedicated non-root system user `omerta`
#   - Generates a random 32-byte OMERTA_MASTER_KEY in /etc/omerta/omerta.env (chmod 0640 root:omerta)
#   - Binds to 127.0.0.1:8080 by default (place behind an HTTPS reverse proxy or WireGuard/Tailscale)
#   - Hardened systemd unit (NoNewPrivileges, ProtectSystem=strict, PrivateTmp=true, MemoryDenyWriteExecute=true)

set -euo pipefail

OMERTA_USER="${OMERTA_USER:-omerta}"
OMERTA_BIN="${OMERTA_BIN:-/usr/local/bin/omerta}"
OMERTA_DATA_DIR="${OMERTA_DATA_DIR:-/var/lib/omerta}"
OMERTA_CONFIG_DIR="${OMERTA_CONFIG_DIR:-/etc/omerta}"
OMERTA_ENV_FILE="${OMERTA_CONFIG_DIR}/omerta.env"
OMERTA_REPO="${OMERTA_REPO:-https://github.com/zLdR89/omerta.git}"
OMERTA_REF="${OMERTA_REF:-main}"
OMERTA_RELEASE_REPO="${OMERTA_RELEASE_REPO:-zLdR89/omerta}"
OMERTA_RELEASE_BASE_URL="${OMERTA_RELEASE_BASE_URL:-https://github.com/${OMERTA_RELEASE_REPO}/releases/latest/download}"
OMERTA_RELEASE_URL="${OMERTA_RELEASE_URL:-}"
OMERTA_SHA256SUMS_URL="${OMERTA_SHA256SUMS_URL:-}"
OMERTA_LISTEN_ADDR="${OMERTA_LISTEN_ADDR:-127.0.0.1:8080}"
OMERTA_COOKIE_SECURE="${OMERTA_COOKIE_SECURE:-false}"

log() {
  printf '[omerta-lxc] %s\n' "$*"
}

detect_arch() {
  local raw_arch
  raw_arch="$(dpkg --print-architecture 2>/dev/null || uname -m)"
  case "${raw_arch}" in
    amd64 | x86_64) echo "amd64" ;;
    arm64 | aarch64) echo "arm64" ;;
    *)
      echo "Unsupported architecture: ${raw_arch} (supported: amd64, arm64)" >&2
      exit 1
      ;;
  esac
}

if [[ "$(id -u)" -ne 0 ]]; then
  echo "This script must be run as root inside the target LXC container." >&2
  echo "For Proxmox VE host-side container creation, run deploy/proxmox/ct/omerta.sh instead." >&2
  exit 1
fi

log "Installing base prerequisites..."
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq ca-certificates curl openssl

if ! id -u "${OMERTA_USER}" >/dev/null 2>&1; then
  log "Creating non-root system user '${OMERTA_USER}'..."
  useradd --system --home-dir "${OMERTA_DATA_DIR}" --shell /usr/sbin/nologin "${OMERTA_USER}"
fi

install -d -m 0750 -o "${OMERTA_USER}" -g "${OMERTA_USER}" "${OMERTA_DATA_DIR}"
install -d -m 0750 -o root -g "${OMERTA_USER}" "${OMERTA_CONFIG_DIR}"

ARCH="$(detect_arch)"
ASSET_NAME="omerta-linux-${ARCH}"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

if [[ -n "${OMERTA_RELEASE_URL}" ]]; then
  log "Downloading prebuilt static binary from ${OMERTA_RELEASE_URL}..."
  curl -fsSL "${OMERTA_RELEASE_URL}" -o "${TMP_DIR}/${ASSET_NAME}"
  if [[ -n "${OMERTA_SHA256SUMS_URL}" ]]; then
    curl -fsSL "${OMERTA_SHA256SUMS_URL}" -o "${TMP_DIR}/SHA256SUMS"
    (cd "${TMP_DIR}" && grep " ${ASSET_NAME}\$" SHA256SUMS | sha256sum -c - >/dev/null 2>&1)
  fi
  install -m 0755 "${TMP_DIR}/${ASSET_NAME}" "${OMERTA_BIN}"
elif [[ -x "./bin/omerta" ]]; then
  log "Installing local prebuilt binary ./bin/omerta..."
  install -m 0755 ./bin/omerta "${OMERTA_BIN}"
elif curl -fsSL "${OMERTA_RELEASE_BASE_URL}/${ASSET_NAME}" -o "${TMP_DIR}/${ASSET_NAME}" 2>/dev/null; then
  log "Downloaded prebuilt static binary (${ASSET_NAME})..."
  if curl -fsSL "${OMERTA_RELEASE_BASE_URL}/SHA256SUMS" -o "${TMP_DIR}/SHA256SUMS" 2>/dev/null; then
    if grep -q " ${ASSET_NAME}\$" "${TMP_DIR}/SHA256SUMS"; then
      (cd "${TMP_DIR}" && grep " ${ASSET_NAME}\$" SHA256SUMS | sha256sum -c - >/dev/null 2>&1)
      log "Verified SHA-256 checksum for ${ASSET_NAME}."
    fi
  fi
  install -m 0755 "${TMP_DIR}/${ASSET_NAME}" "${OMERTA_BIN}"
else
  log "No prebuilt release found; building Omerta static binary from source (${OMERTA_REPO}@${OMERTA_REF})..."
  apt-get install -y -qq git
  if ! command -v go >/dev/null 2>&1; then
    echo "Go 1.26+ is required to build from source, or set OMERTA_RELEASE_URL to a prebuilt binary." >&2
    exit 1
  fi
  git clone --depth 1 --branch "${OMERTA_REF}" "${OMERTA_REPO}" "${TMP_DIR}/src"
  (cd "${TMP_DIR}/src" && CGO_ENABLED=0 GOOS=linux GOARCH="${ARCH}" go build -trimpath -ldflags="-s -w" -o "${OMERTA_BIN}" ./cmd/omerta)
  chmod 0755 "${OMERTA_BIN}"
fi

if [[ ! -f "${OMERTA_ENV_FILE}" ]]; then
  log "Generating new AES-256-GCM master key in ${OMERTA_ENV_FILE}..."
  MASTER_KEY="$(openssl rand -base64 32)"
  cat >"${OMERTA_ENV_FILE}" <<EOF
# Omerta LXC Environment Configuration (chmod 0640 root:${OMERTA_USER})
# Back up OMERTA_MASTER_KEY securely — losing it prevents decrypting stored connector secrets.
OMERTA_LISTEN_ADDR=${OMERTA_LISTEN_ADDR}
OMERTA_DB_DRIVER=sqlite
OMERTA_DB_DSN=${OMERTA_DATA_DIR}/omerta.db
OMERTA_MASTER_KEY=${MASTER_KEY}
OMERTA_COOKIE_SECURE=${OMERTA_COOKIE_SECURE}
OMERTA_SYNC_ENABLED=true
OMERTA_SYNC_INTERVAL=8h
# Optional: enable local portal-sync sidecar (Amazon Visa / Openbank Pay; recommended 1024 MB RAM)
# OMERTA_PORTAL_SYNC_URL=http://127.0.0.1:8089
# OMERTA_PORTAL_SYNC_SECRET=
OMERTA_AI_PII_MODE=disabled
OMERTA_LOG_LEVEL=info
EOF
  chown "root:${OMERTA_USER}" "${OMERTA_ENV_FILE}"
  chmod 0640 "${OMERTA_ENV_FILE}"
else
  log "Existing ${OMERTA_ENV_FILE} detected — preserving existing configuration and master key."
fi

log "Installing hardened systemd unit /etc/systemd/system/omerta.service..."
cat >/etc/systemd/system/omerta.service <<EOF
[Unit]
Description=Omerta Self-Hosted Open Banking Hub & Personal Finance Engine
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=${OMERTA_USER}
Group=${OMERTA_USER}
EnvironmentFile=${OMERTA_ENV_FILE}
ExecStart=${OMERTA_BIN} serve
WorkingDirectory=${OMERTA_DATA_DIR}
Restart=on-failure
RestartSec=5s

# Systemd Hardening
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=${OMERTA_DATA_DIR}
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
RestrictRealtime=true
LockPersonality=true
MemoryDenyWriteExecute=true

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable --now omerta.service

PROBE_ADDR="${OMERTA_LISTEN_ADDR/0.0.0.0:/127.0.0.1:}"
PROBE_ADDR="${PROBE_ADDR/\[::\]:/127.0.0.1:}"
if [[ "${PROBE_ADDR}" == :* ]]; then
  PROBE_ADDR="127.0.0.1${PROBE_ADDR}"
fi

log "Omerta is running on ${OMERTA_LISTEN_ADDR}."
log "Verify health: curl -s http://${PROBE_ADDR}/readyz"
log "IMPORTANT: Back up ${OMERTA_ENV_FILE} securely — losing OMERTA_MASTER_KEY prevents decrypting stored connector secrets."
