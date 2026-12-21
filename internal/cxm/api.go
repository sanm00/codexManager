package cxm

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

type fields map[string]any

const schemaVersion = 1

type failure struct {
	code  string
	cause error
}

func (e *failure) Error() string { return e.cause.Error() }
func (e *failure) Unwrap() error { return e.cause }
func coded(code string, e error) error {
	if e == nil {
		return nil
	}
	return &failure{code, e}
}
func problem(code, format string, args ...any) error { return coded(code, fmt.Errorf(format, args...)) }

// Diagnostics for automation never interpolate arguments, configuration or stderr.
func publicError(err error) fields {
	code := "internal_error"
	var f *failure
	switch {
	case errors.As(err, &f):
		code = f.code
	case errors.Is(err, ErrCanceled):
		code = "canceled"
	case errors.Is(err, errAccountName):
		code = "invalid_argument"
	}
	return fields{"code": code, "message": strings.ReplaceAll(code, "_", " ")}
}
func machine(cmd *cobra.Command) bool { v, _ := cmd.Root().PersistentFlags().GetBool("json"); return v }
func reply(cmd *cobra.Command, data any, err error) error {
	var detail any
	if err != nil {
		detail = publicError(err)
		data = nil
	}
	name := cmd.Name()
	if name == "cxm" && cmd.Flags().Changed("version") {
		name = "version"
	}
	return json.NewEncoder(cmd.OutOrStdout()).Encode(fields{"schema_version": schemaVersion, "command": name, "data": data, "error": detail})
}
func interactive(cmd *cobra.Command) bool {
	in, ok := cmd.InOrStdin().(*os.File)
	return ok && !machine(cmd) && term.IsTerminal(int(in.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
}
func (s Store) authState(name string) string {
	i, err := os.Lstat(filepath.Join(s.home(name), "auth.json"))
	if err == nil && i.Mode().IsRegular() {
		return "present"
	}
	if errors.Is(err, os.ErrNotExist) {
		return "absent"
	}
	return "check"
}

type usage struct {
	running int
	busy    bool
}

func counts(rs []Instance) (int, map[string]usage) {
	total := 0
	byName := map[string]usage{}
	for _, r := range rs {
		u := byName[r.Account]
		if r.auth() {
			u.busy = true
		} else {
			u.running++
			total++
		}
		byName[r.Account] = u
	}
	return total, byName
}
func (u usage) available(a Account, remaining int) int {
	if u.busy || !a.Enabled {
		return 0
	}
	return max(0, min(remaining, a.MaxConcurrency-u.running))
}

func (r Instance) public() fields {
	status := "running"
	if r.Orphan {
		status = "orphan"
	}
	return fields{"id": r.ID, "task_id": r.TaskID, "account": r.Account, "mode": r.Mode, "pid": r.PID, "manager_pid": r.ManagerPID, "work_dir": r.WorkDir, "started_at": r.Started, "orphan": r.Orphan, "status": status}
}

// The caller owns the descriptor. Validate it before opening registry files.
type eventStream struct{ out *os.File }

func openEvents() (eventStream, error) {
	value := os.Getenv("CXM_EVENT_FD")
	if value == "" {
		return eventStream{}, nil
	}
	fd, err := strconv.Atoi(value)
	if err != nil || fd < 3 {
		return eventStream{}, problem("invalid_argument", "CXM_EVENT_FD must be an open writable descriptor >= 3.")
	}
	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFL, 0)
	if err != nil || flags&unix.O_ACCMODE == unix.O_RDONLY {
		return eventStream{}, problem("invalid_argument", "CXM_EVENT_FD is not writable.")
	}
	unix.CloseOnExec(fd)
	return eventStream{os.NewFile(uintptr(fd), "cxm-events")}, nil
}
func (events eventStream) send(kind string, data fields) {
	if events.out == nil {
		return
	}
	data["event"] = kind
	data["schema_version"] = schemaVersion
	if err := json.NewEncoder(events.out).Encode(data); err != nil {
		fmt.Fprintln(os.Stderr, "cxm: cannot deliver manager event")
	}
}
