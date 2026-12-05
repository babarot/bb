package tui

import (
	"strings"
	"testing"

	"github.com/babarot/bb/internal/model"
	"github.com/babarot/bb/internal/tui/keymap"
)

// Names sent first show a still mark for sizes and times, and the cursor
// keeps its row when the whole listing follows.
func TestPartialListing(t *testing.T) {
	m, f := start(t, keymap.Default(), 100, 24)
	names := []model.Entry{{Name: "a.txt", Kind: model.KindFile}, {Name: "b.txt", Kind: model.KindFile}}
	m.Update(eventMsg{View: leftView, Gen: f.gens[leftView], Listing: model.Listing{Path: f.last(leftView), Entries: names, Partial: true}})
	result(m, f, rightView, fixture()...)
	lines := plainLines(m)
	if !strings.Contains(lines[3], "a.txt") || !strings.Contains(lines[3], "·") {
		t.Fatalf("names first:\n%s", screen(m))
	}
	result(m, f, leftView, file("a.txt", 4_100), file("b.txt", 12))
	if lines := plainLines(m); strings.Contains(lines[3], "·") || !strings.Contains(lines[3], "4.0K") {
		t.Errorf("filled:\n%s", screen(m))
	}
	if cursorName(m, 0) != "a.txt" {
		t.Errorf("cursor on %q", cursorName(m, 0))
	}
}
