// Package preview turns the head of a file into the lines a preview
// shows: text highlighted in the theme's colors, a hex dump of a binary
// file, or an image, drawn with half blocks or sent to a terminal that
// draws its pixels. It reads no file and writes to no terminal: the
// engine reads, and the screen sends what this package encodes.
package preview

import (
	"bytes"
	"fmt"
	"image"
	"strings"
	"unicode/utf8"

	// The image formats a preview decodes. HEIC has no decoder in Go.
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"

	"github.com/babarot/tfx/internal/name"
)

// Kind is what a file's head says it is.
type Kind int

const (
	KindText Kind = iota
	KindBinary
	KindImage
	KindEmpty
	// KindArchive is a zip, whose entries are listed.
	KindArchive
)

// Detect says what the file named n is, from its head: an image when its
// format is one a preview decodes, a binary file when it holds a NUL or
// is not UTF-8, text otherwise.
func Detect(head []byte) Kind {
	if len(head) == 0 {
		return KindEmpty
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(head)); err == nil {
		return KindImage
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return KindBinary
	}
	// A head cut in the middle of a character is still text.
	if !utf8.Valid(trimCut(head)) {
		return KindBinary
	}
	return KindText
}

// trimCut is b without a character cut short at its end.
func trimCut(b []byte) []byte {
	for i := 1; i < utf8.UTFMax && i <= len(b); i++ {
		if utf8.RuneStart(b[len(b)-i]) {
			if !utf8.FullRune(b[len(b)-i:]) {
				return b[:len(b)-i]
			}
			break
		}
	}
	return b
}

// tabWidth is the columns a tab takes.
const tabWidth = 4

// lines splits text into lines as they are shown: tabs expanded, control
// characters and escapes made visible (see name.Display), so that a file
// cannot drive the terminal.
func lines(text string) []string {
	text = strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	ls := strings.Split(text, "\n")
	for i, l := range ls {
		ls[i] = name.Display(expandTabs(l))
	}
	return ls
}

func expandTabs(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	var b strings.Builder
	col := 0
	for _, r := range s {
		if r == '\t' {
			n := tabWidth - col%tabWidth
			b.WriteString(strings.Repeat(" ", n))
			col += n
			continue
		}
		b.WriteRune(r)
		col++
	}
	return b.String()
}

// Hex is a hex dump of data, 16 bytes a line, with the offset and the
// bytes as letters where they are printable.
func Hex(data []byte) []string {
	var out []string
	for off := 0; off < len(data); off += 16 {
		row := data[off:min(off+16, len(data))]
		var hx, as strings.Builder
		for i := range 16 {
			if i == 8 {
				hx.WriteByte(' ')
			}
			if i < len(row) {
				fmt.Fprintf(&hx, "%02x ", row[i])
				if c := row[i]; c >= 0x20 && c < 0x7f {
					as.WriteByte(c)
				} else {
					as.WriteByte('.')
				}
			} else {
				hx.WriteString("   ")
			}
		}
		out = append(out, fmt.Sprintf("%08x  %s |%s|", off, hx.String(), as.String()))
	}
	return out
}

// Plain is text as lines, not highlighted: for a text too long to
// highlight at once.
func Plain(text string) []string { return lines(text) }
