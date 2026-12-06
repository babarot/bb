package archive

import (
	"archive/zip"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/japanese"

	"github.com/babarot/tfx/internal/model"
)

type entry struct {
	name, body string
	mode       fs.FileMode
	nonUTF8    bool
}

// makeZip writes a zip of es and returns its path.
func makeZip(t *testing.T, es ...entry) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "a.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, e := range es {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate, Modified: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), NonUTF8: e.nonUTF8}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		fw, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(fw, e.body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return p
}

func names(es []model.Entry) string {
	var out []string
	for _, e := range es {
		n := e.Name
		switch e.Kind {
		case model.KindDir:
			n += "/"
		case model.KindSymlink:
			n += "@"
		}
		out = append(out, n)
	}
	return strings.Join(out, " ")
}

func sjis(t *testing.T, s string) string {
	b, err := japanese.ShiftJIS.NewEncoder().String(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The tree holds directories only named by the files in them, leaves out
// names that leave the zip, and reads Shift_JIS names.
func TestTree(t *testing.T) {
	p := makeZip(t,
		entry{name: "top.txt", body: "top"},
		entry{name: "a/b/deep.txt", body: "deep"},
		entry{name: "a/", mode: fs.ModeDir | 0o700},
		entry{name: "../evil.txt", body: "x"},
		entry{name: "/etc/passwd", body: "x"},
		entry{name: "a/../../up.txt", body: "x"},
		entry{name: `C:\win.txt`, body: "x"},
		entry{name: "link", body: "top.txt", mode: fs.ModeSymlink | 0o777},
		entry{name: sjis(t, `表\データ.txt`), body: "sjis", nonUTF8: true},
		entry{name: "ok/./fine.txt", body: "fine"},
		entry{name: "open.txt", body: "x", mode: 0o666},
	)
	a, err := read(p)
	if err != nil {
		t.Fatal(err)
	}
	defer a.f.Close()
	if a.Skipped != 4 {
		t.Errorf("skipped %d", a.Skipped)
	}
	for _, tt := range []struct{ dir, want string }{
		{"", "a/ link@ ok/ open.txt top.txt 表/"},
		{"a", "b/"},
		{"a/b", "deep.txt"},
		{"表", "データ.txt"},
		{"ok", "fine.txt"},
	} {
		es, err := a.ReadDir(tt.dir)
		if err != nil || names(es) != tt.want {
			t.Errorf("%q: %q, %v; want %q", tt.dir, names(es), err, tt.want)
		}
	}
	if es, _ := a.ReadDir("a"); es[0].ModTime.IsZero() {
		t.Error("a directory named only by its files has no time")
	}
	id, _ := a.Identify("a")
	if !id.Exists || id.Kind != model.KindDir || id.Perm != 0o700 {
		t.Errorf("a: %+v", id)
	}
	if id, _ := a.Identify("link"); id.Kind != model.KindOther {
		t.Errorf("a link is %v, which would be copied", id.Kind)
	}
	if id, _ := a.Identify("open.txt"); id.Perm != 0o644 {
		t.Errorf("open.txt extracts as %v, which others may write", id.Perm)
	}
	if id, _ := a.Identify("nope"); id.Exists {
		t.Error("nope exists")
	}
	r, err := a.Open("表/データ.txt")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(r)
	r.Close()
	if string(b) != "sjis" {
		t.Errorf("content %q", b)
	}
	if _, err := a.Open("link"); err == nil {
		t.Error("a link was read")
	}
}

// A zip changed on the disk is read again; one used while evicted stays
// open until let go.
func TestCache(t *testing.T) {
	var c Cache
	reads := 0
	c.Read = func(string, int) { reads++ }
	p := makeZip(t, entry{name: "one.txt"})
	list := func() string {
		var s string
		if err := c.Use(p, func(a *Archive) error {
			es, err := a.ReadDir("")
			s = names(es)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if got := list(); got != "one.txt" {
		t.Fatal(got)
	}
	q := makeZip(t, entry{name: "two.txt"})
	future := time.Now().Add(time.Hour)
	if err := errors.Join(os.Rename(q, p), os.Chtimes(p, future, future)); err != nil {
		t.Fatal(err)
	}
	if got := list(); got != "two.txt" || reads != 2 {
		t.Errorf("not read again: %s, %d reads", got, reads)
	}
	var others []string
	for range keep + 1 {
		others = append(others, makeZip(t, entry{name: "x"}))
	}
	err := c.Use(p, func(a *Archive) error {
		for _, o := range others {
			if err := c.Use(o, func(*Archive) error { return nil }); err != nil {
				return err
			}
		}
		r, err := a.Open("two.txt")
		if err != nil {
			return err
		}
		return r.Close()
	})
	if err != nil {
		t.Errorf("evicted while used: %v", err)
	}
	if len(c.kept) != keep {
		t.Errorf("kept %d", len(c.kept))
	}
}
