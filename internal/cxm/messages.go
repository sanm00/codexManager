package cxm

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

// Keep the cause for errors.Is/As without printing low-level syscall details.
type userError struct {
	cause   error
	message string
}

func (e *userError) Error() string { return e.message }
func (e *userError) Unwrap() error { return e.cause }

var shellWord = regexp.MustCompile(`^[a-zA-Z0-9_./-]+$`)

func quoteWord(word string) string {
	if shellWord.MatchString(word) {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

func programName() string {
	program := quoteWord(os.Args[0])
	if strings.Contains(os.Args[0], "/go-build") && strings.HasSuffix(os.Args[0], "/exe/cxm") {
		program = "go run ./cmd/cxm"
	}
	return program
}

// Suggest commands for the same manager directory, even for a one-off CM_HOME.
func (s Store) homeFlag() string {
	home, err := os.UserHomeDir()
	if err != nil || s.Root != filepath.Join(home, ".codex-manager") || os.Getenv("CM_HOME") != "" {
		return " --home " + quoteWord(s.Root)
	}
	return ""
}

func (s Store) cli(args string) string {
	return programName() + s.homeFlag() + " " + args
}

func (s Store) loginHint(name string) string {
	if s.Root != "" && s.Root == os.Getenv("CXM_DEV_HOME") {
		return fmt.Sprintf("Sign in with either command.\n  ./dev.sh login %s\n  cxm login %s --home %s", name, name, quoteWord(s.Root))
	}
	return "Run this command to sign in.\n  " + programName() + " login " + name + s.homeFlag()
}

func (s Store) configReadError(err error) error {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return &userError{err, fmt.Sprintf("Configuration file not found at %s.\nRun this command to create it.\n  %s", s.configPath(), s.cli("init"))}
	case errors.Is(err, os.ErrPermission):
		return &userError{err, fmt.Sprintf("Permission denied while reading %s.\nCheck the file owner and your read and write permissions.", s.configPath())}
	default:
		return err
	}
}

func (s Store) startError(binary string, err error) error {
	switch {
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, os.ErrNotExist):
		return &userError{err, fmt.Sprintf("Could not find the Codex executable %q.\nInstall the official Codex CLI and run `codex --version`, or set codex.binary in %s to the absolute path of the executable.", binary, s.configPath())}
	case errors.Is(err, os.ErrPermission), errors.Is(err, exec.ErrDot):
		return &userError{err, fmt.Sprintf("Cannot run %q.\nCheck its execute permissions and set codex.binary in %s to the absolute path of a trusted executable.", binary, s.configPath())}
	default:
		return fmt.Errorf("Could not start Codex. Check whether %q supports this system.\n%w", binary, err)
	}
}

func (s Store) disabledAccount(name string) error {
	return problem("account_disabled", "Account %s is disabled.\nRun `%s` to see other accounts, or set enabled to true for this account in %s.", name, s.cli("accounts"), s.configPath())
}

var errAccountName = errors.New("Invalid account name.\nUse 1 to 64 ASCII letters, digits, underscores or hyphens. Start with a letter or digit, as in personal.")

func usagePath(cmd *cobra.Command) string {
	return programName() + strings.TrimPrefix(cmd.CommandPath(), cmd.Root().Name())
}

func noArguments(cmd *cobra.Command, args []string) error {
	if len(args) != 0 {
		return problem("invalid_argument", "This command takes no arguments.\nRun %s --help to see how to use it.", usagePath(cmd))
	}
	return nil
}

func (s Store) lookupAccount(c Config, name string) (Account, error) {
	a, err := c.account(name)
	if err != nil {
		return Account{}, problem("account_not_found", "%w\nRun this command to list account names.\n  %s", err, s.cli("accounts"))
	}
	return a, nil
}

func requireArgument(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		what := "account name"
		if cmd.Name() == "stop" {
			what = "process ID (PID)"
		}
		return problem("invalid_argument", "Missing %s.\nUsage: %s", what, strings.Replace(cmd.UseLine(), cmd.CommandPath(), usagePath(cmd), 1))
	}
	if len(args) > 1 && cmd.Name() != "login" && cmd.Name() != "logout" {
		return problem("invalid_argument", "Too many arguments.\nUsage: %s", strings.Replace(cmd.UseLine(), cmd.CommandPath(), usagePath(cmd), 1))
	}
	return nil
}

func explainError(err error) error {
	if pathErr, ok := err.(*os.PathError); ok {
		if errors.Is(err, os.ErrPermission) {
			return fmt.Errorf("Permission denied for %s.\nCheck the directory owner and your read and write permissions.", pathErr.Path)
		}
		return fmt.Errorf("Cannot access %s (%v).\nCheck the path, file permissions and available disk space.", pathErr.Path, pathErr.Err)
	}
	return err
}
