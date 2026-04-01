package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const fileMgrEntry = ">> Open in file manager"

type moverModel struct {
	input      string
	favorites  []string // from config, display form (~/...)
	homeDirs   []string // scanned subdirs of ~, display form
	filtered   []string
	cursor     int
	width      int
	height     int
	ready      bool
	fileMgrCmd string // detected/configured file manager command, empty if none
}

type homeDirsMsg []string
type moverPickedMsg struct{ dest string }
type moverCancelMsg struct{}
type moverFileMgrMsg struct{} // signals triage to launch the external file manager

func newMoverModel(favorites []string, fmCfg fileManager) moverModel {
	cmd := resolveFileManager(fmCfg)
	m := moverModel{
		favorites:  favorites,
		fileMgrCmd: cmd,
	}
	m.refilter()
	return m
}

// resolveFileManager returns the file manager command to use, or "" if none.
func resolveFileManager(cfg fileManager) string {
	if !cfg.Enabled {
		return ""
	}
	if cfg.Command != "" {
		return cfg.Command
	}
	// Auto-detect: yazi → ranger → lf → nnn
	for _, name := range []string{"yazi", "ranger", "lf", "nnn"} {
		if _, err := exec.LookPath(name); err == nil {
			return name
		}
	}
	return ""
}

type fileMgrResultMsg struct {
	dest string
}

func launchFileManagerCmd(command string) tea.Cmd {
	tmpFile, err := os.CreateTemp("", "sift-fm-*")
	if err != nil {
		return func() tea.Msg { return fileMgrResultMsg{} }
	}
	tmpPath := tmpFile.Name()
	tmpFile.Close()

	var cmd *exec.Cmd
	switch command {
	case "ranger":
		cmd = exec.Command("ranger", "--choosedir="+tmpPath)
	case "yazi":
		cmd = exec.Command("yazi", "--cwd-file="+tmpPath)
	case "lf":
		cmd = exec.Command("lf", "-last-dir-path="+tmpPath)
	case "nnn":
		cmd = exec.Command("nnn")
		cmd.Env = append(os.Environ(), "NNN_TMPFILE="+tmpPath)
	default:
		cmd = exec.Command("sh", "-c", command+" "+tmpPath)
	}

	ecmd := tea.ExecProcess(cmd, func(err error) tea.Msg {
		defer os.Remove(tmpPath)
		if err != nil {
			return fileMgrResultMsg{}
		}
		data, err := os.ReadFile(tmpPath)
		if err != nil {
			return fileMgrResultMsg{}
		}
		dest := strings.TrimSpace(string(data))
		if dest == "" {
			return fileMgrResultMsg{}
		}
		return fileMgrResultMsg{dest: compactHome(dest)}
	})
	return ecmd
}

func scanHomeDirs() tea.Msg {
	home, err := os.UserHomeDir()
	if err != nil {
		return homeDirsMsg(nil)
	}
	entries, err := os.ReadDir(home)
	if err != nil {
		return homeDirsMsg(nil)
	}
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			dirs = append(dirs, filepath.Join("~", e.Name()))
		}
	}
	return homeDirsMsg(dirs)
}

func (m *moverModel) refilter() {
	query := strings.ToLower(m.input)
	m.filtered = m.filtered[:0]

	// Favorites first.
	for _, f := range m.favorites {
		if query == "" || strings.Contains(strings.ToLower(f), query) {
			m.filtered = append(m.filtered, f)
		}
	}

	// Home dirs, excluding those already in favorites.
	favSet := make(map[string]bool)
	for _, f := range m.favorites {
		favSet[expandHome(f)] = true
	}
	for _, d := range m.homeDirs {
		if favSet[expandHome(d)] {
			continue
		}
		if query == "" || strings.Contains(strings.ToLower(d), query) {
			m.filtered = append(m.filtered, d)
		}
	}

	// Append file manager option at the bottom if available and not filtering.
	if m.fileMgrCmd != "" && query == "" {
		m.filtered = append(m.filtered, fileMgrEntry)
	}

	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func (m moverModel) Init() tea.Cmd {
	return scanHomeDirs
}

func (m moverModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case homeDirsMsg:
		m.homeDirs = []string(msg)
		m.ready = true
		m.refilter()
		return m, nil

	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyEsc:
			return m, func() tea.Msg { return moverCancelMsg{} }
		case tea.KeyEnter:
			dest := m.input
			if len(m.filtered) > 0 {
				dest = m.filtered[m.cursor]
			}
			if dest == fileMgrEntry {
				return m, func() tea.Msg { return moverFileMgrMsg{} }
			}
			if dest == "" {
				return m, nil
			}
			return m, func() tea.Msg { return moverPickedMsg{dest: dest} }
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

func (m moverModel) View() string {
	overlayWidth := m.width * 60 / 100
	if overlayWidth < 40 {
		overlayWidth = 40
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
	favStyle := lipgloss.NewStyle().Faint(true)

	favSet := make(map[string]bool)
	for _, f := range m.favorites {
		favSet[expandHome(f)] = true
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n", titleStyle.Render("Move to..."))

	display := m.input
	if display == "" {
		display = dimStyle.Render("Type to filter...")
	}
	fmt.Fprintf(&b, "%s\n\n", inputStyle.Render(display))

	// Show up to maxVisible items.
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
		label := entry
		if entry == fileMgrEntry {
			label = dimStyle.Render(entry)
		} else if favSet[expandHome(entry)] {
			label = entry + " " + favStyle.Render("(fav)")
		}
		if i == m.cursor {
			fmt.Fprintf(&b, "  %s\n", selectedStyle.Render(label))
		} else {
			fmt.Fprintf(&b, "  %s\n", label)
		}
	}

	if len(m.filtered) == 0 && m.input != "" {
		fmt.Fprintf(&b, "  %s\n", dimStyle.Render("Enter to use: "+m.input))
	}

	fmt.Fprintf(&b, "\n%s", dimStyle.Render("Enter: select  Esc: cancel"))

	boxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Padding(1, 2).
		Width(overlayWidth)

	return boxStyle.Render(b.String())
}
