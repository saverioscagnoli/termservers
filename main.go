package main

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/filepicker"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type screen int

const (
	screenMain screen = iota
	screenPickServerPath
	screenCreateServer
)

type model struct {
	screen screen
	title  string

	choices  []string
	cursor   int
	selected string
	status   string

	serverPath    string
	picker        filepicker.Model
	pathInput     textinput.Model
	pathInputMode bool

	width  int
	height int
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func expandTilde(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || p[0] != '~' {
		return p
	}

	home, _ := os.UserHomeDir()
	if home == "" {
		return p
	}

	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "~\\") {
		return filepath.Join(home, p[2:])
	}
	return p
}

func validateDirPath(baseDir, raw string) (string, bool) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", false
	}
	p = expandTilde(p)
	if !filepath.IsAbs(p) {
		p = filepath.Join(baseDir, p)
	}
	p = filepath.Clean(p)

	info, err := os.Stat(p)
	if err != nil || !info.IsDir() {
		return "", false
	}
	return p, true
}

func commonPrefix(ss []string) string {
	if len(ss) == 0 {
		return ""
	}
	p := ss[0]
	for _, s := range ss[1:] {
		for p != "" && !strings.HasPrefix(s, p) {
			p = p[:len(p)-1]
		}
		if p == "" {
			return ""
		}
	}
	return p
}

func autocompletePath(m model) model {
	baseDir := m.picker.CurrentDirectory
	sep := string(os.PathSeparator)

	raw := strings.TrimSpace(m.pathInput.Value())
	if raw == "" {
		raw = baseDir + sep
	}

	p := expandTilde(raw)
	if !filepath.IsAbs(p) {
		p = filepath.Join(baseDir, p)
	}

	dir := p
	prefix := ""
	if !strings.HasSuffix(p, sep) {
		dir = filepath.Dir(p)
		prefix = filepath.Base(p)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		m.status = "Can't read directory: " + dir
		return m
	}

	matches := make([]string, 0, 8)
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			matches = append(matches, e.Name())
		}
	}
	if len(matches) == 0 {
		m.status = "No directory matches"
		return m
	}

	sort.Strings(matches)
	cp := commonPrefix(matches)
	if cp == "" {
		cp = matches[0]
	}

	completed := filepath.Join(dir, cp)
	if len(matches) == 1 {
		completed += sep
		m.status = "Autocompleted"
	} else {
		m.status = fmt.Sprintf("%d matches", len(matches))
	}

	m.pathInput.SetValue(completed)
	m.pathInput.CursorEnd()
	return m
}

func newMainModel() model {
	m := model{
		screen:  screenMain,
		title:   "Main menu",
		choices: []string{"Create new server", "Manage an existing server", "Quit"},
	}
	return m
}

func (m model) toMainMenu() model {
	m.screen = screenMain
	m.title = "Main menu"
	m.choices = []string{"Create new server", "Manage an existing server", "Quit"}
	m.cursor = 0
	return m
}

func (m model) toPickServerPath() (model, tea.Cmd) {
	m.screen = screenPickServerPath
	m.title = "Pick server path"
	m.choices = nil
	m.cursor = 0
	m.selected = ""
	m.pathInputMode = false

	fp := filepicker.New()
	fp.FileAllowed = false
	fp.DirAllowed = true
	fp.ShowHidden = false
	fp.ShowPermissions = false
	fp.ShowSize = false
	fp.AutoHeight = false
	fp.KeyMap.Back = key.NewBinding(
		key.WithKeys("h", "backspace", "left"),
		key.WithHelp("h", "up"),
	)

	home, _ := os.UserHomeDir()
	if m.serverPath != "" {
		fp.CurrentDirectory = m.serverPath
	} else if home != "" {
		fp.CurrentDirectory = home
	}
	fp.SetHeight(max(8, m.height-14))
	m.picker = fp

	ti := textinput.New()
	ti.Prompt = "Path: "
	ti.Placeholder = "~/servers/my-server"
	ti.SetValue(fp.CurrentDirectory)
	ti.Blur()
	ti.Width = max(20, m.width-10)
	m.pathInput = ti

	return m, m.picker.Init()
}

func (m model) toCreateServerMenu() model {
	m.screen = screenCreateServer
	m.title = "Create new server"
	m.choices = []string{"Minecraft (Paper)", "Minecraft (Vanilla)", "Back"}
	m.cursor = 0
	return m
}

var (
	docStyle  = lipgloss.NewStyle().Padding(1, 2)
	helpStyle = lipgloss.NewStyle().Faint(true)
)

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Route messages to the filepicker screen when active.
	if m.screen == screenPickServerPath {
		return m.updatePickServerPath(msg)
	}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		switch msg.String() {
		case "up", "k":
			m.cursor--
		case "down", "j":
			m.cursor++
		case "esc", "backspace":
			if m.screen != screenMain {
				m = m.toMainMenu()
				return m, nil
			}
		case "enter":
			if len(m.choices) == 0 {
				break
			}
			m.selected = m.choices[m.cursor]

			switch m.screen {
			case screenMain:
				switch m.selected {
				case "Create new server":
					var cmd tea.Cmd
					m, cmd = m.toPickServerPath()
					return m, cmd
				case "Manage an existing server":
					m.status = "Not implemented yet"
					return m, nil
				case "Quit":
					return m, tea.Quit
				}

			case screenCreateServer:
				switch m.selected {
				case "Back":
					var cmd tea.Cmd
					m, cmd = m.toPickServerPath()
					return m, cmd
				default:
					if m.serverPath == "" {
						m.status = "Selected template: " + m.selected
					} else {
						m.status = "Will create " + m.selected + " at: " + m.serverPath
					}
					m = m.toMainMenu()
					return m, nil
				}
			}

		case "q", "ctrl+c":
			return m, tea.Quit
		}

		// clamp cursor (avoid -1 when there are no choices)
		if len(m.choices) == 0 {
			m.cursor = 0
			return m, nil
		}

		if m.cursor < 0 {
			m.cursor = 0
		}
		if m.cursor >= len(m.choices) {
			m.cursor = len(m.choices) - 1
		}
	}
	return m, nil
}

func (m model) updatePickServerPath(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.picker.SetHeight(max(8, m.height-14))
		m.pathInput.Width = max(20, m.width-10)

	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			m = m.toMainMenu()
			return m, nil
		case "q", "ctrl+c":
			return m, tea.Quit
		case "i":
			// Toggle path input mode.
			m.pathInputMode = !m.pathInputMode
			if m.pathInputMode {
				m.pathInput.SetValue(m.picker.CurrentDirectory)
				m.pathInput.CursorEnd()
				m.pathInput.Focus()
			} else {
				m.pathInput.Blur()
			}
			return m, nil
		case "s":
			// Convenience: select the directory you're currently "in".
			m.serverPath = m.picker.CurrentDirectory
			m.status = "Selected server path: " + m.serverPath
			m = m.toCreateServerMenu()
			return m, nil
		}

		if m.pathInputMode {
			switch msg.String() {
			case "tab":
				m = autocompletePath(m)
				return m, nil
			case "enter":
				picked, ok := validateDirPath(m.picker.CurrentDirectory, m.pathInput.Value())
				if !ok {
					m.status = "That path is not a directory"
					return m, nil
				}
				m.serverPath = picked
				m.status = "Selected server path: " + m.serverPath
				m.pathInputMode = false
				m.pathInput.Blur()
				m = m.toCreateServerMenu()
				return m, nil
			}

			var cmd tea.Cmd
			m.pathInput, cmd = m.pathInput.Update(msg)
			return m, cmd
		}
	}

	var cmd tea.Cmd
	m.picker, cmd = m.picker.Update(msg)
	if didSelect, path := m.picker.DidSelectFile(msg); didSelect {
		m.serverPath = path
		m.status = "Selected server path: " + m.serverPath
		m = m.toCreateServerMenu()
		return m, nil
	}
	if didSelectDisabled, path := m.picker.DidSelectDisabledFile(msg); didSelectDisabled {
		m.status = "That selection is not allowed: " + path
	}
	return m, cmd
}

func (m model) View() string {
	var b strings.Builder

	switch m.screen {
	case screenPickServerPath:
		b.WriteString("Select path where you want the server to live in:\n\n")

		b.WriteString(m.pathInput.View())
		b.WriteString("\n")
		b.WriteString(helpStyle.Render("Tip: press i to toggle path input mode; tab autocompletes directories"))

		b.WriteString("\n\n")
		b.WriteString(helpStyle.Render("Current: " + m.picker.CurrentDirectory))
		b.WriteString("\n\n")
		b.WriteString(m.picker.View())
		b.WriteString("\n\n")
		b.WriteString(helpStyle.Render("(j/k to move, right/l to open, enter to select, h/left/backspace to go up, s selects current dir, esc to cancel)"))

	default:
		u, err := user.Current()
		if err != nil || u == nil || u.Username == "" {
			b.WriteString("Hi! What do you want to do?\n\n")
		} else {
			b.WriteString("Hi ")
			b.WriteString(u.Username)
			b.WriteString("! What do you want to do?\n\n")
		}

		b.WriteString(m.title)
		b.WriteString(":\n\n")

		if m.screen == screenCreateServer && m.serverPath != "" {
			b.WriteString(helpStyle.Render("Server path: " + m.serverPath))
			b.WriteString("\n\n")
		}

		for i, choice := range m.choices {
			cursor := "  "
			if m.cursor == i {
				cursor = "▶ "
			}
			fmt.Fprintf(&b, "%s%s\n", cursor, choice)
		}

		if m.status != "" {
			b.WriteString("\n")
			b.WriteString(helpStyle.Render(m.status))
			b.WriteString("\n")
		}

		b.WriteString("\n")
		b.WriteString(helpStyle.Render("(↑/↓ to move, enter to select, esc to go back, q to quit)"))
	}

	body := docStyle.Render(b.String())
	if m.width <= 0 || m.height <= 0 {
		return body
	}

	// Place ensures the rendered output always fills the entire terminal.
	return lipgloss.Place(m.width, m.height, lipgloss.Left, lipgloss.Top, body)
}

func main() {
	p := tea.NewProgram(newMainModel(), tea.WithAltScreen())
	_, _ = p.Run()
}
