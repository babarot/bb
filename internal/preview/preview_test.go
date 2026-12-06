package preview

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/tfx/internal/theme"
)

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 200, A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestDetect(t *testing.T) {
	for _, tt := range []struct {
		name string
		head []byte
		want Kind
	}{
		{"empty", nil, KindEmpty},
		{"text", []byte("hello\nworld\n"), KindText},
		{"text cut in a character", []byte("あいう")[:7], KindText},
		{"nul", []byte("a\x00b"), KindBinary},
		{"not utf-8", []byte{0xff, 0xfe, 'a'}, KindBinary},
		{"png", pngOf(t, 4, 4), KindImage},
	} {
		if got := Detect(tt.head); got != tt.want {
			t.Errorf("%s: Detect = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestHex(t *testing.T) {
	got := Hex([]byte("0123456789abcdefXY\x00"))
	want := []string{
		"00000000  30 31 32 33 34 35 36 37  38 39 61 62 63 64 65 66  |0123456789abcdef|",
		"00000010  58 59 00                                          |XY.|",
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("Hex =\n%q\nwant\n%q", got, want)
	}
}

// Text is highlighted in the theme's colors, and a file cannot drive the
// terminal: its escapes and control characters are shown, not sent.
func TestText(t *testing.T) {
	p, _ := theme.Get(theme.DefaultDark)
	got := Text("main.go", "package main\n\n// hi\tthere\nvar s = \"\x1b[31mred\"\n", p)
	if len(got) != 4 {
		t.Fatalf("lines %q", got)
	}
	plain := make([]string, len(got))
	for i, l := range got {
		plain[i] = ansi.Strip(l)
	}
	if plain[0] != "package main" || plain[2] != "// hi   there" || plain[3] != `var s = "^[[31mred"` {
		t.Errorf("plain %q", plain)
	}
	if !strings.Contains(got[0], fg(p.Mauve)) {
		t.Errorf("the keyword is not colored: %q", got[0])
	}
	for _, l := range got {
		for _, seq := range strings.Split(l, "\x1b[")[1:] {
			if i := strings.IndexByte(seq, 'm'); i < 0 || strings.ContainsAny(seq[:i], "ABCDHJK") {
				t.Errorf("not an SGR: %q", l)
			}
		}
	}
}

func TestImages(t *testing.T) {
	img, err := Decode(pngOf(t, 40, 20))
	if err != nil {
		t.Fatal(err)
	}
	hb := HalfBlocks(img, 10, 10)
	if len(hb) != 3 || ansi.StringWidth(hb[0]) != 10 {
		t.Errorf("half blocks: %d lines of %d", len(hb), ansi.StringWidth(hb[0]))
	}
	if cols, rows := Cells(40, 20, 10, 10, image.Pt(10, 20)); cols != 4 || rows != 1 {
		t.Errorf("Cells = %d, %d", cols, rows)
	}
	seq, err := Kitty(img, 0x123456, 4, 1, image.Pt(10, 20), true)
	if err != nil || !strings.HasPrefix(seq, "\x1b_G") || !strings.Contains(seq, "i=1193046") {
		t.Errorf("kitty: %q, %v", seq[:min(len(seq), 40)], err)
	}
	ph := Placeholders(0x123456, 4, 2)
	if len(ph) != 2 || ansi.StringWidth(ph[0]) != 4 || !strings.HasPrefix(ph[0], "\x1b[38;2;18;52;86m") {
		t.Errorf("placeholders %q", ph)
	}
}

// A long thin image is drawn without taking memory in step with its
// length.
func TestHalfBlocksThin(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 1, 4<<20))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	HalfBlocks(img, 10, 10)
	runtime.ReadMemStats(&after)
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 16<<20 {
		t.Errorf("allocated %d MiB", grew>>20)
	}
}

// An image that says it is huge is not decoded.
func TestDecodeRefusesHuge(t *testing.T) {
	data := pngOf(t, 1, 1)
	// Width and height 1<<20 in the IHDR, with its CRC.
	copy(data[16:24], []byte{0, 0x10, 0, 0, 0, 0x10, 0, 0})
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	if _, err := Decode(data); !errors.Is(err, ErrTooLarge) {
		t.Errorf("Decode = %v", err)
	}
}

// Highlighting past its deadline gives the text plain.
func TestTextUntilDeadline(t *testing.T) {
	p, _ := theme.Get(theme.DefaultDark)
	got, ok := TextUntil(context.Background(), "a.go", strings.Repeat("package main\n", 200), p, time.Now().Add(-time.Second))
	if ok || len(got) != 200 || got[0] != "package main" {
		t.Errorf("ok %v, %d lines, %q", ok, len(got), got[0])
	}
}

// A text that a lexer takes minutes over is given up near the deadline.
func TestTextUntilSlowLexer(t *testing.T) {
	p, _ := theme.Get(theme.DefaultDark)
	text := strings.Repeat("<a href='x'><script>", 64<<10/20)
	start := time.Now()
	got, ok := TextUntil(context.Background(), "slow.html", text, p, time.Now().Add(200*time.Millisecond))
	limit := 2 * time.Second
	if raceOn {
		limit *= 20
	}
	if took := time.Since(start); took > limit {
		t.Errorf("took %v", took)
	}
	if ok || len(got) != 1 {
		t.Errorf("ok %v, %d lines", ok, len(got))
	}
}

// Highlighting in pieces keeps every line, and colors each piece.
func TestTextPieces(t *testing.T) {
	p, _ := theme.Get(theme.DefaultDark)
	var src strings.Builder
	for i := range 2000 {
		fmt.Fprintf(&src, "func f%d() {}\n", i)
		if i%7 == 0 {
			src.WriteString("\n")
		}
	}
	got := Text("a.go", src.String(), p)
	want := lines(src.String())
	if len(got) != len(want) {
		t.Fatalf("%d lines, want %d", len(got), len(want))
	}
	for i := range got {
		if ansi.Strip(got[i]) != want[i] {
			t.Fatalf("line %d: %q, want %q", i, ansi.Strip(got[i]), want[i])
		}
	}
	if !strings.Contains(got[len(got)-1], fg(p.Mauve)) {
		t.Errorf("the last piece is not colored: %q", got[len(got)-1])
	}
}
