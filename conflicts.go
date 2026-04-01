package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type MoveResolution string

const (
	ResLeave     MoveResolution = "leave"
	ResOverwrite MoveResolution = "overwrite"
	ResRename    MoveResolution = "rename"
)

type MoveConflict struct {
	FileName string
	Dest     string // display form (~/...)
	DestPath string // expanded absolute dest file path
}

type conflictModel struct {
	conflicts   []MoveConflict
	resolutions map[string]MoveResolution // fileName -> resolution
	index       int
	width       int
	height      int
}

type conflictsDoneMsg struct {
	resolutions map[string]MoveResolution
}

// detectMoveConflicts scans decisions (and tag resolutions) for moves
// where the destination file already exists.
func detectMoveConflicts(dir string, state *State) []MoveConflict {
	var conflicts []MoveConflict
	for name, d := range state.Decisions {
		action := d.Action
		dest := d.Dest
		if action == ActionTag && d.Tag != "" {
			if res, ok := state.TagResolutions[d.Tag]; ok {
				action = res.Action
				dest = res.Dest
			} else {
				continue
			}
		}
		if action != ActionMove || dest == "" {
			continue
		}
		srcPath := filepath.Join(dir, name)
		if _, err := os.Stat(srcPath); os.IsNotExist(err) {
			continue
		}
		expanded := expandHome(dest)
		destPath := filepath.Join(expanded, name)
		if fileExists(destPath) {
			conflicts = append(conflicts, MoveConflict{
				FileName: name,
				Dest:     dest,
				DestPath: destPath,
			})
		}
	}
	return conflicts
}

func newConflictModel(conflicts []MoveConflict) conflictModel {
	return conflictModel{
		conflicts:   conflicts,
		resolutions: make(map[string]MoveResolution),
	}
}

func (m conflictModel) Init() tea.Cmd {
	return nil
}

func (m conflictModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.index >= len(m.conflicts) {
		return m, func() tea.Msg {
			return conflictsDoneMsg{resolutions: m.resolutions}
		}
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		c := m.conflicts[m.index]
		switch msg.String() {
		case "l", "L":
			m.resolutions[c.FileName] = ResLeave
			return m.advance()
		case "o", "O":
			m.resolutions[c.FileName] = ResOverwrite
			return m.advance()
		case "r", "R":
			m.resolutions[c.FileName] = ResRename
			return m.advance()
		}
	}
	return m, nil
}

func (m conflictModel) advance() (conflictModel, tea.Cmd) {
	m.index++
	if m.index >= len(m.conflicts) {
		return m, func() tea.Msg {
			return conflictsDoneMsg{resolutions: m.resolutions}
		}
	}
	return m, nil
}

func (m conflictModel) View() string {
	if m.index >= len(m.conflicts) {
		return ""
	}

	c := m.conflicts[m.index]

	titleStyle := lipgloss.NewStyle().Bold(true)
	warnStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("11"))
	dimStyle := lipgloss.NewStyle().Faint(true)

	var b strings.Builder
	fmt.Fprintf(&b, "  %s\n\n", titleStyle.Render("Move Conflict"))
	fmt.Fprintf(&b, "  %s\n", warnStyle.Render(fmt.Sprintf("⚠ %s already exists at", c.FileName)))
	fmt.Fprintf(&b, "    %s\n\n", c.Dest)
	fmt.Fprintf(&b, "  Conflict %d of %d\n\n", m.index+1, len(m.conflicts))
	fmt.Fprintf(&b, "  %s\n",
		dimStyle.Render("[L] Leave in place     [O] Overwrite     [R] Rename copy"))

	return b.String()
}
