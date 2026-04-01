package main

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type triageModel struct {
	dir    string
	files  []FileInfo
	index  int
	state  *State
	width  int
	height int
	config Config
}

type triageDoneMsg struct{}

func newTriageModel(dir string, files []FileInfo, st *State, cfg Config) triageModel {
	now := time.Now()
	resurface := cfg.SkipResurfaceDays
	if resurface <= 0 {
		resurface = 30
	}

	// Filter out files that already have a decision,
	// except skips that have resurfaced.
	var pending []FileInfo
	for _, f := range files {
		d, ok := st.Decisions[f.Name]
		if !ok {
			pending = append(pending, f)
			continue
		}
		if d.Action == ActionSkip {
			daysSince := now.Sub(d.DecidedAt).Hours() / 24
			if daysSince >= float64(resurface) {
				delete(st.Decisions, f.Name)
				pending = append(pending, f)
			}
		}
	}

	return triageModel{
		dir:    dir,
		files:  pending,
		state:  st,
		config: cfg,
	}
}

func (m triageModel) Init() tea.Cmd {
	return nil
}

func (m triageModel) decide(action Action) (triageModel, tea.Cmd) {
	file := m.files[m.index]
	m.state.Decisions[file.Name] = Decision{
		Action:    action,
		DecidedAt: time.Now(),
	}

	m.index++
	if m.index >= len(m.files) {
		return m, func() tea.Msg { return triageDoneMsg{} }
	}
	return m, nil
}

func (m triageModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if len(m.files) == 0 {
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "k", "K":
			return m.decide(ActionKeep)
		case "d", "D":
			return m.decide(ActionTrash)
		case "x", "X":
			return m.decide(ActionDelete)
		case "s", "S":
			return m.decide(ActionSkip)
		case "q", "Q":
			return m, func() tea.Msg { return triageDoneMsg{} }
		}
	}

	return m, nil
}

func (m triageModel) View() string {
	if len(m.files) == 0 {
		return m.renderEmpty()
	}

	file := m.files[m.index]

	// File card (left pane).
	card := m.renderFileCard(file)

	// Status bar.
	status := m.renderStatusBar()

	// Key hints.
	hints := m.renderKeyHints()

	return lipgloss.JoinVertical(lipgloss.Left, card, "", status, hints)
}

func (m triageModel) renderEmpty() string {
	style := lipgloss.NewStyle().
		Bold(true).
		Padding(1, 2)

	return style.Render("No files to triage. Directory is clean!")
}

func (m triageModel) renderFileCard(f FileInfo) string {
	nameStyle := lipgloss.NewStyle().Bold(true)
	dimStyle := lipgloss.NewStyle().Faint(true)

	var b strings.Builder
	fmt.Fprintf(&b, "  %s\n", nameStyle.Render(f.Name))
	fmt.Fprintf(&b, "  %s  %s\n", dimStyle.Render(FormatSize(f.Size)), dimStyle.Render(FormatAge(f.ModTime)))
	fmt.Fprintf(&b, "\n")
	fmt.Fprintf(&b, "  File %d of %d", m.index+1, len(m.files))

	return b.String()
}

func (m triageModel) renderStatusBar() string {
	decided := len(m.state.Decisions)
	remaining := len(m.files) - m.index

	return fmt.Sprintf("  Decided: %d  |  Remaining: %d", decided, remaining)
}

func (m triageModel) renderKeyHints() string {
	style := lipgloss.NewStyle().Faint(true)
	return style.Render("  [K] Keep  [D] Trash  [X] Delete  [S] Skip  [Q] Done  [Esc] Save & Quit")
}
