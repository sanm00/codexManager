package cxm

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"sort"

	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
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

// Cobra stops parsing at the first invalid flag. Keep manager errors in JSON
// even if --json follows that flag. Never inspect arguments past the boundary.
func requestedJSON(args []string) bool {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--":
			return false
		case "--home", "--description", "--max-concurrency", "-a", "--account":
			i++
		case "--json", "--json=true":
			return true
		}
	}
	return false
}
func Execute() int {
	events, err := openEvents()
	if err != nil {
		fmt.Fprintln(os.Stderr, "cxm:", err)
		return 1
	}
	root := newRoot(events)
	cmd, err := root.ExecuteC()
	if err == nil {
		return 0
	}
	var child *exec.ExitError
	if !errors.As(err, &child) {
		if machine(root) || requestedJSON(os.Args[1:]) {
			if e := reply(cmd, nil, err); e != nil {
				fmt.Fprintln(os.Stderr, e)
			}
		} else {
			events.send("error", fields{"error": publicError(err)})
			fmt.Fprintln(os.Stderr, "cxm:", explainError(err))
		}
	}
	return exitCode(err)
}
func NewRoot() *cobra.Command { return newRoot(eventStream{}) }
func newRoot(events eventStream) *cobra.Command {
	var home string
	root := &cobra.Command{Use: "cxm", Short: "Manage multiple Codex CLI accounts and concurrent local sessions", SilenceUsage: true, SilenceErrors: true, Args: cobra.ArbitraryArgs, SuggestionsMinimumDistance: 1}
	root.PersistentFlags().Bool("json", false, "Print manager results as JSON")
	root.Flags().BoolP("version", "v", false, "Show version and optional JSON capabilities")
	root.PersistentPreRunE = func(cmd *cobra.Command, args []string) error {
		switch cmd.Name() {
		case "run", "exec", "login", "logout":
			if machine(cmd) {
				return problem("invalid_argument", "Pass Codex flags after --. See cxm exec --help.")
			}
		}
		return nil
	}
	root.RunE = func(cmd *cobra.Command, args []string) error {
		if cmd.Flags().Changed("version") && len(args) == 0 {
			if machine(cmd) {
				return reply(cmd, fields{"version": Version, "capabilities": []string{"accounts", "ps", "instance_id", "task_id", "event_fd", "stop_by_id"}}, nil)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "cxm version", Version)
			return nil
		}
		if len(args) == 0 && machine(cmd) {
			return problem("invalid_argument", "Specify a command.")
		}
		if len(args) == 0 {
			return cmd.Help()
		}
		if names := cmd.SuggestionsFor(args[0]); len(names) == 1 {
			return problem("invalid_argument", "Unknown command %q.\nDid you mean %s? Run %s %s --help to see how to use it.", args[0], names[0], programName(), names[0])
		}
		return problem("invalid_argument", "Unknown command %q.\nRun %s --help to list available commands.", args[0], programName())
	}
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return problem("invalid_argument", "Invalid option (%w).\nRun %s --help for usage. Put Codex arguments after --.", err, usagePath(cmd))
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
		if e == nil && machine(cmd) {
			return reply(cmd, fields{"created": created, "config_path": s.configPath()}, nil)
		}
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
			return problem("invalid_argument", "Invalid concurrency limit.\nSet --max-concurrency to a positive integer such as 3.")
		}
		e = s.transaction(func() error {
			c, e := s.load()
			if e != nil {
				return e
			}
			if _, e = c.account(name); e == nil {
				return problem("account_exists", "Account %s already exists.\nRun `%s` to list accounts or choose another name.", name, s.cli("accounts"))
			}
			// macOS usually uses a case-insensitive filesystem: prevent aliases.
			for _, a := range c.Accounts {
				if strings.EqualFold(a.Name, name) {
					return problem("account_exists", "Account names %s and %s differ only in case.\nChoose a distinct name.", name, a.Name)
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
			if machine(cmd) {
				return reply(cmd, fields{"name": name, "enabled": true, "max_concurrency": limit}, nil)
			}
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
			return s.launch(events, args[0], mode, args[1:])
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
			if machine(cmd) {
				return reply(cmd, fields{"default_account": args[0]}, nil)
			}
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
			total, usage := counts(rs)
			remaining := max(0, c.Global.MaxConcurrency-total)
			rows := []fields{}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			if !machine(cmd) {
				fmt.Fprintln(w, "ACCOUNT\tDEFAULT\tENABLED\tAUTH FILE\tRUNNING\tAVAILABLE\tDESCRIPTION")
			}
			for _, a := range c.Accounts {
				u := usage[a.Name]
				def := a.Name == c.Global.DefaultAccount
				state := s.authState(a.Name)
				available := u.available(a, remaining)
				if machine(cmd) {
					rows = append(rows, fields{"name": a.Name, "default": def, "enabled": a.Enabled, "auth_file": state, "running": u.running, "max_concurrency": a.MaxConcurrency, "available": available, "busy": u.busy})
				} else {
					fmt.Fprintf(w, "%s\t%t\t%t\t%s\t%d/%d\t%d\t%s\n", a.Name, def, a.Enabled, state, u.running, a.MaxConcurrency, available, a.Description)
				}
			}
			if machine(cmd) {
				return reply(cmd, fields{"default_account": c.Global.DefaultAccount, "max_concurrency": c.Global.MaxConcurrency, "running": total, "available": remaining, "accounts": rows}, nil)
			}
			fmt.Fprintf(w, "Global: %d/%d running, %d available\n", total, c.Global.MaxConcurrency, remaining)
			return w.Flush()
		})
	}})
	for _, mode := range []string{"run", "exec"} {
		mode := mode
		var account string
		var useDefault bool
		c := &cobra.Command{Use: mode + " [-a NAME] [-- CODEX_ARGS...]", Short: map[string]string{"run": "Launch Codex or run a Codex subcommand", "exec": "Run a non-interactive Codex task"}[mode], Args: cobra.ArbitraryArgs, RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("account") && account == "" {
				return problem("invalid_argument", "Account name cannot be empty.\nProvide a name with -a NAME or omit the flag to use normal account selection.")
			}
			if account != "" && useDefault {
				return problem("invalid_argument", "Cannot use --account and --default together.\nChoose an account with -a NAME or use --default on its own.")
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
					total, usage := counts(rs)
					for _, a := range cfg.Accounts {
						if !a.Enabled {
							continue
						}
						u := usage[a.Name]
						opts = append(opts, option{account: a, running: u.running, isDefault: a.Name == cfg.Global.DefaultAccount, available: u.available(a, cfg.Global.MaxConcurrency-total), auth: s.authState(a.Name)})
					}
					return nil
				})
				if e != nil {
					return e
				}
				if len(cfg.Accounts) == 0 {
					return problem("account_not_found", "No accounts configured.\nAdd an account and sign in. This example uses the name personal.\n  %s\n  %s", s.cli("add personal"), s.cli("login personal"))
				}
				if len(opts) == 0 {
					return problem("account_disabled", "All accounts are disabled.\nSet enabled to true for at least one account in %s.", s.configPath())
				}
				if mode == "run" && !useDefault && cfg.Global.InteractiveSelect && interactive(cmd) && events.out == nil && os.Getenv("CXM_TASK_ID") == "" {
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
					return problem("account_not_found", "No default account selected.\nUse -a NAME for this session or run the command below to set a default.\n  %s", s.cli("use "+opts[0].account.Name))
				}
			}
			return s.launch(events, name, mode, args)
		}}
		c.Flags().StringVarP(&account, "account", "a", "", "account name")
		c.Flags().BoolVar(&useDefault, "default", false, "use the default account without prompting")
		root.AddCommand(c)
	}
	root.AddCommand(&cobra.Command{Use: "ps [ID]", Short: "List managed Codex processes and their PIDs", Args: maxOne, RunE: func(cmd *cobra.Command, args []string) error {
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
			total, _ := counts(rs)
			if len(args) > 0 {
				r, err := resolveInstance(rs, args[0])
				if err != nil {
					return err
				}
				rs = []Instance{r}
			}
			if machine(cmd) {
				rows := make([]fields, 0, len(rs))
				for _, r := range rs {
					rows = append(rows, r.public())
				}
				return reply(cmd, fields{"running": total, "max_concurrency": cfg.Global.MaxConcurrency, "available": max(0, cfg.Global.MaxConcurrency-total), "instances": rows}, nil)
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(w, "PID\tMANAGER\tACCOUNT\tMODE\tSTATUS\tUPTIME\tID\tWORKDIR")
			for _, r := range rs {
				status := "running"
				if r.Orphan {
					status = "orphan"
				}
				fmt.Fprintf(w, "%d\t%d\t%s\t%s\t%s\t%s\t%s\t%s\n", r.PID, r.ManagerPID, r.Account, r.Mode, status, time.Since(r.Started).Round(time.Second), shortID(r.ID), compactPath(r.WorkDir))
			}
			fmt.Fprintf(w, "Active run/exec: %d/%d\n", total, cfg.Global.MaxConcurrency)
			return w.Flush()
		})
	}})
	root.AddCommand(&cobra.Command{Use: "stop [PID|ID]", Short: "Select a process or stop it by PID or instance ID", Args: maxOne, RunE: func(cmd *cobra.Command, args []string) error {
		s, e := store()
		if e != nil {
			return e
		}
		key, e := s.choose(cmd, args, false)
		if e != nil {
			return e
		}
		var r Instance
		if e = s.stop(key, &r); e != nil {
			return e
		}
		if machine(cmd) {
			return reply(cmd, fields{"id": r.ID, "pid": r.PID, "status": "stopped"}, nil)
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Stopped process", r.PID)
		return nil
	}})
	registerCompletion(root, store)
	return root
}
