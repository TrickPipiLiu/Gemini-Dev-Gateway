#!/usr/bin/env bash
# Headless CLI-only LaunchAgent installer (installs standalone ~/.local/bin/gdg without the macOS Menu Bar app).
# For the standard macOS desktop experience, use `scripts/build-dmg.sh` or `scripts/install-menubar.sh` instead.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN_DIR="${HOME}/.local/bin"
CONFIG_DIR="${HOME}/.config/gdg"
STATE_DIR="${HOME}/.local/state/gdg"
PLIST_DIR="${HOME}/Library/LaunchAgents"
PLIST_PATH="${PLIST_DIR}/com.local.gdg.plist"
UID_NUM="$(id -u)"

echo "==> Building gdg binary..."
cd "${REPO_ROOT}"
go test ./...
go build -o "${REPO_ROOT}/bin/gdg" ./cmd/gdg

echo "==> Installing binary to ${BIN_DIR}/gdg..."
mkdir -p "${BIN_DIR}" "${CONFIG_DIR}" "${STATE_DIR}" "${PLIST_DIR}"
chmod 700 "${CONFIG_DIR}" "${STATE_DIR}"
install -m 755 "${REPO_ROOT}/bin/gdg" "${BIN_DIR}/gdg"

if [ ! -f "${CONFIG_DIR}/policy.yaml" ]; then
  echo "==> Initializing default policy at ${CONFIG_DIR}/policy.yaml..."
  install -m 600 "${REPO_ROOT}/configs/policy.example.yaml" "${CONFIG_DIR}/policy.yaml"
  echo "    NOTE: Edit ${CONFIG_DIR}/policy.yaml to add your project directories under 'workspaces:'"
else
  echo "==> Keeping existing ${CONFIG_DIR}/policy.yaml"
fi

echo "==> Rendering LaunchAgent plist to ${PLIST_PATH}..."
sed "s|__HOME__|${HOME}|g" "${REPO_ROOT}/deploy/launchd/com.local.gdg.plist.tmpl" > "${PLIST_PATH}"

echo "==> Reloading com.local.gdg via launchctl..."
launchctl bootout "gui/${UID_NUM}" "${PLIST_PATH}" 2>/dev/null || true
launchctl bootstrap "gui/${UID_NUM}" "${PLIST_PATH}"
launchctl kickstart -k "gui/${UID_NUM}/com.local.gdg"

sleep 1
echo "==> Verifying healthz..."
curl -fsS http://127.0.0.1:8770/healthz
echo "==> Done! GDG is running as a LaunchAgent (logs: ${STATE_DIR}/gdg.log)"
