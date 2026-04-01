package main

import (
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type taggerModel struct {
	input      string
	tags       []string // all known tags, ranked
	filtered   []string
	cursor     int
	width      int
	height     int
}

type tagPickedMsg struct{ tag string }
type tagCancelMsg struct{}

func newTaggerModel(state *State) taggerModel {
	// Rank tags: recent first, then by count, then alphabetical.
	countMap := make(map[string]int)
	for _, files := range state.Tags {
		countMap[files[0]] = 0 // just to init; we count the tag itself
	}
	for tag, files := range state.Tags {
		countMap[tag] = len(files)
	}

	recentSet := make(map[string]int)
	for i, t := range state.RecentTags {
		recentSet[t] = i
	}

	var allTags []string
	for tag := range countMap {
		allTags = append(allTags, tag)
	}
	// Also include tags from RecentTags that might not be in Tags map yet.
	for _, t := range state.RecentTags {
		if _, ok := countMap[t]; !ok {
			allTags = append(allTags, t)
			countMap[t] = 0
		}
	}

	sort.Slice(allTags, func(i, j int) bool {
		ri, okI := recentSet[allTags[i]]
		rj, okJ := recentSet[allTags[j]]
		// Recent tags first, ordered by recency.
		if okI && okJ {
			return ri < rj
		}
		if okI {
			return true
		}
		if okJ {
			return false
		}
		// Then by count descending.
		if countMap[allTags[i]] != countMap[allTags[j]] {
			return countMap[allTags[i]] > countMap[allTags[j]]
		}
		// Then alphabetical.
		return allTags[i] < allTags[j]
	})

	m := taggerModel{
		tags: allTags,
	}
	m.refilter()
	return m
}

func (m *taggerModel) refilter() {
	query := strings.ToLower(m.input)
	m.filtered = m.filtered[:0]
	for _, t := range m.tags {
		if query == "" || strings.Contains(strings.ToLower(t), query) {
			m.filtered = append(m.filtered, t)
		}
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func (m taggerModel) Init() tea.Cmd {
	return nil
}

func (m taggerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyEsc:
			return m, func() tea.Msg { return tagCancelMsg{} }
		case tea.KeyEnter:
			tag := m.input
			if len(m.filtered) > 0 {
				tag = m.filtered[m.cursor]
			}
			tag = strings.TrimSpace(tag)
			if tag == "" {
				return m, nil
			}
			return m, func() tea.Msg { return tagPickedMsg{tag: tag} }
		case tea.KeyUp:
			if m.cursor > 0 {
				m.cursor--
			}
			return m, nil
		case tea.KeyDown:
			if m.cursor < len(m.filtered)-1 {
				m.cursor++
			}
			return m, nil
		case tea.KeyBackspace:
			if len(m.input) > 0 {
				m.input = m.input[:len(m.input)-1]
				m.refilter()
			}
			return m, nil
		case tea.KeyRunes:
			m.input += string(msg.Runes)
			m.refilter()
			return m, nil
		}
	}
	return m, nil
}

func (m taggerModel) View() string {
	overlayWidth := m.width * 50 / 100
	if overlayWidth < 36 {
		overlayWidth = 36
	}
	if overlayWidth > m.width-4 {
		overlayWidth = m.width - 4
	}

	titleStyle := lipgloss.NewStyle().Bold(true)
	inputStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Width(overlayWidth - 6)
	dimStyle := lipgloss.NewStyle().Faint(true)
	selectedStyle := lipgloss.NewStyle().Bold(true).Reverse(true)

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Tag as..."))

	display := m.input
	if display == "" {
		display = dimStyle.Render("Type to filter or create...")
	}
	fmt.Fprintf(&b, "%s\n\n", inputStyle.Render(display))

	maxVisible := m.height/2 - 6
	if maxVisible < 5 {
		maxVisible = 5
	}

	start := 0
	if m.cursor >= maxVisible {
		start = m.cursor - maxVisible + 1
	}
	end := start + maxVisible
	if end > len(m.filtered) {
		end = len(m.filtered)
	}

	for i := start; i < end; i++ {
		entry := m.filtered[i]
		if i == m.cursor {
			fmt.Fprintf(&b, "  %s\n", selectedStyle.Render(entry))
		} else {
			fmt.Fprintf(&b, "  %s\n", entry)
		}
	}

	if len(m.filtered) == 0 && m.input != "" {
		fmt.Fprintf(&b, "  %s\n", dimStyle.Render("Enter to create: "+m.input))
	}

	fmt.Fprintf(&b, "\n%s", dimStyle.Render("Enter: select  Esc: cancel"))

	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Padding(1, 2).
		Width(overlayWidth)

	return boxStyle.Render(b.String())
}
