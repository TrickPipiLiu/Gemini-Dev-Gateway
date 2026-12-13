#!/usr/bin/env bash
set -euo pipefail

# Gemini Dev Gateway 标准化发版辅助脚本
# 用法：
#   ./scripts/release.sh --bump <X.Y.Z> [--build <N>]   同步更新版本号与构建号
#   ./scripts/release.sh --check                        执行发版前全量门禁预检（不修改文件、不打标）
#   ./scripts/release.sh --tag                          预检通过后创建附注标签 vX.Y.Z

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

BUILD_APP_SH="scripts/build-app.sh"
CHECKER_SWIFT="macos/GDGMenuBar/Sources/GDGMenuBarCore/Updater/AppUpdateChecker.swift"

usage() {
  cat <<'EOF'
Gemini Dev Gateway 标准化发版工具

用法:
  ./scripts/release.sh --bump <X.Y.Z> [--build <N>]
      同步更新 scripts/build-app.sh 的 BASE_VERSION 与 AppUpdateChecker.swift 的回退版本号/构建号。
      未指定 --build 时自动将当前构建号加 1。

  ./scripts/release.sh --check
      执行发版前门禁检查（分支、版本号一致性、go vet/test、swift test、shell 语法检查），不产生任何修改。

  ./scripts/release.sh --tag
      执行全部门禁检查（含工作区干净校验），通过后创建附注标签 vX.Y.Z。
EOF
}

read_build_app_version() {
  sed -nE 's/^BASE_VERSION="([^"]+)"$/\1/p' "$BUILD_APP_SH" | head -n 1
}

read_checker_build() {
  python3 - "$CHECKER_SWIFT" <<'PY'
import re, sys
content = open(sys.argv[1], 'r', encoding='utf-8').read()
m = re.search(r'CFBundleVersion[^\n]*\n\s*\.nilIfEmpty \?\? "([^"]+)"', content)
print(m.group(1) if m else "1")
PY
}

bump_version() {
  local new_ver="$1"
  local new_build="${2:-}"

  if [[ ! "$new_ver" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "❌ 版本号格式错误：$new_ver（应为语义化版本号，例如 0.6.0）" >&2
    exit 1
  fi

  local cur_ver cur_build
  cur_ver="$(read_build_app_version)"
  cur_build="$(read_checker_build)"

  if [[ -z "$new_build" ]]; then
    if [[ "$cur_build" =~ ^[0-9]+$ ]]; then
      new_build="$((cur_build + 1))"
    else
      new_build="1"
    fi
  elif [[ ! "$new_build" =~ ^[0-9]+$ ]]; then
    echo "❌ 构建号必须为正整数：$new_build" >&2
    exit 1
  fi

  python3 - "$BUILD_APP_SH" "$CHECKER_SWIFT" "$new_ver" "$new_build" <<'PY'
import re, sys
build_sh, checker_swift, new_ver, new_build = sys.argv[1:5]

sh_content = open(build_sh, 'r', encoding='utf-8').read()
sh_updated, n0 = re.subn(
    r'^BASE_VERSION="[^"]+"$',
    f'BASE_VERSION="{new_ver}"',
    sh_content,
    count=1,
    flags=re.MULTILINE
)
if n0 != 1:
    sys.stderr.write(f"❌ 未能在 {build_sh} 精确匹配 BASE_VERSION\n")
    sys.exit(1)
open(build_sh, 'w', encoding='utf-8').write(sh_updated)

sw_content = open(checker_swift, 'r', encoding='utf-8').read()
sw_updated, n1 = re.subn(
    r'(CFBundleShortVersionString[^\n]*\n\s*\.nilIfEmpty \?\? ")[^"]+(")',
    rf'\g<1>{new_ver}\g<2>',
    sw_content,
    count=1
)
sw_updated, n2 = re.subn(
    r'(CFBundleVersion[^\n]*\n\s*\.nilIfEmpty \?\? ")[^"]+(")',
    rf'\g<1>{new_build}\g<2>',
    sw_updated,
    count=1
)
if n1 != 1 or n2 != 1:
    sys.stderr.write(f"❌ 未能在 {checker_swift} 精确匹配内置回退版本号（n1={n1}, n2={n2}）\n")
    sys.exit(1)
open(checker_swift, 'w', encoding='utf-8').write(sw_updated)
PY

  echo "✓ 版本号已同步：${cur_ver} (${cur_build}) → ${new_ver} (${new_build})"
  echo "  已更新：${BUILD_APP_SH}"
  echo "  已更新：${CHECKER_SWIFT}"
}

run_preflight() {
  local require_clean="$1"
  local ver build tag branch

  ver="$(read_build_app_version)"
  build="$(read_checker_build)"
  tag="v${ver}"
  branch="$(git rev-parse --abbrev-ref HEAD)"

  echo "=== Gemini Dev Gateway 发版前门禁检查 (${tag}, Build ${build}) ==="

  if [[ "$branch" != "main" ]]; then
    echo "❌ 当前分支为 '${branch}'，请在 'main' 分支执行发版。" >&2
    exit 1
  fi
  echo "✓ 当前分支：main"

  if [[ "$require_clean" == "true" ]]; then
    if [[ -n "$(git status --porcelain)" ]]; then
      echo "❌ 工作区存在未提交改动，请先完成提交再创建发布标签。" >&2
      git status --short >&2
      exit 1
    fi
    echo "✓ 工作区干净"
  fi

  python3 - "$CHECKER_SWIFT" "$ver" "$build" <<'PY'
import re, sys
path, ver, build = sys.argv[1], sys.argv[2], sys.argv[3]
content = open(path, 'r', encoding='utf-8').read()
m1 = re.search(r'CFBundleShortVersionString[^\n]*\n\s*\.nilIfEmpty \?\? "([^"]+)"', content)
m2 = re.search(r'CFBundleVersion[^\n]*\n\s*\.nilIfEmpty \?\? "([^"]+)"', content)
if not m1 or m1.group(1) != ver:
    sys.stderr.write(f"❌ {path} 回退版本号 ({m1.group(1) if m1 else 'N/A'}) 与 build-app.sh ({ver}) 不一致！\n")
    sys.exit(1)
if not m2 or m2.group(1) != build:
    sys.stderr.write(f"❌ {path} 回退构建号 ({m2.group(1) if m2 else 'N/A'}) 不一致！\n")
    sys.exit(1)
PY
  echo "✓ build-app.sh 与 AppUpdateChecker.swift 版本号一致：${ver} (${build})"

  echo "→ 正在校验 Shell 脚本语法..."
  bash -n install.sh scripts/build-app.sh scripts/build-dmg.sh scripts/release.sh
  echo "✓ Shell 脚本语法检查通过"

  echo "→ 正在运行 Go vet 与竞态单测..."
  go vet ./...
  go test -race -count=1 ./...
  echo "✓ Go 测试全部通过"

  echo "→ 正在运行 Swift 单元测试..."
  (cd macos/GDGMenuBar && swift test)
  echo "✓ Swift 单元测试全部通过"
}

create_tag() {
  run_preflight "true"

  local ver tag
  ver="$(read_build_app_version)"
  tag="v${ver}"

  if git rev-parse -q --verify "refs/tags/${tag}" >/dev/null; then
    echo "❌ 标签 ${tag} 已存在，请勿重复打标。如需发新版本请先运行 ./scripts/release.sh --bump <X.Y.Z>" >&2
    exit 1
  fi

  git tag -a "$tag" -m "Release ${tag}"
  echo ""
  echo "✓ 已创建附注标签：${tag}"
  echo "  打包命令：GDG_VERSION=${ver} ./scripts/build-dmg.sh --zip --release-version"
  echo "  推送顺序："
  echo "    1. git push origin main"
  echo "    2. git push origin ${tag}"
}

case "${1:-}" in
  --bump)
    [[ $# -ge 2 ]] || { usage; exit 1; }
    new_ver="$2"
    new_build=""
    if [[ "${3:-}" == "--build" ]]; then
      new_build="${4:-}"
    fi
    bump_version "$new_ver" "$new_build"
    ;;
  --check)
    run_preflight "false"
    ;;
  --tag)
    create_tag
    ;;
  -h|--help|"")
    usage
    ;;
  *)
    echo "❌ 未知参数：$1" >&2
    usage
    exit 1
    ;;
esac
