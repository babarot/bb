package tui

import (
	"io/fs"
	"strings"
	"syscall"
	"testing"

	"github.com/babarot/tfx/internal/engine"
	"github.com/babarot/tfx/internal/model"
	"github.com/babarot/tfx/internal/tui/keymap"
)

// Names sent first show a still mark for sizes and times, and the cursor
// keeps its row when the whole listing follows.
func TestPartialListing(t *testing.T) {
	m, f := start(t, keymap.Default(), 100, 24)
	names := []model.Entry{{Name: "a.txt", Kind: model.KindFile}, {Name: "b.txt", Kind: model.KindFile}}
	m.Update(eventMsg{View: leftView, Gen: f.gens[leftView], Listing: model.Listing{Path: f.last(leftView), Entries: names, Partial: true}})
	result(m, f, rightView, fixture()...)
	lines := plainLines(m)
	if !strings.Contains(lines[4], "a.txt") || !strings.Contains(lines[4], "·") {
		t.Fatalf("names first:\n%s", screen(m))
	}
	result(m, f, leftView, file("a.txt", 4_100), file("b.txt", 12))
	if lines := plainLines(m); strings.Contains(lines[4], "·") || !strings.Contains(lines[4], "4.0K") {
		t.Errorf("filled:\n%s", screen(m))
	}
	if cursorName(m, 0) != "a.txt" {
		t.Errorf("cursor on %q", cursorName(m, 0))
	}
}

// partial sends m the names of es for v's latest open.
func partial(m *Model, f *fakeEngine, v engine.View, es ...model.Entry) {
	names := make([]model.Entry, len(es))
	for i, e := range es {
		names[i] = model.Entry{Name: e.Name, Kind: e.Kind}
	}
	m.Update(eventMsg{View: v, Gen: f.gens[v], Listing: model.Listing{Path: f.last(v), Entries: names, Partial: true}})
}

// A directory whose names came but whose listing failed is left, as one
// that could not be read at all.
func TestPartialThenFailure(t *testing.T) {
	m, f := loaded(t)
	press(m, "enter") // docs
	partial(m, f, leftView, file("a.txt", 1))
	failure(m, f, leftView, &fs.PathError{Op: "lstat", Path: "/home/me/src/tfx/docs/a.txt", Err: syscall.EIO})
	if f.last(leftView) != "/home/me/src/tfx" {
		t.Errorf("did not go back: %q", f.last(leftView))
	}
}

// The viewer opened on a row whose size was still being read reads the
// file again when the size comes.
func TestViewerSizeLater(t *testing.T) {
	m, f := loaded(t)
	press(m, "enter") // docs
	big := strings.Repeat("x\n", viewerHead)
	f.files = map[string][]byte{"/home/me/src/tfx/docs/big.txt": []byte(big)}
	partial(m, f, leftView, file("big.txt", int64(len(big))))
	press(m, "enter")
	settle(m)
	if m.view == nil || !m.view.sizeLater {
		t.Fatalf("viewer: %+v", m.view)
	}
	result(m, f, leftView, file("big.txt", int64(len(big))))
	settle(m)
	if m.view.sizeLater || m.view.size != int64(len(big)) {
		t.Errorf("size %d later %v:\n%s", m.view.size, m.view.sizeLater, screen(m))
	}
}

// A read of the viewer's file that ends after a later one is not shown.
func TestViewerLateRead(t *testing.T) {
	m, f := loaded(t)
	f.files = map[string][]byte{"/home/me/src/tfx/README.md": []byte("new")}
	onto(t, m, "README.md")
	press(m, "enter")
	settle(m)
	if m.view == nil {
		t.Fatal("no viewer")
	}
	m.view.gen++
	m.previewed(peekedMsg{viewer: true, gen: m.view.gen - 1, s: &shown{path: m.view.path, lines: []string{"old"}}})
	if !strings.HasSuffix(m.view.path, "README.md") || strings.Contains(screen(m), "old") {
		t.Errorf("an earlier read was shown:\n%s", screen(m))
	}
}
