## 变更类型

- [ ] `feat` 新功能
- [ ] `fix` 缺陷修复
- [ ] `refactor` / `perf` 重构或性能优化
- [ ] `docs` 仅文档更新
- [ ] `ci` / `build` / `chore` 工程、打包或发版配置

## 变更说明

- 本次 PR 解决了什么问题或新增了什么能力？

## 自检清单

- [ ] `make vet` 零警告通过
- [ ] `make test`（`go test -race -count=1 ./...`）全量通过
- [ ] `make swift`（`swift build -c release`）与 `(cd macos/GDGMenuBar && swift test)` 通过（如涉及 `macos/GDGMenuBar` 改动）
- [ ] 如涉及脚本或发版流程，已通过 `bash -n` 与 `./scripts/release.sh --check`
- [ ] 已同步更新 `README.md` / `README.en.md` / `CHANGELOG.md` / `docs/`（如适用）
- [ ] 未引入个人用户名、绝对本地路径或敏感凭据
- [ ] 核心安全不变量保持完好（Fail-Closed 默认策略、UDS 独占控制面、工具注解契约）
