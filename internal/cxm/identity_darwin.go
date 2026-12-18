package cxm

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// execve replaces the executable (e.g. node -> codex), but not its start time.
func processIdentity(pid int) string {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || int(info.Proc.P_pid) != pid {
		return ""
	}
	const szomb = 5 // Darwin sys/proc.h
	if info.Proc.P_stat == szomb {
		return zombie
	}
	start := info.Proc.P_starttime
	return fmt.Sprintf("darwin:%d:%06d", start.Sec, start.Usec)
}
