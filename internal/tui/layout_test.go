package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// drag presses at (x, y), moves to (tx, ty) and lets go, giving what the
// release starts to m.
func drag(m *Model, x, y, tx, ty int) tea.Cmd {
	m.render()
	m.mouse(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	m.mouse(tea.MouseMotionMsg{X: tx, Y: ty, Button: tea.MouseLeft})
	return m.mouse(tea.MouseReleaseMsg{X: tx, Y: ty, Button: tea.MouseLeft})
}

// The border between the panes follows a drag, within the least a pane
// keeps, and the layout is kept when the button is let go.
func TestDragPanes(t *testing.T) {
	var saved []Layout
	m, _ := loaded(t, func(s *Settings) {
		s.SaveLayout = func(l Layout) error { saved = append(saved, l); return nil }
	})
	if m.leftWidth() != 50 {
		t.Fatalf("starts at %d", m.leftWidth())
	}
	cmd := drag(m, 50, 5, 30, 5)
	if m.leftWidth() != 30 || m.left != 0.3 {
		t.Errorf("dragged to %d (%v)", m.leftWidth(), m.left)
	}
	if run(m, cmd); len(saved) != 1 || saved[0].Left != 0.3 {
		t.Errorf("saved %+v", saved)
	}
	if lines := plainLines(m); !strings.HasPrefix(lines[2], "│") || []rune(lines[2])[29] != '│' || []rune(lines[2])[30] != '│' {
		t.Errorf("not drawn there:\n%s", screen(m))
	}
	drag(m, 29, 5, 2, 5)
	if m.leftWidth() != minPaneWidth {
		t.Errorf("went past the least: %d", m.leftWidth())
	}
	// A click on the border that does not move keeps nothing, and a
	// click on a row moves no border.
	n := len(saved)
	click(m, minPaneWidth, 5)
	click(m, 10, 4)
	if len(saved) != n || m.leftWidth() != minPaneWidth {
		t.Errorf("saved %d more, width %d", len(saved)-n, m.leftWidth())
	}
	// The share holds as the terminal grows.
	m.Update(tea.WindowSizeMsg{Width: 200, Height: 24})
	if m.leftWidth() != 40 {
		t.Errorf("at 200 columns: %d", m.leftWidth())
	}
}

// The top edge of a preview below the panes follows a drag; the layout
// read at start is where the screen starts.
func TestDragSplit(t *testing.T) {
	m, _ := loaded(t, func(s *Settings) {
		s.PreviewSplit = true
		s.Layout = Layout{Left: 0.4}
	})
	if m.leftWidth() != 40 {
		t.Errorf("the layout kept is not used: %d", m.leftWidth())
	}
	press(m, "v")
	_, py, _, ph := m.previewBox()
	drag(m, 70, py, 70, py-3)
	if _, _, _, nh := m.previewBox(); nh != ph+3 {
		t.Errorf("height %d, want %d", nh, ph+3)
	}
	_, py, _, _ = m.previewBox()
	drag(m, 70, py, 70, 0)
	if m.paneHeight() != minPaneHeight {
		t.Errorf("the panes kept %d rows", m.paneHeight())
	}
}
