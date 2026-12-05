package theme

import (
	"reflect"
	"regexp"
	"testing"
)

// Every color of every scheme is set and written as #rrggbb, so no part of
// the screen is drawn in the terminal's own color by mistake.
func TestPalettesAreComplete(t *testing.T) {
	hex := regexp.MustCompile(`^#[0-9a-f]{6}$`)
	for _, name := range Names() {
		p, _ := Get(name)
		v := reflect.ValueOf(p)
		for i := range v.NumField() {
			f := v.Type().Field(i)
			if f.Type.Kind() != reflect.String {
				continue
			}
			if c := v.Field(i).String(); !hex.MatchString(c) {
				t.Errorf("%s.%s = %q, not #rrggbb", name, f.Name, c)
			}
		}
	}
	for _, n := range []string{DefaultDark, DefaultLight} {
		if _, ok := Get(n); !ok {
			t.Errorf("the default scheme %q does not exist", n)
		}
	}
	if d, _ := Get(DefaultDark); !d.Dark {
		t.Errorf("%s is not a dark scheme", DefaultDark)
	}
	if l, _ := Get(DefaultLight); l.Dark {
		t.Errorf("%s is a dark scheme", DefaultLight)
	}
}
