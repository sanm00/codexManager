#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PREFIX="${PREFIX:-$HOME/.local}"
cd "$ROOT"
if ! command -v go >/dev/null || ! go version >/dev/null 2>&1; then echo "Go 1.23+ is required (https://go.dev/dl/)" >&2; exit 1; fi
make install PREFIX="$PREFIX"
printf 'Installed: %s/bin/cxm\nAdd to PATH if needed:\n  export PATH="%s/bin:$PATH"\n' "$PREFIX" "$PREFIX"
if ! command -v codex >/dev/null; then printf 'Install official Codex CLI separately; see https://developers.openai.com/codex/cli/\n'; fi
