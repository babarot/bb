package recording

import (
	"path/filepath"
	"strings"
	"testing"
)

// No path leads out of Root.
func TestReal(t *testing.T) {
	f := FS{Root: "/tmp/tfx-demo-x"}
	for _, p := range []string{Home + "/../../etc/passwd", Home + "/a/../../..", "../x", "/etc", "", Home, Home + "/src/./garden"} {
		r := f.real(p)
		if r != f.Root && !strings.HasPrefix(r, f.Root+"/") {
			t.Errorf("%q leads to %q", p, r)
		}
	}
	if got := f.real(Home + "/src/garden"); got != filepath.Join(f.Root, "src", "garden") {
		t.Errorf("home: %q", got)
	}
}
