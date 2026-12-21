package cxm

import (
	"errors"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type option struct {
	account   Account
	running   int
	isDefault bool
	available int
	auth      string
}
type selector struct {
	options  []option
	cursor   int
	chosen   string
	canceled bool
}

func (m selector) Init() tea.Cmd { return nil }
func (m selector) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}
		case "down", "j":
			if m.cursor < len(m.options)-1 {
				m.cursor++
			}
		case "enter":
			m.chosen = m.options[m.cursor].account.Name
			return m, tea.Quit
		case "esc", "q", "ctrl+c":
			m.canceled = true
			return m, tea.Quit
		}
	}
	return m, nil
}
func (m selector) View() string {
	if m.chosen != "" || m.canceled {
		return ""
	}
	var b strings.Builder
	b.WriteString("Select a Codex account\n\n")
	for i, o := range m.options {
		pointer := "  "
		if i == m.cursor {
			pointer = "> "
		}
		def := ""
		if o.isDefault {
			def = " (default)"
		}
		fmt.Fprintf(&b, "%s%s%s  [%d/%d]  %d available  auth: %s  %s\n", pointer, o.account.Name, def, o.running, o.account.MaxConcurrency, o.available, o.auth, o.account.Description)
	}
	b.WriteString("\n↑/↓ or j/k to select   Enter to launch   Esc/q to cancel\n")
	return b.String()
}

var ErrCanceled = errors.New("Account selection canceled.")

func selectAccount(opts []option) (string, error) {
	if len(opts) == 0 {
		return "", errors.New("No accounts available.\nRun cxm accounts to check account status.")
	}
	m := selector{options: opts}
	for i, o := range opts {
		if o.isDefault {
			m.cursor = i
			break
		}
	}
	final, e := tea.NewProgram(m).Run()
	if e != nil {
		return "", e
	}
	model, ok := final.(selector)
	if !ok || model.chosen == "" {
		return "", ErrCanceled
	}
	return model.chosen, nil
}
