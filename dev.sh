#!/usr/bin/env bash
# Use the current development sources and an isolated manager home.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export CM_HOME="$ROOT/.dev"
export CXM_DEV_HOME="$CM_HOME"

cd "$ROOT"
exec go run ./cmd/cxm "$@"
