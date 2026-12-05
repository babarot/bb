// Package name makes the name a file is shown by from the name the disk
// has. The two are kept apart: the disk's name, bytes unchanged, is what
// opens, renames and finds a file, and the shown name is only drawn.
//
// A name can hold anything but "/" and NUL: escape sequences that would
// move the cursor or change the terminal's title, line breaks, characters
// that reverse the text after them. A zip from elsewhere or an SMB share
// can bring them. Display writes each as visible text, so a name always
// takes the cells it seems to, and nothing in it reaches the terminal.
package name

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Display is the name to show for n, a name as the disk has it:
//
//   - a C0 control character as caret notation (^[ for ESC, ^I for a
//     tab), DEL as ^?, and a C1 control character as the caret notation
//     of its 7-bit form (^[[ for CSI);
//   - a character that changes the direction of the text after it as
//     <U+202E>;
//   - a byte that is not UTF-8 as \xff;
//   - the rest in NFC, so that a name a Mac or an SMB share returns
//     decomposed (NFD) draws and sorts as the one typed.
func Display(n string) string {
	if isPlain(n) {
		return n
	}
	var b strings.Builder
	for i := 0; i < len(n); {
		r, size := utf8.DecodeRuneInString(n[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			fmt.Fprintf(&b, `\x%02x`, n[i])
		case r < 0x20:
			b.WriteString("^" + string(r+0x40))
		case r == 0x7f:
			b.WriteString("^?")
		case r >= 0x80 && r < 0xa0:
			b.WriteString("^[" + string(r-0x40))
		case isBidi(r):
			fmt.Fprintf(&b, "<U+%04X>", r)
		default:
			b.WriteString(n[i : i+size])
		}
		i += size
	}
	// NFC over the whole, not run by run: a combining mark after a
	// replacement joins the replacement's last letter.
	return norm.NFC.String(b.String())
}

// isPlain reports whether n is printable ASCII, which Display leaves as
// it is: most names, read without allocating.
func isPlain(n string) bool {
	for i := 0; i < len(n); i++ {
		if c := n[i]; c < 0x20 || c >= 0x7f {
			return false
		}
	}
	return true
}

// isBidi reports whether r changes the direction of the text after it:
// the embeddings, overrides and isolates of Unicode's bidirectional
// algorithm. A name could otherwise show "txt.exe" as "exe.txt".
func isBidi(r rune) bool {
	return (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
}
