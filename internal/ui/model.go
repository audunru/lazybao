// Package ui holds the Bubble Tea models of lazybao.
package ui

import (
	tea "charm.land/bubbletea/v2"
)

type model struct{}

// New returns the root model.
func New() tea.Model {
	return model{}
}

func (model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch key.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		}
	}
	return m, nil
}

func (model) View() tea.View {
	return tea.NewView("lazybao\n\nq quit\n")
}
