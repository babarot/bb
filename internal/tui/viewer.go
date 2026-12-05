package tui

import (
	"image"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/babarot/bb/internal/name"
	"github.com/babarot/bb/internal/preview"
	"github.com/babarot/bb/internal/tui/keymap"
)

// The viewer shows a whole file over the panes, to read it: text
// highlighted (plain past highlightMax), a hex dump of a binary file, an
// image as large as the screen lets it. The nav keys scroll it; esc and
// quit close it.

// highlightMax is the most text the viewer highlights.
const highlightMax = 1 << 20

// viewState is the viewer open.
type viewState struct {
	path, title string
	cur         *shown
	lines       []string
	top         int
	slot        imageSlot
}

// openViewer opens the viewer on the file under p's cursor.
func (m *Model) openViewer(path string, size int64) tea.Cmd {
	m.view = &viewState{path: path, title: name.Display(filepath.Base(path))}
	return m.peek(path, size, viewerHead, 0, true)
}

// viewerLines are the lines of the viewer's text, made once.
func (m *Model) viewerLines(v *viewState) []string {
	s := v.cur
	if v.lines != nil || s == nil || s.err != nil {
		return v.lines
	}
	switch s.kind {
	case preview.KindText:
		if len(s.data) > highlightMax {
			v.lines = preview.Plain(string(s.data))
		} else {
			v.lines = preview.Text(filepath.Base(s.path), string(s.data), m.palette())
		}
	case preview.KindBinary:
		v.lines = preview.Hex(s.data)
	}
	return v.lines
}

// viewerKey takes a key while the viewer is open.
func (m *Model) viewerKey(k string) tea.Cmd {
	if k == keymap.Back || m.km.Matches("quit", k) {
		return m.closeViewer()
	}
	room := m.viewerRoom()
	page := max(room-1, 1)
	for _, d := range []struct {
		action keymap.Action
		by     int
	}{{"up", -1}, {"down", 1}, {"page_up", -page}, {"page_down", page}, {"top", -1 << 30}, {"bottom", 1 << 30}} {
		if m.km.Matches(d.action, k) {
			m.scrollViewer(d.by)
			return nil
		}
	}
	return nil
}

// scrollViewer moves the viewer by d lines, within its text.
func (m *Model) scrollViewer(d int) {
	v := m.view
	total := len(m.viewerLines(v))
	v.top = max(0, min(v.top+d, total-m.viewerRoom()))
}

// closeViewer closes the viewer; its image is taken away.
func (m *Model) closeViewer() tea.Cmd {
	cmd := m.syncSlot(&m.view.slot, nil, image.Point{})
	m.view = nil
	return cmd
}

// viewerRoom is how many lines the viewer shows.
func (m *Model) viewerRoom() int { return max(m.height-2-2, 0) }

// viewerImageRoom is the cells an image in the viewer may take.
func (m *Model) viewerImageRoom() image.Point {
	return image.Pt(max(m.width-3, 0), max(m.viewerRoom()-1, 0))
}

// drawViewer draws the viewer over the body.
func (m *Model) drawViewer() []string {
	v := m.view
	h := max(m.height-2, 0)
	var body []string
	switch {
	case v.cur == nil:
		body = []string{m.st.label.Render("reading…")}
	case v.cur.err != nil || v.cur.kind == preview.KindImage || v.cur.kind == preview.KindEmpty:
		body = m.shownBody(v.cur, &v.slot, m.width-3, h-2)
	default:
		body = m.viewerLines(v)
	}
	return m.framed(v.title, body, m.width, h, true, v.top)
}
