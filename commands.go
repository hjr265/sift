package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type command struct {
	name string
	desc string
}

var commandList = []command{
	{name: "dup-scan", desc: "Scan for duplicates"},
	{name: "large", desc: "Find large files"},
	{name: "old", desc: "Find old files"},
	{name: "clear-skips", desc: "Clear skips"},
	{name: "export", desc: "Export session report"},
}

type commandsModel struct {
	cursor   int
	files    []FileInfo
	config   Config
	state    *State
	dir      string
	width    int
	height   int
	scanning bool
	progress int // files hashed so far
	total    int // total files to hash
}

// Messages emitted by commands.
type cmdCloseMsg struct{}
type cmdDupScanCompleteMsg struct {
	hashes map[string]string // name -> hash
}
type cmdSortByMsg struct{ mode string }
type cmdClearSkipsMsg struct{}
type cmdExportDoneMsg struct{ path string }

// Progress message for hashing.
type cmdDupProgressMsg struct {
	done   int
	total  int
	hashes map[string]string
}

func newCommandsModel(files []FileInfo, cfg Config, state *State, dir string) commandsModel {
	return commandsModel{
		files:  files,
		config: cfg,
		state:  state,
		dir:    dir,
	}
}

func (m commandsModel) Init() tea.Cmd {
	return nil
}

func (m commandsModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.scanning {
		switch msg := msg.(type) {
		case cmdDupProgressMsg:
			m.progress = msg.done
			m.total = msg.total
			if msg.done >= msg.total {
				m.scanning = false
				return m, func() tea.Msg {
					return cmdDupScanCompleteMsg{hashes: msg.hashes}
				}
			}
			return m, nil
		case tea.KeyMsg:
			// Ignore keys during scan.
			return m, nil
		}
		return m, nil
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyEsc:
			return m, func() tea.Msg { return cmdCloseMsg{} }
		case tea.KeyUp:
			if m.cursor > 0 {
				m.cursor--
			}
			return m, nil
		case tea.KeyDown:
			if m.cursor < len(commandList)-1 {
				m.cursor++
			}
			return m, nil
		case tea.KeyEnter:
			return m.execute()
		}
	}
	return m, nil
}

func (m commandsModel) execute() (commandsModel, tea.Cmd) {
	cmd := commandList[m.cursor]
	switch cmd.name {
	case "dup-scan":
		m.scanning = true
		m.progress = 0
		files := m.files
		return m, hashAllFilesCmd(files)
	case "large":
		return m, func() tea.Msg { return cmdSortByMsg{mode: "size"} }
	case "old":
		return m, func() tea.Msg { return cmdSortByMsg{mode: "age"} }
	case "clear-skips":
		return m, func() tea.Msg { return cmdClearSkipsMsg{} }
	case "export":
		state := m.state
		dir := m.dir
		allFiles := m.files
		return m, exportReportCmd(dir, state, allFiles)
	}
	return m, func() tea.Msg { return cmdCloseMsg{} }
}

func hashAllFilesCmd(files []FileInfo) tea.Cmd {
	return func() tea.Msg {
		// Group files by size. Only files sharing a size can be exact duplicates.
		sizeGroups := make(map[int64][]int)
		for i, f := range files {
			sizeGroups[f.Size] = append(sizeGroups[f.Size], i)
		}

		// Count how many files need hashing (those in size groups > 1).
		var candidates []int
		for _, indices := range sizeGroups {
			if len(indices) > 1 {
				candidates = append(candidates, indices...)
			}
		}
		total := len(candidates)

		hashes := make(map[string]string)
		done := 0
		for _, idx := range candidates {
			f := files[idx]
			h, err := hashFile(f.Path)
			if err == nil {
				hashes[f.Name] = h
			}
			done++
		}

		return cmdDupProgressMsg{
			done:   done,
			total:  total,
			hashes: hashes,
		}
	}
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func exportReportCmd(dir string, state *State, files []FileInfo) tea.Cmd {
	return func() tea.Msg {
		fileSizes := make(map[string]int64)
		for _, f := range files {
			fileSizes[f.Name] = f.Size
		}

		type reportEntry struct {
			File   string `json:"file"`
			Action string `json:"action"`
			Tag    string `json:"tag,omitempty"`
			Dest   string `json:"dest,omitempty"`
			Size   int64  `json:"size"`
		}

		var entries []reportEntry
		for name, d := range state.Decisions {
			e := reportEntry{
				File:   name,
				Action: string(d.Action),
				Size:   fileSizes[name],
			}
			if d.Action == ActionTag {
				e.Tag = d.Tag
				if res, ok := state.TagResolutions[d.Tag]; ok {
					e.Action = fmt.Sprintf("tag:%s:%s", d.Tag, res.Action)
					e.Dest = res.Dest
				}
			}
			if d.Action == ActionMove {
				e.Dest = d.Dest
			}
			entries = append(entries, e)
		}

		data, err := json.MarshalIndent(entries, "", "  ")
		if err != nil {
			return cmdCloseMsg{}
		}

		reportPath := filepath.Join(dir, "sift-report.json")
		if err := os.WriteFile(reportPath, data, 0644); err != nil {
			return cmdCloseMsg{}
		}

		return cmdExportDoneMsg{path: reportPath}
	}
}

func (m commandsModel) View() string {
	overlayWidth := 40
	if overlayWidth > m.width-4 {
		overlayWidth = m.width - 4
	}

	titleStyle := lipgloss.NewStyle().Bold(true)
	dimStyle := lipgloss.NewStyle().Faint(true)
	selectedStyle := lipgloss.NewStyle().Bold(true).Reverse(true)

	var b strings.Builder

	if m.scanning {
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Scanning for duplicates..."))
		pct := 0
		if m.total > 0 {
			pct = m.progress * 100 / m.total
		}
		barWidth := overlayWidth - 10
		if barWidth < 10 {
			barWidth = 10
		}
		filled := barWidth * pct / 100
		bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
		fmt.Fprintf(&b, "  %s %d%%\n\n", bar, pct)
		fmt.Fprintf(&b, "  %s", dimStyle.Render(fmt.Sprintf("%d / %d files", m.progress, m.total)))
	} else {
		fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Commands"))
		for i, cmd := range commandList {
			if i == m.cursor {
				fmt.Fprintf(&b, "  %s\n", selectedStyle.Render(cmd.desc))
			} else {
				fmt.Fprintf(&b, "  %s\n", cmd.desc)
			}
		}
		fmt.Fprintf(&b, "\n%s", dimStyle.Render("Enter: run  Esc: cancel"))
	}

	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Padding(1, 2).
		Width(overlayWidth)

	return boxStyle.Render(b.String())
}
