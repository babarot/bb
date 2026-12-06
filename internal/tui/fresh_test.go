package tui

import (
	"os"
	"testing"
	"time"

	"github.com/babarot/tfx/internal/tui/keymap"
)

// Rows that come or change after the first listing of an open stand out
// for a while, and the screen is woken when they stop; the first listing,
// and the one that fills in names sent first, make nothing stand out.
func TestFreshRows(t *testing.T) {
	at := clock
	m, f := loaded(t, func(s *Settings) { s.Now = func() time.Time { return at } })
	p := m.panes[0].tab()
	if len(p.fresh) != 0 {
		t.Fatalf("the first listing stands out: %v", p.fresh)
	}
	es := fixture()
	for i := range es {
		if es[i].Name == "README.md" {
			es[i].Size++
		}
	}
	result(m, f, leftView, append(es, file("new.txt", 1))...)
	for _, n := range []string{"new.txt", "README.md"} {
		if !p.isFresh(n, at) {
			t.Errorf("%s does not stand out", n)
		}
	}
	if p.isFresh("docs", at) || p.isFresh("build.sh", at) {
		t.Error("an unchanged row stands out")
	}
	if want := at.Add(freshFor); !m.due.Equal(want) {
		t.Errorf("the screen is woken at %v, not when the rows stop standing out (%v)", m.due, want)
	}
	at = at.Add(freshFor)
	if p.isFresh("new.txt", at) {
		t.Error("new.txt still stands out")
	}

	// A listing after a failed read is compared with nothing.
	m.panes[1].tab().fresh = nil
	failure(m, f, rightView, os.ErrPermission)
	result(m, f, rightView, fixture()...)
	if len(m.panes[1].tab().fresh) != 0 {
		t.Errorf("the listing after a failed read stands out: %v", m.panes[1].tab().fresh)
	}

	// Names first, then the whole listing: part of the first.
	press(m, "j", "enter")
	partial(m, f, leftView, file("a", 1), file("b", 2))
	result(m, f, leftView, file("a", 1), file("b", 2), file("c", 3))
	if len(p.fresh) != 0 {
		t.Errorf("filling in names stands out: %v", p.fresh)
	}
}

// A row that stands out is drawn otherwise than once it stops; the
// cursor's row keeps the cursor's look.
func TestFreshRowIsDrawn(t *testing.T) {
	at := clock
	m, f := start(t, keymap.Default(), 100, 24, func(s *Settings) { s.Now = func() time.Time { return at } })
	result(m, f, leftView, file("a", 1))
	result(m, f, rightView, file("a", 1))
	result(m, f, leftView, file("a", 1), file("b", 1))
	p := m.panes[0].tab()
	draw := func(i int) string { return m.drawRow(p, true, p.line(i), columnsFor(40), 40).s }
	fresh, cur := draw(1), draw(0)
	at = at.Add(freshFor)
	if draw(1) == fresh {
		t.Error("b looks the same standing out and not")
	}
	if draw(0) != cur {
		t.Error("the cursor's row changed look")
	}
}
