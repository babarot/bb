package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/babarot/tfx/internal/engine"
	"github.com/babarot/tfx/internal/migemo"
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
			return migemo.Load(strings.NewReader("ぎじゅつ\tがぎ\n"))
		}
	})
	run(m, m.loadMigemo())
	if m.dict == nil {
		t.Fatal("not loaded")
	}
	// がぎ is read ぎじゅつ in this dictionary, which is in no name.
	press(m, "/", "g", "i", "j", "u", "t", "u")
	if got := cursorName(m, 0); !strings.HasSuffix(got, ".txt") || strings.HasPrefix(got, "red") {
		t.Errorf("gijutu: %q", got)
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

// A job's question waits for a search being typed: a key typed in it
// must not answer the question.
func TestSearchHoldsQuestions(t *testing.T) {
	m, f := loaded(t)
	keys(m, "/")
	q := &engine.Question{Src: "/a/x.txt", Dst: "/b/x.txt"}
	jobEvent(m, engine.Job{ID: 7, Spec: engine.JobSpec{Kind: engine.JobCopy, Sources: []string{"/a/x.txt"}, Dest: "/b"}, State: engine.JobAsking, Question: q})
	keys(m, "o")
	if m.pop != nil || len(f.answers) != 0 || m.search.in.String() != "o" {
		t.Fatalf("the question took the key: answers %v, query %q", f.answers, m.search.in.String())
	}
	keys(m, "enter")
	if _, ok := m.pop.(*conflictPopup); !ok {
		t.Error("the question was not asked after the search")
	}
}

// A click ends a search where it is; pasted text goes into the query.
func TestSearchClickAndPaste(t *testing.T) {
	m, _ := loaded(t)
	press(m, "/")
	m.Update(tea.PasteMsg{Content: "READ"})
	if got := cursorName(m, 0); got != "README.md" || m.search.in.String() != "READ" {
		t.Fatalf("paste: %q, query %q", got, m.search.in.String())
	}
	m.render()
	click(m, m.width-10, 5) // the right pane
	if m.search != nil || cursorName(m, 0) != "README.md" {
		t.Errorf("the click did not end the search")
	}
	press(m, "tab", "n")
	if got := cursorName(m, 0); got != "README.md" {
		t.Errorf("n after the click: %q", got)
	}
}
