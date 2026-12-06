package tui

import "github.com/babarot/tfx/internal/engine"

// pane is one of the two panes: its tabs, and the one shown. The engine
// reads for the pane, as one view, the directory of the tab shown alone.
type pane struct {
	view engine.View
	tabs []*tab
	// at is the index of the tab shown.
	at int
}

func newPane(v engine.View) *pane {
	return &pane{view: v, tabs: []*tab{newTab(v)}}
}

// tab is the tab shown.
func (p *pane) tab() *tab { return p.tabs[p.at] }
