package cxm

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func testStore(t *testing.T) Store {
	t.Helper()
	s := Store{Root: filepath.Join(t.TempDir(), "cxm")}
	if e := s.prepare(); e != nil {
		t.Fatal(e)
	}
	return s
}
func TestConfigRoundtrip(t *testing.T) {
	s := testStore(t)
	c := defaults()
	c.Accounts = append(c.Accounts, Account{"personal", "个人", true, 3})
	c.Global.DefaultAccount = "personal"
	if e := s.save(c); e != nil {
		t.Fatal(e)
	}
	got, e := s.load()
	if e != nil || !reflect.DeepEqual(got, c) {
		t.Fatalf("%+v %v", got, e)
	}
	st, e := os.Stat(s.configPath())
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatal("expected private config")
	}
	c.Accounts = append(c.Accounts, Account{"Personal", "collision", true, 3})
	if e := c.validate(); e == nil {
		t.Fatal("case collision accepted")
	}
}
func TestAccountInitialization(t *testing.T) {
	s := testStore(t)
	if e := s.initAccount("../bad"); e == nil {
		t.Fatal("path traversal accepted")
	}
	if e := s.initAccount("personal"); e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(s.home("personal"), "config.toml")
	b, e := os.ReadFile(p)
	if e != nil || !strings.Contains(string(b), `cli_auth_credentials_store = "file"`) {
		t.Fatalf("%s %v", b, e)
	}
	if e = os.WriteFile(p, []byte("custom=true\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = s.initAccount("personal"); e != nil {
		t.Fatal(e)
	}
	b, _ = os.ReadFile(p)
	if string(b) != "custom=true\n" {
		t.Fatal("config overwritten")
	}
	if e = os.Symlink(p, filepath.Join(s.home("personal"), "auth.json")); e != nil {
		t.Fatal(e)
	}
	if e = s.secureAccount("personal"); e == nil {
		t.Fatal("symlink accepted")
	}
}
func TestEnv(t *testing.T) {
	got := childEnv([]string{"CODEX_HOME=old", "OPENAI_API_KEY=secret", "CODEX_API_KEY=secret", "CODEX_ACCESS_TOKEN=secret", "OPENAI_IDENTITY_TOKEN_FILE=/tmp/id", "OPENAI_IDENTITY_PROVIDER_ID=id", "PATH=/bin", "CUSTOM=1"}, "/new")
	want := []string{"PATH=/bin", "CUSTOM=1", "CODEX_HOME=/new"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}
func TestCommandArgs(t *testing.T) {
	cmd, e := command("codex", "/test", "exec", []string{"--json", "hello world"})
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(cmd.Args, []string{"codex", "-c", `cli_auth_credentials_store="file"`, "exec", "--json", "hello world"}) {
		t.Fatal(cmd.Args)
	}
	if _, e = command("codex", "/test", "run", []string{"-c", `cli_auth_credentials_store="keyring"`}); e == nil {
		t.Fatal("override allowed")
	}
}
func TestCapacity(t *testing.T) {
	c := defaults()
	c.Global.MaxConcurrency = 2
	a := Account{"a", "", true, 1}
	active := Instance{Account: "a", Mode: "run"}
	if e := checkCapacity(c, a, "run", nil); e != nil {
		t.Fatal(e)
	}
	if e := checkCapacity(c, a, "run", []Instance{active}); e == nil {
		t.Fatal("account cap ignored")
	}
	if e := checkCapacity(c, a, "exec", []Instance{{Account: "b", Mode: "run"}, {Account: "c", Mode: "exec"}}); e == nil {
		t.Fatal("global cap ignored")
	}
	if e := checkCapacity(c, a, "logout", []Instance{active}); e == nil {
		t.Fatal("auth exclusivity ignored")
	}
	if e := checkCapacity(c, a, "run", []Instance{{Account: "a", Mode: "login"}}); e == nil {
		t.Fatal("running during login")
	}
	if e := checkCapacity(c, a, "login", []Instance{{Account: "b", Mode: "run"}}); e != nil {
		t.Fatal(e)
	}
}
func TestFileLock(t *testing.T) {
	s := testStore(t)
	p := filepath.Join(s.runtime(), "test.lock")
	l, e := lock(p, true)
	if e != nil {
		t.Fatal(e)
	}
	if other, e := lock(p, true); !busy(e) {
		if other != nil {
			other.close()
		}
		t.Fatalf("wanted busy, got %v", e)
	}
	l.close()
	other, e := lock(p, true)
	if e != nil {
		t.Fatal(e)
	}
	other.close()
}
func TestRegistryOrphanAndStale(t *testing.T) {
	s := testStore(t)
	r := Instance{ID: id(), PID: os.Getpid(), ManagerPID: os.Getpid(), Account: "a", Mode: "run", Identity: identity(os.Getpid())}
	if e := s.record(r); e != nil {
		t.Fatal(e)
	}
	if e := s.transaction(func() error {
		rs, e := s.instances()
		if e != nil {
			return e
		}
		if len(rs) != 1 || !rs[0].Orphan {
			t.Fatal("expected orphan")
		}
		r.Identity = "definitely-not-this-process"
		if e = s.record(r); e != nil {
			return e
		}
		rs, e = s.instances()
		if e != nil {
			return e
		}
		if len(rs) != 0 {
			t.Fatal("expected stale record pruned")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}

func TestExampleConfig(t *testing.T) {
	data, err := os.ReadFile("../../config.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s := testStore(t)
	write := func(contents []byte) {
		t.Helper()
		if err := os.WriteFile(s.configPath(), contents, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(data)
	cfg, err := s.load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Global.DefaultAccount != "personal" || len(cfg.Accounts) != 2 {
		t.Fatalf("example disagrees with quick start: %+v", cfg)
	}
	for _, extra := range []string{"\nunknown: true\n", "\n---\nversion: 1\n"} {
		write(append(data, extra...))
		if _, err := s.load(); err == nil {
			t.Errorf("accepted invalid config suffix %q", extra)
		}
	}
}

func TestCodexBinary(t *testing.T) {
	c := defaults()
	for _, binary := range []string{"", "  ", "./codex", "../codex", "tools/codex"} {
		c.Codex.Binary = binary
		if err := c.validate(); err == nil {
			t.Errorf("accepted unsafe or empty binary %q", binary)
		}
	}
	for _, binary := range []string{"codex", "codex-dev", "/opt/My Tools/codex"} {
		c.Codex.Binary = binary
		if err := c.validate(); err != nil {
			t.Errorf("%q: %v", binary, err)
		}
	}
}
