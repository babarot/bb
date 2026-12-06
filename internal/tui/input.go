package tui

import (
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/tfx/internal/tui/keymap"
)

// input is a one-line text box. It never draws a cursor of its own: the
// popup that holds it says where its cursor is, and the view gives that
// place to the terminal, where an input method shows the text being
// composed (see TestCursorAfterTheTypedText).
type input struct {
	text []rune
	// at is where the cursor is, as an index into text.
	at int
}

// newInput is the one place text boxes are made, holding text with the
// cursor after it.
func newInput(text string) *input {
	r := []rune(text)
	return &input{text: r, at: len(r)}
}

func (in *input) String() string { return string(in.text) }

// empty reports whether nothing is typed.
func (in *input) empty() bool { return len(in.text) == 0 }

// clear empties it.
func (in *input) clear() { in.text, in.at = nil, 0 }

// insert types s at the cursor. A line break in pasted text ends it: a
// name has none.
func (in *input) insert(s string) {
	s, _, _ = strings.Cut(s, "\n")
	// What could reach the terminal as other than text is not typed, so
	// that the text drawn is the text typed, cell for cell.
	var r []rune
	for _, c := range s {
		if !unicode.IsControl(c) && !unicode.Is(unicode.Bidi_Control, c) {
			r = append(r, c)
		}
	}
	in.text = append(in.text[:in.at], append(r, in.text[in.at:]...)...)
	in.at += len(r)
}

// edit takes a key that edits the text, and reports whether it took it:
// a key that types characters, the erase actions, and the keys that move
// the cursor in the line, which are fixed as in every text box.
func (in *input) edit(km keymap.Map, msg tea.KeyPressMsg) bool {
	k := msg.String()
	switch {
	case typed(msg):
		in.insert(msg.Text)
	case km.Matches("erase", k):
		if in.at > 0 {
			in.text = append(in.text[:in.at-1], in.text[in.at:]...)
			in.at--
		}
	case km.Matches("erase_word", k):
		i := in.at
		for i > 0 && unicode.IsSpace(in.text[i-1]) {
			i--
		}
		for i > 0 && !unicode.IsSpace(in.text[i-1]) {
			i--
		}
		in.text = append(in.text[:i], in.text[in.at:]...)
		in.at = i
	case k == "left":
		in.at = max(in.at-1, 0)
	case k == "right":
		in.at = min(in.at+1, len(in.text))
	case k == "home", k == "ctrl+a":
		in.at = 0
	case k == "end", k == "ctrl+e":
		in.at = len(in.text)
	case k == "delete":
		if in.at < len(in.text) {
			in.text = append(in.text[:in.at], in.text[in.at+1:]...)
		}
	default:
		return false
	}
	return true
}

// typed reports whether msg types characters rather than calls an action.
func typed(msg tea.KeyPressMsg) bool {
	return msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModSuper) == 0
}

// view is the text as drawn in w cells, scrolled so that the cursor shows,
// and the cell the cursor stands on in it.
func (in *input) view(w int) (string, int) {
	if w <= 0 {
		return "", 0
	}
	head, tail := string(in.text[:in.at]), string(in.text[in.at:])
	// Keep the cursor's cell inside: drop whole characters from the start
	// until what is before it fits, measuring as the terminal does.
	for cut := ansi.StringWidth(head) - w + 1; ansi.StringWidth(head) >= w; cut++ {
		// A wide character on the edge of the cut is kept whole, which
		// can leave it a cell short: cut one more then.
		head = ansi.TruncateLeft(string(in.text[:in.at]), cut, "")
	}
	before := ansi.StringWidth(head)
	return ansi.Truncate(head+tail, w, ""), before
}
