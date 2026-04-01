package main

import (
	tea "github.com/charmbracelet/bubbletea"
)

type appState int

const (
	stateTriage appState = iota
	stateSummary
)

type model struct {
	state   appState
	triage  triageModel
	dir     string
	config  Config
	width   int
	height  int
	err     error
}

type errMsg struct{ err error }

func newModel(dir string, cfg Config, files []FileInfo, st *State) model {
	return model{
		state:  stateTriage,
		triage: newTriageModel(dir, files, st),
		dir:    dir,
		config: cfg,
	}
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.triage.width = msg.Width
		m.triage.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			if err := SaveState(m.dir, m.triage.state); err != nil {
				m.err = err
			}
			return m, tea.Quit
		case "esc":
			if err := SaveState(m.dir, m.triage.state); err != nil {
				m.err = err
			}
			return m, tea.Quit
		}
	}

	switch m.state {
	case stateTriage:
		updated, cmd := m.triage.Update(msg)
		m.triage = updated.(triageModel)
		return m, cmd
	}

	return m, nil
}

func (m model) View() string {
	if m.err != nil {
		return "Error: " + m.err.Error() + "\n"
	}

	const minWidth = 60
	const minHeight = 15

	if m.width > 0 && m.width < minWidth || m.height > 0 && m.height < minHeight {
		return "Terminal too small. Please resize to at least 60x15.\n"
	}

	switch m.state {
	case stateTriage:
		return m.triage.View()
	default:
		return ""
	}
}
