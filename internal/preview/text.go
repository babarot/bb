package preview

import (
	"fmt"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"

	"github.com/babarot/bb/internal/theme"
)

// Text is text as a preview shows it: its lines highlighted for the
// language its name or content says, in the colors of p. Each line ends
// with its colors reset, so that it can be cut and padded.
func Text(fileName string, text string, p theme.Palette) []string {
	lexer := lexers.Match(fileName)
	if lexer == nil {
		lexer = lexers.Analyse(text) //nolint:misspell // the name of chroma's function
	}
	if lexer == nil {
		lexer = lexers.Fallback
	}
	lexer = chroma.Coalesce(lexer)
	shown := strings.Join(lines(text), "\n")
	it, err := lexer.Tokenise(nil, shown)
	if err != nil {
		return lines(text)
	}
	colors := tokenColors(p)
	var out []string
	var cur strings.Builder
	for tok := it(); tok != chroma.EOF; tok = it() {
		sgr := colorOf(colors, tok.Type)
		parts := strings.Split(tok.Value, "\n")
		for i, part := range parts {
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
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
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
