#!/usr/bin/env bash
set -euo pipefail

# Gemini Dev Gateway 安装 / 升级脚本（纯原生安全校验：URL 白名单 + 强制 SHA-256 + codesign + 原子回滚）
# 用法：
#   ./install.sh
#   ./install.sh --sign-identity "<Local Signing Certificate>"

REPO="TrickPipiLiu/Gemini-Dev-Gateway"
APP_NAME="Gemini Dev Gateway.app"
EXECUTABLE_NAME="GDGMenuBar"
EXPECTED_BUNDLE_ID="com.local.gdg.app"
API_URL="https://api.github.com/repos/${REPO}/releases/latest"
SIGN_IDENTITY=""

while [[ $# -gt 0 ]]; do
    case "$1" in
        --sign-identity)
            SIGN_IDENTITY="${2:-}"
            if [[ -z "${SIGN_IDENTITY}" ]]; then
                echo "Error: --sign-identity 需要指定证书名称。" >&2
                exit 1
            fi
            shift 2
            ;;
        -h|--help)
            cat <<'EOF'
Gemini Dev Gateway 安装 / 升级脚本

选项:
  --sign-identity <name>  可选：使用本机钥匙串中已有的代码签名证书重签应用
  -h, --help              显示此帮助信息
EOF
            exit 0
            ;;
        *)
            echo "Error: 未知参数：$1" >&2
            exit 1
            ;;
    esac
done

if [[ "$(uname -s)" != "Darwin" ]]; then
    echo "Error: Gemini Dev Gateway 仅支持 macOS 13.0 及以上系统。" >&2
    exit 1
fi

echo "==> 正在查询 Gemini Dev Gateway 最新版本..."
RELEASE_JSON="$(curl -fsSL -H "Accept: application/vnd.github+json" -H "User-Agent: GDG-Installer" "${API_URL}")"

read -r TAG_NAME ZIP_URL SHA_URL < <(
    python3 -c '
import json, sys
data = json.loads(sys.stdin.read())
tag = data.get("tag_name", "")
assets = data.get("assets", [])

zips = []
shas = {}
for a in assets:
    name = a.get("name", "")
    url = a.get("browser_download_url", "")
    lower = name.lower()
    if lower.endswith(".zip") and ("gemini-dev-gateway" in lower or "gdg" in lower):
        zips.append((name, url))
    elif lower.endswith(".zip.sha256") and ("gemini-dev-gateway" in lower or "gdg" in lower):
        shas[lower] = url

chosen_name, chosen_zip = "", ""
for name, url in zips:
    if "-v" in name.lower():
        chosen_name, chosen_zip = name, url
        break
if not chosen_zip and zips:
    chosen_name, chosen_zip = zips[0]

chosen_sha = shas.get(f"{chosen_name.lower()}.sha256", "") if chosen_name else ""
print(tag, chosen_zip, chosen_sha)
' <<< "${RELEASE_JSON}"
)

if [[ -z "${ZIP_URL}" || -z "${SHA_URL}" ]]; then
    echo "Error: 未在最新 Release 中找到完整的 Gemini Dev Gateway ZIP 安装包或精确配对的 SHA-256 校验文件。" >&2
    exit 1
fi

validate_github_url() {
    local url="$1"
    python3 - "${url}" "${REPO}" <<'PY'
import sys
from urllib.parse import urlparse

url, repo = sys.argv[1], sys.argv[2].lower()
lower = url.lower()
if ".." in lower or "%2e%2e" in lower:
    sys.exit(1)

parsed = urlparse(url)
if parsed.scheme != "https":
    sys.exit(1)

host = (parsed.hostname or "").lower()
if host == "github.com":
    if not parsed.path.lower().startswith(f"/{repo}/releases/"):
        sys.exit(1)
elif host not in ("objects.githubusercontent.com", "release-assets.githubusercontent.com"):
    sys.exit(1)
PY
}

if ! validate_github_url "${ZIP_URL}"; then
    echo "Error: 拒绝不受信的下载链接：${ZIP_URL}" >&2
    exit 1
fi
if ! validate_github_url "${SHA_URL}"; then
    echo "Error: 拒绝不受信的校验链接：${SHA_URL}" >&2
    exit 1
fi

TMP_DIR="$(mktemp -d -t gdg-install)"
chmod 700 "${TMP_DIR}"
cleanup() {
    rm -rf "${TMP_DIR}"
}
trap cleanup EXIT

ZIP_FILE="${TMP_DIR}/Gemini-Dev-Gateway-${TAG_NAME}.zip"
echo "==> 正在下载 Gemini Dev Gateway ${TAG_NAME}..."
curl -fL --progress-bar "${ZIP_URL}" -o "${ZIP_FILE}"

echo "==> 正在校验 SHA-256 完整性..."
EXPECTED_SHA="$(curl -fsSL "${SHA_URL}" | awk '{print $1}')"
if [[ ! "${EXPECTED_SHA}" =~ ^[0-9a-fA-F]{64}$ ]]; then
    echo "Error: 无效的 SHA-256 校验值，已中止安装。" >&2
    exit 1
fi
EXPECTED_SHA_LOWER="$(printf '%s' "${EXPECTED_SHA}" | tr '[:upper:]' '[:lower:]')"
ACTUAL_SHA="$(/usr/bin/shasum -a 256 "${ZIP_FILE}" | awk '{print $1}' | tr '[:upper:]' '[:lower:]')"
if [[ "${EXPECTED_SHA_LOWER}" != "${ACTUAL_SHA}" ]]; then
    echo "Error: SHA-256 校验失败（期望 ${EXPECTED_SHA_LOWER}，实际 ${ACTUAL_SHA}）。" >&2
    exit 1
fi
echo "    SHA-256 校验通过 ✓"

echo "==> 正在解压安装包..."
EXTRACT_DIR="${TMP_DIR}/extracted"
mkdir -p "${EXTRACT_DIR}"
/usr/bin/ditto -x -k "${ZIP_FILE}" "${EXTRACT_DIR}"

FOUND_APP=""
if [[ -d "${EXTRACT_DIR}/${APP_NAME}" && ! -L "${EXTRACT_DIR}/${APP_NAME}" ]]; then
    FOUND_APP="${EXTRACT_DIR}/${APP_NAME}"
else
    for sub in "${EXTRACT_DIR}"/*; do
        if [[ -d "${sub}" && ! -L "${sub}" && -d "${sub}/${APP_NAME}" && ! -L "${sub}/${APP_NAME}" ]]; then
            FOUND_APP="${sub}/${APP_NAME}"
            break
        fi
    done
fi

if [[ -z "${FOUND_APP}" || ! -d "${FOUND_APP}" ]]; then
    echo "Error: 解压包内未找到有效的 ${APP_NAME}。" >&2
    exit 1
fi

ACTUAL_BUNDLE_ID="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "${FOUND_APP}/Contents/Info.plist" 2>/dev/null || true)"
if [[ "${ACTUAL_BUNDLE_ID}" != "${EXPECTED_BUNDLE_ID}" ]]; then
    echo "Error: 应用 Bundle Identifier 不匹配（${ACTUAL_BUNDLE_ID}），已中止安装。" >&2
    exit 1
fi

echo "==> 正在验证应用代码签名..."
if ! /usr/bin/codesign --verify --deep --strict "${FOUND_APP}" >/dev/null 2>&1; then
    echo "Error: 应用代码签名验证失败，已中止安装。" >&2
    exit 1
fi
echo "    代码签名验证通过 ✓"

if [[ -n "${SIGN_IDENTITY}" ]]; then
    echo "==> 正在使用本机证书「${SIGN_IDENTITY}」重签应用..."
    /usr/bin/codesign --force --timestamp=none --sign "${SIGN_IDENTITY}" "${FOUND_APP}/Contents/MacOS/gdg"
    /usr/bin/codesign --force --timestamp=none --sign "${SIGN_IDENTITY}" "${FOUND_APP}/Contents/MacOS/${EXECUTABLE_NAME}"
    /usr/bin/codesign --force --timestamp=none --sign "${SIGN_IDENTITY}" "${FOUND_APP}"
    /usr/bin/codesign --verify --deep --strict "${FOUND_APP}"
    echo "    重签校验通过 ✓"
fi

if [[ -w "/Applications" ]]; then
    TARGET_DIR="/Applications"
else
    TARGET_DIR="${HOME}/Applications"
    mkdir -p "${TARGET_DIR}"
fi
TARGET_APP="${TARGET_DIR}/${APP_NAME}"

if pgrep -x "${EXECUTABLE_NAME}" >/dev/null 2>&1; then
    echo "==> 正在温和关闭旧版 Gemini Dev Gateway..."
    /usr/bin/osascript -e 'tell application "Gemini Dev Gateway" to quit' >/dev/null 2>&1 || true
    for _ in $(seq 1 25); do
        if ! pgrep -x "${EXECUTABLE_NAME}" >/dev/null 2>&1; then
            break
        fi
        sleep 0.2
    done
fi

echo "==> 正在安装到 ${TARGET_APP}..."
BACKUP_APP="${TMP_DIR}/GDG-backup.app"
if [[ -d "${TARGET_APP}" ]]; then
    mv "${TARGET_APP}" "${BACKUP_APP}"
fi

if mv "${FOUND_APP}" "${TARGET_APP}"; then
    echo "==> 安装完成！正在启动 Gemini Dev Gateway ${TAG_NAME}..."
    /usr/bin/open -a "${TARGET_APP}"
    echo "✅ Gemini Dev Gateway ${TAG_NAME} 已启动（后台守护进程将自动收敛升级，后续可在应用内一键自动更新）。"
else
    if [[ -d "${BACKUP_APP}" ]]; then
        mv "${BACKUP_APP}" "${TARGET_APP}" || true
    fi
    echo "Error: 安装失败，已自动恢复旧版本。" >&2
    exit 1
fi
