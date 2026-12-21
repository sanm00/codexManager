package cxm

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type Instance struct {
	TaskID     string    `json:"task_id,omitempty"`
	ID         string    `json:"id"`
	PID        int       `json:"pid"`
	ManagerPID int       `json:"manager_pid"`
	Account    string    `json:"account"`
	Mode       string    `json:"mode"`
	WorkDir    string    `json:"work_dir"`
	Started    time.Time `json:"started_at"`
	Identity   string    `json:"identity"`
	Orphan     bool      `json:"-"`
}

func (r Instance) auth() bool { return r.Mode == "login" || r.Mode == "logout" }
func id() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b[:])
}
func (s Store) path(r Instance, ext string) string { return filepath.Join(s.runtime(), r.ID+ext) }
func (s Store) record(r Instance) error {
	b, e := json.Marshal(r)
	if e != nil {
		return e
	}
	return atomicWrite(s.path(r, ".json"), b)
}
func (s Store) cleanup(r Instance) {
	for _, ext := range []string{".json", ".stop", ".lock"} {
		_ = os.Remove(s.path(r, ext))
	}
}

const zombie = "zombie"

func identity(pid int) string {
	if pid <= 0 {
		return ""
	}
	return processIdentity(pid)
}

func (r Instance) stillRunning() bool {
	current := identity(r.PID)
	if current == zombie {
		return false
	}
	// Old macOS records used locale-dependent "ps lstart comm" output.
	// If the identities are incomparable, keep the slot until the PID is gone.
	if current == "" || r.Identity == "" || strings.Contains(r.Identity, " ") {
		return !errors.Is(syscall.Kill(r.PID, 0), syscall.ESRCH)
	}
	return current == r.Identity
}

// Must be called with the registry transaction lock held.
func (s Store) instances() ([]Instance, error) {
	entries, e := os.ReadDir(s.runtime())
	if e != nil {
		return nil, e
	}
	out := []Instance{}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		p := filepath.Join(s.runtime(), entry.Name())
		if e = private(p, false); e != nil {
			return nil, e
		}
		b, e := os.ReadFile(p)
		if e != nil {
			return nil, e
		}
		var r Instance
		if e = json.Unmarshal(b, &r); e != nil {
			return nil, fmt.Errorf("Process record %s is corrupt.\nCheck running Codex processes before restoring the record from a backup.\n%w", p, e)
		}
		if r.ID == "" || filepath.Base(r.ID) != r.ID || s.path(r, ".json") != p || r.PID <= 0 || r.ManagerPID <= 0 {
			return nil, fmt.Errorf("Invalid process record %s.\nCheck running Codex processes before restoring the record from a backup.", p)
		}
		l, e := lock(s.path(r, ".lock"), true)
		if busy(e) {
			out = append(out, r)
			continue
		}
		if e != nil {
			return nil, e
		}
		if r.stillRunning() {
			r.Orphan = true
			out = append(out, r)
			l.close()
			continue
		}
		s.cleanup(r)
		l.close()
	}
	return out, nil
}
func checkCapacity(c Config, a Account, mode string, rs []Instance) error {
	auth := mode == "login" || mode == "logout"
	total, n := 0, 0
	for _, r := range rs {
		if r.Account == a.Name && (auth || r.auth()) {
			return problem("account_busy", "Account %s is busy.", a.Name)
		}
		if !r.auth() {
			total++
			if r.Account == a.Name {
				n++
			}
		}
	}
	if auth {
		return nil
	}
	if total >= c.Global.MaxConcurrency {
		return problem("global_limit_reached", "Global concurrency limit reached (%d/%d).", total, c.Global.MaxConcurrency)
	}
	if n >= a.MaxConcurrency {
		return problem("account_limit_reached", "Account %s has reached its concurrency limit (%d/%d).", a.Name, n, a.MaxConcurrency)
	}
	return nil
}

// Launch, register and acquire a per-instance lifetime lock within one
// registry transaction, so separate manager processes cannot overbook.
func (s Store) launch(events eventStream, name, mode string, args []string) (result error) {
	task := os.Getenv("CXM_TASK_ID")
	if task != "" && !accountName.MatchString(task) {
		return problem("invalid_argument", "Use a short alphanumeric task ID with optional dashes or underscores.")
	}

	var r Instance
	var l *fileLock
	var cmd *exec.Cmd
	var stderr *execStderr
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	e := s.transaction(func() error {
		c, e := s.load()
		if e != nil {
			return e
		}
		a, e := s.lookupAccount(c, name)
		if e != nil {
			return e
		}
		if !a.Enabled {
			return s.disabledAccount(name)
		}
		if e = s.secureAccount(name); e != nil {
			return e
		}
		rs, e := s.instances()
		if e != nil {
			return e
		}
		if e = checkCapacity(c, a, mode, rs); e != nil {
			return fmt.Errorf("%w\nRun `%s` to list active processes. Retry after the relevant session or sign-in operation finishes.", e, s.cli("ps"))
		}
		cmd, e = command(c.Codex.Binary, s.home(name), mode, args)
		if e != nil {
			return coded("invalid_argument", e)
		}
		if mode == "exec" {
			stderr = &execStderr{
				out:  os.Stderr,
				hint: fmt.Sprintf("cxm: Account %q is not logged in.\n%s", name, s.loginHint(name)),
			}
			cmd.Stderr = stderr
			// A descendant can keep the stderr pipe open after Codex exits.
			cmd.WaitDelay = time.Second
		}
		cwd, e := os.Getwd()
		if e != nil {
			return e
		}
		r = Instance{ID: id(), TaskID: task, Account: name, Mode: mode, ManagerPID: os.Getpid(), WorkDir: cwd, Started: time.Now()}
		l, e = lock(s.path(r, ".lock"), true)
		if e != nil {
			return e
		}
		// Retain the foreground process group and native TTY (no PTY proxy).
		if e = cmd.Start(); e != nil {
			l.close()
			s.cleanup(r)
			code := "launch_failed"
			if errors.Is(e, exec.ErrNotFound) || errors.Is(e, os.ErrNotExist) {
				code = "codex_not_found"
			}
			return coded(code, s.startError(c.Codex.Binary, e))
		}
		r.PID = cmd.Process.Pid
		r.Identity = identity(r.PID)
		if e = s.record(r); e != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			l.close()
			s.cleanup(r)
			return e
		}
		return nil
	})
	if e != nil {
		return e
	}
	events.send("started", r.public())
	defer func() { events.send("exited", fields{"id": r.ID, "task_id": r.TaskID, "exit_code": exitCode(result)}) }()
	defer func() {
		// The registry lock serializes cleanup with ps/start/stop.
		if e := s.transaction(func() error { s.cleanup(r); l.close(); return nil }); e != nil {
			l.close()
			fmt.Fprintln(os.Stderr, "cxm: Could not clean up process records. Check the manager directory permissions.", e)
		}
	}()
	defer func() {
		if e := s.secureAccount(name); e != nil {
			fmt.Fprintln(os.Stderr, "cxm: Could not verify account files. Check the account directory and file permissions.", e)
		}
	}()
	done := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		if stderr != nil {
			if errors.Is(err, exec.ErrWaitDelay) {
				// Codex exited successfully but a descendant held the pipe open.
				err = nil
			}
			if flushErr := stderr.flush(); err == nil {
				err = flushErr
			}
		}
		done <- err
	}()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	var deadline <-chan time.Time
	terminate := func() {
		if deadline == nil {
			_ = cmd.Process.Signal(syscall.SIGTERM)
			deadline = time.After(5 * time.Second)
		}
	}
	for {
		select {
		case e := <-done:
			return e
		case sig := <-signals:
			// Ctrl-C goes to the foreground group already; keep native Codex
			// interrupt behavior rather than terminating the entire session.
			if sig != os.Interrupt {
				terminate()
			}
		case <-ticker.C:
			if _, e := os.Stat(s.path(r, ".stop")); e == nil {
				terminate()
			}
		case <-deadline:
			_ = cmd.Process.Kill()
			return <-done
		}
	}
}
func (s Store) stop(key string, selected *Instance) error {
	e := s.transaction(func() error {
		rs, e := s.instances()
		if e != nil {
			return e
		}
		r, e := resolveInstance(rs, key)
		if e != nil {
			return e
		}
		if r.Orphan {
			return problem("instance_orphaned", "cxm cannot stop this process because its manager has exited. Verify the process identity manually.")
		}
		*selected = r
		return atomicWrite(s.path(r, ".stop"), []byte("stop\n"))
	})
	if e != nil {
		return e
	}
	// The request is bound to a random instance ID, never a recycled PID.
	until := time.Now().Add(8 * time.Second)
	for time.Now().Before(until) {
		var exists bool
		e = s.transaction(func() error {
			rs, e := s.instances()
			if e != nil {
				return e
			}
			for _, r := range rs {
				if r.ID == selected.ID {
					exists = true
					if r.Orphan {
						return problem("instance_orphaned", "The manager has exited.\nVerify the process identity before stopping it manually.")
					}
				}
			}
			return nil
		})
		if e != nil {
			return e
		}
		if !exists {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return problem("stop_timeout", "Could not confirm process exit within 8 seconds of the stop request.\nRun `cxm ps` to check the process status.")
}
