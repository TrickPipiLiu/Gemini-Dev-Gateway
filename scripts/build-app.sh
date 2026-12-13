#!/usr/bin/env bash
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PKG_DIR="${REPO_ROOT}/macos/GDGMenuBar"
DIST_DIR="${REPO_ROOT}/dist"
APP_NAME="Gemini Dev Gateway.app"
APP_DIR="${DIST_DIR}/${APP_NAME}"
BASE_VERSION="0.6.0"
BASE_BUILD="1"
GIT_SHA="$(git -C "${REPO_ROOT}" rev-parse --short HEAD 2>/dev/null || echo "dev")"
BUILD_TS="$(date +%Y%m%d.%H%M%S)"
VERSION="${GDG_VERSION:-${BASE_VERSION}-${GIT_SHA}}"
BUILD_NUM="${GDG_BUILD:-${BUILD_TS}}"
CODESIGN_IDENTITY="${CODESIGN_IDENTITY:--}"
EMIT_ZIP=false

for arg in "$@"; do
  case "$arg" in
    --zip)
      EMIT_ZIP=true
      ;;
    --release-version)
      VERSION="${GDG_VERSION:-${BASE_VERSION}}"
      BUILD_NUM="${GDG_BUILD:-${BASE_BUILD}}"
      ;;
    -h|--help)
      echo "Usage: $0 [--zip] [--release-version]"
      exit 0
      ;;
    *)
      echo "Error: unknown argument: ${arg}" >&2
      exit 1
      ;;
  esac
done

echo "==> Building gdg daemon (Go)..."
cd "${REPO_ROOT}"
mkdir -p "${DIST_DIR}"
go build -ldflags="-s -w -X main.Version=${VERSION}" -o "${DIST_DIR}/gdg" ./cmd/gdg

echo "==> Building GDGMenuBar (Swift Release)..."
cd "${PKG_DIR}"
swift build -c release
UI_BIN="$(swift build -c release --show-bin-path)/GDGMenuBar"

ICON_SRC="${PKG_DIR}/Resources/AppIcon.icns"
if [[ ! -f "${ICON_SRC}" && -f "${REPO_ROOT}/scripts/generate-icon.swift" ]]; then
  echo "==> Generating AppIcon.icns..."
  swift "${REPO_ROOT}/scripts/generate-icon.swift" "${PKG_DIR}/Resources"
fi

echo "==> Assembling self-contained bundle: ${APP_DIR}..."
rm -rf "${APP_DIR}"
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources/zh-Hans.lproj" "${APP_DIR}/Contents/Resources/en.lproj"

cp "${UI_BIN}" "${APP_DIR}/Contents/MacOS/GDGMenuBar"
cp "${DIST_DIR}/gdg" "${APP_DIR}/Contents/MacOS/gdg"
chmod 755 "${APP_DIR}/Contents/MacOS/GDGMenuBar" "${APP_DIR}/Contents/MacOS/gdg"
rm -f "${DIST_DIR}/gdg"

if [[ -f "${ICON_SRC}" ]]; then
  cp "${ICON_SRC}" "${APP_DIR}/Contents/Resources/AppIcon.icns"
fi
if [[ -f "${REPO_ROOT}/configs/policy.example.yaml" ]]; then
  cp "${REPO_ROOT}/configs/policy.example.yaml" "${APP_DIR}/Contents/Resources/policy.example.yaml"
fi

cat > "${APP_DIR}/Contents/Info.plist" << EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>
  <string>Gemini Dev Gateway</string>
  <key>CFBundleDisplayName</key>
  <string>Gemini Dev Gateway</string>
  <key>CFBundleIdentifier</key>
  <string>com.local.gdg.app</string>
  <key>CFBundleVersion</key>
  <string>${BUILD_NUM}</string>
  <key>CFBundleShortVersionString</key>
  <string>${VERSION}</string>
  <key>CFBundleExecutable</key>
  <string>GDGMenuBar</string>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleDevelopmentRegion</key>
  <string>zh-Hans</string>
  <key>CFBundleLocalizations</key>
  <array>
    <string>zh-Hans</string>
    <string>en</string>
  </array>
  <key>LSApplicationCategoryType</key>
  <string>public.app-category.developer-tools</string>
  <key>LSMinimumSystemVersion</key>
  <string>13.0</string>
  <key>LSUIElement</key>
  <true/>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
EOF

echo "==> Signing ${APP_NAME} inside-out (identity: ${CODESIGN_IDENTITY})..."
CODESIGN_FLAGS=(--force --sign "${CODESIGN_IDENTITY}")
if [[ "${CODESIGN_IDENTITY}" != "-" ]]; then
  CODESIGN_FLAGS+=(--options runtime --timestamp)
fi
codesign "${CODESIGN_FLAGS[@]}" "${APP_DIR}/Contents/MacOS/gdg"
codesign "${CODESIGN_FLAGS[@]}" "${APP_DIR}/Contents/MacOS/GDGMenuBar"
codesign "${CODESIGN_FLAGS[@]}" "${APP_DIR}"
touch "${APP_DIR}"

echo "==> Built: ${APP_DIR} (v${VERSION} build ${BUILD_NUM})"

if [[ "${EMIT_ZIP}" == "true" ]]; then
  ZIP_NAME="Gemini-Dev-Gateway-v${VERSION}.zip"
  ZIP_PATH="${DIST_DIR}/${ZIP_NAME}"
  SHA_PATH="${ZIP_PATH}.sha256"
  rm -f "${ZIP_PATH}" "${SHA_PATH}"
  echo "==> Packaging flat self-update ZIP: ${ZIP_PATH}..."
  (
    cd "${DIST_DIR}"
    /usr/bin/ditto -c -k --sequesterRsrc --keepParent "${APP_NAME}" "${ZIP_PATH}"
    /usr/bin/shasum -a 256 "${ZIP_NAME}" > "${SHA_PATH}"
  )
  echo "==> SHA-256: $(cat "${SHA_PATH}")"
fi
