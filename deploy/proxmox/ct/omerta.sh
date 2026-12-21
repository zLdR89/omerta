#!/usr/bin/env bash
# Copyright (c) 2021-2026 community-scripts ORG / Omerta Contributors
# Author: Omerta Contributors
# License: AGPL-3.0
# Source: https://github.com/zLdR89/omerta
#
# Proxmox VE Helper-Scripts compatible LXC creation & in-place update script.
#
# Usage on the Proxmox VE host (one-liner, needs a publicly readable repository):
#   bash -c "$(curl -fsSL https://raw.githubusercontent.com/zLdR89/omerta/main/deploy/proxmox/ct/omerta.sh)"
#
# Usage from a local copy (ct/ and install/ must stay side by side; the engine
# then picks up install/omerta-install.sh from disk):
#   bash deploy/proxmox/ct/omerta.sh
#
# Fork or mirror: point COMMUNITY_SCRIPTS_URL at the directory holding ct/ and install/.
#
# Generator / resource overrides:
#   Default (core binary only): 1 vCPU, 512 MB RAM, 4 GB disk
#   With optional portal-sync sidecar (Amazon Visa / Openbank Pay on-demand Chromium):
#   var_cpu=2 var_ram=1024 var_disk=8 bash deploy/proxmox/ct/omerta.sh

# Where the engine fetches install/omerta-install.sh when there is no local copy.
export COMMUNITY_SCRIPTS_URL="${COMMUNITY_SCRIPTS_URL:-https://raw.githubusercontent.com/zLdR89/omerta/main/deploy/proxmox}"
COMMUNITY_SCRIPTS_CORE_URL="${COMMUNITY_SCRIPTS_CORE_URL:-https://raw.githubusercontent.com/community-scripts/core/main}"
OMERTA_RELEASE_REPO="${OMERTA_RELEASE_REPO:-zLdR89/omerta}"
OMERTA_RELEASE_BASE_URL="${OMERTA_RELEASE_BASE_URL:-https://github.com/${OMERTA_RELEASE_REPO}/releases/latest/download}"
OMERTA_RELEASE_URL="${OMERTA_RELEASE_URL:-}"

# shellcheck disable=SC1090
source <(curl -fsSL "${COMMUNITY_SCRIPTS_CORE_URL}/core/build.func")

APP="Omerta"
var_tags="${var_tags:-finance;banking}"
var_cpu="${var_cpu:-1}"
var_ram="${var_ram:-512}"
var_disk="${var_disk:-4}"
var_os="${var_os:-debian}"
var_version="${var_version:-12}"
var_unprivileged="${var_unprivileged:-1}"

header_info "$APP"
variables
color
catch_errors

function detect_omerta_arch() {
  local raw_arch
  if command -v dpkg >/dev/null 2>&1; then
    raw_arch="$(dpkg --print-architecture)"
  else
    raw_arch="$(uname -m)"
  fi
  case "${raw_arch}" in
    amd64 | x86_64) echo "amd64" ;;
    arm64 | aarch64) echo "arm64" ;;
    *)
      msg_error "Unsupported architecture: ${raw_arch} (supported: amd64, arm64)"
      exit 1
      ;;
  esac
}

function omerta_readyz_url() {
  local listen_addr="127.0.0.1:8080"
  if [[ -r /etc/omerta/omerta.env ]]; then
    local configured
    configured="$(awk -F= '/^[[:space:]]*OMERTA_LISTEN_ADDR=/{val=$2} END{print val}' /etc/omerta/omerta.env | tr -d '[:space:]"'"'"'')"
    if [[ -n "${configured}" ]]; then
      listen_addr="${configured}"
    fi
  fi
  listen_addr="${listen_addr/0.0.0.0:/127.0.0.1:}"
  listen_addr="${listen_addr/\[::\]:/127.0.0.1:}"
  if [[ "${listen_addr}" == :* ]]; then
    listen_addr="127.0.0.1${listen_addr}"
  fi
  echo "http://${listen_addr}/readyz"
}

function update_script() {
  header_info
  check_container_storage
  check_container_resources

  if [[ ! -x /usr/local/bin/omerta ]]; then
    msg_error "No ${APP} Installation Found!"
    exit 1
  fi

  local arch asset_name download_url checksums_url tmp_dir current_ver ready_url
  arch="$(detect_omerta_arch)"
  asset_name="omerta-linux-${arch}"
  current_ver="$(/usr/local/bin/omerta version 2>/dev/null | awk '{print $2}' || echo "unknown")"

  if [[ -z "${OMERTA_RELEASE_URL}" ]] && declare -F check_for_gh_release >/dev/null 2>&1; then
    if ! check_for_gh_release "omerta" "${OMERTA_RELEASE_REPO}"; then
      msg_ok "${APP} (${current_ver}) is already up to date."
      exit 0
    fi
  fi

  download_url="${OMERTA_RELEASE_URL:-${OMERTA_RELEASE_BASE_URL}/${asset_name}}"
  checksums_url="${OMERTA_RELEASE_BASE_URL}/SHA256SUMS"

  tmp_dir="$(mktemp -d)"
  # shellcheck disable=SC2064
  trap "rm -rf '${tmp_dir}'" RETURN

  msg_info "Downloading ${APP} static binary (${arch})"
  if ! curl -fsSL "${download_url}" -o "${tmp_dir}/${asset_name}"; then
    msg_error "Failed to download ${APP} release from ${download_url}"
    exit 1
  fi

  if [[ -z "${OMERTA_RELEASE_URL}" ]]; then
    if curl -fsSL "${checksums_url}" -o "${tmp_dir}/SHA256SUMS" 2>/dev/null; then
      if grep -q " ${asset_name}\$" "${tmp_dir}/SHA256SUMS"; then
        if ! (cd "${tmp_dir}" && grep " ${asset_name}\$" SHA256SUMS | sha256sum -c - >/dev/null 2>&1); then
          msg_error "SHA-256 checksum verification failed for ${asset_name}"
          exit 1
        fi
        msg_ok "Downloaded and verified ${asset_name} (SHA-256)"
      else
        msg_ok "Downloaded ${asset_name}"
      fi
    else
      msg_ok "Downloaded ${asset_name}"
    fi
  else
    msg_ok "Downloaded ${asset_name}"
  fi

  msg_info "Stopping ${APP} service"
  systemctl stop omerta.service
  msg_ok "Stopped ${APP} service"

  msg_info "Updating /usr/local/bin/omerta (preserving /etc/omerta/omerta.env and /var/lib/omerta)"
  install -m 0755 "${tmp_dir}/${asset_name}" /usr/local/bin/omerta
  msg_ok "Updated /usr/local/bin/omerta"

  msg_info "Starting ${APP} service"
  systemctl start omerta.service
  msg_ok "Started ${APP} service"

  ready_url="$(omerta_readyz_url)"
  msg_info "Verifying ${APP} readiness (${ready_url})"
  local ok=0
  for _ in $(seq 1 15); do
    if curl -fsS "${ready_url}" >/dev/null 2>&1; then
      ok=1
      break
    fi
    sleep 1
  done
  if [[ "${ok}" -ne 1 ]]; then
    msg_error "${APP} did not pass readiness check at ${ready_url}; inspect 'journalctl -u omerta -n 50'"
    exit 1
  fi
  msg_ok "Verified ${APP} readiness (${ready_url})"

  if [[ -n "${CHECK_UPDATE_RELEASE:-}" ]]; then
    echo "${CHECK_UPDATE_RELEASE}" >~/.omerta
  fi
  msg_ok "Updated ${APP} successfully"
  exit 0
}

start
build_container
description

msg_ok "Completed successfully!\n"
echo -e "${CREATING}${GN}${APP} setup has been successfully initialized!${CL}"
echo -e "${INFO}${YW} Container IP:${CL} ${BL}${IP}${CL}"
echo -e "${INFO}${YW} Default Listen Address:${CL} ${BL}127.0.0.1:8080${CL} (loopback only; override OMERTA_LISTEN_ADDR in /etc/omerta/omerta.env for LAN reverse proxy)"
echo -e "${INFO}${YW} Security Posture:${CL} Place ${APP} behind an HTTPS reverse proxy or WireGuard/Tailscale VPN and set ${BL}OMERTA_COOKIE_SECURE=true${CL}."
echo -e "${INFO}${YW} Backup Reminder:${CL} Back up ${BL}/etc/omerta/omerta.env${CL} securely (contains OMERTA_MASTER_KEY) and ${BL}/var/lib/omerta${CL}."
