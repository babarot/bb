//go:build darwin || linux

package engine_test

import (
	"context"
	"errors"
	"fmt"
	iofs "io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/babarot/tfx/internal/engine"
	bbfs "github.com/babarot/tfx/internal/fs"
	"github.com/babarot/tfx/internal/model"
	"github.com/babarot/tfx/internal/policy"
)

// disk is the real disk, with what a test needs to make it fail: a volume
// without an exchange, a rename across volumes, a step that does not tell
// whether it took effect, and a hook that runs between two steps, where
// another program could change a file.
type disk struct {
	bbfs.Disk
	mu sync.Mutex
	// noExchange is a volume without an exchange.
	noExchange bool
	// network is a network volume.
	network bool
	// crossDevice makes a rename into or out of it fail as across
	// volumes.
	crossDevice string
	// maybeDone makes a commit to a name with this base fail without
	// telling whether it took effect, after it took effect.
	maybeDone string
	// afterCopy runs after a file is written under its temporary name.
	afterCopy func(src, tmp string)
	// beforeExchange runs before a file is swapped in.
	beforeExchange func(a, b string)
	// failMkdir makes Mkdir of a path with this base fail.
	failMkdir string
	// beforeCommit runs before a commit.
	beforeCommit func(from, to string)
	// exchangeMaybe makes an exchange swap the files, then fail without
	// telling whether it took effect.
	exchangeMaybe bool
	// exchangeErr makes an exchange fail with it, swapping nothing.
	exchangeErr error
	// noWatch makes Watch fail.
	noWatch bool
	// copyCtx is the context of the last file written.
	copyCtx context.Context
	// commitErr, when it gives an error for a commit, makes the commit
	// fail with it, moving nothing.
	commitErr func(from, to string) error
	// removeErr, when it gives an error for a path, makes Remove fail
	// with it, removing nothing.
	removeErr func(path string) error
}

// Watch fails with noWatch set: the directory is then only read again
// when asked to, or on a poll.
func (d *disk) Watch(path string, entries int) (<-chan struct{}, func(), error) {
	if d.noWatch {
		return nil, nil, errors.ErrUnsupported
	}
	return d.Disk.Watch(path, entries)
}

func (d *disk) Remove(path string) error {
	if d.removeErr != nil {
		if err := d.removeErr(path); err != nil {
			return err
		}
	}
	return d.Disk.Remove(path)
}

func (d *disk) Volume(path string) (model.Volume, error) {
	v, err := d.Disk.Volume(path)
	v.Network = d.network
	return v, err
}

func (d *disk) Commit(from, to string) error {
	d.mu.Lock()
	cross, maybe := d.crossDevice, d.maybeDone
	d.mu.Unlock()
	if d.beforeCommit != nil {
		d.beforeCommit(from, to)
	}
	if cross != "" && policy.Inside(cross, from) != policy.Inside(cross, to) {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: model.ErrCrossDevice}
	}
	if d.commitErr != nil {
		if err := d.commitErr(from, to); err != nil {
			return err
		}
	}
	err := d.Disk.Commit(from, to)
	if err == nil && maybe != "" && filepath.Base(to) == maybe {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: model.ErrMaybeDone}
	}
	return err
}

func (d *disk) CommitTemp(from, to string) error {
	if d.commitErr != nil && d.commitErr(from, to) != nil {
		return d.Commit(from, to)
	}
	if d.maybeDone != "" && filepath.Base(to) == d.maybeDone {
		return d.Commit(from, to)
	}
	if d.crossDevice != "" && policy.Inside(d.crossDevice, from) != policy.Inside(d.crossDevice, to) {
		return d.Commit(from, to)
	}
	return d.Disk.CommitTemp(from, to)
}

func (d *disk) Exchange(a, b string) error {
	if d.beforeExchange != nil {
		d.beforeExchange(a, b)
	}
	if d.noExchange {
		return errors.ErrUnsupported
	}
	if d.exchangeErr != nil {
		return d.exchangeErr
	}
	if d.exchangeMaybe {
		if err := d.Disk.Exchange(a, b); err != nil {
			return err
		}
		return &os.LinkError{Op: "exchange", Old: a, New: b, Err: model.ErrMaybeDone}
	}
	return d.Disk.Exchange(a, b)
}

func (d *disk) Mkdir(path string) error {
	if d.failMkdir != "" && filepath.Base(path) == d.failMkdir {
		return &os.PathError{Op: "mkdir", Path: path, Err: iofs.ErrPermission}
	}
	return d.Disk.Mkdir(path)
}

func (d *disk) CopyFile(ctx context.Context, src, tmp string, progress func(int64)) (model.CopyResult, error) {
	d.mu.Lock()
	d.copyCtx = ctx
	d.mu.Unlock()
	res, err := d.Disk.CopyFile(ctx, src, tmp, progress)
	if err == nil && d.afterCopy != nil {
		d.afterCopy(src, tmp)
	}
	return res, err
}

// run runs spec on d to its end, answering each question with answer, and
// returns the job's last state.
func run(t *testing.T, d *disk, spec engine.JobSpec, answer func(q engine.Question) engine.Answer) engine.Job {
	t.Helper()
	e := engine.New(d, engine.Options{Run: "test"})
	t.Cleanup(e.Close)
	return runOn(t, e, spec, answer)
}

func runOn(t *testing.T, e *engine.Engine, spec engine.JobSpec, answer func(q engine.Question) engine.Answer) engine.Job {
	t.Helper()
	id := e.Start(spec)
	return wait(t, e, id, answer)
}

func wait(t *testing.T, e *engine.Engine, id uint64, answer func(q engine.Question) engine.Answer) engine.Job {
	t.Helper()
	timeout := time.After(10 * time.Second)
	asked := false
	for {
		select {
		case ev := <-e.Events():
			if ev.Job == nil || ev.Job.ID != id {
				continue
			}
			j := *ev.Job
			if j.State == engine.JobAsking && j.Question != nil && !asked {
				if answer == nil {
					t.Fatalf("asked about %s", j.Question.Dst)
				}
				asked = true
				e.Answer(id, answer(*j.Question))
			}
			if j.State != engine.JobAsking {
				asked = false
			}
			if j.Ended() {
				return j
			}
		case <-timeout:
			t.Fatal("the job did not end")
		}
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// left are the names under dir that a job writes for a moment.
func left(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	_ = filepath.WalkDir(dir, func(p string, de iofs.DirEntry, err error) error {
		if err == nil && (strings.HasPrefix(de.Name(), engine.TempPrefix) || strings.HasPrefix(de.Name(), engine.OldPrefix)) {
			names = append(names, p)
		}
		return nil
	})
	return names
}

func dirs(t *testing.T) (src, dst string) {
	t.Helper()
	root := t.TempDir()
	src, dst = filepath.Join(root, "src"), filepath.Join(root, "dst")
	for _, d := range []string{src, dst} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return src, dst
}

func failed(j engine.Job) string {
	var s []string
	for _, f := range j.Failed {
		s = append(s, fmt.Sprintf("%s: %v", filepath.Base(f.Source), f.Err))
	}
	return strings.Join(s, "; ")
}

// A copy writes a tree: files, a link as a link, and a directory into one
// that is there, file by file; a pipe is skipped and told of.
func TestCopyTree(t *testing.T) {
	src, dst := dirs(t)
	write(t, filepath.Join(src, "d", "a"), "a")
	write(t, filepath.Join(src, "d", "sub", "b"), "b")
	if err := os.Symlink("a", filepath.Join(src, "d", "link")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dst, "d", "kept"), "kept")
	j := run(t, &disk{}, engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "d")}, Dest: dst}, nil)
	if j.State != engine.JobDone || len(j.Failed) > 0 {
		t.Fatalf("state %v, failed %s", j.State, failed(j))
	}
	if read(t, filepath.Join(dst, "d", "a")) != "a" || read(t, filepath.Join(dst, "d", "sub", "b")) != "b" || read(t, filepath.Join(dst, "d", "kept")) != "kept" {
		t.Error("the tree is not merged")
	}
	if target, err := os.Readlink(filepath.Join(dst, "d", "link")); err != nil || target != "a" {
		t.Errorf("the link: %q, %v", target, err)
	}
	if read(t, filepath.Join(src, "d", "a")) != "a" {
		t.Error("the source changed")
	}
	if l := left(t, dst); len(l) > 0 {
		t.Errorf("left: %v", l)
	}
}

// A copy of a directory onto itself, or into itself, is refused, as is a
// directory where a file is.
func TestCopyRefused(t *testing.T) {
	src, dst := dirs(t)
	write(t, filepath.Join(src, "d", "a"), "a")
	write(t, filepath.Join(src, "f"), "f")
	if err := os.Mkdir(filepath.Join(dst, "f"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		spec engine.JobSpec
		err  error
	}{
		{"onto itself", engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "d")}, Dest: src}, policy.ErrSameFile},
		{"a file onto itself", engine.JobSpec{Kind: engine.JobMove, Sources: []string{filepath.Join(src, "f")}, Dest: src}, policy.ErrSameFile},
		{"into itself", engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "d")}, Dest: filepath.Join(src, "d")}, policy.ErrIntoItself},
		{"move into itself", engine.JobSpec{Kind: engine.JobMove, Sources: []string{src}, Dest: filepath.Join(src, "d")}, policy.ErrIntoItself},
		{"a file onto a directory", engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "f")}, Dest: dst}, policy.ErrKind},
	} {
		j := run(t, &disk{}, tt.spec, nil)
		if len(j.Failed) != 1 || !errors.Is(j.Failed[0].Err, tt.err) {
			t.Errorf("%s: failed %s", tt.name, failed(j))
		}
	}
	if read(t, filepath.Join(src, "d", "a")) != "a" || read(t, filepath.Join(src, "f")) != "f" {
		t.Error("a source changed")
	}
}

// A file that appears at the destination after it was found free is
// never replaced: the step is decided again, and the user asked.
func TestCopyNeverReplacesAFileThatAppears(t *testing.T) {
	src, dst := dirs(t)
	write(t, filepath.Join(src, "a"), "new")
	d := &disk{afterCopy: func(_, tmp string) {
		write(t, filepath.Join(filepath.Dir(tmp), "a"), "theirs")
	}}
	var asked string
	j := run(t, d, engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "a")}, Dest: dst}, func(q engine.Question) engine.Answer {
		asked = q.Dst
		return engine.Skip
	})
	if asked != filepath.Join(dst, "a") || j.State != engine.JobDone {
		t.Fatalf("asked %q, state %v", asked, j.State)
	}
	if read(t, filepath.Join(dst, "a")) != "theirs" {
		t.Error("the file that appeared was replaced")
	}
	if l := left(t, dst); len(l) > 0 {
		t.Errorf("left: %v", l)
	}
}

// Overwrite replaces the file the user chose, kept beside keeps both, and
// skip leaves it.
func TestCopyAnswers(t *testing.T) {
	for _, noExchange := range []bool{false, true} {
		for _, tt := range []struct {
			answer engine.Answer
			dst    string
			beside bool
		}{
			{engine.Overwrite, "new", false},
			{engine.KeepBoth, "old", true},
			{engine.Skip, "old", false},
		} {
			src, dst := dirs(t)
			write(t, filepath.Join(src, "a.txt"), "new")
			write(t, filepath.Join(dst, "a.txt"), "old")
			j := run(t, &disk{noExchange: noExchange}, engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "a.txt")}, Dest: dst}, func(engine.Question) engine.Answer { return tt.answer })
			name := fmt.Sprintf("answer %d, no exchange %v", tt.answer, noExchange)
			if j.State != engine.JobDone || len(j.Failed) > 0 || len(j.Notes) > 0 {
				t.Errorf("%s: state %v, failed %s, notes %v", name, j.State, failed(j), j.Notes)
			}
			if got := read(t, filepath.Join(dst, "a.txt")); got != tt.dst {
				t.Errorf("%s: a.txt is %q", name, got)
			}
			if got := exists(filepath.Join(dst, "a (2).txt")); got != tt.beside {
				t.Errorf("%s: the copy beside is there: %v", name, got)
			}
			if l := left(t, dst); len(l) > 0 {
				t.Errorf("%s: left: %v", name, l)
			}
		}
	}
}

// A file replaced after the user chose to overwrite it is not lost: with
// an exchange it is kept under another name and told of; without one,
// nothing is replaced.
func TestOverwriteChecksTheFileRightBefore(t *testing.T) {
	for _, noExchange := range []bool{false, true} {
		src, dst := dirs(t)
		write(t, filepath.Join(src, "a"), "new")
		write(t, filepath.Join(dst, "a"), "old")
		d := &disk{noExchange: noExchange, beforeExchange: func(_, b string) {
			// Another program saves the file anew, as an editor does.
			write(t, b+".x", "theirs")
			if err := os.Rename(b+".x", b); err != nil {
				t.Error(err)
			}
		}}
		j := run(t, d, engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "a")}, Dest: dst}, func(engine.Question) engine.Answer { return engine.Overwrite })
		var theirs []string
		es, _ := os.ReadDir(dst)
		for _, e := range es {
			if read(t, filepath.Join(dst, e.Name())) == "theirs" {
				theirs = append(theirs, e.Name())
			}
		}
		if len(theirs) != 1 {
			t.Errorf("no exchange %v: their file is in %v", noExchange, theirs)
			continue
		}
		if noExchange {
			if theirs[0] != "a" || len(j.Failed) != 1 {
				t.Errorf("no exchange: their file is at %s, failed %s", theirs[0], failed(j))
			}
		} else if !strings.HasPrefix(theirs[0], engine.OldPrefix) || read(t, filepath.Join(dst, "a")) != "new" || len(j.Notes) != 1 {
			t.Errorf("exchange: their file is at %s, notes %v", theirs[0], j.Notes)
		}
	}
}

// A move on one volume renames; into a directory that is there it goes
// item by item, and the emptied source directory is removed.
func TestMove(t *testing.T) {
	src, dst := dirs(t)
	write(t, filepath.Join(src, "d", "a"), "a")
	write(t, filepath.Join(src, "f"), "f")
	write(t, filepath.Join(dst, "d", "b"), "b")
	j := run(t, &disk{}, engine.JobSpec{Kind: engine.JobMove, Sources: []string{filepath.Join(src, "d"), filepath.Join(src, "f")}, Dest: dst}, nil)
	if j.State != engine.JobDone || len(j.Failed) > 0 {
		t.Fatalf("state %v, failed %s", j.State, failed(j))
	}
	if read(t, filepath.Join(dst, "d", "a")) != "a" || read(t, filepath.Join(dst, "d", "b")) != "b" || read(t, filepath.Join(dst, "f")) != "f" {
		t.Error("not moved")
	}
	if exists(filepath.Join(src, "d")) || exists(filepath.Join(src, "f")) {
		t.Error("the sources stay")
	}
}

// A move across volumes copies, then deletes each source file only if it
// is as it was copied: one written meanwhile stays, with its directory.
func TestMoveAcrossVolumes(t *testing.T) {
	src, dst := dirs(t)
	write(t, filepath.Join(src, "d", "a"), "a")
	write(t, filepath.Join(src, "d", "busy"), "1")
	write(t, filepath.Join(src, "f"), "f")
	d := &disk{crossDevice: src, afterCopy: func(s, _ string) {
		if filepath.Base(s) == "busy" {
			write(t, s, "12") // a download goes on
		}
	}}
	j := run(t, d, engine.JobSpec{Kind: engine.JobMove, Sources: []string{filepath.Join(src, "d"), filepath.Join(src, "f")}, Dest: dst}, nil)
	if j.State != engine.JobDone || len(j.Failed) > 0 {
		t.Fatalf("state %v, failed %s", j.State, failed(j))
	}
	if read(t, filepath.Join(dst, "d", "a")) != "a" || read(t, filepath.Join(dst, "f")) != "f" || read(t, filepath.Join(dst, "d", "busy")) != "1" {
		t.Error("not copied")
	}
	if exists(filepath.Join(src, "d", "a")) || exists(filepath.Join(src, "f")) {
		t.Error("an unchanged source stays")
	}
	if read(t, filepath.Join(src, "d", "busy")) != "12" {
		t.Error("the file written meanwhile was deleted")
	}
	if len(j.Notes) == 0 {
		t.Error("the kept file is not told of")
	}
}

// A move across volumes that cannot write all of a source keeps all of
// it.
func TestMoveAcrossVolumesKeepsAPartlyCopiedSource(t *testing.T) {
	src, dst := dirs(t)
	write(t, filepath.Join(src, "d", "a"), "a")
	write(t, filepath.Join(src, "d", "sub", "b"), "b")
	d := &disk{crossDevice: src, failMkdir: "sub"}
	j := run(t, d, engine.JobSpec{Kind: engine.JobMove, Sources: []string{filepath.Join(src, "d")}, Dest: dst}, nil)
	if len(j.Failed) != 1 {
		t.Fatalf("failed %s", failed(j))
	}
	if read(t, filepath.Join(src, "d", "a")) != "a" || read(t, filepath.Join(src, "d", "sub", "b")) != "b" {
		t.Error("a source was deleted")
	}
}

// A step that does not tell whether it took effect ends the job: nothing
// is cleaned up or tried again, and what is where is told.
func TestUnknownOutcome(t *testing.T) {
	src, dst := dirs(t)
	write(t, filepath.Join(src, "a"), "a")
	write(t, filepath.Join(src, "b"), "b")
	d := &disk{network: true, maybeDone: "a"}
	e := engine.New(d, engine.Options{Run: "test"})
	t.Cleanup(e.Close)
	j := runOn(t, e, engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "a"), filepath.Join(src, "b")}, Dest: dst}, nil)
	if j.State != engine.JobUnsure || len(j.Notes) != 1 || !strings.Contains(j.Notes[0], "is there") {
		t.Fatalf("state %v, notes %v", j.State, j.Notes)
	}
	if exists(filepath.Join(dst, "b")) {
		t.Error("the job went on")
	}
	if e.Retry(j.ID) != 0 {
		t.Error("an unsure job was tried again")
	}
}

// A job stopped while it copies removes what it was writing, and goes no
// further.
func TestStopRemovesTheTemporaryFile(t *testing.T) {
	src, dst := dirs(t)
	write(t, filepath.Join(src, "big"), strings.Repeat("x", 1<<20))
	write(t, filepath.Join(src, "next"), "n")
	var stop func()
	var tmps []string
	d := &disk{afterCopy: func(_, tmp string) {
		tmps = append(tmps, tmp)
		stop()
	}}
	e := engine.New(d, engine.Options{Run: "test"})
	t.Cleanup(e.Close)
	var id uint64
	stop = func() {
		d.mu.Lock()
		i := id
		d.mu.Unlock()
		e.Stop(i)
	}
	d.mu.Lock()
	id = e.Start(engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "big"), filepath.Join(src, "next")}, Dest: dst})
	d.mu.Unlock()
	j := wait(t, e, id, nil)
	if j.State != engine.JobStopped || len(tmps) != 1 {
		t.Fatalf("state %v, written %v", j.State, tmps)
	}
	if l := left(t, dst); len(l) > 0 {
		t.Errorf("left: %v", l)
	}
	if exists(filepath.Join(dst, "big")) || exists(filepath.Join(dst, "next")) {
		t.Error("the job went on")
	}
	if e.Retry(id) != 0 {
		t.Error("a stopped job was tried again")
	}
}

// A job asking stops when stopped.
func TestStopWhileAsking(t *testing.T) {
	src, dst := dirs(t)
	write(t, filepath.Join(src, "a"), "new")
	write(t, filepath.Join(dst, "a"), "old")
	e := engine.New(&disk{}, engine.Options{Run: "test"})
	t.Cleanup(e.Close)
	id := e.Start(engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "a")}, Dest: dst})
	j := wait(t, e, id, func(engine.Question) engine.Answer { return engine.StopJob })
	if j.State != engine.JobStopped || read(t, filepath.Join(dst, "a")) != "old" {
		t.Errorf("state %v", j.State)
	}
	if l := left(t, dst); len(l) > 0 {
		t.Errorf("left: %v", l)
	}
}

// Retry does again only what failed, deciding anew.
func TestRetry(t *testing.T) {
	src, dst := dirs(t)
	write(t, filepath.Join(src, "a"), "a")
	write(t, filepath.Join(src, "b"), "b")
	if err := os.Mkdir(filepath.Join(dst, "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	e := engine.New(&disk{}, engine.Options{Run: "test"})
	t.Cleanup(e.Close)
	j := runOn(t, e, engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "a"), filepath.Join(src, "b")}, Dest: dst}, nil)
	if len(j.Failed) != 1 || j.Failed[0].Source != filepath.Join(src, "b") {
		t.Fatalf("failed %s", failed(j))
	}
	if err := os.Remove(filepath.Join(dst, "b")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dst, "a"), "changed")
	id := e.Retry(j.ID)
	if id == 0 {
		t.Fatal("not tried again")
	}
	j = wait(t, e, id, nil)
	if !slices.Equal(j.Spec.Sources, []string{filepath.Join(src, "b")}) || j.State != engine.JobDone || len(j.Failed) > 0 {
		t.Fatalf("retry: sources %v, state %v, failed %s", j.Spec.Sources, j.State, failed(j))
	}
	if read(t, filepath.Join(dst, "b")) != "b" || read(t, filepath.Join(dst, "a")) != "changed" {
		t.Error("retry did more or less than what failed")
	}
}

// Delete removes a tree one item at a time; mkdir makes a directory, and
// fails where something is.
func TestDeleteAndMkdir(t *testing.T) {
	src, dst := dirs(t)
	write(t, filepath.Join(src, "d", "sub", "a"), "a")
	if err := os.Symlink(dst, filepath.Join(src, "d", "link")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dst, "keep"), "k")
	j := run(t, &disk{}, engine.JobSpec{Kind: engine.JobDelete, Sources: []string{filepath.Join(src, "d")}, Dest: src}, nil)
	if j.State != engine.JobDone || len(j.Failed) > 0 || exists(filepath.Join(src, "d")) {
		t.Fatalf("delete: state %v, failed %s", j.State, failed(j))
	}
	if read(t, filepath.Join(dst, "keep")) != "k" {
		t.Error("delete followed a link")
	}
	j = run(t, &disk{}, engine.JobSpec{Kind: engine.JobMkdir, Dest: filepath.Join(src, "new")}, nil)
	if j.State != engine.JobDone || len(j.Failed) > 0 {
		t.Fatalf("mkdir: failed %s", failed(j))
	}
	if fi, err := os.Stat(filepath.Join(src, "new")); err != nil || !fi.IsDir() {
		t.Error("not made")
	}
}

// Two jobs writing to one directory run one after the other.
func TestLanes(t *testing.T) {
	src, dst := dirs(t)
	write(t, filepath.Join(src, "a"), "new")
	write(t, filepath.Join(dst, "a"), "old")
	write(t, filepath.Join(src, "b"), "b")
	e := engine.New(&disk{}, engine.Options{Run: "test"})
	t.Cleanup(e.Close)
	first := e.Start(engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "a")}, Dest: dst})
	second := e.Start(engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "b")}, Dest: dst})
	// The first waits for its answer; the second waits for the first.
	deadline := time.Now().Add(5 * time.Second)
	for {
		js := e.Jobs()
		if len(js) == 2 && js[0].State == engine.JobAsking {
			if js[1].State != engine.JobWaiting {
				t.Fatalf("the second job is %v", js[1].State)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("jobs: %+v", js)
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.Answer(first, engine.Skip)
	if j := wait(t, e, second, nil); j.State != engine.JobDone {
		t.Errorf("the second job: %v", j.State)
	}
}

// A move that is to overwrite a file that is gone or changed keeps its
// source.
func TestMoveOverwriteKeepsTheSource(t *testing.T) {
	for _, noExchange := range []bool{false, true} {
		src, dst := dirs(t)
		write(t, filepath.Join(src, "a"), "mine")
		write(t, filepath.Join(dst, "a"), "old")
		d := &disk{noExchange: noExchange, beforeExchange: func(_, b string) {
			if err := os.Remove(b); err != nil {
				t.Error(err)
			}
			if err := os.Mkdir(b, 0o755); err != nil {
				t.Error(err)
			}
		}}
		j := run(t, d, engine.JobSpec{Kind: engine.JobMove, Sources: []string{filepath.Join(src, "a")}, Dest: dst}, func(engine.Question) engine.Answer { return engine.Overwrite })
		if !exists(filepath.Join(src, "a")) && !exists(filepath.Join(dst, "a")) {
			t.Fatalf("no exchange %v: the source is lost; failed %s, notes %v", noExchange, failed(j), j.Notes)
		}
		found := false
		_ = filepath.WalkDir(filepath.Dir(src), func(p string, de iofs.DirEntry, err error) error {
			if err == nil && !de.IsDir() && read(t, p) == "mine" {
				found = true
			}
			return nil
		})
		if !found {
			t.Errorf("no exchange %v: the source's content is lost; failed %s, notes %v", noExchange, failed(j), j.Notes)
		}
	}
}

// A link to a directory is copied as a link, not refused as a copy into
// itself.
func TestCopyALinkToItsOwnDirectory(t *testing.T) {
	src, dst := dirs(t)
	if err := os.Symlink(dst, filepath.Join(src, "to-dst")); err != nil {
		t.Fatal(err)
	}
	j := run(t, &disk{}, engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "to-dst")}, Dest: dst}, nil)
	if len(j.Failed) > 0 {
		t.Fatalf("failed %s", failed(j))
	}
	if target, err := os.Readlink(filepath.Join(dst, "to-dst")); err != nil || target != dst {
		t.Errorf("the link: %q, %v", target, err)
	}
}

// A trash job runs the command for all its sources, and a source still
// there after it, or in a run that failed, failed.
func TestTrash(t *testing.T) {
	src, _ := dirs(t)
	for _, n := range []string{"a", "b", "c"} {
		write(t, filepath.Join(src, n), n)
	}
	var got []string
	e := engine.New(&disk{}, engine.Options{Run: "test", Trash: func(_ context.Context, paths []string) error {
		got = paths
		if err := os.Remove(paths[0]); err != nil {
			return err
		}
		return &model.PathsError{Paths: paths[2:], Err: errors.New("refused")}
	}})
	t.Cleanup(e.Close)
	sources := []string{filepath.Join(src, "a"), filepath.Join(src, "b"), filepath.Join(src, "c")}
	j := runOn(t, e, engine.JobSpec{Kind: engine.JobTrash, Sources: sources, Dest: src}, nil)
	if !slices.Equal(got, sources) {
		t.Errorf("the command got %v", got)
	}
	if j.Items != 1 || len(j.Failed) != 2 || j.Failed[0].Source != sources[1] || j.Failed[1].Err.Error() != "refused" {
		t.Errorf("items %d, failed %s", j.Items, failed(j))
	}
	j = run(t, &disk{}, engine.JobSpec{Kind: engine.JobTrash, Sources: sources[1:2], Dest: src}, nil)
	if len(j.Failed) != 1 || !exists(sources[1]) {
		t.Errorf("without a command: failed %s", failed(j))
	}
}

// A directory that does not empty, as when a file is added while it is
// deleted, fails the delete.
func TestDeleteTellsADirectoryLeft(t *testing.T) {
	src, _ := dirs(t)
	write(t, filepath.Join(src, "d", "a"), "a")
	d := &disk{}
	e := engine.New(&rmdirFails{disk: d}, engine.Options{Run: "test"})
	t.Cleanup(e.Close)
	j := runOn(t, e, engine.JobSpec{Kind: engine.JobDelete, Sources: []string{filepath.Join(src, "d")}, Dest: src}, nil)
	if len(j.Failed) != 1 || !exists(filepath.Join(src, "d")) {
		t.Errorf("failed %s", failed(j))
	}
}

type rmdirFails struct{ *disk }

func (r *rmdirFails) RemoveTree(ctx context.Context, path string, removed func(string, int64)) error {
	return &os.PathError{Op: "rmdir", Path: path, Err: iofs.ErrExist}
}

// An exchange whose outcome is not known removes nothing: the temporary
// name may hold the file that was at the destination.
func TestUnknownExchangeRemovesNothing(t *testing.T) {
	src, dst := dirs(t)
	write(t, filepath.Join(src, "a"), "new")
	write(t, filepath.Join(dst, "a"), "old")
	j := run(t, &disk{network: true, exchangeMaybe: true}, engine.JobSpec{Kind: engine.JobCopy, Sources: []string{filepath.Join(src, "a")}, Dest: dst}, func(engine.Question) engine.Answer { return engine.Overwrite })
	if j.State != engine.JobUnsure {
		t.Fatalf("state %v", j.State)
	}
	var contents []string
	es, _ := os.ReadDir(dst)
	for _, e := range es {
		contents = append(contents, read(t, filepath.Join(dst, e.Name())))
	}
	slices.Sort(contents)
	if !slices.Equal(contents, []string{"new", "old"}) {
		t.Errorf("the destination holds %q", contents)
	}
}

// A move keeps a source directory whose extended attributes hold content,
// when it merges into a directory there.
func TestMoveKeepsADirectoryWithContentAttributes(t *testing.T) {
	for _, cross := range []bool{false, true} {
		src, dst := dirs(t)
		write(t, filepath.Join(src, "d", "a"), "a")
		write(t, filepath.Join(dst, "d", "b"), "b")
		name := "user.tfx.test"
		if runtime.GOOS == "darwin" {
			name = "org.example.tfx"
		}
		if err := unix.Setxattr(filepath.Join(src, "d"), name, []byte("v"), 0); err != nil {
			t.Skip("no extended attributes here:", err)
		}
		d := &disk{}
		if cross {
			d.crossDevice = src
		}
		j := run(t, d, engine.JobSpec{Kind: engine.JobMove, Sources: []string{filepath.Join(src, "d")}, Dest: dst}, nil)
		if !exists(filepath.Join(src, "d")) || read(t, filepath.Join(dst, "d", "a")) != "a" || len(j.Notes) == 0 {
			t.Errorf("across volumes %v: the source directory is gone, or not told of; notes %v, failed %s", cross, j.Notes, failed(j))
		}
	}
}

// A file put at a source's name between its check and its deletion, after
// a move across volumes, is not deleted; nor is a source whose extended
// attributes changed after it was copied.
func TestMoveAcrossVolumesDeletesOnlyWhatWasCopied(t *testing.T) {
	src, dst := dirs(t)
	write(t, filepath.Join(src, "a"), "a")
	write(t, filepath.Join(src, "b"), "b")
	name := "user.tfx.test"
	if runtime.GOOS == "darwin" {
		name = "org.example.tfx"
	}
	d := &disk{crossDevice: src}
	xattrs := true
	d.afterCopy = func(s, _ string) {
		if filepath.Base(s) == "b" {
			xattrs = unix.Setxattr(s, name, []byte("added"), 0) == nil
		}
	}
	d.beforeCommit = func(from, to string) {
		if filepath.Base(from) == "a" && strings.HasPrefix(filepath.Base(to), engine.OldPrefix) {
			// Another program saves a anew, just before it goes aside.
			write(t, from+".x", "theirs")
			if err := os.Rename(from+".x", from); err != nil {
				t.Error(err)
			}
		}
	}
	j := run(t, d, engine.JobSpec{Kind: engine.JobMove, Sources: []string{filepath.Join(src, "a"), filepath.Join(src, "b")}, Dest: dst}, nil)
	if read(t, filepath.Join(src, "a")) != "theirs" || read(t, filepath.Join(dst, "a")) != "a" {
		t.Errorf("the file put at a is lost; notes %v", j.Notes)
	}
	if xattrs && !exists(filepath.Join(src, "b")) {
		t.Errorf("b went with an attribute not copied; notes %v", j.Notes)
	}
	if l := left(t, src); len(l) > 0 {
		t.Errorf("left: %v", l)
	}
}

// An extract's name is never one that leaves the destination.
func TestExtractName(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "src", "f"), "x")
	if err := os.Mkdir(filepath.Join(dir, "out"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, as := range []string{"..", ".", "a/b"} {
		j := run(t, &disk{}, engine.JobSpec{Kind: engine.JobExtract, Sources: []string{filepath.Join(dir, "src")}, Dest: filepath.Join(dir, "out"), As: as}, nil)
		if len(j.Failed) != 1 || !strings.Contains(j.Failed[0].Err.Error(), "not a name") {
			t.Errorf("%q: %v %v", as, j.State, j.Failed)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "f")); err == nil {
		t.Error("written above the destination")
	}
}
