package main

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type triageModel struct {
	dir         string
	allFiles    []FileInfo // all scanned files, for size lookups
	files       []FileInfo // pending files only
	index       int
	state       *State
	width       int
	height      int
	config      Config
	mover       moverModel
	moverActive bool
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
		dir:      dir,
		allFiles: files,
		files:    pending,
		state:    st,
		config:   cfg,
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

func (m triageModel) decideMove(dest string) (triageModel, tea.Cmd) {
	file := m.files[m.index]
	m.state.Decisions[file.Name] = Decision{
		Action:    ActionMove,
		Dest:      dest,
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

	// When mover overlay is active, delegate to it.
	if m.moverActive {
		switch msg := msg.(type) {
		case moverPickedMsg:
			m.moverActive = false
			return m.decideMove(msg.dest)
		case moverCancelMsg:
			m.moverActive = false
			return m, nil
		default:
			updated, cmd := m.mover.Update(msg)
			m.mover = updated.(moverModel)
			return m, cmd
		}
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
		case "m", "M":
			m.moverActive = true
			m.mover = newMoverModel(m.config.Favorites.Destinations)
			m.mover.width = m.width
			m.mover.height = m.height
			return m, scanHomeDirs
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

	width := m.width
	if width <= 0 {
		width = 80
	}
	height := m.height
	if height <= 0 {
		height = 24
	}

	// Reserve rows for the bottom bar.
	hintsHeight := 3 // border + hints + border
	mainHeight := height - hintsHeight
	if mainHeight < 5 {
		mainHeight = 5
	}

	// Split width: ~65% left, ~35% right, minus borders.
	sidebarWidth := width * 35 / 100
	if sidebarWidth < 20 {
		sidebarWidth = 20
	}
	cardWidth := width - sidebarWidth

	file := m.files[m.index]
	leftPane := m.renderFileCard(file, cardWidth, mainHeight)
	rightPane := m.renderSidebar(sidebarWidth, mainHeight)

	mainRow := lipgloss.JoinHorizontal(lipgloss.Top, leftPane, rightPane)

	hints := m.renderKeyHints(width)

	bg := lipgloss.JoinVertical(lipgloss.Left, mainRow, hints)

	if m.moverActive {
		overlay := m.mover.View()
		bg = lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, overlay,
			lipgloss.WithWhitespaceChars(" "),
		)
	}

	return bg
}

func (m triageModel) renderEmpty() string {
	style := lipgloss.NewStyle().
		Bold(true).
		Padding(1, 2)

	return style.Render("No files to triage. Directory is clean!")
}

func (m triageModel) renderFileCard(f FileInfo, w, h int) string {
	nameStyle := lipgloss.NewStyle().Bold(true)
	dimStyle := lipgloss.NewStyle().Faint(true)

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", nameStyle.Render(f.Name))
	fmt.Fprintf(&b, "%s  %s\n", dimStyle.Render(FormatSize(f.Size)), dimStyle.Render(FormatAge(f.ModTime)))
	fmt.Fprintf(&b, "\n")
	fmt.Fprintf(&b, "%s", dimStyle.Render(fmt.Sprintf("File %d of %d", m.index+1, len(m.files))))

	style := lipgloss.NewStyle().
		Width(w - 2).
		Height(h - 2).
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderRight(false)

	return style.Render(b.String())
}

func (m triageModel) renderSidebar(w, h int) string {
	dimStyle := lipgloss.NewStyle().Faint(true)
	headerStyle := lipgloss.NewStyle().Bold(true)

	var trashCount, deleteCount, keepCount, skipCount, moveCount int
	var trashSize, deleteSize, keepSize, skipSize, moveSize int64

	fileSizes := make(map[string]int64)
	for _, f := range m.allFiles {
		fileSizes[f.Name] = f.Size
	}

	for name, d := range m.state.Decisions {
		size := fileSizes[name]
		switch d.Action {
		case ActionTrash:
			trashCount++
			trashSize += size
		case ActionDelete:
			deleteCount++
			deleteSize += size
		case ActionKeep:
			keepCount++
			keepSize += size
		case ActionSkip:
			skipCount++
			skipSize += size
		case ActionMove:
			moveCount++
			moveSize += size
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", headerStyle.Render("Stats"))

	remaining := len(m.files) - m.index
	decided := trashCount + deleteCount + keepCount + skipCount + moveCount
	fmt.Fprintf(&b, "Remaining  %s\n", dimStyle.Render(fmt.Sprintf("%d", remaining)))
	fmt.Fprintf(&b, "Decided    %s\n", dimStyle.Render(fmt.Sprintf("%d", decided)))
	fmt.Fprintf(&b, "\n")

	if trashCount > 0 {
		fmt.Fprintf(&b, "Trash   %s  %s\n", dimStyle.Render(fmt.Sprintf("%3d", trashCount)), dimStyle.Render(FormatSize(trashSize)))
	}
	if deleteCount > 0 {
		fmt.Fprintf(&b, "Delete  %s  %s\n", dimStyle.Render(fmt.Sprintf("%3d", deleteCount)), dimStyle.Render(FormatSize(deleteSize)))
	}
	if moveCount > 0 {
		fmt.Fprintf(&b, "Move    %s  %s\n", dimStyle.Render(fmt.Sprintf("%3d", moveCount)), dimStyle.Render(FormatSize(moveSize)))
	}
	if keepCount > 0 {
		fmt.Fprintf(&b, "Keep    %s  %s\n", dimStyle.Render(fmt.Sprintf("%3d", keepCount)), dimStyle.Render(FormatSize(keepSize)))
	}
	if skipCount > 0 {
		fmt.Fprintf(&b, "Skip    %s  %s\n", dimStyle.Render(fmt.Sprintf("%3d", skipCount)), dimStyle.Render(FormatSize(skipSize)))
	}

	queuedSize := trashSize + deleteSize
	if queuedSize > 0 {
		fmt.Fprintf(&b, "\n%s %s",
			dimStyle.Render("Queued"),
			FormatSize(queuedSize))
	}

	style := lipgloss.NewStyle().
		Width(w - 2).
		Height(h - 2).
		Padding(1, 2).
		Border(lipgloss.RoundedBorder()).
		BorderLeft(false)

	return style.Render(b.String())
}

func (m triageModel) renderKeyHints(w int) string {
	dimStyle := lipgloss.NewStyle().Faint(true)
	content := dimStyle.Render("[D] Trash  [X] Delete  [M] Move  [K] Keep  [S] Skip  [Q] Done  [Esc] Save & Quit")

	style := lipgloss.NewStyle().
		Width(w - 2).
		Align(lipgloss.Center).
		Padding(0, 1).
		Border(lipgloss.RoundedBorder()).
		BorderTop(false)

	return style.Render(content)
}
