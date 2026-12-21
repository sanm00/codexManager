package cxm

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Version int `yaml:"version"`
	Codex   struct {
		Binary string `yaml:"binary"`
	} `yaml:"codex"`
	Global struct {
		DefaultAccount    string `yaml:"default_account"`
		MaxConcurrency    int    `yaml:"max_concurrency"`
		InteractiveSelect bool   `yaml:"interactive_select"`
	} `yaml:"global"`
	Accounts []Account `yaml:"accounts"`
}
type Account struct {
	Name           string `yaml:"name"`
	Description    string `yaml:"description"`
	Enabled        bool   `yaml:"enabled"`
	MaxConcurrency int    `yaml:"max_concurrency"`
}

func defaults() Config {
	var c Config
	c.Version = 1
	c.Codex.Binary = "codex"
	c.Global.MaxConcurrency = 6
	c.Global.InteractiveSelect = true
	c.Accounts = []Account{}
	return c
}

var accountName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

func (c Config) account(name string) (Account, error) {
	for _, a := range c.Accounts {
		if a.Name == name {
			return a, nil
		}
	}
	return Account{}, fmt.Errorf("Account %q does not exist.", name)
}
func (c Config) validate() error {
	if c.Version != 1 || c.Global.MaxConcurrency < 1 {
		return errors.New("Set version to 1 and global.max_concurrency to a positive integer.")
	}
	// The working directory belongs to the project being opened. Never
	// resolve a configured executable path relative to that project.
	binary := c.Codex.Binary
	if strings.TrimSpace(binary) == "" || (!filepath.IsAbs(binary) && filepath.Base(binary) != binary) {
		return errors.New("Set codex.binary to a command on PATH or an absolute path to the executable.")
	}
	seen := map[string]bool{}
	for _, a := range c.Accounts {
		if !accountName.MatchString(a.Name) || a.MaxConcurrency < 1 || seen[strings.ToLower(a.Name)] {
			return fmt.Errorf("Invalid settings for account %q. Check the name, make sure it is unique regardless of case, and set max_concurrency to a positive integer.", a.Name)
		}
		seen[strings.ToLower(a.Name)] = true
	}
	if c.Global.DefaultAccount != "" {
		a, e := c.account(c.Global.DefaultAccount)
		if e != nil || !a.Enabled {
			return errors.New("Set global.default_account to an existing enabled account or leave it empty.")
		}
	}
	return nil
}

type Store struct{ Root string }

func NewStore(root string) (Store, error) {
	if root == "" {
		root = os.Getenv("CM_HOME")
	}
	if root == "" {
		h, e := os.UserHomeDir()
		if e != nil {
			return Store{}, e
		}
		root = filepath.Join(h, ".codex-manager")
	}
	p, e := filepath.Abs(root)
	if e != nil {
		return Store{}, e
	}
	return Store{Root: p}, nil
}
func (s Store) configPath() string      { return filepath.Join(s.Root, "config.yaml") }
func (s Store) home(name string) string { return filepath.Join(s.Root, "accounts", name) }
func (s Store) runtime() string         { return filepath.Join(s.Root, "runtime") }

// Reject symlinks and files owned by other users; tighten existing private files.
func private(path string, dir bool) error {
	i, e := os.Lstat(path)
	if e != nil {
		return e
	}
	if (dir && !i.IsDir()) || (!dir && !i.Mode().IsRegular()) {
		return fmt.Errorf("Unsafe path type for %s.\nUse a regular file or directory and avoid symbolic links.", path)
	}
	st, ok := i.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Getuid() {
		return fmt.Errorf("You do not own %s.\nCheck the owner or use --home to select a private directory you own.", path)
	}
	if !dir && st.Nlink != 1 {
		return fmt.Errorf("Detected a hard link at %s.\nUse a separate private file.", path)
	}
	mode := os.FileMode(0600)
	if dir {
		mode = 0700
	}
	if i.Mode().Perm() != mode {
		return os.Chmod(path, mode)
	}
	return nil
}
func privateDir(path string) error {
	if e := os.MkdirAll(path, 0700); e != nil {
		return e
	}
	return private(path, true)
}
func (s Store) prepare() error {
	for _, p := range []string{s.Root, filepath.Join(s.Root, "accounts"), s.runtime()} {
		if e := privateDir(p); e != nil {
			return e
		}
	}
	return nil
}
func (s Store) load() (Config, error) {
	c, e := s.readConfig()
	if errors.Is(e, os.ErrNotExist) {
		return c, coded("config_not_found", e)
	}
	return c, coded("config_invalid", e)
}
func (s Store) readConfig() (Config, error) {
	var c Config
	if e := private(s.configPath(), false); e != nil {
		return c, s.configReadError(e)
	}
	b, e := os.ReadFile(s.configPath())
	if e != nil {
		return c, s.configReadError(e)
	}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if e = d.Decode(&c); errors.Is(e, io.EOF) {
		return c, fmt.Errorf("Configuration file %s is empty.\nRestore it from a backup or move it aside and run `%s` to create a new one.", s.configPath(), s.cli("init"))
	} else if e != nil {
		return c, fmt.Errorf("Cannot parse configuration file %s.\nCheck the YAML indentation, field names and value types.\n%w", s.configPath(), e)
	}
	var extra any
	if e = d.Decode(&extra); e != io.EOF {
		return c, fmt.Errorf("Unexpected content in %s.\nKeep only one YAML document in the configuration file.", s.configPath())
	}
	if e = c.validate(); e != nil {
		return c, fmt.Errorf("Invalid configuration in %s.\n%w", s.configPath(), e)
	}
	return c, nil
}
func atomicWrite(path string, data []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".cxm-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, e = f.Write(data); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(f.Name(), path)
}
func (s Store) save(c Config) error {
	if e := c.validate(); e != nil {
		return e
	}
	b, e := yaml.Marshal(c)
	if e != nil {
		return e
	}
	return atomicWrite(s.configPath(), b)
}
func (s Store) initAccount(name string) error {
	if !accountName.MatchString(name) {
		return errAccountName
	}
	h := s.home(name)
	if e := privateDir(h); e != nil {
		return e
	}
	p := filepath.Join(h, "config.toml")
	f, e := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(e, os.ErrExist) {
		return private(p, false)
	}
	if e != nil {
		return e
	}
	_, e = f.WriteString("cli_auth_credentials_store = \"file\"\n")
	closeErr := f.Close()
	if e != nil {
		return e
	}
	return closeErr
}
func (s Store) secureAccount(name string) error {
	h := s.home(name)
	for _, path := range []string{h, filepath.Join(h, "config.toml")} {
		if err := private(path, path == h); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return &userError{err, fmt.Sprintf("Account %s is missing %s.\nCheck the manager directory or restore the account directory and configuration from a backup.", name, path)}
			}
			return err
		}
	}
	e := private(filepath.Join(h, "auth.json"), false)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	return e
}
