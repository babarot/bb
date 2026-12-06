package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/babarot/tfx/internal/logging"
)

// Layout is where the screen is split, as shares, so that it keeps its
// proportions when the terminal is resized; 0 is the default.
type Layout struct {
	// Left is the share of the width the left pane takes.
	Left float64
	// Split is the share of the body a preview below both panes takes.
	Split float64
}

// The default shares, and the least a pane keeps when a border is dragged.
const (
	defaultLeft   = 0.5
	defaultSplit  = 0.45
	minPaneWidth  = 20
	minPaneHeight = 5
)

// leftWidth is the width of the left pane.
func (m *Model) leftWidth() int {
	share := m.left
	if share <= 0 || share >= 1 {
		share = defaultLeft
	}
	if m.width < 2*minPaneWidth {
		return m.width / 2
	}
	return max(minPaneWidth, min(int(float64(m.width)*share+0.5), m.width-minPaneWidth))
}

// splitShare is the share of the body a preview below both panes takes.
func (m *Model) splitShare() float64 {
	if m.split <= 0 || m.split >= 1 {
		return defaultSplit
	}
	return m.split
}

// grabBorder starts a drag when (x, y) is on the border between the panes
// or on the top edge of a preview below them, and reports whether it is.
func (m *Model) grabBorder(x, y int) bool {
	if m.view != nil || m.width < 2*minPaneWidth {
		return false
	}
	lw := m.leftWidth()
	if paneH := m.paneHeight(); (x == lw-1 || x == lw) && y >= 1 && y < 1+paneH {
		off := x - lw
		m.drag = func(to, _ int) {
			w := max(minPaneWidth, min(to-off, m.width-minPaneWidth))
			m.left, m.resized = float64(w)/float64(m.width), true
		}
		return true
	}
	if _, py, pw, _ := m.previewBox(); pw > 0 && m.set.PreviewSplit && y == py {
		bodyH := m.bodyHeight()
		off := y - py
		m.drag = func(_, to int) {
			ph := max(3, min(1+bodyH-(to-off), bodyH-minPaneHeight))
			m.split, m.resized = float64(ph)/float64(bodyH), true
		}
		return true
	}
	return false
}

// saveLayout keeps the layout for the next run.
func (m *Model) saveLayout() tea.Cmd {
	save, l, log := m.set.SaveLayout, Layout{Left: m.left, Split: m.split}, m.log
	if save == nil {
		return nil
	}
	return func() tea.Msg {
		if err := save(l); err != nil {
			log.Warn("the layout was not kept", logging.KeyErr, err.Error())
		}
		return nil
	}
}
