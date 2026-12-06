package preview

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/babarot/tfx/internal/theme"
)

// Text is text as a preview shows it: its lines highlighted for the
// language its name or content says, in the colors of p. Each line ends
// with its colors reset, so that it can be cut and padded.
func Text(fileName string, text string, p theme.Palette) []string {
	out, _ := TextUntil(context.Background(), fileName, text, p, time.Time{})
	return out
}

// TextUntil is Text, given up at deadline (none when it is zero) or when
// ctx is done: then the lines are plain, and ok is false.
//
// Some lexers take time in the square of the text on some inputs, inside
// a single token, where no deadline can stop them: an HTML file of
// unclosed <script> tags takes minutes for 64 KiB. The text is highlighted
// in pieces of about chunkSize, cut at a blank line where there is one,
// so that one piece takes about a tenth of a second at most, and the
// deadline is looked at between them. A string or comment across a cut
// is colored wrong after it.
func TextUntil(ctx context.Context, fileName string, text string, p theme.Palette, deadline time.Time) (out []string, ok bool) {
	lexer := lexers.Match(fileName)
	if lexer == nil {
		lexer = lexers.Analyse(text[:min(len(text), 4<<10)]) //nolint:misspell // the name of chroma's function
	}
	if lexer == nil {
		lexer = lexers.Fallback
	}
	lexer = chroma.Coalesce(lexer)
	shown := lines(text)
	all := strings.Join(shown, "\n")
	colors := tokenColors(p)
	late := func() bool {
		return ctx.Err() != nil || !deadline.IsZero() && time.Now().After(deadline)
	}
	out = []string{""}
	for start := 0; start < len(all); {
		if late() {
			return shown, false
		}
		end := cutAt(all, start)
		hl, err := highlight(lexer, all[start:end], colors, late)
		if err != nil {
			return shown, false
		}
		// A piece may end inside a line: the next one goes on with it.
		out[len(out)-1] += hl[0]
		out = append(out, hl[1:]...)
		start = end
	}
	return out, true
}

// chunkSize is about how many bytes of text are highlighted at once.
const chunkSize = 2 << 10

// cutAt is where the piece of text that starts at start ends: at most
// chunkSize bytes on, after a blank line in its last quarter if there is
// one, else after the last newline, else after a space or a '>', else
// where a character starts.
func cutAt(text string, start int) int {
	end := start + chunkSize
	if end >= len(text) {
		return len(text)
	}
	piece := text[start:end]
	if i := strings.LastIndex(piece, "\n\n"); i >= chunkSize*3/4 {
		return start + i + 2
	}
	if i := strings.LastIndexByte(piece, '\n'); i >= 0 {
		return start + i + 1
	}
	if i := strings.LastIndexAny(piece, " >"); i >= chunkSize*3/4 {
		return start + i + 1
	}
	for end > start+1 && !utf8.RuneStart(text[end]) {
		end--
	}
	return end
}

// highlight colors text and gives its lines, one more than its newlines;
// each line ends with its colors reset.
func highlight(lexer chroma.Lexer, text string, colors map[chroma.TokenType]string, late func() bool) ([]string, error) {
	n := strings.Count(text, "\n") + 1
	it, err := lexer.Tokenise(nil, text)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, n)
	var cur strings.Builder
	for k, tok := 0, it(); tok != chroma.EOF; k, tok = k+1, it() {
		if k%64 == 63 && late() {
			return nil, context.DeadlineExceeded
		}
		sgr := colorOf(colors, tok.Type)
		for i, part := range strings.Split(tok.Value, "\n") {
			if i > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
			if part == "" {
				continue
			}
			if sgr != "" {
				cur.WriteString(sgr + part + "\x1b[39;23m")
			} else {
				cur.WriteString(part)
			}
		}
	}
	out = append(out, cur.String())
	// A lexer may add a newline at the end.
	for len(out) < n {
		out = append(out, "")
	}
	return out[:n], nil
}

// tokenColors are the colors of the kinds of token, from the theme: the
// theme is the only place colors come from.
func tokenColors(p theme.Palette) map[chroma.TokenType]string {
	return map[chroma.TokenType]string{
		chroma.Keyword:           fg(p.Mauve),
		chroma.NameFunction:      fg(p.Blue),
		chroma.NameClass:         fg(p.Yellow),
		chroma.NameBuiltin:       fg(p.Yellow),
		chroma.KeywordType:       fg(p.Yellow),
		chroma.NameTag:           fg(p.Blue),
		chroma.NameAttribute:     fg(p.Yellow),
		chroma.LiteralString:     fg(p.Green),
		chroma.LiteralNumber:     fg(p.Peach),
		chroma.Operator:          fg(p.Teal),
		chroma.Comment:           fg(p.Dim) + "\x1b[3m",
		chroma.GenericDeleted:    fg(p.Red),
		chroma.GenericInserted:   fg(p.Green),
		chroma.GenericHeading:    fg(p.Blue),
		chroma.GenericSubheading: fg(p.Mauve),
	}
}

// colorOf is the color of t, or of the kind it is a sub-kind of; "" for
// plain text.
func colorOf(colors map[chroma.TokenType]string, t chroma.TokenType) string {
	for _, k := range []chroma.TokenType{t, t.SubCategory(), t.Category()} {
		if c, ok := colors[k]; ok {
			return c
		}
	}
	return ""
}

// fg is the SGR that sets the foreground to the color hex, "#rrggbb".
func fg(hex string) string {
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); err != nil {
		return ""
	}
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", r, g, b)
}
