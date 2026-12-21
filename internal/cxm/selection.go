package cxm

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

func maxOne(cmd *cobra.Command, args []string) error {
	if len(args) > 1 {
		return problem("invalid_argument", "Usage: %s", cmd.UseLine())
	}
	return nil
}
func shortID(id string) string {
	prefix := id[:min(8, len(id))]
	if _, err := strconv.Atoi(prefix); err == nil {
		return "id:" + prefix
	}
	return prefix
}
func compactPath(path string) string {
	if home, e := os.UserHomeDir(); e == nil && strings.HasPrefix(path, home+"/") {
		return "~" + path[len(home):]
	}
	return path
}
func resolveInstance(rs []Instance, key string) (Instance, error) {
	var match Instance
	prefix, forceID := strings.CutPrefix(key, "id:")
	pid, err := strconv.Atoi(key)
	numeric := err == nil && !forceID && len(key) < 8
	if numeric && pid <= 0 || !numeric && (len(prefix) < 6 || len(prefix) > 32 || strings.Trim(prefix, "0123456789abcdef") != "") {
		return match, problem("invalid_argument", "Specify a positive PID or at least six characters of an instance ID.")
	}
	for _, r := range rs {
		if (numeric && pid == r.PID) || (!numeric && strings.HasPrefix(r.ID, prefix)) {
			if match.ID != "" {
				return Instance{}, problem("instance_ambiguous", "Several instances match. Use a longer ID.")
			}
			match = r
		}
	}
	if match.ID == "" {
		return match, problem("instance_not_found", "No matching process. Run cxm ps to list managed instances.")
	}
	return match, nil
}

// Copy identifiers while locked. Never wait for a person under the registry lock.
func (s Store) choose(cmd *cobra.Command, args []string, account bool) (string, error) {
	if len(args) > 0 {
		return args[0], nil
	}
	if !interactive(cmd) {
		return "", problem("invalid_argument", "Specify an account for remove or a PID or ID for stop.")
	}
	var keys, labels []string
	err := s.transaction(func() error {
		if account {
			c, e := s.load()
			if e != nil {
				return e
			}
			for _, a := range c.Accounts {
				keys = append(keys, a.Name)
				labels = append(labels, a.Name)
			}
		} else {
			rs, e := s.instances()
			if e != nil {
				return e
			}
			for _, r := range rs {
				if r.Orphan {
					continue
				}
				keys = append(keys, r.ID)
				labels = append(labels, fmt.Sprintf("%s  PID %d  %s  %q", r.Account, r.PID, r.Mode, compactPath(r.WorkDir)))
			}
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(keys) == 0 && account {
		return "", problem("account_not_found", "No accounts configured.")
	}
	if len(keys) == 0 {
		return "", problem("instance_not_found", "No entries available.")
	}
	for i, label := range labels {
		fmt.Fprintf(cmd.ErrOrStderr(), "%d  %s\n", i+1, label)
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "Select number to %s (Enter cancels): ", cmd.Name())
	line, e := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	n, parseErr := strconv.Atoi(strings.TrimSpace(line))
	if e != nil || parseErr != nil || n < 1 || n > len(keys) {
		return "", ErrCanceled
	}
	return keys[n-1], nil
}

// Completion reads a snapshot and never invokes Codex.
func registerCompletion(root *cobra.Command, store func() (Store, error)) {
	complete := func(cmd *cobra.Command, args []string, prefix string) ([]string, cobra.ShellCompDirective) {
		var result []string
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		s, err := store()
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		if _, err = os.Stat(s.configPath()); err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		err = s.transaction(func() error {
			if cmd.Name() == "stop" || cmd.Name() == "ps" {
				rs, e := s.instances()
				if e != nil {
					return e
				}
				for _, r := range rs {
					if cmd.Name() == "stop" && r.Orphan {
						continue
					}
					if strings.HasPrefix(r.ID, prefix) {
						result = append(result, r.ID+"\t"+r.Account)
					}
				}
				return nil
			}
			c, e := s.load()
			if e != nil {
				return e
			}
			for _, a := range c.Accounts {
				if strings.HasPrefix(a.Name, prefix) {
					result = append(result, a.Name)
				}
			}
			return nil
		})
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return result, cobra.ShellCompDirectiveNoFileComp
	}
	for _, cmd := range root.Commands() {
		switch cmd.Name() {
		case "run", "exec":
			_ = cmd.RegisterFlagCompletionFunc("account", complete)
		case "login", "logout", "use", "remove", "stop", "ps":
			cmd.ValidArgsFunction = complete
		}
	}
}
