#!/usr/bin/env bash
set -euo pipefail

# Gemini Dev Gateway 标准化发版辅助脚本
# 用法：
#   ./scripts/release.sh --bump <X.Y.Z> [--build <N>]   同步版本号/构建号与文档单一来源
#   ./scripts/release.sh --check                        执行发版前全量门禁预检（不修改文件、不打标）
#   ./scripts/release.sh --tag                          预检通过后以 RELEASE_NOTES 创建附注标签 vX.Y.Z

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

BUILD_APP_SH="scripts/build-app.sh"
CHECKER_SWIFT="macos/GDGMenuBar/Sources/GDGMenuBarCore/Updater/AppUpdateChecker.swift"
RELEASE_NOTES="docs/RELEASE_NOTES.md"
CHANGELOG="CHANGELOG.md"

usage() {
  cat <<'EOF'
Gemini Dev Gateway 标准化发版工具

用法:
  ./scripts/release.sh --bump <X.Y.Z> [--build <N>]
      同步更新 scripts/build-app.sh 的 BASE_VERSION / BASE_BUILD 与
      AppUpdateChecker.swift 的回退版本号/构建号。
      未指定 --build 时自动将当前 BASE_BUILD 加 1。

  ./scripts/release.sh --check
      执行发版前门禁检查（分支、版本/构建号一致性、发布说明与文档同步、
      shell 语法、go vet/test、swift test），不产生任何修改。

  ./scripts/release.sh --tag
      执行全部门禁检查（含工作区干净校验），通过后以 docs/RELEASE_NOTES.md
      创建附注标签 vX.Y.Z，并输出标准的分步推送命令。
EOF
}

fail() {
  echo "❌ $*" >&2
  exit 1
}

read_build_app_version() {
  sed -nE 's/^BASE_VERSION="([^"]+)"$/\1/p' "$BUILD_APP_SH" | head -n 1
}

read_build_app_build() {
  sed -nE 's/^BASE_BUILD="([^"]+)"$/\1/p' "$BUILD_APP_SH" | head -n 1
}

read_checker_version() {
  python3 - "$CHECKER_SWIFT" <<'PY'
import re, sys
content = open(sys.argv[1], 'r', encoding='utf-8').read()
m = re.search(r'CFBundleShortVersionString[^\n]*\n\s*\.nilIfEmpty \?\? "([^"]+)"', content)
print(m.group(1) if m else "")
PY
}

read_checker_build() {
  python3 - "$CHECKER_SWIFT" <<'PY'
import re, sys
content = open(sys.argv[1], 'r', encoding='utf-8').read()
m = re.search(r'CFBundleVersion[^\n]*\n\s*\.nilIfEmpty \?\? "([^"]+)"', content)
print(m.group(1) if m else "")
PY
}

bump_version() {
  local new_ver="$1"
  local new_build="${2:-}"

  if [[ ! "$new_ver" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    fail "版本号格式错误：$new_ver（应为语义化版本号，例如 0.6.1）"
  fi

  local cur_ver cur_build
  cur_ver="$(read_build_app_version)"
  cur_build="$(read_build_app_build)"

  if [[ -z "$new_build" ]]; then
    if [[ "$cur_build" =~ ^[0-9]+$ ]]; then
      new_build="$((cur_build + 1))"
    else
      new_build="1"
    fi
  elif [[ ! "$new_build" =~ ^[0-9]+$ ]]; then
    fail "构建号必须为正整数：$new_build"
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
sh_updated, nb = re.subn(
    r'^BASE_BUILD="[^"]+"$',
    f'BASE_BUILD="{new_build}"',
    sh_updated,
    count=1,
    flags=re.MULTILINE
)
if n0 != 1 or nb != 1:
    sys.stderr.write(f"❌ 未能在 {build_sh} 精确匹配 BASE_VERSION / BASE_BUILD（n0={n0}, nb={nb}）\n")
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
  echo ""
  echo "下一步："
  echo "  1. 更新 ${RELEASE_NOTES}（必须包含 v${new_ver} 发布说明）"
  echo "  2. 更新 ${CHANGELOG}（新增 ## [${new_ver}] - YYYY-MM-DD）"
  echo "  3. 更新 README.md / README.en.md 的 GDG_VERSION=${new_ver}"
  echo "  4. 更新 SECURITY.md / docs/SECURITY.en.md 的支持版本表（${new_ver%.*}.x）"
  echo "  5. 提交后运行 ./scripts/release.sh --check"
}

check_docs() {
  local ver="$1"
  local tag="v${ver}"
  local minor="${ver%.*}"
  local f

  [[ -f "$RELEASE_NOTES" ]] || fail "缺少 ${RELEASE_NOTES}！"
  grep -qF "$tag" "$RELEASE_NOTES" || fail "${RELEASE_NOTES} 未包含版本号 ${tag}！"
  echo "✓ ${RELEASE_NOTES} 已包含 ${tag} 发布说明"

  grep -qF "## [${ver}]" "$CHANGELOG" || fail "${CHANGELOG} 未包含 '## [${ver}]' 段落！"
  echo "✓ ${CHANGELOG} 已包含 v${ver} 变更记录"

  for f in README.md README.en.md; do
    grep -qF "GDG_VERSION=${ver}" "$f" || fail "${f} 未包含 GDG_VERSION=${ver} 版本示例！"
  done
  echo "✓ README.md / README.en.md 版本示例已同步：GDG_VERSION=${ver}"

  for f in SECURITY.md docs/SECURITY.en.md; do
    grep -qF "\`${minor}.x\`" "$f" || fail "${f} 支持版本表未包含 \`${minor}.x\`！"
  done
  echo "✓ SECURITY.md / docs/SECURITY.en.md 支持版本表已同步：${minor}.x"
}

run_preflight() {
  local require_clean="$1"
  local ver build tag branch

  ver="$(read_build_app_version)"
  build="$(read_build_app_build)"
  tag="v${ver}"
  branch="$(git rev-parse --abbrev-ref HEAD)"

  [[ -n "$ver" ]] || fail "无法从 ${BUILD_APP_SH} 读取 BASE_VERSION。"
  [[ -n "$build" ]] || fail "无法从 ${BUILD_APP_SH} 读取 BASE_BUILD。"

  echo "=== Gemini Dev Gateway 发版前门禁检查 (${tag}, Build ${build}) ==="

  if [[ "$branch" != "main" ]]; then
    fail "当前分支为 '${branch}'，请在 'main' 分支执行发版。"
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

  local checker_ver checker_build
  checker_ver="$(read_checker_version)"
  checker_build="$(read_checker_build)"

  if [[ "$checker_ver" != "$ver" ]]; then
    fail "${CHECKER_SWIFT} 回退版本号 (${checker_ver:-N/A}) 与 build-app.sh (${ver}) 不一致！请运行 ./scripts/release.sh --bump ${ver} --build ${build}"
  fi
  if [[ "$checker_build" != "$build" ]]; then
    fail "${CHECKER_SWIFT} 回退构建号 (${checker_build:-N/A}) 与 build-app.sh (${build}) 不一致！请运行 ./scripts/release.sh --bump ${ver} --build ${build}"
  fi
  echo "✓ build-app.sh 与 AppUpdateChecker.swift 版本/构建号一致：${ver} (${build})"

  check_docs "$ver"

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
    fail "标签 ${tag} 已存在，请勿重复打标。如需发新版本请先运行 ./scripts/release.sh --bump <X.Y.Z>"
  fi

  git tag -a "$tag" -F "$RELEASE_NOTES"
  echo ""
  echo "✓ 已创建附注标签：${tag}（说明取自 ${RELEASE_NOTES}）"
  echo ""
  echo "请按以下分步顺序推送（避免 main CI 与 Release CI 同时争抢 macOS Runner）："
  echo "  1. 先推送主分支：git push origin main"
  echo "  2. 确认 main CI 通过后，再推送发布标签：git push origin ${tag}"
  echo ""
  echo "本地预打包验证（可选）："
  echo "  ./scripts/build-dmg.sh --zip --release-version"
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
