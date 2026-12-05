package name

import (
	"testing"

	"golang.org/x/text/unicode/norm"
)

func TestDisplay(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"notes.txt", "notes.txt"},
		{"", ""},
		{"space name", "space name"},
		{"日本語.md", "日本語.md"},
		// がぎぐ decomposed, as a SMB share may return it.
		{"か\u3099き\u3099く\u3099.txt", "がぎぐ.txt"},
		{"red\x1b[31m.txt", "red^[[31m.txt"},
		{"tab\there", "tab^Ihere"},
		{"line\nbreak", "line^Jbreak"},
		{"del\x7f", "del^?"},
		{"csi\u009b31m", "csi^[[31m"},
		{"evil\u202etxt.exe", "evil<U+202E>txt.exe"},
		{"bad\xffbyte", `bad\xffbyte`},
		// The text around a replaced character is still put in NFC.
		{"か\u3099\x01き\u3099", "が^Aぎ"},
	} {
		if got := Display(tt.in); got != tt.want {
			t.Errorf("Display(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// Whatever a name holds, what is shown has no control character, no
// character that turns the text around, and is valid UTF-8 in NFC.
func FuzzDisplay(f *testing.F) {
	for _, s := range []string{"a", "\x1b]0;title\x07", "\u202e", "\xff\xfe", "か\u3099"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		d := Display(s)
		if !norm.NFC.IsNormalString(d) {
			t.Fatalf("Display(%q) = %q is not NFC", s, d)
		}
		for _, r := range d {
			if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || isBidi(r) || r == 0xfffd && !containsReplacement(s) {
				t.Fatalf("Display(%q) = %q holds %U", s, d, r)
			}
		}
	})
}

func containsReplacement(s string) bool {
	for _, r := range s {
		if r == 0xfffd {
			return true
		}
	}
	return false
}
