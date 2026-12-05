package tui

import (
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/babarot/bb/internal/logging"
	"github.com/babarot/bb/internal/model"
	"github.com/babarot/bb/internal/tui/keymap"
)

// key handles a key pressed, by the action it is bound to.
func (m *Model) key(k string) tea.Cmd {
	p := m.panes[m.active]
	m.line.KeyPressed()
	switch {
	case k == keymap.Interrupt, m.km.Matches("quit", k):
		m.log.Debug("quit", "key", k)
		return tea.Quit
	case m.km.Matches("up", k):
		p.moveTo(p.cursor - 1)
	case m.km.Matches("down", k):
		p.moveTo(p.cursor + 1)
	case m.km.Matches("top", k):
		p.moveTo(0)
	case m.km.Matches("bottom", k):
		p.moveTo(len(p.rows()) - 1)
	case m.km.Matches("page_up", k):
		p.moveTo(p.cursor - max(m.listRoom()-1, 1))
	case m.km.Matches("page_down", k):
		p.moveTo(p.cursor + max(m.listRoom()-1, 1))
	case m.km.Matches("switch_pane", k):
		m.active = 1 - m.active
	case m.km.Matches("open", k):
		m.enter(p)
	case m.km.Matches("parent", k):
		m.parent(p)
	case m.km.Matches("mark", k):
		if r, ok := p.current(); ok && !r.gone {
			p.marks[r.Name] = !p.marks[r.Name]
			if !p.marks[r.Name] {
				delete(p.marks, r.Name)
			}
			p.moveTo(p.cursor + 1)
		}
	case m.km.Matches("retry", k):
		m.eng.Reload(p.view)
	}
	return nil
}

// enter opens the directory under the cursor, or the one a symbolic link
// under it points to: the engine says so when it is not one, and the pane
// goes back.
func (m *Model) enter(p *pane) {
	r, ok := p.current()
	if !ok || r.gone {
		return
	}
	switch r.Kind {
	case model.KindDir, model.KindSymlink:
		m.log.Debug("enter", logging.KeyDir, filepath.Join(p.path, r.Name))
		p.open(m.eng, filepath.Join(p.path, r.Name), "", p.path)
	default:
		m.line.Refuse(m.now(), "no viewer yet")
	}
}

// parent opens the directory above p's, with the cursor on the one left.
func (m *Model) parent(p *pane) {
	up := filepath.Dir(p.path)
	if up == p.path {
		return
	}
	p.open(m.eng, up, filepath.Base(p.path), p.path)
}

// listRoom is how many rows a pane shows at the current size.
func (m *Model) listRoom() int {
	logH := 0
	if m.height >= logMinHeight {
		logH = logHeight
	}
	return max(m.height-2-logH-3, 0)
}
