package main

import (
	"fmt"
	"strings"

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
}

func newTriageModel(dir string, files []FileInfo, st *State) triageModel {
	// Filter out files that already have a keep decision.
	var pending []FileInfo
	for _, f := range files {
		if d, ok := st.Decisions[f.Name]; ok && d.Action == ActionKeep {
			continue
		}
		pending = append(pending, f)
	}

	return triageModel{
		dir:   dir,
		files: pending,
		state: st,
	}
}

func (m triageModel) Init() tea.Cmd {
	return nil
}

func (m triageModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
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
	return style.Render("  [K] Keep  [D] Trash  [Esc] Save & Quit")
}
