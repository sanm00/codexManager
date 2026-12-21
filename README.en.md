# Codex Manager CLI (cxm)

[![cxm v0.2.0](https://img.shields.io/badge/cxm-v0.2.0-2563EB)](CHANGELOG.md)
[![Go 1.23+](https://img.shields.io/badge/Go-1.23%2B-007D9C?logo=go&logoColor=white)](go.mod)
[![macOS amd64 / arm64](https://img.shields.io/badge/macOS-amd64%20%2F%20arm64-333333?logo=apple&logoColor=white)](Makefile)
[![Linux amd64 / arm64](https://img.shields.io/badge/Linux-amd64%20%2F%20arm64-555555?logo=linux&logoColor=white)](Makefile)
[![CI with GitHub Actions](https://img.shields.io/badge/CI-GitHub%20Actions-2088FF?logo=githubactions&logoColor=white)](.github/workflows/ci.yml)

[简体中文](README.md) · **English**

**Use personal and work accounts with one installation of Codex CLI.** cxm gives each account its own `CODEX_HOME`. You can choose an account in your current project, see which sessions are running, and limit how many run at once on your machine.

cxm is a small Go wrapper around the official Codex CLI. Codex handles sign-in, model requests, sessions, permissions, and terminal interaction. cxm never calls unofficial APIs, proxies or replays requests, or switches accounts automatically to bypass service quotas.

[Quick start](#five-minute-quick-start) · [Commands](#commands) · [Example configuration](config.example.yaml) · [Changelog](CHANGELOG.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)

[Releases](https://github.com/sanm00/codexManager/releases/latest) · [Agent API](docs/agent.md)

Run `cxm stop` or `cxm remove` in a terminal to select a process or account. Scripts should supply the full instance ID for stop, or a name and `--yes` for removal. Use `cxm accounts --json` and `cxm ps --json` for capacity and process data. Put Codex flags after `--`.

## Installation

cxm supports macOS on Apple Silicon and Intel, and Linux on amd64 and arm64. Native Windows is unsupported.

If you're upgrading from `cm`, reinstall the binary, replace `cm` with `cxm` in your scripts, and regenerate shell completions. Your existing `CM_HOME` or default `~/.codex-manager/` directory still works without migrating accounts.

### Prerequisites

- Build from source with Go 1.23 or later, Make, and Bash. The first build downloads Go modules.
- [Install the official Codex CLI](https://developers.openai.com/codex/cli/) and verify that `codex --version` works.
- Development tests also require Python 3, awk, grep, seq, and a C toolchain for the Go race detector.

If you already have the source, open the directory containing `go.mod` and skip the first two lines.

```bash
git clone https://github.com/sanm00/codexManager.git
cd codexManager
bash scripts/install.sh
export PATH="$HOME/.local/bin:$PATH"
cxm --version
cxm --help
```

Add the `export` line to `~/.zshrc` or `~/.bashrc` to keep the command available in new terminals. To change the install location, run `PREFIX=/your/path bash scripts/install.sh`. The installer writes to `$PREFIX/bin/cxm`. It leaves the official `codex` binary alone. Check for an existing `cxm` binary before installing.

To try cxm without installing it, run `make build` and use `./bin/cxm` in place of `cxm` below. To uninstall, delete the installed `cxm` binary. Your account data and credentials remain in the manager directory.

## Five-minute quick start

```bash
cxm init
cxm add personal --description "Personal account" --max-concurrency 3
cxm add work --description "Work account" --max-concurrency 2
cxm login personal
cxm login work
cxm accounts
cxm use personal
cxm run
```

Codex opens your browser for sign-in. Check which ChatGPT account the browser has selected each time. Separate browser profiles can help you keep the accounts apart. If a token expires or the service revokes it, sign in again.

On a machine without a browser, use device authentication if your account and CLI support it. The second command checks the sign-in status.

```bash
cxm login work -- --device-auth
cxm login work -- status
```

In an interactive terminal, use the arrow keys or `j` and `k` to select an account. Press Enter to launch, or Esc or `q` to cancel. If only one account is enabled, cxm skips the picker. Non-interactive sessions, `cxm exec`, and `--default` use the configured default unless you explicitly select an account.

In scripts, omit `-a` to use the default. Both `run` and `exec` reject empty values such as `-a ""` and `--account=` so an empty variable cannot silently select a different account.

```bash
# Keep the current directory and terminal, and choose the work account
cxm run -a work
cxm run --default

# Put Codex flags, subcommands, and arguments after --
cxm run -a personal -- --model MODEL_ID
cxm run -a personal -- resume
cxm exec -a work -- --json "Review current git changes"

# Pass input to Codex through stdin
printf 'Explain this project\n' | cxm exec -a work -- -
cxm ps
cxm stop 12345     # Replace 12345 with a Codex PID from cxm ps
cxm logout work
```

Use `cxm run --help` for cxm help and `cxm run -- --help` for Codex help. cxm preserves the Codex exit code and never retries a request or switches accounts in the background.

Use `cxm login NAME` and `cxm logout NAME` for account authentication. `cxm run` blocks top-level Codex sign-in and sign-out commands, even after other options. If a new option makes the argument boundaries ambiguous, cxm may also block a standalone `login` or `logout`. To use one of these words as a prompt, pass a second `--` to Codex, as in `cxm run -a work -- -- logout`. Both `cxm exec -a work -- "logout"` and `cxm run -a work -- mcp login SERVER` pass through.

## Troubleshooting

If you run `./cxm exec` before initialization, cxm shows the missing file's path and the command that creates it. On Linux you might see the following message.

```text
cxm: Configuration file not found at /home/alex/.codex-manager/config.yaml.
Run this command to create it.
  ./cxm init
```

| Problem | What to do |
| --- | --- |
| No accounts configured | Run `cxm add personal`, then `cxm login personal`. |
| Unknown account or missing default | Check the names with `cxm accounts`, then set a default with `cxm use personal`. |
| Invalid configuration | Compare the reported field or line with the [example configuration](config.example.yaml). Running `init` again preserves the existing file. |
| Codex executable missing | Run `codex --version` in the same shell and check `codex.binary`. |
| Account busy or concurrency limit reached | Run `cxm ps` and wait for the relevant session to finish. |

cxm writes its own errors to stderr and exits with code 1. Canceling the account picker returns 130. Once Codex starts, cxm preserves its exit code.

When `cxm exec` recognizes the Codex sign-in error that suggests `codex login` or `CODEX_API_KEY`, it replaces that line on stderr with the login command for the selected account. Standard output, including JSON, stays intact.

For example, if `work` is your default account, run `cxm login work`. If you started with `./dev.sh exec`, use `./dev.sh login work` or the suggested `cxm login` command with `--home` to sign in to the same development directory.

## Commands

| Command | Purpose |
| --- | --- |
| `cxm init` | Create the manager directory and configuration, preserving any existing configuration. |
| `cxm add NAME` | Register an account and initialize its own `config.toml`. |
| `cxm remove [NAME]` | Unregister an account and keep its local data. |
| `cxm rm NAME --purge --yes` | Permanently delete the account's local data and registration without prompting. |
| `cxm login NAME [-- FLAGS]` | Sign in or check status through Codex. |
| `cxm logout NAME` | Sign out through Codex. |
| `cxm accounts` | Show the default account, credential file presence, and running session counts. |
| `cxm use NAME` | Set the default account. |
| `cxm run [-a NAME] [-- ARGS]` | Start interactive Codex or run a native subcommand. |
| `cxm exec [-a NAME] [-- ARGS]` | Run a non-interactive Codex task. |
| `cxm ps` | Show child and manager PIDs, account, mode, status, uptime, and working directory. |
| `cxm stop [PID/ID]` | Ask the owning manager to stop the child and confirm its exit. |
| `cxm --version` | Print the version. |
| `cxm completion zsh` | Generate a Zsh completion script with Cobra. |

For Zsh completion, create `~/.local/share/`, run `cxm completion zsh > ~/.local/share/cxm-completion.zsh`, then source that file from your Zsh configuration.

## Removing an account

Run `cxm ps` first. Exit any active sessions or stop them with `cxm stop PID`. If you want to sign out, run `cxm logout work` before removing the account.

Choose **one** of these alternatives.

| Command | Local data | Confirmation |
| --- | --- | --- |
| `cxm remove work` | Keep credentials, settings, and session history | Required |
| `cxm rm work --purge` | Permanently delete the account directory | Required |
| `cxm remove work --purge --yes` | Permanently delete the account directory | Skipped |

- Type `y` or `yes` and press Enter to confirm. An empty response, `n`, or end of input cancels the operation. `-y` is short for `--yes`.
- By default, removal only updates the YAML registration. Running `cxm add work` again reuses the retained directory. Even `--purge` leaves your ChatGPT account and remote sign-in intact.
- cxm refuses removal while it detects a running or orphaned process for the account, including sign-in and sign-out operations. It can only track processes managed through the same `CM_HOME`.
- Removing the default account selects the first remaining enabled account in configuration order. If none remain, cxm clears the default.
- Removal uses the same cross-process lock as launching a session. After confirmation, cxm checks the account again. For a purge, it moves the directory into a temporary `accounts/.removed-NAME-*` directory, saves the configuration, then removes the staged data. If saving fails, it attempts to restore the directory. After an interruption or cleanup failure, inspect any leftover directory carefully before deleting it. It may contain your only copy of the data.
- The development script operates on `.dev/` by default. An explicit `--home` overrides that setting.

## Development mode

Use `dev.sh` from the project root to run the current source with isolated account data.

```bash
./dev.sh init
./dev.sh add personal
./dev.sh login personal
./dev.sh run
./dev.sh accounts
./dev.sh remove personal --yes
```

The script sets `CM_HOME` to the project's `.dev/` directory and runs `go run ./cmd/cxm`. Go compiles the current source and uses its build cache. You can skip `make build` and `make install` during development.

The script changes to this repository's root, so Codex starts there even if you invoke the script from another project. Git ignores `.dev/`. Keep that directory private and avoid passing a production directory to `--home` during testing.

## Configuration

The default configuration file is `~/.codex-manager/config.yaml`. To use a different location, set `CM_HOME` or run `cxm --home /absolute/path init`. An explicit `--home` takes precedence. All instances must use the same manager directory to share concurrency counts.

Choose a dedicated private directory on a local filesystem. cxm adjusts its permissions. Avoid network filesystems, synced folders, general-purpose directories, and source repositories for normal use.

Run `cxm add` to initialize each account directory and its `config.toml` before editing the YAML. Copying the [sample file](config.example.yaml) alone leaves those directories uninitialized. A two-account configuration might look like this.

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
    description: Personal development
    enabled: true
    max_concurrency: 3
  - name: work
    description: Work projects
    enabled: true
    max_concurrency: 3
```

- `cxm init` starts with an empty account list. The first account you add becomes the default.
- `codex.binary` accepts a command on `PATH` or an absolute path. Replace relative paths such as `./codex` before upgrading. This prevents a project-local executable from being selected by a relative path.
- Names must start with an ASCII letter or digit and contain up to 64 ASCII letters, digits, underscores, or hyphens. Names that differ only in case conflict.
- Set `enabled: false` to disable an account. Switch or clear the default before disabling the current default account.
- Edit the file only when no other cxm command is updating it. Lowering a concurrency limit leaves running tasks alone and blocks new launches until capacity becomes available.
- The `AUTH FILE` column in `cxm accounts` reports whether a local `auth.json` exists. To check whether the login is valid, run `cxm login NAME -- status`.

```text
~/.codex-manager/
├── config.yaml
├── accounts/
│   ├── personal/
│   │   ├── config.toml
│   │   ├── auth.json       # Created by Codex during sign-in
│   │   └── sessions/       # Managed by Codex
│   └── work/
│       ├── config.toml
│       └── auth.json
└── runtime/
    ├── registry.lock
    └── <random-instance-id>.{json,lock,stop}
```

### Accounts and credentials

- cxm sets `CODEX_HOME` for the child process. It leaves `~/.codex` alone and never copies, reads, parses, or prints the contents of `auth.json`.
- The initial `config.toml` and the native `-c` argument specify `cli_auth_credentials_store="file"`. cxm preserves existing per-account configuration files. You can configure models and MCP servers independently. Other programs running as your OS user can still access local files. Avoid overriding the credential store in custom settings.
- cxm filters inherited `OPENAI_API_KEY`, `CODEX_API_KEY`, `CODEX_ACCESS_TOKEN`, `OPENAI_IDENTITY_TOKEN_FILE`, and `OPENAI_IDENTITY_PROVIDER_ID`. It preserves `PATH`, proxies, and other environment variables needed by MCP. This version targets ChatGPT accounts and has no per-account API key manager. Check custom provider and MCP settings for exposed secrets.
- cxm sets private directories to `0700` and manager configuration, process records, and existing credential files to `0600` when checked. It verifies ownership and rejects symlinks at the checked paths and hard-linked private files. File credentials have no additional token encryption from cxm. Never share or commit these directories.
- Signing in or out requires exclusive access to the account. Avoid changing credentials through another program using the same `CODEX_HOME` while a session is running.
- Multiple sessions can use one account. Codex controls how they refresh tokens and update shared settings. If refresh fails, close all sessions for that account before signing in again.
- Process records contain the working directory, account name, and process metadata. They omit raw arguments, prompts, and credentials. Directory names can still reveal sensitive information.

## Concurrency and terminal behavior

Each launch uses a cross-process `flock` lock while cxm loads the configuration, removes stale records, checks global and per-account limits, launches Codex, and registers the process. Each instance also holds a separate lock for its lifetime. Configuration updates use the same registry lock and an atomic rename.

Sign-in and sign-out operations block other work for the same account without consuming `run` or `exec` slots. When a limit is reached, cxm exits with a nonzero status without queuing the request.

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

Interactive `cxm run` inherits the terminal directly. Codex handles Ctrl-C in the foreground. On SIGTERM, SIGHUP, or a stop request, the manager sends TERM to its child, waits up to five seconds, then sends KILL if necessary.

`cxm stop` uses a control file associated with a random instance ID to ask the owning manager to stop its child. This avoids signaling a recycled numeric PID directly. After sending the request, cxm polls for the record to disappear for up to eight seconds. Waiting for a file lock can extend the elapsed time.

Since v0.1.2, cxm reads the runtime directory entry by entry, treating `[]`, `*`, and `?` in paths literally. It identifies processes by kernel start time on macOS and start ticks from `/proc` on Linux. The identity survives a launcher switching from Node to Codex. For legacy macOS records or missing start times, cxm keeps the slot occupied until it can confirm the PID has exited. Close older cxm instances before upgrading.

If the manager receives SIGKILL while Codex continues running, the next `ps` or `run` marks the process as `orphan` and counts it toward the limit. `cxm stop` refuses to signal orphaned processes. Verify the process identity through your operating system before stopping it manually.

Killing a manager between child launch and registration can leave an unregistered process. Detached descendants can also outlive their parent. cxm has no resident supervisor and cannot guarantee cleanup of an entire process tree. Normal exits clean up the records. Never manually delete active lock files.

**Concurrency limits apply only to local Codex CLI instances sharing the same manager directory.** They do not limit agents or HTTP requests inside Codex, change service quotas or rate limits, or bypass HTTP 429 responses.

## Project layout

```text
cmd/cxm/main.go             CLI entry point and exit code
internal/cxm/root.go        Cobra commands and configuration transactions
internal/cxm/messages.go    Error messages and suggested commands
internal/cxm/remove.go      Removal, confirmation, default selection, and cleanup
internal/cxm/config.go      YAML, private directories, and atomic writes
internal/cxm/lock.go        Unix flock
internal/cxm/client.go      Credential isolation and native arguments
internal/cxm/exec_stderr.go Sign-in guidance for non-interactive tasks
internal/cxm/process.go     Process registry, concurrency, and stop requests
internal/cxm/identity_*.go  Process identity on macOS and Linux
internal/cxm/ui.go          Bubble Tea account picker
internal/cxm/*_test.go      Unit tests
scripts/integration.sh      Cross-process tests with a mock Codex CLI
scripts/install.sh          Local installation
scripts/notices.sh          Third-party notices for distribution
dev.sh                      Development launcher using .dev/
Makefile                    Build, test, install, and cross-compile targets
go.mod / go.sum             Dependencies and checksums
```

```bash
make check   # Formatting, scripts, modules, race tests, go vet, and integration tests
make dist    # darwin/amd64, darwin/arm64, linux/amd64, linux/arm64
```

Integration tests use a mock CLI and make no model requests. Cross-compilation verifies the build only. Test browser sign-in and terminal interaction on the target system.

`make dist` writes four executables, third-party notices, and a SHA-256 checksum manifest to `dist/`. See the [contribution and release guide](CONTRIBUTING.md) for the release checklist.
