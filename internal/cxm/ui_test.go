package cxm

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestSelector(t *testing.T) {
	m := selector{options: []option{{account: Account{Name: "a"}}, {account: Account{Name: "b"}}}}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	next, _ = next.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if next.(selector).chosen != "b" {
		t.Fatal("wrong choice")
	}
}
