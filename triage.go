package main

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type triageModel struct {
	dir          string
	allFiles     []FileInfo // all scanned files, for size lookups
	files        []FileInfo // pending files only
	index        int
	state        *State
	width        int
	height       int
	config       Config
	mover        moverModel
	moverActive  bool
	tagger       taggerModel
	taggerActive bool
	lastTag      string // for R key (retag)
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

	var lastTag string
	if len(st.RecentTags) > 0 {
		lastTag = st.RecentTags[0]
	}

	return triageModel{
		dir:      dir,
		allFiles: files,
		files:    pending,
		state:    st,
		config:   cfg,
		lastTag:  lastTag,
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

func (m triageModel) decideTag(tag string) (triageModel, tea.Cmd) {
	file := m.files[m.index]
	m.state.Decisions[file.Name] = Decision{
		Action:    ActionTag,
		Tag:       tag,
		DecidedAt: time.Now(),
	}

	// Update tags map.
	if m.state.Tags == nil {
		m.state.Tags = make(map[string][]string)
	}
	m.state.Tags[tag] = append(m.state.Tags[tag], file.Name)

	// Update recent tags: move this tag to front.
	recent := []string{tag}
	for _, t := range m.state.RecentTags {
		if t != tag {
			recent = append(recent, t)
		}
	}
	m.state.RecentTags = recent
	m.lastTag = tag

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

	// When tagger overlay is active, delegate to it.
	if m.taggerActive {
		switch msg := msg.(type) {
		case tagPickedMsg:
			m.taggerActive = false
			return m.decideTag(msg.tag)
		case tagCancelMsg:
			m.taggerActive = false
			return m, nil
		default:
			updated, cmd := m.tagger.Update(msg)
			m.tagger = updated.(taggerModel)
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
		case "t", "T":
			m.taggerActive = true
			m.tagger = newTaggerModel(m.state)
			m.tagger.width = m.width
			m.tagger.height = m.height
			return m, nil
		case "r", "R":
			if m.lastTag != "" {
				return m.decideTag(m.lastTag)
			}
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

	// The outer box border takes 2 columns and 2 rows.
	innerWidth := width - 2
	// Reserve 1 row for the horizontal rule and 1 row for hints.
	innerHeight := height - 2 - 1 - 1
	if innerHeight < 5 {
		innerHeight = 5
	}

	// Split inner width: ~65% left, ~35% right, minus 1 for the vertical divider.
	sidebarWidth := innerWidth * 35 / 100
	if sidebarWidth < 18 {
		sidebarWidth = 18
	}
	cardWidth := innerWidth - sidebarWidth - 1 // -1 for │ divider

	file := m.files[m.index]
	leftContent := m.renderFileCard(file, cardWidth, innerHeight)
	rightContent := m.renderSidebar(sidebarWidth, innerHeight)

	// Build each row of the main area by joining left │ right.
	leftLines := strings.Split(leftContent, "\n")
	rightLines := strings.Split(rightContent, "\n")
	for len(leftLines) < innerHeight {
		leftLines = append(leftLines, strings.Repeat(" ", cardWidth))
	}
	for len(rightLines) < innerHeight {
		rightLines = append(rightLines, strings.Repeat(" ", sidebarWidth))
	}

	var mainRows strings.Builder
	for i := 0; i < innerHeight; i++ {
		l := padRight(leftLines[i], cardWidth)
		r := padRight(rightLines[i], sidebarWidth)
		mainRows.WriteString(l + "│" + r)
		if i < innerHeight-1 {
			mainRows.WriteString("\n")
		}
	}

	// Horizontal rule between main area and hints.
	hr := "├" + strings.Repeat("─", cardWidth) + "┴" + strings.Repeat("─", sidebarWidth) + "┤"

	// Hints row.
	dimStyle := lipgloss.NewStyle().Faint(true)
	retagHint := ""
	if m.lastTag != "" {
		retagHint = "  [R] Retag: " + m.lastTag
	}
	hints := dimStyle.Render("[D] Trash  [X] Delete  [M] Move  [K] Keep  [S] Skip  [T] Tag" + retagHint + "  [Q] Done  [Esc] Quit")
	hintsVis := lipgloss.Width(hints)
	leftPad := (innerWidth - hintsVis) / 2
	if leftPad < 0 {
		leftPad = 0
	}
	hintsLine := padRight(strings.Repeat(" ", leftPad)+hints, innerWidth)

	// Assemble with outer border.
	topBorder := "╭" + strings.Repeat("─", cardWidth) + "┬" + strings.Repeat("─", sidebarWidth) + "╮"
	botBorder := "╰" + strings.Repeat("─", innerWidth) + "╯"

	var out strings.Builder
	out.WriteString(topBorder + "\n")
	lines := strings.Split(mainRows.String(), "\n")
	for _, line := range lines {
		out.WriteString("│" + line + "│\n")
	}
	out.WriteString(hr + "\n")
	out.WriteString("│" + hintsLine + "│\n")
	out.WriteString(botBorder)

	bg := out.String()

	if m.moverActive {
		overlay := m.mover.View()
		bg = lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, overlay,
			lipgloss.WithWhitespaceChars(" "),
		)
	}

	if m.taggerActive {
		overlay := m.tagger.View()
		bg = lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, overlay,
			lipgloss.WithWhitespaceChars(" "),
		)
	}

	return bg
}

func padRight(s string, w int) string {
	// Compute visible width using lipgloss.
	vis := lipgloss.Width(s)
	if vis >= w {
		return s
	}
	return s + strings.Repeat(" ", w-vis)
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
	fmt.Fprintf(&b, " %s\n", nameStyle.Render(f.Name))
	fmt.Fprintf(&b, " %s  %s\n", dimStyle.Render(FormatSize(f.Size)), dimStyle.Render(FormatAge(f.ModTime)))
	fmt.Fprintf(&b, "\n")
	fmt.Fprintf(&b, " %s", dimStyle.Render(fmt.Sprintf("File %d of %d", m.index+1, len(m.files))))

	return b.String()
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

	// Tag piles section.
	if len(m.state.Tags) > 0 {
		fmt.Fprintf(&b, " %s\n\n", headerStyle.Render("Tags"))

		// Show tags ordered by RecentTags, then any remaining.
		shown := make(map[string]bool)
		for _, tag := range m.state.RecentTags {
			files := m.state.Tags[tag]
			if len(files) == 0 {
				continue
			}
			var tagSize int64
			for _, name := range files {
				tagSize += fileSizes[name]
			}
			fmt.Fprintf(&b, " %-12s %s  %s\n", tag, dimStyle.Render(fmt.Sprintf("%d", len(files))), dimStyle.Render(FormatSize(tagSize)))
			shown[tag] = true
		}
		for tag, files := range m.state.Tags {
			if shown[tag] || len(files) == 0 {
				continue
			}
			var tagSize int64
			for _, name := range files {
				tagSize += fileSizes[name]
			}
			fmt.Fprintf(&b, " %-12s %s  %s\n", tag, dimStyle.Render(fmt.Sprintf("%d", len(files))), dimStyle.Render(FormatSize(tagSize)))
		}
		fmt.Fprintf(&b, "\n")
	}

	// Stats section.
	fmt.Fprintf(&b, " %s\n\n", headerStyle.Render("Stats"))

	remaining := len(m.files) - m.index
	decided := trashCount + deleteCount + keepCount + skipCount + moveCount
	fmt.Fprintf(&b, " Remaining  %s\n", dimStyle.Render(fmt.Sprintf("%d", remaining)))
	fmt.Fprintf(&b, " Decided    %s\n", dimStyle.Render(fmt.Sprintf("%d", decided)))
	fmt.Fprintf(&b, "\n")

	if trashCount > 0 {
		fmt.Fprintf(&b, " Trash   %s  %s\n", dimStyle.Render(fmt.Sprintf("%3d", trashCount)), dimStyle.Render(FormatSize(trashSize)))
	}
	if deleteCount > 0 {
		fmt.Fprintf(&b, " Delete  %s  %s\n", dimStyle.Render(fmt.Sprintf("%3d", deleteCount)), dimStyle.Render(FormatSize(deleteSize)))
	}
	if moveCount > 0 {
		fmt.Fprintf(&b, " Move    %s  %s\n", dimStyle.Render(fmt.Sprintf("%3d", moveCount)), dimStyle.Render(FormatSize(moveSize)))
	}
	if keepCount > 0 {
		fmt.Fprintf(&b, " Keep    %s  %s\n", dimStyle.Render(fmt.Sprintf("%3d", keepCount)), dimStyle.Render(FormatSize(keepSize)))
	}
	if skipCount > 0 {
		fmt.Fprintf(&b, " Skip    %s  %s\n", dimStyle.Render(fmt.Sprintf("%3d", skipCount)), dimStyle.Render(FormatSize(skipSize)))
	}

	queuedSize := trashSize + deleteSize
	if queuedSize > 0 {
		fmt.Fprintf(&b, "\n %s %s",
			dimStyle.Render("Queued"),
			FormatSize(queuedSize))
	}

	return b.String()
}
