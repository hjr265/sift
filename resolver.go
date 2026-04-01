package main

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type resolverModel struct {
	state       *State
	tags        []string // unresolved tags in order
	index       int
	fileSizes   map[string]int64
	width       int
	height      int
	mover       moverModel
	moverActive bool
	config      Config
}

type resolveDoneMsg struct{}

func newResolverModel(st *State, files []FileInfo, cfg Config) resolverModel {
	fileSizes := make(map[string]int64)
	for _, f := range files {
		fileSizes[f.Name] = f.Size
	}

	// Find tags that have files but no resolution yet.
	var unresolved []string
	for _, tag := range st.RecentTags {
		if _, ok := st.TagResolutions[tag]; ok {
			continue
		}
		if len(st.Tags[tag]) > 0 {
			unresolved = append(unresolved, tag)
		}
	}
	// Also check tags not in RecentTags.
	seen := make(map[string]bool)
	for _, t := range unresolved {
		seen[t] = true
	}
	for tag, files := range st.Tags {
		if seen[tag] || len(files) == 0 {
			continue
		}
		if _, ok := st.TagResolutions[tag]; !ok {
			unresolved = append(unresolved, tag)
		}
	}

	return resolverModel{
		state:     st,
		tags:      unresolved,
		fileSizes: fileSizes,
		config:    cfg,
	}
}

func (m resolverModel) Init() tea.Cmd {
	return nil
}

func (m resolverModel) HasUnresolved() bool {
	return len(m.tags) > 0
}

func (m resolverModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if len(m.tags) == 0 {
		return m, func() tea.Msg { return resolveDoneMsg{} }
	}

	// Delegate to mover overlay if active.
	if m.moverActive {
		switch msg := msg.(type) {
		case moverPickedMsg:
			m.moverActive = false
			tag := m.tags[m.index]
			if m.state.TagResolutions == nil {
				m.state.TagResolutions = make(map[string]TagResolution)
			}
			m.state.TagResolutions[tag] = TagResolution{
				Action: ActionMove,
				Dest:   msg.dest,
			}
			return m.advance()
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
		case "d", "D":
			return m.resolve(ActionTrash)
		case "x", "X":
			return m.resolve(ActionDelete)
		case "k", "K":
			return m.resolve(ActionKeep)
		case "m", "M":
			m.moverActive = true
			m.mover = newMoverModel(m.config.Favorites.Destinations, m.config.FileManager)
			m.mover.width = m.width
			m.mover.height = m.height
			return m, scanHomeDirs
		}
	}

	return m, nil
}

func (m resolverModel) resolve(action Action) (resolverModel, tea.Cmd) {
	tag := m.tags[m.index]
	if m.state.TagResolutions == nil {
		m.state.TagResolutions = make(map[string]TagResolution)
	}
	m.state.TagResolutions[tag] = TagResolution{Action: action}
	return m.advance()
}

func (m resolverModel) advance() (resolverModel, tea.Cmd) {
	m.index++
	if m.index >= len(m.tags) {
		return m, func() tea.Msg { return resolveDoneMsg{} }
	}
	return m, nil
}

func (m resolverModel) View() string {
	if len(m.tags) == 0 || m.index >= len(m.tags) {
		return "  No tags to resolve.\n"
	}

	width := m.width
	if width <= 0 {
		width = 80
	}
	height := m.height
	if height <= 0 {
		height = 24
	}

	tag := m.tags[m.index]
	files := m.state.Tags[tag]

	titleStyle := lipgloss.NewStyle().Bold(true)
	dimStyle := lipgloss.NewStyle().Faint(true)
	nameStyle := lipgloss.NewStyle().Bold(true)

	var totalSize int64
	for _, name := range files {
		totalSize += m.fileSizes[name]
	}

	innerWidth := width - 4

	var b strings.Builder
	fmt.Fprintf(&b, "  %s\n\n", titleStyle.Render("Resolve Tags"))
	fmt.Fprintf(&b, "  Tag %d of %d\n\n", m.index+1, len(m.tags))
	fmt.Fprintf(&b, "  %s  %s  %s\n\n",
		nameStyle.Render(tag),
		dimStyle.Render(fmt.Sprintf("%d files", len(files))),
		dimStyle.Render(FormatSize(totalSize)),
	)

	// Show files in this tag.
	maxFiles := height - 12
	if maxFiles < 3 {
		maxFiles = 3
	}
	for i, name := range files {
		if i >= maxFiles {
			fmt.Fprintf(&b, "  %s\n", dimStyle.Render(fmt.Sprintf("... and %d more", len(files)-maxFiles)))
			break
		}
		size := m.fileSizes[name]
		fmt.Fprintf(&b, "    %s  %s\n", name, dimStyle.Render(FormatSize(size)))
	}

	fmt.Fprintf(&b, "\n  %s\n",
		dimStyle.Render("What should happen to these files?"))
	fmt.Fprintf(&b, "\n  %s",
		dimStyle.Render("[D] Trash  [X] Delete  [M] Move  [K] Keep"))

	content := b.String()

	if m.moverActive {
		overlay := m.mover.View()
		return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, overlay,
			lipgloss.WithWhitespaceChars(" "),
		)
	}

	// Pad to fill screen.
	_ = innerWidth
	return content
}
