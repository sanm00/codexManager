package cxm

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var output bytes.Buffer
	cmd := NewRoot()
	cmd.SetArgs(args)
	cmd.SetIn(strings.NewReader(""))
	cmd.SetOut(&output)
	cmd.SetErr(&output)
	err := cmd.Execute()
	return output.String(), err
}

func TestAccountLifecycle(t *testing.T) {
	home := filepath.Join(t.TempDir(), "manager")
	t.Setenv("CM_HOME", home)
	run := func(args ...string) string {
		t.Helper()
		out, err := runCLI(t, args...)
		if err != nil {
			t.Fatalf("%q: %v", args, err)
		}
		return out
	}
	run("init")
	run("add", "personal")
	run("add", "work", "--description", "Team", "--max-concurrency", "2")
	run("use", "work")
	run("init")
	out := run("accounts")
	if !strings.Contains(strings.Join(strings.Fields(out), " "), "work true true absent 0/2 2 Team") {
		t.Fatalf("expected work to remain the default after init:\n%s", out)
	}
	for _, args := range [][]string{
		{"add", "Work"}, {"add", "work"}, {"add", "../escape"},
		{"add", "other", "--max-concurrency", "0"}, {"use", "missing"},
		{"run", "--default", "-a", "work"}, {"stop", "0"},
	} {
		if _, err := runCLI(t, args...); err == nil {
			t.Errorf("unexpected success for %q", args)
		}
	}
	if got := run("accounts"); got != out {
		t.Fatalf("rejected commands changed account state:\n%s", got)
	}
	if got := run("ps"); !strings.Contains(got, "Active run/exec: 0/6") {
		t.Fatalf("unexpected process list: %s", got)
	}
}

func TestHomePrecedence(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CM_HOME", "")
	s, err := NewStore("")
	if err != nil || s.Root != filepath.Join(home, ".codex-manager") {
		t.Fatalf("default store: %+v, %v", s, err)
	}
	t.Setenv("CM_HOME", filepath.Join(home, "environment"))
	explicit := filepath.Join(home, "flag")
	if _, err := runCLI(t, "--home", explicit, "init"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(explicit, "config.yaml")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(os.Getenv("CM_HOME")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("environment directory touched despite --home: %v", err)
	}
}

func TestFirstRunGuidance(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "custom home")
	t.Setenv("CM_HOME", "")
	args := []string{"--home", dir}
	command := func(cmd ...string) string {
		t.Helper()
		out, err := runCLI(t, append(args, cmd...)...)
		if err == nil || out != "" || exitCode(err) != 1 {
			t.Fatalf("%v: expected only an error, got %q %v", cmd, out, err)
		}
		return err.Error()
	}
	for _, cmd := range []string{"exec", "run", "accounts", "ps"} {
		msg := command(cmd)
		for _, part := range []string{"Configuration file not found", filepath.Join(dir, "config.yaml"), "--home '" + dir + "' init"} {
			if !strings.Contains(msg, part) || strings.Contains(msg, "lstat") {
				t.Errorf("%s: unexpected message %q", cmd, msg)
			}
		}
	}
	if _, err := runCLI(t, append(args, "init")...); err != nil {
		t.Fatal(err)
	}
	if msg := command("exec"); !strings.Contains(msg, "add personal") || !strings.Contains(msg, "login personal") {
		t.Fatal(msg)
	}
	if _, err := runCLI(t, append(args, "add", "work")...); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	if msg := command("exec"); !strings.Contains(msg, "Could not find the Codex executable") || !strings.Contains(msg, "codex.binary") {
		t.Fatal(msg)
	}
}

func TestConfigErrorsDoNotSuggestInit(t *testing.T) {
	s := testStore(t)
	t.Setenv("CM_HOME", s.Root)
	for input, hint := range map[string]string{
		"version: [":                                "YAML",
		"version: 1\nunknown: true":                 "field names",
		"version: 1\nglobal:\n  max_concurrency: 0": "global.max_concurrency",
	} {
		if err := os.WriteFile(s.configPath(), []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := runCLI(t, "exec")
		if err == nil || !strings.Contains(err.Error(), hint) || strings.Contains(err.Error(), " init") {
			t.Errorf("input %q: %v", input, err)
		}
	}
	err := s.configReadError(os.ErrPermission)
	if !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), "Permission denied") || strings.Contains(err.Error(), " init") {
		t.Fatal(err)
	}
}

func TestUsageGuidance(t *testing.T) {
	t.Setenv("CM_HOME", t.TempDir())
	for _, tc := range []struct {
		args []string
		hint string
	}{
		{[]string{"exex"}, "exec --help"},
		{[]string{"accounts", "extra"}, "accounts --help"},
		{[]string{"login"}, "login NAME"},
		{[]string{"exec", "--json"}, "exec --help"},
		{[]string{"exec", "--account="}, "Account name cannot be empty"},
		{[]string{"run", "-a", ""}, "Account name cannot be empty"},
		{[]string{"stop"}, "PID"},
	} {
		_, err := runCLI(t, tc.args...)
		if err == nil || !strings.Contains(err.Error(), tc.hint) {
			t.Errorf("%q: expected %q, got %v", tc.args, tc.hint, err)
		}
	}
}
