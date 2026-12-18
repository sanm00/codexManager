#!/usr/bin/env bash
# Emit the license files of the modules linked into the requested binaries.
set -euo pipefail
GO="${GO:-go}"
print_notices() {
  local component="$1" dir="$2" file
  if [[ ! -f "$dir/LICENSE" && ! -f "$dir/LICENSE.txt" ]]; then
    printf 'Missing license for %s\n' "$component" >&2
    return 1
  fi
  for file in LICENSE LICENSE.txt NOTICE PATENTS; do
    if [[ -f "$dir/$file" ]]; then
      printf '\n===== %s (%s) =====\n\n' "$component" "$file"
      cat "$dir/$file"
      printf '\n'
    fi
  done
}

printf 'Codex Manager CLI — Third-party notices\n'
print_notices "$("$GO" env GOVERSION)" "$("$GO" env GOROOT)"
for platform in "$@"; do
  CGO_ENABLED=0 GOOS="${platform%/*}" GOARCH="${platform#*/}" \
    "$GO" list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}@{{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/cxm
done | LC_ALL=C sort -u | while read -r component dir; do
  if [[ -n "$component" ]]; then
    print_notices "$component" "$dir"
  fi
done
