#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PKG_DIR="${REPO_ROOT}/macos/GDGMenuBar"
APP_DIR="${HOME}/Applications/GDGMenuBar.app"

echo "==> Building GDGMenuBar (Release)..."
cd "${PKG_DIR}"
swift build -c release

BIN_PATH="$(swift build -c release --show-bin-path)/GDGMenuBar"

echo "==> Packaging ${APP_DIR}..."
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources"
cp "${BIN_PATH}" "${APP_DIR}/Contents/MacOS/GDGMenuBar"
chmod 755 "${APP_DIR}/Contents/MacOS/GDGMenuBar"

cat > "${APP_DIR}/Contents/Info.plist" << 'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>
  <string>GDGMenuBar</string>
  <key>CFBundleDisplayName</key>
  <string>GDG Menu Bar</string>
  <key>CFBundleIdentifier</key>
  <string>com.local.gdg.menubar</string>
  <key>CFBundleVersion</key>
  <string>1</string>
  <key>CFBundleShortVersionString</key>
  <string>0.3.0</string>
  <key>CFBundleExecutable</key>
  <string>GDGMenuBar</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>LSMinimumSystemVersion</key>
  <string>13.0</string>
  <key>LSUIElement</key>
  <true/>
</dict>
</plist>
EOF

echo "==> Restarting GDGMenuBar.app..."
pkill -x GDGMenuBar 2>/dev/null || true
open "${APP_DIR}"
echo "==> Done! Look for the shield icon in your macOS menu bar."
