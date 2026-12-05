package tui

import (
	"strings"
	"testing"

	"github.com/babarot/bb/internal/migemo"
)

// Typing a search moves the cursor to the first name that has it, from
// where the search started; esc takes it back, enter keeps it, and the
// next key goes on.
func TestSearch(t *testing.T) {
	m, _ := loaded(t)
	press(m, "j") // src/
	press(m, "/", "r", "e")
	if got := cursorName(m, 0); got != "README.md" {
		t.Fatalf("re: %q", got)
	}
	if s := plainLines(m)[m.height-1]; !strings.HasPrefix(s, " /re") || strings.Contains(s, "migemo") {
		t.Errorf("status: %q", s)
	}
	if _, cur := m.frame(); cur == nil || cur.X != 4 || cur.Y != m.height-1 {
		t.Errorf("the cursor is not in the query: %+v", cur)
	}
	press(m, "esc")
	if got := cursorName(m, 0); got != "src" || m.search != nil {
		t.Errorf("esc: %q", got)
	}
	// j and k are typed, not moved by.
	press(m, "/", "b", "u", "i", "l", "d", "backspace", "enter")
	if got := cursorName(m, 0); got != "build.sh" || m.search != nil {
		t.Errorf("enter: %q", got)
	}
	press(m, "/", ".", "down")
	first := cursorName(m, 0)
	press(m, "down")
	if cursorName(m, 0) == first {
		t.Errorf("down did not go to the next match: %q", first)
	}
	press(m, "enter", "n")
	if cursorName(m, 0) == first {
		t.Error("n did not go on")
	}
	press(m, "/", "z", "z", "z", "enter")
	press(m, "n")
	if !strings.Contains(plainLines(m)[m.height-1], "nothing matches zzz") {
		t.Errorf("no match is not said: %q", plainLines(m)[m.height-1])
	}
}

// With the dictionary, romaji finds the names read so.
func TestSearchMigemo(t *testing.T) {
	m, _ := loaded(t, func(s *Settings) {
		s.Migemo = func() (*migemo.Dict, error) {
			return migemo.Load(strings.NewReader("ふぉと\tphoto\n"))
		}
	})
	run(m, m.loadMigemo())
	if m.dict == nil {
		t.Fatal("not loaded")
	}
	// ふぉと is read photo in the dictionary: foto is in no name.
	press(m, "/", "f", "o", "t", "o")
	if got := cursorName(m, 0); got != "photo.heic" {
		t.Errorf("foto: %q", got)
	}
	if s := plainLines(m)[m.height-1]; !strings.Contains(s, "(migemo)") {
		t.Errorf("status: %q", s)
	}
}

func TestSearchGolden(t *testing.T) {
	m, _ := loaded(t)
	press(m, "/", "r", "e")
	golden(t, "search-dark", m)
}
