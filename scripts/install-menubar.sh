#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST_APP="${REPO_ROOT}/dist/Gemini Dev Gateway.app"
TARGET_APP="/Applications/Gemini Dev Gateway.app"
LEGACY_APP="${HOME}/Applications/GDGMenuBar.app"
PLIST_PATH="${HOME}/Library/LaunchAgents/com.local.gdg.plist"
UID_NUM="$(id -u)"

bash "${REPO_ROOT}/scripts/build-app.sh"

echo "==> Stopping menu bar app and LaunchAgent cleanly..."
pkill -x GDGMenuBar 2>/dev/null || true
if [[ -f "${PLIST_PATH}" ]]; then
  launchctl bootout "gui/${UID_NUM}" "${PLIST_PATH}" 2>/dev/null || true
fi

if [[ -d "${LEGACY_APP}" ]]; then
  echo "==> Removing legacy ${LEGACY_APP}..."
  rm -rf "${LEGACY_APP}"
fi

# Clean up any dangling legacy login item for GDGMenuBar
osascript -e 'tell application "System Events" to if exists login item "GDGMenuBar" then delete login item "GDGMenuBar"' 2>/dev/null || true

STAGE_APP="/Applications/.Gemini Dev Gateway.app.staging.$$"
BACKUP_APP="/Applications/.Gemini Dev Gateway.app.backup.$$"
cleanup() {
  rm -rf "${STAGE_APP}"
  if [[ -d "${BACKUP_APP}" && ! -d "${TARGET_APP}" ]]; then
    mv "${BACKUP_APP}" "${TARGET_APP}"
  fi
}
trap cleanup EXIT

echo "==> Staging and atomically replacing ${TARGET_APP}..."
ditto "${DIST_APP}" "${STAGE_APP}"
if [[ -d "${TARGET_APP}" ]]; then
  mv "${TARGET_APP}" "${BACKUP_APP}"
fi
mv "${STAGE_APP}" "${TARGET_APP}"
rm -rf "${BACKUP_APP}"
touch "${TARGET_APP}"

echo "==> Syncing CLI binary to ${HOME}/.local/bin/gdg..."
mkdir -p "${HOME}/.local/bin"
install -m 755 "${TARGET_APP}/Contents/MacOS/gdg" "${HOME}/.local/bin/gdg"

echo "==> Launching ${TARGET_APP} (auto-bootstraps bundled gdg daemon)..."
open "${TARGET_APP}"
echo "==> Done! Gemini Dev Gateway is installed in /Applications and running in your menu bar."
