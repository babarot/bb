package engine_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/babarot/tfx/internal/engine"
	bbfs "github.com/babarot/tfx/internal/fs"
)

// The jobs on a real network volume, in a directory of their own under
// TFX_NETWORK_DIR, removed after: a copy onto it, an overwrite there (SMB
// has no exchange), and a move from the local disk onto it.
func TestNetworkJobs(t *testing.T) {
	base := os.Getenv("TFX_NETWORK_DIR")
	if base == "" {
		t.Skip("TFX_NETWORK_DIR is not set")
	}
	dst := filepath.Join(base, "tfx-jobs-"+strconv.FormatInt(time.Now().UnixNano(), 36))
	if err := os.Mkdir(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := (bbfs.Disk{}).RemoveTree(context.Background(), dst, func(string, int64) {}); err != nil {
			t.Errorf("%s left: %v", dst, err)
		}
	})
	src := t.TempDir()
	write(t, filepath.Join(src, "a.txt"), "first")
	write(t, filepath.Join(src, "dir", "b.txt"), "inside")
	d := &disk{}

	j := run(t, d, engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "a.txt"), filepath.Join(src, "dir")}, Dest: dst}, nil)
	if j.State != engine.JobDone || len(j.Failed) > 0 || read(t, filepath.Join(dst, "dir", "b.txt")) != "inside" {
		t.Fatalf("copy: %v %v", j.State, j.Failed)
	}
	write(t, filepath.Join(src, "a.txt"), "second")
	j = run(t, d, engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "a.txt")}, Dest: dst},
		func(engine.Question) engine.Answer { return engine.Overwrite })
	if j.State != engine.JobDone || len(j.Failed) > 0 || read(t, filepath.Join(dst, "a.txt")) != "second" {
		t.Errorf("overwrite: %v %v %v", j.State, j.Failed, j.Notes)
	}
	if es, _ := os.ReadDir(dst); len(es) != 2 {
		t.Errorf("left beside the files: %v", es)
	}
	write(t, filepath.Join(src, "moved.txt"), "moved")
	j = run(t, d, engine.JobSpec{Kind: engine.JobMove, Sources: []string{filepath.Join(src, "moved.txt")}, Dest: dst}, nil)
	if j.State != engine.JobDone || len(j.Failed) > 0 || read(t, filepath.Join(dst, "moved.txt")) != "moved" {
		t.Errorf("move: %v %v %v", j.State, j.Failed, j.Notes)
	}
	if _, err := os.Lstat(filepath.Join(src, "moved.txt")); err == nil {
		t.Errorf("the source of the move stays: %v", j.Notes)
	}
}
