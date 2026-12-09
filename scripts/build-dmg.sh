#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST_DIR="${REPO_ROOT}/dist"
APP_NAME="Gemini Dev Gateway.app"
VOL_NAME="Gemini Dev Gateway"
DMG_PATH="${DIST_DIR}/Gemini-Dev-Gateway.dmg"

bash "${REPO_ROOT}/scripts/build-app.sh"

STAGING_DIR="$(mktemp -d /tmp/gdg-dmg.XXXXXX)"
trap 'rm -rf "${STAGING_DIR}"' EXIT

echo "==> Staging DMG contents..."
cp -R "${DIST_DIR}/${APP_NAME}" "${STAGING_DIR}/${APP_NAME}"
ln -s /Applications "${STAGING_DIR}/Applications"

echo "==> Creating macOS installer image: ${DMG_PATH}..."
rm -f "${DMG_PATH}"
hdiutil create \
  -volname "${VOL_NAME}" \
  -srcfolder "${STAGING_DIR}" \
  -ov \
  -format UDZO \
  -imagekey zlib-level=9 \
  "${DMG_PATH}"

echo "==> Done! Open ${DMG_PATH} and drag '${APP_NAME}' into Applications."
