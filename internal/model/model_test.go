package model

import "testing"

func TestSplitArchive(t *testing.T) {
	for _, tt := range []struct{ path, zip, inner string }{
		{"/d/a.zip:", "/d/a.zip", ""},
		{"/d/a.zip:/x/y.txt", "/d/a.zip", "x/y.txt"},
		{"/d/A.ZIP:/x", "/d/A.ZIP", "x"},
		{"/d/a.zip:b/c.zip:/x", "/d/a.zip:b/c.zip", "x"},
		{"/d/a.zip:/b.zip:/x", "/d/a.zip", "b.zip:/x"},
	} {
		zip, inner, ok := SplitArchive(tt.path)
		if !ok || zip != tt.zip || inner != tt.inner {
			t.Errorf("%q: %q %q %v", tt.path, zip, inner, ok)
		}
	}
	for _, p := range []string{"/d/a.zip", "/d/a.zipx:/y", "/d/x"} {
		if _, _, ok := SplitArchive(p); ok {
			t.Errorf("%q is taken as inside a zip", p)
		}
	}
}
