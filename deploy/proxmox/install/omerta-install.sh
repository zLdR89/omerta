#!/usr/bin/env bash
# Copyright (c) 2021-2026 community-scripts ORG / Omerta Contributors
# Author: Omerta Contributors
# License: AGPL-3.0
# Source: https://github.com/zLdR89/omerta
#
# Container-side installation script for Omerta (Proxmox VE Helper-Scripts compliant).

# shellcheck disable=SC1090
source /dev/stdin <<<"$FUNCTIONS_FILE_PATH"
color
verb_ip6
catch_errors
setting_up_container
network_check
update_os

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
OMERTA_LISTEN_ADDR="${OMERTA_LISTEN_ADDR:-127.0.0.1:8080}"
OMERTA_COOKIE_SECURE="${OMERTA_COOKIE_SECURE:-false}"

detect_arch() {
  local raw_arch
  raw_arch="$(dpkg --print-architecture 2>/dev/null || uname -m)"
  case "${raw_arch}" in
    amd64 | x86_64) echo "amd64" ;;
    arm64 | aarch64) echo "arm64" ;;
    *)
      msg_error "Unsupported container architecture: ${raw_arch}"
      exit 1
      ;;
  esac
}

msg_info "Installing minimal dependencies"
$STD apt-get install -y ca-certificates curl openssl
msg_ok "Installed minimal dependencies"

msg_info "Creating dedicated non-root system user and directories"
if ! id -u "${OMERTA_USER}" >/dev/null 2>&1; then
  useradd --system --home-dir "${OMERTA_DATA_DIR}" --shell /usr/sbin/nologin "${OMERTA_USER}"
fi
install -d -m 0750 -o "${OMERTA_USER}" -g "${OMERTA_USER}" "${OMERTA_DATA_DIR}"
install -d -m 0750 -o root -g "${OMERTA_USER}" "${OMERTA_CONFIG_DIR}"
msg_ok "Created user '${OMERTA_USER}' and hardened directories"

ARCH="$(detect_arch)"
ASSET_NAME="omerta-linux-${ARCH}"
BINARY_INSTALLED=0
# No EXIT trap here: it would replace the engine's own completion handler.
TMP_DL="$(mktemp -d)"

msg_info "Deploying Omerta static binary (${ARCH})"
if [[ -n "${OMERTA_RELEASE_URL}" ]]; then
  if curl -fsSL "${OMERTA_RELEASE_URL}" -o "${TMP_DL}/${ASSET_NAME}"; then
    if [[ -n "${OMERTA_SHA256SUMS_URL:-}" ]]; then
      curl -fsSL "${OMERTA_SHA256SUMS_URL}" -o "${TMP_DL}/SHA256SUMS"
      (cd "${TMP_DL}" && grep " ${ASSET_NAME}\$" SHA256SUMS | sha256sum -c - >/dev/null 2>&1)
    fi
    install -m 0755 "${TMP_DL}/${ASSET_NAME}" "${OMERTA_BIN}"
    BINARY_INSTALLED=1
  fi
elif curl -fsSL "${OMERTA_RELEASE_BASE_URL}/${ASSET_NAME}" -o "${TMP_DL}/${ASSET_NAME}" 2>/dev/null; then
  if curl -fsSL "${OMERTA_RELEASE_BASE_URL}/SHA256SUMS" -o "${TMP_DL}/SHA256SUMS" 2>/dev/null; then
    if grep -q " ${ASSET_NAME}\$" "${TMP_DL}/SHA256SUMS"; then
      if ! (cd "${TMP_DL}" && grep " ${ASSET_NAME}\$" SHA256SUMS | sha256sum -c - >/dev/null 2>&1); then
        msg_error "SHA-256 checksum verification failed for ${ASSET_NAME}"
        exit 1
      fi
    fi
  fi
  install -m 0755 "${TMP_DL}/${ASSET_NAME}" "${OMERTA_BIN}"
  BINARY_INSTALLED=1
elif declare -F fetch_and_deploy_gh_release >/dev/null 2>&1; then
  if fetch_and_deploy_gh_release "omerta" "${OMERTA_RELEASE_REPO}" "singlefile" "latest" "/usr/local/bin" "${ASSET_NAME}"; then
    if [[ -f "/usr/local/bin/${ASSET_NAME}" ]]; then
      mv "/usr/local/bin/${ASSET_NAME}" "${OMERTA_BIN}"
    fi
    chmod 0755 "${OMERTA_BIN}"
    BINARY_INSTALLED=1
  fi
fi

if [[ "${BINARY_INSTALLED}" -ne 1 ]]; then
  msg_info "No prebuilt release asset found; building Omerta static binary from source"
  $STD apt-get install -y git
  if declare -F setup_go >/dev/null 2>&1; then
    setup_go
  elif ! command -v go >/dev/null 2>&1; then
    msg_error "Go toolchain is required for source fallback when no release binary is published"
    exit 1
  fi
  export PATH="/usr/local/go/bin:${PATH}"
  git clone --depth 1 --branch "${OMERTA_REF}" "${OMERTA_REPO}" "${TMP_DL}/src" >/dev/null 2>&1
  (
    cd "${TMP_DL}/src"
    CGO_ENABLED=0 GOOS=linux GOARCH="${ARCH}" go build -trimpath -ldflags="-s -w" -o "${OMERTA_BIN}" ./cmd/omerta
  )
  chmod 0755 "${OMERTA_BIN}"
fi
rm -rf "${TMP_DL}"
msg_ok "Deployed Omerta static binary to ${OMERTA_BIN}"

# The engine's update check reads the installed version from this file.
INSTALLED_VERSION="$("${OMERTA_BIN}" version 2>/dev/null | awk '{print $2}' || true)"
if [[ "${INSTALLED_VERSION}" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "${INSTALLED_VERSION}" >"${HOME:-/root}/.omerta"
fi

msg_info "Configuring Omerta environment (${OMERTA_ENV_FILE})"
if [[ ! -f "${OMERTA_ENV_FILE}" ]]; then
  MASTER_KEY="$(openssl rand -base64 32)"
  cat >"${OMERTA_ENV_FILE}" <<EOF
# Omerta Environment Configuration (chmod 0640 root:${OMERTA_USER})
# Back up OMERTA_MASTER_KEY securely — losing it prevents decrypting stored connector secrets.
OMERTA_LISTEN_ADDR=${OMERTA_LISTEN_ADDR}
OMERTA_DB_DRIVER=sqlite
OMERTA_DB_DSN=${OMERTA_DATA_DIR}/omerta.db
OMERTA_MASTER_KEY=${MASTER_KEY}
OMERTA_COOKIE_SECURE=${OMERTA_COOKIE_SECURE}
OMERTA_SYNC_ENABLED=true
OMERTA_SYNC_INTERVAL=6h
OMERTA_AI_PII_MODE=disabled
OMERTA_LOG_LEVEL=info
EOF
  chown "root:${OMERTA_USER}" "${OMERTA_ENV_FILE}"
  chmod 0640 "${OMERTA_ENV_FILE}"
  msg_ok "Generated ${OMERTA_ENV_FILE} with fresh AES-256-GCM master key"
else
  msg_ok "Preserved existing ${OMERTA_ENV_FILE} and OMERTA_MASTER_KEY"
fi

msg_info "Installing hardened systemd service"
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
systemctl enable -q --now omerta.service
msg_ok "Enabled and started omerta.service"

PROBE_ADDR="${OMERTA_LISTEN_ADDR/0.0.0.0:/127.0.0.1:}"
PROBE_ADDR="${PROBE_ADDR/\[::\]:/127.0.0.1:}"
if [[ "${PROBE_ADDR}" == :* ]]; then
  PROBE_ADDR="127.0.0.1${PROBE_ADDR}"
fi
msg_info "Verifying Omerta readiness (http://${PROBE_ADDR}/readyz)"
READY=0
for _ in $(seq 1 15); do
  if curl -fsS "http://${PROBE_ADDR}/readyz" >/dev/null 2>&1; then
    READY=1
    break
  fi
  sleep 1
done
if [[ "${READY}" -ne 1 ]]; then
  msg_error "Omerta failed readiness check on http://${PROBE_ADDR}/readyz"
  exit 1
fi
msg_ok "Verified Omerta readiness"

motd_ssh
customize
cleanup_lxc
