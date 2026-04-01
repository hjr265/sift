package main

import (
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type summaryModel struct {
	dir    string
	state  *State
	files  []FileInfo
	scroll int
	height int
}

type commitMsg struct{}

func newSummaryModel(dir string, files []FileInfo, st *State) summaryModel {
	return summaryModel{
		dir:   dir,
		state: st,
		files: files,
	}
}

func (m summaryModel) Init() tea.Cmd {
	return nil
}

func (m summaryModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "y", "Y":
			return m, func() tea.Msg { return commitMsg{} }
		case "n", "N":
			return m, tea.Quit
		case "up", "k":
			if m.scroll > 0 {
				m.scroll--
			}
		case "down", "j":
			m.scroll++
		}
	}
	return m, nil
}

func (m summaryModel) resolveAction(d Decision) (Action, string) {
	if d.Action == ActionTag && d.Tag != "" {
		if res, ok := m.state.TagResolutions[d.Tag]; ok {
			return res.Action, res.Dest
		}
	}
	return d.Action, d.Dest
}

func (m summaryModel) View() string {
	var trashCount, deleteCount, keepCount, skipCount, moveCount int
	var trashSize, deleteSize, moveSize int64

	fileSizes := make(map[string]int64)
	for _, f := range m.files {
		fileSizes[f.Name] = f.Size
	}

	// Count effective actions (resolving tags to their resolved action).
	grouped := map[Action][]string{}
	for name, d := range m.state.Decisions {
		size := fileSizes[name]
		action, _ := m.resolveAction(d)
		switch action {
		case ActionTrash:
			trashCount++
			trashSize += size
		case ActionDelete:
			deleteCount++
			deleteSize += size
		case ActionKeep:
			keepCount++
		case ActionSkip:
			skipCount++
		case ActionMove:
			moveCount++
			moveSize += size
		}
		if d.Action != ActionTag {
			grouped[d.Action] = append(grouped[d.Action], name)
		}
	}
	for _, names := range grouped {
		sort.Strings(names)
	}

	titleStyle := lipgloss.NewStyle().Bold(true).Padding(1, 2)
	lineStyle := lipgloss.NewStyle().Padding(0, 2)
	dimStyle := lipgloss.NewStyle().Faint(true)
	sectionStyle := lipgloss.NewStyle().Bold(true).Padding(0, 2)

	var lines []string

	lines = append(lines, titleStyle.Render("Session Summary"))
	lines = append(lines, "")

	if trashCount > 0 {
		lines = append(lines, lineStyle.Render(fmt.Sprintf("Trash     %d files   (%s)", trashCount, FormatSize(trashSize))))
	}
	if deleteCount > 0 {
		lines = append(lines, lineStyle.Render(fmt.Sprintf("Delete    %d files   (%s)", deleteCount, FormatSize(deleteSize))))
	}
	if moveCount > 0 {
		lines = append(lines, lineStyle.Render(fmt.Sprintf("Move      %d files   (%s)", moveCount, FormatSize(moveSize))))
	}
	if keepCount > 0 {
		lines = append(lines, lineStyle.Render(fmt.Sprintf("Keep      %d files", keepCount)))
	}
	if skipCount > 0 {
		lines = append(lines, lineStyle.Render(fmt.Sprintf("Skip      %d files", skipCount)))
	}

	total := trashCount + deleteCount + moveCount + keepCount + skipCount
	if total == 0 {
		lines = append(lines, lineStyle.Render("No decisions made."))
		lines = append(lines, "")
		lines = append(lines, dimStyle.Padding(0, 2).Render("Confirm and apply? [Y / N]"))
		return strings.Join(lines, "\n")
	}

	// Detail list: direct actions first, then tags.
	lines = append(lines, "")

	actionOrder := []struct {
		action Action
		label  string
	}{
		{ActionTrash, "Trash"},
		{ActionDelete, "Delete"},
		{ActionMove, "Move"},
		{ActionKeep, "Keep"},
		{ActionSkip, "Skip"},
	}

	for _, ao := range actionOrder {
		names := grouped[ao.action]
		if len(names) == 0 {
			continue
		}
		lines = append(lines, sectionStyle.Render(ao.label+":"))
		for _, name := range names {
			size := fileSizes[name]
			detail := dimStyle.Render(FormatSize(size))
			if ao.action == ActionMove {
				if d, ok := m.state.Decisions[name]; ok && d.Dest != "" {
					detail = dimStyle.Render(FormatSize(size) + " -> " + d.Dest)
				}
			}
			lines = append(lines, lineStyle.Render(fmt.Sprintf("  %s  %s", name, detail)))
		}
		lines = append(lines, "")
	}

	// Tag groups.
	for _, tag := range m.state.RecentTags {
		files := m.state.Tags[tag]
		if len(files) == 0 {
			continue
		}
		res, ok := m.state.TagResolutions[tag]
		resLabel := "unresolved"
		if ok {
			resLabel = string(res.Action)
			if res.Action == ActionMove && res.Dest != "" {
				resLabel += " -> " + res.Dest
			}
		}
		lines = append(lines, sectionStyle.Render(fmt.Sprintf("Tag \"%s\" (%s):", tag, resLabel)))
		sorted := make([]string, len(files))
		copy(sorted, files)
		sort.Strings(sorted)
		for _, name := range sorted {
			size := fileSizes[name]
			lines = append(lines, lineStyle.Render(fmt.Sprintf("  %s  %s", name, dimStyle.Render(FormatSize(size)))))
		}
		lines = append(lines, "")
	}

	lines = append(lines, dimStyle.Padding(0, 2).Render("Confirm and apply? [Y / N]  |  Scroll: Up/Down"))

	// Apply scrolling.
	visible := m.height
	if visible <= 0 {
		visible = 30
	}
	maxScroll := len(lines) - visible
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.scroll > maxScroll {
		m.scroll = maxScroll
	}

	end := m.scroll + visible
	if end > len(lines) {
		end = len(lines)
	}
	return strings.Join(lines[m.scroll:end], "\n")
}
