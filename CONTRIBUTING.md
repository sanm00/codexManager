# 参与开发

欢迎用中文或英文提交问题和改进。涉及账号隔离、凭据泄漏或误删数据的报告请先阅读 [安全说明](SECURITY.md)。

## 复现开发环境

在包含 `go.mod` 的目录运行以下命令。需要 Go 1.23+、make、Bash、Python 3、awk、grep、seq 和可供 CGO 使用的 C 编译器。首次构建需要下载 Go 模块。常规测试不需要安装 Codex 或登录账号。

```bash
make build
./bin/cxm --help
make check
```

只调试账号管理时，可以在当前终端的子 Shell 中使用临时目录。退出子 Shell 后会恢复原环境。

```bash
(
  set -eu
  CM_HOME="$(mktemp -d)"
  export CM_HOME
  ./bin/cxm init
  ./bin/cxm add demo
  ./bin/cxm accounts
  ./bin/cxm ps
  printf '测试数据保留在 %s\n' "$CM_HOME"
)
```

需要多次复用开发账号时，使用 `./dev.sh`。它将数据放在项目的 `.dev/`。显式传入 `--home` 会覆盖这个隔离设置。通过开发脚本执行登录或会话命令时会调用真实 Codex。

## 修改与验证

| 修改范围 | 重点检查 |
| --- | --- |
| 账号、配置或迁移 | 保留已有数据，覆盖重复操作、坏配置和权限错误，同步示例 |
| 原生参数和环境变量 | 保留参数边界与退出码，使用假凭据测试隔离 |
| 并发、锁或进程识别 | 在 `scripts/integration.sh` 覆盖跨进程行为，说明实际运行过的操作系统 |
| 交互界面 | 单测覆盖按键和取消，手动检查终端恢复，截图需脱敏 |

- 使用 `make fmt` 格式化。定位问题可执行 `go test ./internal/cxm -run TestAccountLifecycle -v` 或 `make integration`。
- 修改依赖后运行 `go mod tidy` 并审阅 `go.mod` 和 `go.sum` 的差异。
- 提交前运行 `make check`，它检查格式、脚本语法、模块一致性、竞态、静态分析，并用临时目录中的模拟 Codex 进行集成测试。完整流程见 [CI](.github/workflows/ci.yml)。
- 一个 PR 集中解决一个问题。说明原有行为、复现方法、变更后的行为、兼容性和已执行的检查。修复缺陷时添加可复现的测试。
- 用 `git status --short` 和 `git diff --cached` 检查待提交文件。不要提交账号目录、原始日志、令牌、真实提示词或本机构建产物。自定义的 `CM_HOME` 可能不在忽略规则内。

## 维护者发布检查

1. 确认仓库地址、模块路径、项目许可证、依赖许可声明和私密漏洞报告渠道。公开发布前检查源码与构建产物的内容。
2. 在干净工作区中更新 Makefile 的默认版本，把 [变更记录](CHANGELOG.md) 的待发布内容归入对应版本。检查升级说明和最低 Go 版本。
3. 在 Linux 和 macOS 运行 `make check`。在可用的真实终端中检查账号选择和取消，记录未验证的场景。
4. 运行 `make dist`。在 `dist/` 中运行 `sha256sum -c SHA256SUMS` 或 `shasum -a 256 -c SHA256SUMS`，并在本机确认相应二进制的 `--version`。
5. 仅选取校验清单中列出的四个二进制、`THIRD_PARTY_NOTICES.txt` 和 `SHA256SUMS`，随版本说明和所需许可声明一起分发。校验和用于发现文件损坏，校验清单本身也需来自可信渠道。

### 标签发布流程

将版本写入 Makefile、CHANGELOG 和 README。确认 main 的 CI 成功后，给同一提交创建并推送单个带注释的 `vX.Y.Z` 标签。标签必须和 Makefile 一致。CI 重新运行完整检查，生成 GitHub Release 草稿。下载草稿中全部六个文件，校验 SHA256SUMS、版本和平台，核对标签指向的提交后发布。若发布失败，先检查现有草稿与日志，禁止移动已发布标签。
