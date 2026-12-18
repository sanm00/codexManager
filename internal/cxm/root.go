package cxm

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var Version = "dev"

func exitCode(e error) int {
	if e == nil {
		return 0
	}
	if errors.Is(e, ErrCanceled) {
		return 130
	}
	var child *exec.ExitError
	if errors.As(e, &child) {
		if code := child.ExitCode(); code >= 0 {
			return code
		}
		if status, ok := child.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 128 + int(status.Signal())
		}
	}
	return 1
}
func Execute() int {
	root := NewRoot()
	if e := root.Execute(); e != nil {
		var child *exec.ExitError
		if !errors.As(e, &child) {
			fmt.Fprintln(os.Stderr, "cxm:", explainError(e))
		}
		return exitCode(e)
	}
	return 0
}
func NewRoot() *cobra.Command {
	var home string
	root := &cobra.Command{Use: "cxm", Short: "Manage multiple Codex CLI accounts and concurrent local sessions", Version: Version, SilenceUsage: true, SilenceErrors: true, Args: cobra.ArbitraryArgs, SuggestionsMinimumDistance: 1}
	root.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return cmd.Help()
		}
		if names := cmd.SuggestionsFor(args[0]); len(names) == 1 {
			return fmt.Errorf("Unknown command %q.\nDid you mean %s? Run %s %s --help to see how to use it.", args[0], names[0], programName(), names[0])
		}
		return fmt.Errorf("Unknown command %q.\nRun %s --help to list available commands.", args[0], programName())
	}
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return fmt.Errorf("Invalid option (%w).\nRun %s --help for usage. Put Codex arguments after --.", err, usagePath(cmd))
	})
	root.PersistentFlags().StringVar(&home, "home", "", "manager directory (defaults to CM_HOME or ~/.codex-manager)")
	store := func() (Store, error) { return NewStore(home) }
	root.AddCommand(&cobra.Command{Use: "init", Short: "Create the configuration file if it does not exist", Args: noArguments, RunE: func(cmd *cobra.Command, args []string) error {
		s, e := store()
		if e != nil {
			return e
		}
		created := false
		e = s.transaction(func() error {
			if _, e := os.Lstat(s.configPath()); e == nil {
				_, e = s.load()
				return e
			} else if !errors.Is(e, os.ErrNotExist) {
				return e
			}
			created = true
			return s.save(defaults())
		})
		if e == nil && created {
			fmt.Fprintf(cmd.OutOrStdout(), "Created configuration file %s.\nChoose a name for your first account and add it as shown below.\n  %s\n", s.configPath(), s.cli("add personal"))
		} else if e == nil {
			fmt.Fprintf(cmd.OutOrStdout(), "Configuration file %s already exists. No changes made.\n", s.configPath())
		}
		return e
	}})
	var desc string
	var limit int
	add := &cobra.Command{Use: "add NAME", Short: "Add an account with its own settings and credentials", Args: requireArgument, RunE: func(cmd *cobra.Command, args []string) error {
		s, e := store()
		if e != nil {
			return e
		}
		name := args[0]
		if !accountName.MatchString(name) {
			return errAccountName
		}
		if limit < 1 {
			return errors.New("Invalid concurrency limit.\nSet --max-concurrency to a positive integer such as 3.")
		}
		e = s.transaction(func() error {
			c, e := s.load()
			if e != nil {
				return e
			}
			if _, e = c.account(name); e == nil {
				return fmt.Errorf("Account %s already exists.\nRun `%s` to list accounts or choose another name.", name, s.cli("accounts"))
			}
			// macOS usually uses a case-insensitive filesystem: prevent aliases.
			for _, a := range c.Accounts {
				if strings.EqualFold(a.Name, name) {
					return fmt.Errorf("Account names %s and %s differ only in case.\nChoose a distinct name.", name, a.Name)
				}
			}
			if e = s.initAccount(name); e != nil {
				return e
			}
			c.Accounts = append(c.Accounts, Account{Name: name, Description: desc, Enabled: true, MaxConcurrency: limit})
			if c.Global.DefaultAccount == "" {
				c.Global.DefaultAccount = name
			}
			return s.save(c)
		})
		if e == nil {
			fmt.Fprintf(cmd.OutOrStdout(), "Added account %s. %s\n", name, s.loginHint(name))
		}
		return e
	}}
	add.Flags().StringVar(&desc, "description", "", "account description")
	add.Flags().IntVar(&limit, "max-concurrency", 3, "maximum number of concurrent sessions for this account")
	root.AddCommand(add)
	root.AddCommand(newRemoveCommand(store))
	for _, mode := range []string{"login", "logout"} {
		mode := mode
		root.AddCommand(&cobra.Command{Use: mode + " NAME [-- CODEX_FLAGS]", Short: map[string]string{"login": "Sign in to an account or check its login status", "logout": "Sign out of an account"}[mode], Args: requireArgument, RunE: func(cmd *cobra.Command, args []string) error {
			s, e := store()
			if e != nil {
				return e
			}
			return s.launch(args[0], mode, args[1:])
		}})
	}
	root.AddCommand(&cobra.Command{Use: "use NAME", Short: "Set the default account", Args: requireArgument, RunE: func(cmd *cobra.Command, args []string) error {
		s, e := store()
		if e != nil {
			return e
		}
		e = s.transaction(func() error {
			c, e := s.load()
			if e != nil {
				return e
			}
			a, e := s.lookupAccount(c, args[0])
			if e != nil {
				return e
			}
			if !a.Enabled {
				return s.disabledAccount(a.Name)
			}
			c.Global.DefaultAccount = a.Name
			return s.save(c)
		})
		if e == nil {
			fmt.Fprintln(cmd.OutOrStdout(), "Default account set to", args[0])
		}
		return e
	}})
	root.AddCommand(&cobra.Command{Use: "accounts", Short: "List accounts, local credential status and running session counts", Args: noArguments, RunE: func(cmd *cobra.Command, args []string) error {
		s, e := store()
		if e != nil {
			return e
		}
		return s.transaction(func() error {
			c, e := s.load()
			if e != nil {
				return e
			}
			rs, e := s.instances()
			if e != nil {
				return e
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(w, "ACCOUNT\tDEFAULT\tENABLED\tAUTH FILE\tRUNNING\tDESCRIPTION")
			for _, a := range c.Accounts {
				n := 0
				for _, r := range rs {
					if r.Account == a.Name && !r.auth() {
						n++
					}
				}
				state := "absent"
				if i, e := os.Lstat(filepath.Join(s.home(a.Name), "auth.json")); e == nil && i.Mode().IsRegular() {
					state = "present"
				} else if e == nil || !errors.Is(e, os.ErrNotExist) {
					state = "check"
				}
				fmt.Fprintf(w, "%s\t%t\t%t\t%s\t%d/%d\t%s\n", a.Name, c.Global.DefaultAccount == a.Name, a.Enabled, state, n, a.MaxConcurrency, a.Description)
			}
			return w.Flush()
		})
	}})
	for _, mode := range []string{"run", "exec"} {
		mode := mode
		var account string
		var useDefault bool
		c := &cobra.Command{Use: mode + " [-a NAME] [-- CODEX_ARGS...]", Short: map[string]string{"run": "Launch Codex or run a Codex subcommand", "exec": "Run a non-interactive Codex task"}[mode], Args: cobra.ArbitraryArgs, RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("account") && account == "" {
				return errors.New("Account name cannot be empty.\nProvide a name with -a NAME or omit the flag to use normal account selection.")
			}
			if account != "" && useDefault {
				return errors.New("Cannot use --account and --default together.\nChoose an account with -a NAME or use --default on its own.")
			}
			s, e := store()
			if e != nil {
				return e
			}
			name := account
			if name == "" {
				var cfg Config
				var opts []option
				e = s.transaction(func() error {
					var e error
					cfg, e = s.load()
					if e != nil {
						return e
					}
					rs, e := s.instances()
					if e != nil {
						return e
					}
					for _, a := range cfg.Accounts {
						if !a.Enabled {
							continue
						}
						n := 0
						for _, r := range rs {
							if r.Account == a.Name && !r.auth() {
								n++
							}
						}
						opts = append(opts, option{a, n, a.Name == cfg.Global.DefaultAccount})
					}
					return nil
				})
				if e != nil {
					return e
				}
				if len(cfg.Accounts) == 0 {
					return fmt.Errorf("No accounts configured.\nAdd an account and sign in. This example uses the name personal.\n  %s\n  %s", s.cli("add personal"), s.cli("login personal"))
				}
				if len(opts) == 0 {
					return fmt.Errorf("All accounts are disabled.\nSet enabled to true for at least one account in %s.", s.configPath())
				}
				if mode == "run" && !useDefault && cfg.Global.InteractiveSelect && term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())) {
					if len(opts) == 1 {
						name = opts[0].account.Name
					} else {
						name, e = selectAccount(opts)
						if e != nil {
							return e
						}
					}
				} else {
					name = cfg.Global.DefaultAccount
				}
				if name == "" {
					return fmt.Errorf("No default account selected.\nUse -a NAME for this session or run the command below to set a default.\n  %s", s.cli("use "+opts[0].account.Name))
				}
			}
			return s.launch(name, mode, args)
		}}
		c.Flags().StringVarP(&account, "account", "a", "", "account name")
		c.Flags().BoolVar(&useDefault, "default", false, "use the default account without prompting")
		root.AddCommand(c)
	}
	root.AddCommand(&cobra.Command{Use: "ps", Short: "List managed Codex processes and their PIDs", Args: noArguments, RunE: func(cmd *cobra.Command, args []string) error {
		s, e := store()
		if e != nil {
			return e
		}
		return s.transaction(func() error {
			cfg, e := s.load()
			if e != nil {
				return e
			}
			rs, e := s.instances()
			if e != nil {
				return e
			}
			sort.Slice(rs, func(i, j int) bool { return rs[i].PID < rs[j].PID })
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(w, "PID\tMANAGER\tACCOUNT\tMODE\tSTATUS\tUPTIME\tWORKDIR")
			n := 0
			for _, r := range rs {
				status := "running"
				if r.Orphan {
					status = "orphan"
				}
				if !r.auth() {
					n++
				}
				fmt.Fprintf(w, "%d\t%d\t%s\t%s\t%s\t%s\t%s\n", r.PID, r.ManagerPID, r.Account, r.Mode, status, time.Since(r.Started).Round(time.Second), r.WorkDir)
			}
			fmt.Fprintf(w, "Active run/exec: %d/%d\n", n, cfg.Global.MaxConcurrency)
			return w.Flush()
		})
	}})
	root.AddCommand(&cobra.Command{Use: "stop PID", Short: "Stop a managed Codex process by PID", Args: requireArgument, RunE: func(cmd *cobra.Command, args []string) error {
		s, e := store()
		if e != nil {
			return e
		}
		pid, e := strconv.Atoi(args[0])
		if e != nil || pid <= 0 {
			return fmt.Errorf("The PID must be a positive integer.\nRun `%s` to list valid PIDs.", s.cli("ps"))
		}
		if e = s.stop(pid); e != nil {
			return e
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Stopped process", pid)
		return nil
	}})
	return root
}
