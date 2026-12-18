package cxm

import (
	"fmt"
	"os"
	"strings"
)

func processIdentity(pid int) string {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return ""
	}
	// The command in parentheses can itself contain spaces and parentheses.
	text := string(b)
	end := strings.LastIndex(text, ")")
	if end < 0 {
		return ""
	}
	fields := strings.Fields(text[end+1:])
	if len(fields) <= 19 {
		return ""
	}
	if fields[0] == "Z" {
		return zombie
	}
	return "proc:" + fields[19] // field 22, start time in clock ticks
}
