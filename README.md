# Codex Manager CLI (cxm)

[![cxm v0.2.0](https://img.shields.io/badge/cxm-v0.2.0-2563EB)](CHANGELOG.md)
[![Go 1.23+](https://img.shields.io/badge/Go-1.23%2B-007D9C?logo=go&logoColor=white)](go.mod)
[![macOS amd64 / arm64](https://img.shields.io/badge/macOS-amd64%20%2F%20arm64-333333?logo=apple&logoColor=white)](Makefile)
[![Linux amd64 / arm64](https://img.shields.io/badge/Linux-amd64%20%2F%20arm64-555555?logo=linux&logoColor=white)](Makefile)
[![CI with GitHub Actions](https://img.shields.io/badge/CI-GitHub%20Actions-2088FF?logo=githubactions&logoColor=white)](.github/workflows/ci.yml)

**简体中文** · [English](README.en.md)

**用同一个 Codex CLI 管理个人和工作账号。** cxm 为每个账号分配独立的 `CODEX_HOME`，让你在当前项目中选择账号、查看运行中的实例，并限制本机并发数。

cxm 使用 Go 编写。登录、模型调用、会话、权限和终端交互仍由官方 Codex CLI 处理。cxm 不调用非官方接口、不代理或重放请求，也不会自动切换账号来绕过服务端配额。

[快速开始](#5-分钟快速开始) · [命令](#命令) · [配置示例](config.example.yaml) · [变更记录](CHANGELOG.md) · [参与开发](CONTRIBUTING.md) · [安全报告](SECURITY.md)

[下载发行版](https://github.com/sanm00/codexManager/releases/latest) · [Agent 接口](docs/agent.md)

直接运行 `cxm stop` 选择要停止的实例，或运行 `cxm remove` 选择账号并确认移除。脚本使用完整实例 ID，非交互移除须指定账号并传入 `--yes`。用 `cxm accounts --json` 查看容量，`cxm ps --json` 查询进程。

## 安装

从 `cm` 升级时，重新安装后将脚本中的命令改为 `cxm`，并重新生成 Shell 补全。原有的 `CM_HOME` 和默认目录 `~/.codex-manager/` 保持不变，无需迁移账号。

支持 macOS（Apple Silicon / Intel）和 Linux（amd64 / arm64）。不支持原生 Windows。

从源码安装需要以下工具。
- Go 1.23+、make 和 Bash。首次构建需要下载 Go 模块。
- 按[官方安装说明](https://developers.openai.com/codex/cli/)安装 Codex CLI，执行 `codex --version` 确认已安装。
- 仅开发测试需要 Python 3、awk、grep、seq 和 CGO 编译工具链。

如果已经下载源码，进入包含 `go.mod` 的项目根目录，跳过前两行。

```bash
git clone https://github.com/sanm00/codexManager.git
cd codexManager
bash scripts/install.sh
export PATH="$HOME/.local/bin:$PATH"
cxm --version
cxm --help
```

要在新终端中继续使用，请将上述 `export` 命令写入 `~/.zshrc` 或 `~/.bashrc`。自定义安装路径：`PREFIX=/your/path bash scripts/install.sh`。安装不需要 sudo，也不会覆盖官方 codex；如果已有名为 cxm 的程序，检查安装目录和 PATH 冲突。

只想试用时运行 `make build`，然后将下文中的 `cxm` 替换为 `./bin/cxm`。卸载时删除安装目录下的 `cxm` 可执行文件即可，账号和凭据仍保留在管理目录中。

## 5 分钟快速开始

```bash
cxm init
cxm add personal --description "个人账号" --max-concurrency 3
cxm add work --description "工作账号" --max-concurrency 2
cxm login personal
cxm login work
cxm accounts
cxm use personal
cxm run
```

登录时由官方 CLI 启动浏览器，确认网页选择的是对应的 ChatGPT 账号；多账号可先用浏览器自身的不同用户配置登录。服务端主动撤销、过期的令牌仍需要重新登录。无浏览器服务器可使用官方设备码流程（如果账号和 CLI 支持）：

```bash
cxm login work -- --device-auth
cxm login work -- status
```

启动时在终端用上下键、Enter 选择账号；Esc / q 取消。只启用一个账号时直接启动。非交互终端、`cxm exec` 或 `--default` 优先使用配置的默认账号。

脚本中要使用默认账号，请省略 `-a`。如果显式传入空账号名（如 `-a ""` 或 `--account=`），`run` 和 `exec` 会报错退出，避免变量为空时误用其他账号。

```bash
# 启动指定账号，保留当前目录、stdin/stdout/stderr、TTY
cxm run -a work
cxm run --default
# 原生选项、子命令和参数使用 -- 隔离
cxm run -a personal -- --model MODEL_ID
cxm run -a personal -- resume
cxm exec -a work -- --json "Review current git changes"
# stdin 也会传给官方 CLI
printf 'Explain this project\n' | cxm exec -a work -- -
cxm ps
cxm stop 12345     # 用 cxm ps 列出的 Codex PID 替换
cxm logout work
```

`cxm run -- --help` 透传官方 Codex 的帮助；`cxm run --help` 显示 cxm 自己的帮助。cxm 保留官方 CLI 的退出码。没有额外的自动重试/后台账号切换。

账号登录和退出请使用 `cxm login NAME` 和 `cxm logout NAME`。`cxm run` 会拦截带前置选项的原生登录和退出命令。遇到无法确定参数边界的新选项时，cxm 会保守拦截独立的 `login` 或 `logout`。若要把这些词作为提示词，可以用 `cxm run -a work -- -- logout`，第二个 `--` 由 Codex 处理。`cxm exec -a work -- "logout"` 和 `cxm run -a work -- mcp login SERVER` 仍可透传。

## 遇到错误时

首次直接执行 `./cxm exec`，如果还没有配置文件，终端会显示实际路径和生成命令。例如在 Linux 上可能看到以下提示。

```text
cxm: Configuration file not found at /home/alex/.codex-manager/config.yaml.
Run this command to create it.
  ./cxm init
```

| 情况 | 下一步 |
| --- | --- |
| 尚未添加账号 | 依次运行 `cxm add personal`、`cxm login personal` |
| 找不到账号或未设置默认项 | 用 `cxm accounts` 核对名称，再用 `cxm use personal` 设置默认项 |
| 无法解析配置 | 参考 [配置示例](config.example.yaml) 修正提示中的字段或行。重复 `init` 会保留已有文件 |
| 找不到 Codex | 检查 `codex --version` 及 `codex.binary`，确认当前终端能找到官方 CLI |
| 账号忙或达到并发上限 | 运行 `cxm ps`，等待相关会话退出 |

管理器错误写入标准错误，退出码为 1。取消交互选择返回 130。cxm 保留 Codex 的退出码。对于 `cxm exec`，当 Codex 在标准错误中提示未登录并建议执行 `codex login` 或设置 `CODEX_API_KEY` 时，cxm 会将这条提示替换为当前账号对应的登录命令。标准输出（包括 JSON）保持原样。

例如，默认账号为 `work` 时，运行 `cxm login work` 登录。使用 `./dev.sh exec` 时，请运行 `./dev.sh login work`，或使用提示中带 `--home` 的 `cxm login` 命令，确保登录到同一个开发目录。

## 命令

| 命令 | 说明 |
|---|---|
| `cxm init` | 建立管理目录和默认配置；重复执行不覆盖 |
| `cxm add NAME` | 添加账号、初始化独立 config.toml |
| `cxm remove [NAME]` | 删除账号登记，默认保留本地数据 |
| `cxm rm NAME --purge --yes` | 删除账号及本地数据，不再询问确认 |
| `cxm login NAME [-- FLAGS]` | 官方登录或状态查询 |
| `cxm logout NAME` | 官方退出 |
| `cxm accounts` | 账号、默认项、认证文件存在情况、实例数 |
| `cxm use NAME` | 设置默认账号 |
| `cxm run [-a NAME] [-- ARGS]` | 交互式 Codex 或原生子命令 |
| `cxm exec [-a NAME] [-- ARGS]` | 非交互式 Codex exec |
| `cxm ps` | 已登记的 PID、manager PID、账号、模式、状态、运行时长、目录 |
| `cxm stop [PID/ID]` | 请求所属 manager 终止实际子进程并确认退出 |
| `cxm --version` | 查看版本 |
| `cxm completion zsh` | Cobra 自动生成 shell 补全脚本 |

补全：`cxm completion zsh > ~/.local/share/cxm-completion.zsh`，然后在自己的 zsh 配置中 source（请先创建目标目录）。

## 删除账号

先运行 `cxm ps`，退出相关会话或用 `cxm stop PID` 停止实例。如果需要退出登录，请在删除前运行 `cxm logout work`。

以下三种操作**任选一种**。

| 命令 | 本地数据 | 是否需要确认 |
| --- | --- | --- |
| `cxm remove work` | 保留凭据、配置和历史会话 | 是 |
| `cxm rm work --purge` | 永久删除账号目录 | 是 |
| `cxm remove work --purge --yes` | 永久删除账号目录 | 否 |

- 输入 `y` 或 `yes` 并按回车确认。直接回车、输入 `n` 或遇到 EOF 都会取消操作。`--yes` 可简写为 `-y`。
- 默认只移除 YAML 中的账号登记。重新运行 `cxm add work` 可以复用保留的目录。即使使用 `--purge`，也不会删除 ChatGPT 账号或主动撤销远程登录。
- 拒绝删除仍有活动实例或检测到孤儿实例的账号，包括 login/logout。只跟踪同一 CM_HOME 下由 cxm 管理的实例。
- 删除默认账号后选择配置顺序中的第一个仍启用的账号；如果没有，清空默认账号。
- 删除使用与启动一致的跨进程文件锁；确认后再次检查账号状态。purge 会先把目录移动到 accounts/ 下随机命名的 .removed-NAME-* 目录，再提交配置并清理。若保存失败会尝试恢复目录；如果操作被强制中断或清理失败，可能留下该私有暂存目录，需要人工检查。切勿误删尚未恢复的数据。
- 开发脚本默认操作 `.dev/` 下的数据。显式指定 `--home` 会覆盖这一设置。

## 开发模式

在项目根目录使用 `dev.sh`，可以用独立的账号数据运行当前源码。

```bash
./dev.sh init
./dev.sh add personal
./dev.sh login personal
./dev.sh run
./dev.sh accounts
./dev.sh remove personal --yes
```

dev.sh 设置 CM_HOME 为项目根目录的 .dev，执行 go run ./cmd/cxm，使用最新源码，不需要预先执行 make build 或 make install。Go 在运行时仍会编译源码，并由 Go 缓存管理编译结果。脚本会切换到本项目根目录，因此从其他项目调用时 Codex 仍从本项目目录启动。开发数据已通过 .gitignore 排除，不能提交到 Git。请勿使用 --home 显式指向正式数据目录，除非确实需要操作正式环境。

## 配置

默认路径 `~/.codex-manager/config.yaml`。可以直接编辑，也可以用 `cxm --home /absolute/path init` 或设置 `CM_HOME` 指向专用私有目录。所有 cxm 实例必须使用同一个管理目录才能共享并发统计；不要把管理目录放在网络文件系统、共享同步盘、现有通用目录或版本库中。

以下是添加两个账号后的示例。请先用 `cxm add` 创建账号目录和 `config.toml`，再修改配置。仅复制 YAML 不会初始化账号目录。

```yaml
version: 1
codex:
  binary: codex
global:
  default_account: personal
  max_concurrency: 6
  interactive_select: true
accounts:
  - name: personal
    description: 个人开发
    enabled: true
    max_concurrency: 3
  - name: work
    description: 工作开发
    enabled: true
    max_concurrency: 3
```

首次 init 列表为空，第一次 add 自动设置默认账号。`codex.binary` 接受 PATH 中的命令名或绝对路径。升级前请将 `./codex` 等相对路径改为绝对路径，避免在当前项目中执行同名程序。账号名允许 ASCII 字母、数字、下划线和连字符，首字符须为字母或数字，最长 64 字符；不允许大小写冲突。enabled: false 禁用账号；当前默认账号必须保持启用或先切换默认账号。修改配置请在没有其他 cxm 配置操作时进行。配置降低并发上限不会主动终止现有任务，但会阻止新任务直到释放容量。cxm accounts 的 AUTH FILE 仅表示本地 auth.json 是否存在，不代表令牌有效；用 cxm login NAME -- status 验证官方状态。

```text
~/.codex-manager/
├── config.yaml
├── accounts/
│   ├── personal/
│   │   ├── config.toml
│   │   ├── auth.json       # 官方登录生成
│   │   └── sessions/       # 官方 CLI 管理
│   └── work/
│       ├── config.toml
│       └── auth.json
└── runtime/
    ├── registry.lock
    └── <random-instance-id>.{json,lock,stop}
```

### 账号及凭据安全

- 只通过子进程的 CODEX_HOME 设置认证目录，不覆盖 ~/.codex，也不复制/输出 auth.json。
- 初始 config.toml 和启动时的原生 -c 参数指定 `cli_auth_credentials_store="file"`。允许用户自行配置独立的模型、MCP 等选项，但 cxm 不是防止本机用户更改认证方式的沙箱；请勿通过其他 native 参数或自定义配置绕过管理器的认证约束。
- 过滤继承的 OPENAI_API_KEY、CODEX_API_KEY、CODEX_ACCESS_TOKEN、OPENAI_IDENTITY_TOKEN_FILE、OPENAI_IDENTITY_PROVIDER_ID 等认证相关环境变量；保留 PATH、代理及 MCP 所需环境变量。此版本面向 ChatGPT 账号，未实现每账号的 API Key 管理。使用者应自行避免在自定义 provider 或 MCP 配置中泄露密钥。
- 管理目录权限 0700，管理配置/记录及已有 auth.json 权限 0600；拒绝私有路径本身是符号链接或文件是硬链接，要求当前用户为所有者。不读、不解析、不打印认证文件的内容；没有 token 级加密（官方文件认证存储本身为本地敏感文件）。不要共享或提交这些目录。
- accounts/NAME 下的 config.toml 若已存在则不覆盖。登录/退出与同账号 run/exec 互斥，避免 cxm 自己引起凭据更新冲突。不要在 cxm 外使用同一 CODEX_HOME 并发修改认证。
- 同一账号的会话可并行，但官方 CLI 如何同步更新访问令牌/共享配置由其自身决定；如果出现刷新错误，请先结束该账号所有实例后重新登录。
- 进程记录不包含原始参数、prompt、认证信息，只保存运行目录、账号及身份标识。目录名仍可能包含敏感信息。

## 并发管理与终端

每次启动使用跨进程 flock 锁保护“加载配置 → 清理失效记录 → 检查全局/账号容量 → 启动子进程 → 登记”事务，一个实例持有独立的生命周期锁；配置写入用同一事务锁 + 原子 rename。登录与退出不占 run/exec 数量，但会互斥同账号所有工作。超过容量直接返回非零退出码，不自动排队。

```text
cxm run
  └─ registry.lock
       ├─ check global/account counts
       ├─ create instance.lock
       ├─ start official codex
       └─ atomic registry record
          └─ unlock registry
              └─ wait for codex / control request / signal
                  └─ cleanup record and instance lock
```

交互式 `cxm run` 直接继承终端，Ctrl-C 保留官方前台程序的处理方式。manager 收到 SIGTERM / SIGHUP 或 cxm stop 请求后向实际子进程发送 TERM，等待最多 5 秒，未退出再发送 KILL。`cxm stop` 通过随机实例 ID 的控制文件请求对应的 manager 终止子进程，避免直接向已复用的数字 PID 发送信号。发出请求后，cxm 会在 8 秒内轮询登记状态，等待文件锁可能延长实际耗时。

v0.1.2 逐项读取 runtime 目录，路径中的 `[]`、`*` 和 `?` 均按普通字符处理。macOS 使用内核提供的进程启动时间，Linux 使用 /proc 的启动时钟计数。启动器从 Node 切换到 Codex 时，进程身份保持不变。遇到旧版 macOS 记录或无法读取启动时间时，cxm 会保守占用名额，直到确认 PID 已退出。升级前建议先结束旧版 cxm 实例，避免两个版本同时管理记录。

若 manager 被 SIGKILL，而 Codex 仍在运行，下次 ps/run 会检测记录并标为 orphan，保守计入容量直到其退出。cxm stop 拒绝直接信号已失去所属 manager 的孤儿进程。手动检查进程身份再通过操作系统结束。强制杀死 manager 恰好发生在子进程启动与记录写入之间时，仍可能留下未登记子进程；直接子进程启动的分离后台后代也不保证被清理。该版本没有常驻监督进程或容器级进程树收割能力。正常工作时退出记录会清理；不要手动删除仍在运行的锁文件。

并发限制仅控制 **由同一个 CM_HOME 启动的本地 Codex CLI 实例数量**，不限制 Codex 内部并行 agent/HTTP 请求数，不更改官方使用额度、RPM/TPM 或服务端 429 限制。独立账号不是规避服务端限制的机制。

## 工程结构

```text
cmd/cxm/main.go             CLI 入口、退出码
internal/cxm/root.go        Cobra 命令、配置事务
internal/cxm/messages.go    错误提示、下一步命令
internal/cxm/remove.go      账号删除、默认账号调整、确认与清理
internal/cxm/config.go      YAML 与私有目录、原子写入
internal/cxm/lock.go        Unix flock
internal/cxm/client.go      认证环境隔离、原生参数透传
internal/cxm/exec_stderr.go 非交互模式的登录提示
internal/cxm/process.go     并发登记、进程管理、停止请求
internal/cxm/identity_*.go  macOS 和 Linux 进程身份识别
internal/cxm/ui.go          Bubble Tea 账号选择
internal/cxm/*_test.go      单元测试
scripts/integration.sh      mock Codex 跨进程集成测试
scripts/install.sh          本机安装
scripts/notices.sh          汇总分发包的第三方许可声明
dev.sh                      独立 .dev 开发环境启动脚本
Makefile                    构建 / 测试 / 安装 / 跨平台
go.mod / go.sum             固定依赖与校验和
```

```bash
make check   # 格式、脚本、依赖、race 单元测试、go vet、模拟集成测试
make dist    # darwin/amd64, darwin/arm64, linux/amd64, linux/arm64
```

交叉构建成功不等于目标 OS 已运行测试。真实 ChatGPT 网页登录与交互式终端体验需要在自己的机器上验证；集成测试不会发起任何真实模型请求。`make dist` 会在 `dist/` 生成四个可执行文件、第三方许可声明和 SHA-256 校验清单。详见 [贡献与发布指南](CONTRIBUTING.md)。
