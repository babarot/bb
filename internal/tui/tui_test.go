package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/bb/internal/logging"
	"github.com/babarot/bb/internal/tui/keymap"
)

func newModel(t *testing.T, km keymap.Map) *Model {
	t.Helper()
	m := New(km, logging.Discard(), Settings{ThemeDark: "default", ThemeLight: "latte", Dir: "/home/me/src", Home: "/home/me"})
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 10})
	return m
}

// quits reports whether cmd is tea.Quit.
func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestQuit(t *testing.T) {
	m := newModel(t, keymap.Default())
	if !quits(m.key("q")) || !quits(m.key(keymap.Interrupt)) {
		t.Error("q and ctrl+c do not quit")
	}
	if quits(m.key("x")) {
		t.Error("x quits")
	}
	km, ps := keymap.Apply(keymap.Default(), map[string][]string{"quit": {"Q"}})
	if len(ps) > 0 {
		t.Fatal(ps)
	}
	m = newModel(t, km)
	if quits(m.key("q")) || !quits(m.key("Q")) {
		t.Error("quit does not follow its key")
	}
}

// Every line is as wide as the terminal, and the status line names the
// keys as the keymap has them.
func TestRender(t *testing.T) {
	km, _ := keymap.Apply(keymap.Default(), map[string][]string{"quit": {"Q"}})
	m := newModel(t, km)
	lines := strings.Split(m.render(), "\n")
	if len(lines) != 10 {
		t.Fatalf("%d lines, want 10", len(lines))
	}
	for i, l := range lines {
		if w := lipgloss.Width(l); w != 60 {
			t.Errorf("line %d is %d cells wide: %q", i, w, l)
		}
	}
	plain := func(s string) string { return strings.TrimRight(ansi.Strip(s), " ") }
	if got := plain(lines[0]); got != " bb  // ~/src" {
		t.Errorf("header = %q", got)
	}
	if got := strings.TrimSpace(plain(lines[9])); got != "Q quit · ? keys" {
		t.Errorf("status = %q", got)
	}
	if New(km, logging.Discard(), Settings{}).render() != "" {
		t.Error("drawn before the terminal's size is known")
	}
}

func TestTilde(t *testing.T) {
	for _, tt := range []struct{ path, home, want string }{
		{"/home/me/src", "/home/me", "~/src"},
		{"/home/me", "/home/me", "~"},
		{"/home/meow", "/home/me", "/home/meow"},
		{"/srv", "", "/srv"},
	} {
		if got := tilde(tt.path, tt.home); got != tt.want {
			t.Errorf("tilde(%q, %q) = %q, want %q", tt.path, tt.home, got, tt.want)
		}
	}
}

// A light background switches to the light theme.
func TestBackground(t *testing.T) {
	m := newModel(t, keymap.Default())
	dark := m.render()
	m.light = true
	m.st = newStyles(m.palette())
	if m.render() == dark {
		t.Error("the light theme draws as the dark one")
	}
	if m.Init() == nil {
		t.Error("the background is not asked for when the themes differ")
	}
	m.set.ThemeLight = m.set.ThemeDark
	if m.Init() != nil {
		t.Error("the background is asked for when one theme is used on both")
	}
}
