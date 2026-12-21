package cxm

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

// Caller must hold the registry lock so active sessions cannot race removal.
func (s Store) removableConfig(name string) (Config, error) {
	c, err := s.load()
	if err != nil {
		return c, err
	}
	if _, err := s.lookupAccount(c, name); err != nil {
		return c, err
	}
	records, err := s.instances()
	if err != nil {
		return c, err
	}
	for _, r := range records {
		if r.Account == name {
			return c, problem("account_busy", "Cannot remove account %s while it is in use (PID %d).\nClose all sessions for this account and try again.", name, r.PID)
		}
	}
	return c, nil
}

func (s Store) removeAccount(name string, purge bool) error {
	if !accountName.MatchString(name) {
		return errAccountName
	}
	return s.transaction(func() error {
		c, err := s.removableConfig(name)
		if err != nil {
			return err
		}
		for i, a := range c.Accounts {
			if a.Name == name {
				c.Accounts = append(c.Accounts[:i], c.Accounts[i+1:]...)
				break
			}
		}
		if c.Global.DefaultAccount == name {
			c.Global.DefaultAccount = ""
			for _, a := range c.Accounts {
				if a.Enabled {
					c.Global.DefaultAccount = a.Name
					break
				}
			}
		}

		// Move data aside before committing YAML. If the config write fails,
		// attempt to restore the original directory; never erase it on failure.
		var staged string
		home := s.home(name)
		if purge {
			err = private(home, true)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("Removal canceled because the account directory failed a safety check.\n%w", err)
			}
			if err == nil {
				staged, err = os.MkdirTemp(filepath.Dir(home), ".removed-"+name+"-")
				if err != nil {
					return err
				}
				if err := os.Rename(home, filepath.Join(staged, "data")); err != nil {
					_ = os.Remove(staged)
					return fmt.Errorf("Could not move the account data. Removal canceled.\nCheck directory permissions and available disk space.\n%w", err)
				}
			}
		}
		if err := s.save(c); err != nil {
			if staged != "" {
				if restoreErr := os.Rename(filepath.Join(staged, "data"), home); restoreErr != nil {
					return fmt.Errorf("Could not save the configuration (%v) or restore the account data (%v).\nBack up the data in %s before restoring it manually.", err, restoreErr, staged)
				}
				_ = os.Remove(staged)
			}
			return err
		}
		if staged != "" {
			if err := os.RemoveAll(staged); err != nil {
				return fmt.Errorf("Removed the account from the configuration.\nReview and manually clean up the remaining data in %s.\n%w", staged, err)
			}
		}
		return nil
	})
}

func newRemoveCommand(store func() (Store, error)) *cobra.Command {
	var purge, yes bool
	cmd := &cobra.Command{
		Use:     "remove [NAME]",
		Aliases: []string{"rm"},
		Short:   "Remove an account and keep its local data by default",
		Args:    maxOne,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := store()
			if err != nil {
				return err
			}
			name, err := s.choose(cmd, args, true)
			if err != nil {
				return err
			}
			if !accountName.MatchString(name) {
				return errAccountName
			}
			if !yes && !interactive(cmd) {
				return problem("confirmation_required", "Pass --yes to confirm removal without a terminal.")
			}
			if !yes {
				// Check before prompting, then recheck under lock at commit.
				// Never hold the registry lock while waiting for user input.
				if err := s.transaction(func() error {
					_, err := s.removableConfig(name)
					return err
				}); err != nil {
					return err
				}
				action := "keep local credentials and sessions"
				if purge {
					action = "PERMANENTLY delete local credentials, settings and sessions"
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "Remove account %q and %s? [y/N] ", name, action)
				answer, readErr := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
				answer = strings.ToLower(strings.TrimSpace(answer))
				if readErr != nil || (answer != "y" && answer != "yes") {
					fmt.Fprintln(cmd.OutOrStdout(), "Canceled. No changes made.")
					return nil
				}
			}
			if err := s.removeAccount(name, purge); err != nil {
				return err
			}
			if machine(cmd) {
				return reply(cmd, fields{"name": name, "removed": true, "purged": purge}, nil)
			}
			if purge {
				fmt.Fprintf(cmd.OutOrStdout(), "Removed account %s and its local data.\n", name)
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "Removed account %s. Local data remains in %s.\n", name, s.home(name))
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&purge, "purge", false, "permanently delete local account data")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "skip the confirmation prompt")
	return cmd
}
