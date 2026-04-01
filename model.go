package main

import (
	"fmt"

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
	summary summaryModel
	dir     string
	config  Config
	files   []FileInfo
	width   int
	height  int
	result  *CommitResult
	err     error
}

type errMsg struct{ err error }

func newModel(dir string, cfg Config, files []FileInfo, st *State) model {
	return model{
		state:  stateTriage,
		triage: newTriageModel(dir, files, st, cfg),
		dir:    dir,
		config: cfg,
		files:  files,
	}
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			if err := SaveState(m.dir, m.triage.state); err != nil {
				m.err = err
			}
			return m, tea.Quit
		case "esc":
			if m.state == stateTriage && !m.triage.moverActive {
				if err := SaveState(m.dir, m.triage.state); err != nil {
					m.err = err
				}
				return m, tea.Quit
			}
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.triage.width = msg.Width
		m.triage.height = msg.Height
		m.summary.height = msg.Height
		return m, nil

	case triageDoneMsg:
		m.state = stateSummary
		m.summary = newSummaryModel(m.dir, m.files, m.triage.state)
		m.summary.height = m.height
		return m, nil

	case commitMsg:
		result := CommitActions(m.dir, m.triage.state, &m.config)
		m.result = &result
		// Keep skip and keep decisions in state; clear the rest.
		remaining := make(map[string]Decision)
		for name, d := range m.triage.state.Decisions {
			if d.Action == ActionSkip || d.Action == ActionKeep {
				remaining[name] = d
			}
		}
		m.triage.state.Decisions = remaining
		if err := SaveState(m.dir, m.triage.state); err != nil {
			m.err = err
		}
		return m, tea.Quit
	}

	switch m.state {
	case stateTriage:
		updated, cmd := m.triage.Update(msg)
		m.triage = updated.(triageModel)
		return m, cmd
	case stateSummary:
		updated, cmd := m.summary.Update(msg)
		m.summary = updated.(summaryModel)
		return m, cmd
	}

	return m, nil
}

func (m model) View() string {
	if m.result != nil {
		return fmt.Sprintf("\n  %s\n\n", FormatCommitResult(*m.result))
	}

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
	case stateSummary:
		return m.summary.View()
	default:
		return ""
	}
}
