#!/usr/bin/env bash
set -euo pipefail

UID_NUM="$(id -u)"
PLIST_PATH="${HOME}/Library/LaunchAgents/com.local.gdg.plist"
TARGET_APP="/Applications/Gemini Dev Gateway.app"
LEGACY_APP="${HOME}/Applications/GDGMenuBar.app"
PURGE="${1:-}"

echo "==> Stopping Gemini Dev Gateway..."
pkill -x GDGMenuBar 2>/dev/null || true
osascript -e 'tell application "System Events" to if exists login item "GDGMenuBar" then delete login item "GDGMenuBar"' 2>/dev/null || true
launchctl bootout "gui/${UID_NUM}" "${PLIST_PATH}" 2>/dev/null || true
rm -f "${PLIST_PATH}"

echo "==> Removing application bundles..."
rm -rf "${TARGET_APP}" "${LEGACY_APP}" "${HOME}/.local/bin/gdg" "${HOME}/.local/run/gdg.sock"

if [[ "${PURGE}" == "--purge" ]]; then
  echo "==> Purging config and state (~/.config/gdg, ~/.local/state/gdg)..."
  rm -rf "${HOME}/.config/gdg" "${HOME}/.local/state/gdg"
else
  echo "==> Preserved user config at ~/.config/gdg/policy.yaml (pass --purge to delete)."
fi

echo "==> Uninstalled Gemini Dev Gateway."
