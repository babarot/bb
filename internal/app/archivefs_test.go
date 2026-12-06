package app

import (
	"archive/zip"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/babarot/tfx/internal/engine"
	"github.com/babarot/tfx/internal/model"
)

// writeZip writes a zip of name to body ("/" at the end for a directory,
// "@" at the start for a link to the rest).
func writeZip(t *testing.T, p string, files map[string]string) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, body := range files {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Date(2025, 5, 6, 7, 8, 9, 0, time.UTC)}
		h.SetMode(0o640)
		if target, ok := strings.CutPrefix(body, "@"); ok {
			h.SetMode(fs.ModeSymlink | 0o777)
			body = target
		}
		fw, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(fw, body); err != nil {
			t.Fatal(err)
		}
	}
	w.Close()
	f.Close()
}

func runJob(t *testing.T, e *engine.Engine, spec engine.JobSpec) engine.Job {
	t.Helper()
	id := e.Start(spec)
	timeout := time.After(10 * time.Second)
	for {
		select {
		case ev := <-e.Events():
			if ev.Job != nil && ev.Job.ID == id && ev.Job.Ended() {
				return *ev.Job
			}
			if ev.Job != nil && ev.Job.ID == id && ev.Job.State == engine.JobAsking {
				t.Fatalf("asked about %s", ev.Job.Question.Dst)
			}
		case <-timeout:
			t.Fatal("the job did not end")
		}
	}
}

// A zip extracts to a new directory with its files' content, modes and
// times; its links are not made, and nothing is written inside it.
func TestExtract(t *testing.T) {
	dir := t.TempDir()
	z := filepath.Join(dir, "a.zip")
	writeZip(t, z, map[string]string{
		"top.txt":      "top",
		"sub/deep.txt": "deep",
		"link":         "@/etc/passwd",
		"../evil.txt":  "evil",
	})
	e := engine.New(&archiveFS{}, engine.Options{Run: "test"})
	t.Cleanup(e.Close)
	j := runJob(t, e, engine.JobSpec{Kind: engine.JobExtract, Sources: []string{z + model.ArchiveMark}, Dest: dir, As: "a"})
	if j.State != engine.JobDone || len(j.Failed) != 0 {
		t.Fatalf("%v, failed %v", j.State, j.Failed)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a", "sub", "deep.txt")); string(b) != "deep" {
		t.Errorf("deep.txt: %q", b)
	}
	fi, _ := os.Stat(filepath.Join(dir, "a", "top.txt"))
	if fi == nil || fi.Mode().Perm() != 0o640 || !fi.ModTime().Equal(time.Date(2025, 5, 6, 7, 8, 9, 0, time.UTC)) {
		t.Errorf("top.txt: %v", fi)
	}
	if _, err := os.Lstat(filepath.Join(dir, "a", "link")); err == nil {
		t.Error("the link was made")
	}
	if len(j.Notes) == 0 {
		t.Error("the link left out is not told of")
	}
	if _, err := os.Lstat(filepath.Join(dir, "evil.txt")); err == nil {
		t.Error("an entry went up out of the zip")
	}
	// A file copied out of the zip, and none into it.
	out := t.TempDir()
	j = runJob(t, e, engine.JobSpec{Kind: engine.JobCopy, Sources: []string{z + ":/sub/deep.txt"}, Dest: out})
	if b, _ := os.ReadFile(filepath.Join(out, "deep.txt")); j.State != engine.JobDone || string(b) != "deep" {
		t.Errorf("copy out: %v %q", j.State, b)
	}
	j = runJob(t, e, engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(out, "deep.txt")}, Dest: z + model.ArchiveMark})
	if len(j.Failed) != 1 || !strings.Contains(j.Failed[0].Err.Error(), "read only") {
		t.Errorf("copy in: %v %v", j.State, j.Failed)
	}
}

// The inside of a zip reads as a directory, on a read-only volume.
func TestArchiveFSReads(t *testing.T) {
	dir := t.TempDir()
	z := filepath.Join(dir, "b.zip")
	writeZip(t, z, map[string]string{"x/y.txt": "hello world"})
	a := &archiveFS{}
	es, err := a.ReadDir(context.Background(), z+":")
	if err != nil || len(es) != 1 || es[0].Name != "x" || es[0].Kind != model.KindDir {
		t.Fatalf("%+v %v", es, err)
	}
	v, _ := a.Volume(z + ":/x")
	if !v.ReadOnly || v.FSType != "zip" {
		t.Errorf("volume %+v", v)
	}
	if b, err := a.ReadHead(context.Background(), z+":/x/y.txt", 5); err != nil || string(b) != "hello" {
		t.Errorf("head %q %v", b, err)
	}
	real, _ := filepath.EvalSymlinks(z)
	if p, _ := a.RealPath(z + ":/x"); p != real+":/x" {
		t.Errorf("real path %q", p)
	}
	ch, stop, err := a.Watch(z+":/x", 1)
	stop()
	stop()
	if _, open := <-ch; err != nil || open {
		t.Error("stopping a watch in a zip does not end it")
	}
	if err := a.Mkdir(z + ":/new"); err == nil {
		t.Error("made a directory in a zip")
	}
	if es, err := a.ReadDir(context.Background(), dir); err != nil || len(es) != 1 {
		t.Errorf("the disk: %v %v", es, err)
	}
}
