#!/usr/bin/env bash
set -euo pipefail
CXM="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
TMP="$(mktemp -d)"
manager=""
cleanup() {
  if [[ -n "$manager" ]]; then
    kill "$manager" 2>/dev/null || true
    wait "$manager" 2>/dev/null || true
  fi
  rm -rf "$TMP"
}
trap cleanup EXIT
export CM_HOME="$TMP/cxm[1]"
mkdir -p "$TMP/bin"
export PATH="$TMP/bin:$PATH"
cat > "$TMP/bin/codex" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
[[ "$1" == '-c' && "$2" == 'cli_auth_credentials_store="file"' ]]
shift 2
[[ -z "${OPENAI_API_KEY+x}" && -z "${CODEX_API_KEY+x}" && -z "${CODEX_ACCESS_TOKEN+x}" ]]
case "${1:-}" in
login) printf '{}' > "$CODEX_HOME/auth.json";;
logout) rm -f "$CODEX_HOME/auth.json";;
replace)
  # Wait for cxm to record this shell, then change the executable under the same PID.
  read -r _
  exec python3 -u -c 'import os,sys; print(os.getpid()); sys.stdin.read()';;
*) if [[ "${1:-}" == exec ]]; then shift; fi
   if [[ "${1:-}" == hold ]]; then
     trap 'exit 0' TERM HUP
     while :; do sleep 0.1; done
   elif [[ "${1:-}" == unauthenticated ]]; then
     printf '%s\n' '{"event":"test"}'
     printf '%s\n' 'warning' 'Error: Not logged in. Run `codex login` or set CODEX_API_KEY.' >&2
     exit 23
   elif [[ "${1:-}" == fail ]]; then exit 17
   else printf '%s\n' "$CODEX_HOME" "$@"; fi;;
esac
MOCK
chmod +x "$TMP/bin/codex"
export OPENAI_API_KEY=fake CODEX_API_KEY=fake CODEX_ACCESS_TOKEN=fake
[[ "$("$CXM" --version)" == "cxm version "* ]]
[[ "$("$CXM" completion zsh)" == *"#compdef cxm"* ]]
# The suggested command must work without an installed cxm or an existing config.
(
  cd "$(dirname "$CXM")"
  unset CM_HOME
  export HOME="$TMP/empty home"
  if ./cxm exec >"$TMP/out" 2>"$TMP/err"; then exit 1; fi
  [[ ! -s "$TMP/out" ]]
  grep -q 'Configuration file not found' "$TMP/err"
  grep -Fxq '  ./cxm init' "$TMP/err"
  if grep -q 'lstat' "$TMP/err"; then exit 1; fi
)
"$CXM" init
"$CXM" init
"$CXM" add personal --max-concurrency 1
"$CXM" add work --max-concurrency 1
if "$CXM" add ../bad; then echo "accepted traversal"; exit 1; fi
"$CXM" login personal
"$CXM" login work
[[ -f "$CM_HOME/accounts/personal/auth.json" && -f "$CM_HOME/accounts/work/auth.json" ]]
"$CXM" use work
"$CXM" accounts
for account in work personal; do
  args=(exec)
  if [[ "$account" == personal ]]; then args+=(-a personal); fi
  rc=0
  "$CXM" "${args[@]}" -- unauthenticated >"$TMP/out" 2>"$TMP/err" || rc=$?
  [[ "$rc" == 23 && "$(cat "$TMP/out")" == '{"event":"test"}' ]]
  grep -Fxq 'warning' "$TMP/err"
  grep -Fq "login $account" "$TMP/err"
  if grep -Eq 'codex login|CODEX_API_KEY' "$TMP/err"; then exit 1; fi
done
# An omitted account uses the default in non-interactive mode. An explicit
# empty account (e.g. an unset script variable) must never launch Codex.
for mode in run exec; do
  out="$("$CXM" "$mode" -- 'test prompt' </dev/null)"
  [[ "$out" == *"$CM_HOME/accounts/work"* && "$out" == *'test prompt'* ]]
  if "$CXM" "$mode" -a "" -- 'test prompt' </dev/null >"$TMP/out" 2>"$TMP/err"; then
    echo "$mode accepted an empty account" >&2
    exit 1
  fi
  [[ ! -s "$TMP/out" ]]
  grep -q 'Account name cannot be empty' "$TMP/err"
done
if "$CXM" run -a work -- -c 'model="placeholder"' logout; then exit 1; fi
if "$CXM" run -a work -- --no-alt-screen login status; then exit 1; fi
[[ -f "$CM_HOME/accounts/work/auth.json" ]]
out="$("$CXM" run --default -- --model model-x 'hello world')"
[[ "$out" == *"$CM_HOME/accounts/work"* && "$out" == *'hello world'* && "$out" == *'--model'* ]]
out="$("$CXM" exec -a personal -- --json 'test prompt')"
[[ "$out" == *"$CM_HOME/accounts/personal"* && "$out" == *'--json'* ]]
set +e
"$CXM" exec -a work -- fail
rc=$?
set -e
[[ "$rc" == 17 ]]
# Set global cap to one so an active personal session blocks work too.
python3 - "$CM_HOME/config.yaml" <<'PY'
import sys
from pathlib import Path
p = Path(sys.argv[1])
p.write_text(p.read_text().replace('max_concurrency: 6','max_concurrency: 1',1))
PY
"$CXM" run -a personal -- hold >"$TMP/run.log" 2>&1 &
manager=$!
pid=""
for _ in $(seq 1 100); do
  pid="$("$CXM" ps | awk '$3=="personal" && $4=="run" {print $1; exit}')"
  [[ -n "$pid" ]] && break
  sleep 0.1
done
[[ -n "$pid" ]]
if "$CXM" exec -a personal -- blocked; then exit 1; fi
if "$CXM" exec -a work -- blocked; then exit 1; fi
if "$CXM" logout personal; then exit 1; fi
if "$CXM" remove personal --purge --yes; then exit 1; fi
"$CXM" stop "$pid"
wait "$manager"
manager=""
"$CXM" ps | grep -q 'Active run/exec: 0/1'
# Verify orphan detection after an exec transition and abrupt manager death.
python3 - "$CXM" <<'PY'
import json, os, select, subprocess, sys, time
from pathlib import Path

cxm = sys.argv[1]
def run(*args, ok=True):
    result = subprocess.run([cxm, *args], capture_output=True, text=True, timeout=5)
    assert (result.returncode == 0) == ok, (args, result)
    return result.stdout

manager = subprocess.Popen([cxm, 'run', '-a', 'personal', '--', 'replace'],
                           stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
try:
    for _ in range(100):
        if 'Active run/exec: 1/1' in run('ps'):
            break
        time.sleep(0.05)
    else:
        raise AssertionError('missing active record')
    runtime = Path(os.environ['CM_HOME']) / 'runtime'
    record = json.loads(next(runtime.glob('*.json')).read_text())
    assert record['identity'], 'missing start time'
    manager.stdin.write('go\n')
    manager.stdin.flush()
    assert select.select([manager.stdout], [], [], 5)[0], 'exec timeout'
    pid = manager.stdout.readline().strip()
    assert pid == str(record['pid'])
    manager.kill()
    manager.wait(timeout=5)
    listing = run('ps')
    assert 'orphan' in listing and 'Active run/exec: 1/1' in listing, listing
    run('stop', pid, ok=False)
    run('exec', '-a', 'work', '--', 'blocked', ok=False)
    run('logout', 'personal', ok=False)
    run('remove', 'personal', '--purge', '--yes', ok=False)
    os.kill(int(pid), 0)
finally:
    manager.stdin.close()
    manager.wait(timeout=5)
    manager.stdout.close()
for _ in range(100):
    if 'Active run/exec: 0/1' in run('ps'):
        break
    time.sleep(0.05)
else:
    raise AssertionError('orphan record was not reclaimed')

# Wait for a definite loser instead of assuming both launches finish in 0.5s.
managers = []
try:
    for account in ('personal', 'work'):
        managers.append(subprocess.Popen([cxm, 'run', '-a', account, '--', 'hold'],
                                         stderr=subprocess.PIPE, text=True))
    for _ in range(100):
        finished = [m for m in managers if m.poll() is not None]
        if finished:
            break
        time.sleep(0.05)
    assert len(finished) == 1 and finished[0].returncode == 1
    assert 'Global concurrency limit reached' in finished[0].stderr.read()
    listing = run('ps')
    assert 'Active run/exec: 1/1' in listing, listing
    pid, = [line.split()[0] for line in listing.splitlines() if line.split()[0].isdigit()]
    run('stop', pid)
    assert sorted(m.wait(timeout=5) for m in managers) == [0, 1]
    assert 'Active run/exec: 0/1' in run('ps')
finally:
    for m in managers:
        if m.poll() is None:
            m.terminate()
        m.wait(timeout=8)
        m.stderr.close()
PY
"$CXM" logout personal
[[ ! -f "$CM_HOME/accounts/personal/auth.json" && -f "$CM_HOME/accounts/work/auth.json" ]]
# Remove default work account without deleting credentials, then re-add.
if "$CXM" remove work --purge </dev/null; then exit 1; fi
[[ -f "$CM_HOME/accounts/work/auth.json" ]]
"$CXM" remove work --yes
[[ -f "$CM_HOME/accounts/work/auth.json" ]]
"$CXM" accounts | grep -Eq '^personal[[:space:]]+true'
"$CXM" add work
[[ -f "$CM_HOME/accounts/work/auth.json" ]]
"$CXM" rm work --purge --yes
[[ ! -e "$CM_HOME/accounts/work" ]]
"$CXM" remove personal --purge --yes
[[ ! -e "$CM_HOME/accounts/personal" ]]
if "$CXM" run --default; then exit 1; fi
echo "Integration tests passed"
