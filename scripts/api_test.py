"""Exercise JSON and side-channel contracts with a disposable Codex stand-in."""
import json
import os
from pathlib import Path
import subprocess as sp
import sys
import tempfile

cxm = str(Path(sys.argv[1]).resolve())
with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp).resolve()
    env = dict(os.environ, CM_HOME=str(root / "manager"), PATH=str(root)+":"+os.environ["PATH"])
    for name in ("CXM_EVENT_FD", "CXM_TASK_ID"):
        env.pop(name, None)

    def cli(*args, error=None):
        p = sp.run([cxm, *args, "--json"], cwd=root, env=env, timeout=6,
                   stdin=sp.DEVNULL, capture_output=True, text=True)
        assert p.returncode == int(error is not None), (args, p)
        obj = json.loads(p.stdout)
        assert obj["schema_version"] == 1 and "PRIVATE_MARKER" not in p.stdout
        if error:
            assert obj["error"]["code"] == error and obj["data"] is None, obj
        else:
            assert obj["error"] is None, obj
        return obj["data"]

    assert "event_fd" in cli("--version")["capabilities"]
    cli("ps", "--bad", error="invalid_argument")
    cli("accounts", error="config_not_found")
    assert cli("init")["created"]
    assert not cli("init")["created"]
    cli("add", "work", "--max-concurrency", "1", "--description", "PRIVATE_MARKER")
    cli("add", "WORK", error="account_exists")
    cli("use", "missing", error="account_not_found")
    assert cli("use", "work")["default_account"] == "work"
    cli("stop", error="invalid_argument")
    cli("remove", "work", error="confirmation_required")
    assert not cli("ps")["instances"]
    binary = root / "codex"
    binary.write_text("""#!/usr/bin/env python3
import os, sys, time
assert not any(k in os.environ for k in ('CXM_TASK_ID','CXM_EVENT_FD'))
assert sys.argv[-2:] == ['--json', 'PRIVATE_MARKER']
print('{"agent":true}', flush=True)
time.sleep(30)
""")
    binary.chmod(0o700)
    r, w = os.pipe()
    agent = dict(env, CXM_TASK_ID="issue-101", CXM_EVENT_FD=str(w))
    args = [cxm, "exec", "-a", "work", "--", "--json", "PRIVATE_MARKER"]
    proc = sp.Popen(args, env=agent, cwd=root, stdout=sp.PIPE, text=True, pass_fds=(w,))
    os.close(w)
    try:
        import select
        with os.fdopen(r) as events:
            assert select.select([events], [], [], 8)[0]
            line = events.readline()
            assert "PRIVATE_MARKER" not in line
            start = json.loads(line)
            assert start["event"] == "started" and start["task_id"] == "issue-101"
            assert start["work_dir"] == str(root)
            assert select.select([proc.stdout], [], [], 8)[0]
            assert json.loads(proc.stdout.readline()) == {"agent": True}
            iid = start["id"]
            assert cli("ps", iid)["instances"][0]["manager_pid"] == proc.pid
            assert cli("accounts")["accounts"][0]["available"] == 0
            with tempfile.TemporaryFile() as errors:
                fd = errors.fileno()
                blocked = sp.run(args, cwd=root, pass_fds=(fd,), capture_output=True, timeout=5,
                                 env=dict(agent, CXM_EVENT_FD=str(fd)))
                assert blocked.returncode == 1 and not blocked.stdout
                errors.seek(0)
                assert json.load(errors)["error"]["code"] == "account_limit_reached"
            cli("remove", "work", "--yes", error="account_busy")
            assert cli("stop", iid[:8])["id"] == iid
            assert proc.wait(timeout=8) == 143
            end = json.loads(events.readline())
            assert (end["event"], end["exit_code"], end["id"]) == ("exited", 143, iid)
            assert not proc.stdout.read()
    finally:
        if proc.poll() is None:
            proc.terminate()
            proc.wait(timeout=10)
    cli("stop", iid, error="instance_not_found")
    assert cli("remove", "work", "--yes")["removed"]
    assert not cli("accounts")["accounts"]
print("Agent interface tests passed")
