// Package tui is bb's screen. It reads keys by action through the keymap,
// draws in the theme's colors alone, and writes what it does to the log,
// never to the terminal it draws on.
package tui

import (
	"context"
	"log/slog"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/babarot/bb/internal/theme"
	"github.com/babarot/bb/internal/tui/keymap"
)

// Settings are what the screen takes from the config file.
type Settings struct {
	// ThemeDark and ThemeLight are the themes for a dark and a light
	// terminal background.
	ThemeDark, ThemeLight string
	// Dir is the directory the panes start in, as an absolute path.
	Dir string
	// Home is the home directory, which the screen writes as ~; none
	// when it is empty.
	Home string
}

// Model is the screen's state.
type Model struct {
	km  keymap.Map
	log *slog.Logger
	set Settings

	width, height int
	// light is true once the terminal says its background is light.
	light bool
	st    styles
}

// New makes the screen.
func New(km keymap.Map, log *slog.Logger, set Settings) *Model {
	m := &Model{km: km, log: log, set: set}
	m.st = newStyles(m.palette())
	return m
}

// Run shows the screen until it quits.
func Run(ctx context.Context, km keymap.Map, log *slog.Logger, set Settings) error {
	_, err := tea.NewProgram(New(km, log, set), tea.WithContext(ctx)).Run()
	return err
}

// Init asks for the terminal's background when it decides the theme.
func (m *Model) Init() tea.Cmd {
	if m.set.ThemeDark != m.set.ThemeLight {
		return tea.RequestBackgroundColor
	}
	return nil
}

// Update handles a message.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.light = !msg.IsDark()
		m.st = newStyles(m.palette())
	case tea.KeyPressMsg:
		return m, m.key(msg.String())
	}
	return m, nil
}

// key handles a key press, as Bubble Tea writes it.
func (m *Model) key(k string) tea.Cmd {
	switch {
	case k == keymap.Interrupt, m.km.Matches("quit", k):
		m.log.Debug("quit", "key", k)
		return tea.Quit
	}
	return nil
}

// View draws the screen.
func (m *Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	return v
}

// render draws the screen: the header, the empty body, and the status
// line, each line as wide as the terminal.
func (m *Model) render() string {
	if m.width == 0 || m.height == 0 {
		return ""
	}
	lines := make([]string, m.height)
	lines[0] = m.header()
	for i := 1; i < m.height-1; i++ {
		lines[i] = m.st.base.Width(m.width).Render("")
	}
	if m.height > 1 {
		lines[m.height-1] = m.status()
	}
	return strings.Join(lines, "\n")
}

// header is the first line: bb's name, and the directory the panes start in.
func (m *Model) header() string {
	name := m.st.name.Render(" bb ")
	rest := m.st.dim.Render(" // ") + m.st.text.Render(tilde(m.set.Dir, m.set.Home))
	return fill(m.st.base, name+rest, m.width)
}

// status is the last line: how to quit and how to see the keys.
func (m *Model) status() string {
	quit := m.km.Keys("quit")
	help := m.km.Keys("help")
	var parts []string
	if len(quit) > 0 {
		parts = append(parts, m.st.key.Render(quit[0])+m.st.label.Render(" quit"))
	}
	if len(help) > 0 {
		parts = append(parts, m.st.key.Render(help[0])+m.st.label.Render(" keys"))
	}
	right := strings.Join(parts, m.st.dim.Render(" · ")) + m.st.base.Render(" ")
	pad := max(m.width-lipgloss.Width(right), 0)
	return fill(m.st.base, m.st.base.Width(pad).Render("")+right, m.width)
}

// tilde is path with home written as ~, as the screen shows a path.
func tilde(path, home string) string {
	if home == "" || home == "/" {
		return path
	}
	if path == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(path, home+"/"); ok {
		return "~/" + rest
	}
	return path
}

// fill pads or cuts s, a styled line, to width cells.
func fill(base lipgloss.Style, s string, width int) string {
	if w := lipgloss.Width(s); w < width {
		return s + base.Width(width-w).Render("")
	}
	return lipgloss.NewStyle().MaxWidth(width).Render(s)
}

// palette is the theme for the terminal's background.
func (m *Model) palette() theme.Palette {
	name := m.set.ThemeDark
	if m.light {
		name = m.set.ThemeLight
	}
	p, ok := theme.Get(name)
	if !ok {
		p, _ = theme.Get(theme.DefaultDark)
	}
	return p
}

// styles are the palette's colors given their uses on the screen.
type styles struct {
	base, name, text, dim, key, label lipgloss.Style
}

func newStyles(p theme.Palette) styles {
	c := lipgloss.Color
	base := lipgloss.NewStyle().Background(c(p.Base)).Foreground(c(p.Text))
	return styles{
		base:  base,
		name:  base.Foreground(c(p.Blue)).Background(c(p.Surface0)).Bold(true),
		text:  base.Foreground(c(p.Subtext1)),
		dim:   base.Foreground(c(p.Dim)),
		key:   base.Foreground(c(p.Blue)).Bold(true),
		label: base.Foreground(c(p.Overlay)),
	}
}
