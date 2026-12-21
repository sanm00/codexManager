package cxm

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func removalStore(t *testing.T) Store {
	t.Helper()
	s := testStore(t)
	c := defaults()
	c.Accounts = []Account{
		{Name: "personal", Enabled: true, MaxConcurrency: 3},
		{Name: "disabled", Enabled: false, MaxConcurrency: 3},
		{Name: "work", Enabled: true, MaxConcurrency: 3},
	}
	c.Global.DefaultAccount = "personal"
	for _, a := range c.Accounts {
		if err := s.initAccount(a.Name); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(s.home(a.Name), "auth.json"), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.save(c); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRemoveKeepAndDefault(t *testing.T) {
	s := removalStore(t)
	if err := s.removeAccount("personal", false); err != nil {
		t.Fatal(err)
	}
	c, err := s.load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.account("personal"); err == nil {
		t.Fatal("removed account still registered")
	}
	if c.Global.DefaultAccount != "work" {
		t.Fatalf("default: %q", c.Global.DefaultAccount)
	}
	if _, err := os.Stat(filepath.Join(s.home("personal"), "auth.json")); err != nil {
		t.Fatal("credentials not retained:", err)
	}
	if err := s.removeAccount("work", true); err != nil {
		t.Fatal(err)
	}
	c, err = s.load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Global.DefaultAccount != "" {
		t.Fatalf("default should be empty: %q", c.Global.DefaultAccount)
	}
	if _, err := os.Stat(s.home("work")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("work data still exists: %v", err)
	}
}

func TestRemoveRejectActive(t *testing.T) {
	s := removalStore(t)
	r := Instance{ID: id(), PID: os.Getpid(), ManagerPID: os.Getpid(), Account: "personal", Mode: "run", Identity: identity(os.Getpid())}
	l, err := lock(s.path(r, ".lock"), true)
	if err != nil {
		t.Fatal(err)
	}
	defer l.close()
	if err := s.record(r); err != nil {
		t.Fatal(err)
	}
	if err := s.removeAccount("personal", true); err == nil {
		t.Fatal("deleted active account")
	}
	if _, err := os.Stat(s.home("personal")); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveRejectUnsafePath(t *testing.T) {
	s := removalStore(t)
	target := t.TempDir()
	if err := os.RemoveAll(s.home("personal")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, s.home("personal")); err != nil {
		t.Fatal(err)
	}
	if err := s.removeAccount("personal", true); err == nil {
		t.Fatal("purged symlink")
	}
	if err := s.removeAccount("../outside", true); err == nil {
		t.Fatal("accepted traversal")
	}
	if err := s.removeAccount("missing", true); err == nil {
		t.Fatal("accepted unknown account")
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal(err)
	}
	c, err := s.load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.account("personal"); err != nil {
		t.Fatal("config altered despite refusal:", err)
	}
}

func TestRemoveConfirmationAndAlias(t *testing.T) {
	s := removalStore(t)
	run := func(input string, args ...string) error {
		root := NewRoot()
		root.SetArgs(append([]string{"--home", s.Root}, args...))
		root.SetIn(strings.NewReader(input))
		root.SetOut(&bytes.Buffer{})
		root.SetErr(&bytes.Buffer{})
		return root.Execute()
	}
	for _, input := range []string{"n\n", "\n", "", "y", "yes"} {
		if err := run(input, "remove", "personal", "--purge"); err == nil {
			t.Fatal("expected noninteractive refusal")
		}
		if _, err := os.Stat(s.home("personal")); err != nil {
			t.Fatalf("input %q did not cancel: %v", input, err)
		}
	}
	if err := run("", "rm", "personal", "--purge", "--yes"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.home("personal")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("data still exists: %v", err)
	}
}
