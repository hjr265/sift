package main

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

type appState int

const (
	stateTriage appState = iota
	stateResolve
	stateSummary
	stateConflicts
)

type model struct {
	state     appState
	triage    triageModel
	resolver  resolverModel
	summary   summaryModel
	conflicts conflictModel
	dir       string
	config    Config
	files     []FileInfo
	width     int
	height    int
	result    *CommitResult
	err       error
}

type errMsg struct{ err error }

func newModel(dir string, cfg Config, files []FileInfo, st *State) model {
	m := model{
		state:  stateTriage,
		triage: newTriageModel(dir, files, st, cfg),
		dir:    dir,
		config: cfg,
		files:  files,
	}

	// If unresolved tags exist from a previous session, start with tag resolution.
	r := newResolverModel(st, files, cfg)
	if r.HasUnresolved() {
		r.width = m.width
		r.height = m.height
		m.resolver = r
		m.state = stateResolve
	}

	return m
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
			if m.state == stateTriage && !m.triage.moverActive && !m.triage.taggerActive && !m.triage.cmdsActive {
				if err := SaveState(m.dir, m.triage.state); err != nil {
					m.err = err
				}
				return m, tea.Quit
			}
			if m.state == stateResolve && !m.resolver.moverActive {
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
		m.resolver.width = msg.Width
		m.resolver.height = msg.Height
		m.summary.height = msg.Height
		return m, nil

	case triageDoneMsg:
		// After triage, go to tag resolution if there are unresolved tags.
		r := newResolverModel(m.triage.state, m.files, m.config)
		r.width = m.width
		r.height = m.height
		m.resolver = r
		if r.HasUnresolved() {
			m.state = stateResolve
			return m, nil
		}
		// No tags to resolve, go straight to summary.
		m.state = stateSummary
		m.summary = newSummaryModel(m.dir, m.files, m.triage.state)
		m.summary.height = m.height
		return m, nil

	case resolveDoneMsg:
		m.state = stateSummary
		m.summary = newSummaryModel(m.dir, m.files, m.triage.state)
		m.summary.height = m.height
		return m, nil

	case commitMsg:
		// Check for move conflicts before committing.
		conflicts := detectMoveConflicts(m.dir, m.triage.state)
		if len(conflicts) > 0 {
			m.state = stateConflicts
			m.conflicts = newConflictModel(conflicts)
			m.conflicts.width = m.width
			m.conflicts.height = m.height
			return m, nil
		}
		return m, m.doCommit(nil)

	case conflictsDoneMsg:
		return m, m.doCommit(msg.resolutions)

	case doCommitMsg:
		result := CommitActions(m.dir, m.triage.state, &m.config, msg.resolutions)
		m.result = &result
		// Keep skip and keep decisions in state; clear the rest.
		remaining := make(map[string]Decision)
		for name, d := range m.triage.state.Decisions {
			if d.Action == ActionSkip || d.Action == ActionKeep {
				remaining[name] = d
			}
		}
		m.triage.state.Decisions = remaining
		// Clear resolved tags and tag maps after commit.
		m.triage.state.Tags = make(map[string][]string)
		m.triage.state.TagResolutions = make(map[string]TagResolution)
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
	case stateResolve:
		updated, cmd := m.resolver.Update(msg)
		m.resolver = updated.(resolverModel)
		return m, cmd
	case stateSummary:
		updated, cmd := m.summary.Update(msg)
		m.summary = updated.(summaryModel)
		return m, cmd
	case stateConflicts:
		updated, cmd := m.conflicts.Update(msg)
		m.conflicts = updated.(conflictModel)
		return m, cmd
	}

	return m, nil
}

func (m model) doCommit(moveResolutions map[string]MoveResolution) tea.Cmd {
	return func() tea.Msg {
		return doCommitMsg{resolutions: moveResolutions}
	}
}

type doCommitMsg struct {
	resolutions map[string]MoveResolution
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
	case stateResolve:
		return m.resolver.View()
	case stateSummary:
		return m.summary.View()
	case stateConflicts:
		return m.conflicts.View()
	default:
		return ""
	}
}
