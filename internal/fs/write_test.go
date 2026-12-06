//go:build darwin || linux

package fs

import (
	"context"
	"errors"
	iofs "io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
	"time"

	"golang.org/x/sys/unix"

	"github.com/babarot/tfx/internal/model"
)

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

// Commit gives a file or a directory a free name, and never one taken.
func TestCommitNeverReplaces(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	write(t, a, "a")
	write(t, b, "b")
	if err := (Disk{}).Commit(a, b); !errors.Is(err, iofs.ErrExist) {
		t.Fatalf("onto b: %v", err)
	}
	if read(t, b) != "b" || read(t, a) != "a" {
		t.Fatal("a file was replaced")
	}
	d, e := filepath.Join(dir, "d"), filepath.Join(dir, "e")
	if err := os.MkdirAll(filepath.Join(d, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(e, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := (Disk{}).Commit(d, e); !errors.Is(err, iofs.ErrExist) {
		t.Fatalf("a directory onto an empty one: %v", err)
	}
	if err := (Disk{}).Commit(d, filepath.Join(dir, "f")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "f", "x")); err != nil {
		t.Error(err)
	}
}

// On a volume with neither an exclusive rename nor links, the name is
// taken with an empty file or directory first, and renamed over.
func TestCommitOverPlaceholder(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	write(t, a, "a")
	if err := commitOverPlaceholder(a, b, false); err != nil {
		t.Fatal(err)
	}
	if read(t, b) != "a" {
		t.Error("b is not a")
	}
	write(t, a, "new")
	if err := commitOverPlaceholder(a, b, false); !errors.Is(err, iofs.ErrExist) {
		t.Fatalf("onto b: %v", err)
	}
	if read(t, b) != "a" || read(t, a) != "new" {
		t.Error("a file was replaced")
	}
	d := filepath.Join(dir, "d")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	err := commitOverPlaceholder(d, filepath.Join(dir, "e"), true)
	// A rename onto an empty directory is refused by some volumes, APFS
	// among them; the placeholder is taken away then.
	if err != nil {
		if _, serr := os.Stat(filepath.Join(dir, "e")); !errors.Is(serr, iofs.ErrNotExist) {
			t.Errorf("the placeholder stays after %v", err)
		}
	}
}

// Exchange swaps two files in one step.
func TestExchange(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	write(t, a, "a")
	write(t, b, "b")
	if err := (Disk{}).Exchange(a, b); err != nil {
		if errors.Is(err, errors.ErrUnsupported) {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	if read(t, a) != "b" || read(t, b) != "a" {
		t.Error("not swapped")
	}
}

// A copy holds the content, the mode, the time and the extended
// attributes; it fails onto a file that is there, and when stopped it
// leaves nothing.
func TestCopyFile(t *testing.T) {
	dir := t.TempDir()
	src, tmp := filepath.Join(dir, "src"), filepath.Join(dir, ".tmp")
	write(t, src, "content")
	if err := os.Chmod(src, 0o751); err != nil {
		t.Fatal(err)
	}
	mt := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(src, mt, mt); err != nil {
		t.Fatal(err)
	}
	xattr := "user.tfx.test"
	if runtime.GOOS == "darwin" {
		xattr = "org.example.tfx"
	}
	hasXattr := unix.Setxattr(src, xattr, []byte("v"), 0) == nil
	var n int64
	res, err := Disk{}.CopyFile(context.Background(), src, tmp, func(d int64) { n += d })
	if err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(tmp)
	if read(t, tmp) != "content" || n != 7 || fi.Mode().Perm() != 0o751 || !fi.ModTime().Equal(mt) {
		t.Errorf("copy: %q, %d bytes told, mode %v, time %v, warnings %v", read(t, tmp), n, fi.Mode(), fi.ModTime(), res.Warnings)
	}
	if hasXattr {
		if v, err := getxattr(tmp, xattr); err != nil || string(v) != "v" {
			t.Errorf("xattr: %q, %v", v, err)
		}
	}
	if _, err := (Disk{}).CopyFile(context.Background(), src, tmp, func(int64) {}); !errors.Is(err, iofs.ErrExist) {
		t.Errorf("onto a file: %v", err)
	}

	// The write itself, as on a volume that does not clone.
	noClone = true
	t.Cleanup(func() { noClone = false })
	written := filepath.Join(dir, ".written")
	if _, err := (Disk{}).CopyFile(context.Background(), src, written, func(int64) {}); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(written); read(t, written) != "content" || fi.Mode().Perm() != 0o751 || !fi.ModTime().Equal(mt) {
		t.Errorf("written: mode %v, time %v", fi.Mode(), fi.ModTime())
	}
	if hasXattr {
		if v, err := getxattr(written, xattr); err != nil || string(v) != "v" {
			t.Errorf("written xattr: %q, %v", v, err)
		}
	}

	big := filepath.Join(dir, "big")
	write(t, big, string(make([]byte, 3<<20)))
	ctx, cancel := context.WithCancel(context.Background())
	stopped := filepath.Join(dir, ".stopped")
	_, err = Disk{}.CopyFile(ctx, big, stopped, func(int64) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("stopped: %v", err)
	}
	if _, err := os.Lstat(stopped); !errors.Is(err, iofs.ErrNotExist) {
		t.Error("a stopped copy left its file")
	}
}

// A directory gets its mode once what is in it is written.
func TestCopyMeta(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	for _, d := range []string{src, dst} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(src, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(src, 0o755); _ = os.Chmod(dst, 0o755) })
	if _, err := (Disk{}).CopyMeta(src, dst); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(dst); fi.Mode().Perm() != 0o500 {
		t.Errorf("mode %v", fi.Mode())
	}
}

func TestSmallWrites(t *testing.T) {
	dir := t.TempDir()
	d := Disk{}
	p := filepath.Join(dir, "d")
	if err := d.Mkdir(p); err != nil {
		t.Fatal(err)
	}
	if err := d.Mkdir(p); !errors.Is(err, iofs.ErrExist) {
		t.Errorf("mkdir again: %v", err)
	}
	l := filepath.Join(dir, "l")
	if err := d.Symlink("d", l); err != nil {
		t.Fatal(err)
	}
	if err := d.Symlink("x", l); !errors.Is(err, iofs.ErrExist) {
		t.Errorf("symlink again: %v", err)
	}
	if got, err := d.Readlink(l); got != "d" || err != nil {
		t.Errorf("readlink: %q, %v", got, err)
	}
	if err := d.Remove(p); err == nil {
		t.Error("Remove removed a directory")
	}
	write(t, filepath.Join(p, "f"), "")
	if err := d.Rmdir(p); !errors.Is(err, iofs.ErrExist) {
		t.Errorf("rmdir of a full directory: %v", err)
	}
	if err := d.Remove(l); err != nil {
		t.Error(err)
	}
	if id, _ := d.Identify(filepath.Join(p, "f")); !id.Exists || id.Kind != model.KindFile || id.Size != 0 {
		t.Errorf("identity: %+v", id)
	}
}

func TestClassify(t *testing.T) {
	for _, tt := range []struct {
		err  error
		kind error
	}{
		{syscall.EEXIST, iofs.ErrExist},
		{syscall.EXDEV, model.ErrCrossDevice},
		{syscall.ENOTSUP, errors.ErrUnsupported},
		{syscall.ETIMEDOUT, model.ErrMaybeDone},
		{syscall.ESTALE, model.ErrMaybeDone},
	} {
		if err := classify("rename", "a", "b", tt.err); !errors.Is(err, tt.kind) || !errors.Is(err, tt.err) {
			t.Errorf("classify(%v) = %v", tt.err, err)
		}
	}
	if err := classify("open", "a", "", syscall.EACCES); !errors.Is(err, iofs.ErrPermission) {
		t.Errorf("EACCES: %v", err)
	}
}

// RemoveTree deletes a tree, and nothing a link in it points to.
func TestRemoveTree(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(root, "outside")
	write(t, outside, "keep")
	d := filepath.Join(root, "d")
	if err := os.MkdirAll(filepath.Join(d, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(d, "sub", "a"), "a")
	if err := os.Symlink(root, filepath.Join(d, "up")); err != nil {
		t.Fatal(err)
	}
	var removed []string
	if err := (Disk{}).RemoveTree(context.Background(), d, func(p string, _ int64) { removed = append(removed, p) }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(d); !errors.Is(err, iofs.ErrNotExist) {
		t.Error("the tree stays")
	}
	if read(t, outside) != "keep" || len(removed) != 4 {
		t.Errorf("removed %v", removed)
	}
	if err := (Disk{}).RemoveTree(context.Background(), filepath.Join(root, "none"), func(string, int64) {}); err != nil {
		t.Errorf("a path not there: %v", err)
	}
}

// A directory swapped for a link to another while it is deleted is not
// followed.
func TestRemoveTreeDoesNotFollowASwap(t *testing.T) {
	root := t.TempDir()
	other := filepath.Join(root, "other")
	write(t, filepath.Join(other, "precious"), "p")
	d := filepath.Join(root, "d")
	write(t, filepath.Join(d, "a", "x"), "x")
	write(t, filepath.Join(d, "b", "y"), "y")
	swapped := false
	err := (Disk{}).RemoveTree(context.Background(), d, func(p string, _ int64) {
		n := filepath.Base(p)
		if swapped || filepath.Dir(p) != d || (n != "a" && n != "b") {
			return
		}
		// Once one is gone, the other is swapped for a link to other.
		swapped = true
		next := filepath.Join(d, map[string]string{"a": "b", "b": "a"}[n])
		if err := os.RemoveAll(next); err != nil {
			t.Error(err)
		}
		if err := os.Symlink(other, next); err != nil {
			t.Error(err)
		}
	})
	if !swapped {
		t.Fatal("not swapped")
	}
	if read(t, filepath.Join(other, "precious")) != "p" {
		t.Errorf("a file outside the tree was deleted (%v)", err)
	}
}

// Without an exclusive rename, a temporary file is committed by a link
// then an unlink, which fails too when the name is taken.
func TestCommitByLink(t *testing.T) {
	noExclusive = true
	t.Cleanup(func() { noExclusive = false })
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	write(t, a, "a")
	write(t, b, "b")
	if err := (Disk{}).CommitTemp(a, b); !errors.Is(err, iofs.ErrExist) {
		t.Fatalf("onto b: %v", err)
	}
	if read(t, a) != "a" || read(t, b) != "b" {
		t.Fatal("a file was replaced")
	}
	c := filepath.Join(dir, "c")
	if err := (Disk{}).CommitTemp(a, c); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(a); !errors.Is(err, iofs.ErrNotExist) || read(t, c) != "a" {
		t.Error("not moved by a link")
	}
	// A directory takes an empty directory as placeholder, and is
	// renamed over it.
	d := filepath.Join(dir, "d")
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(d, "in"), "in")
	if err := (Disk{}).Commit(d, filepath.Join(dir, "e")); err != nil {
		t.Fatalf("directory: %v", err)
	}
	if read(t, filepath.Join(dir, "e", "in")) != "in" {
		t.Error("the directory was not moved")
	}
	// Nor over a directory that is there.
	if err := os.Mkdir(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := (Disk{}).Commit(d, filepath.Join(dir, "e")); !errors.Is(err, iofs.ErrExist) {
		t.Fatalf("onto e: %v", err)
	}
	if read(t, filepath.Join(dir, "e", "in")) != "in" {
		t.Error("a directory was replaced")
	}
}

// Without an exclusive rename, any other file is committed over an empty
// placeholder, never by a link: its inode moves in one step.
func TestCommitWithoutExclusiveRename(t *testing.T) {
	noExclusive = true
	t.Cleanup(func() { noExclusive = false })
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	write(t, a, "a")
	before, _ := (Disk{}).Identify(a)
	if err := (Disk{}).Commit(a, b); err != nil {
		t.Fatal(err)
	}
	after, _ := (Disk{}).Identify(b)
	if !before.Same(after) || read(t, b) != "a" {
		t.Error("not moved as the same file")
	}
	write(t, a, "new")
	if err := (Disk{}).Commit(a, b); !errors.Is(err, iofs.ErrExist) || read(t, b) != "a" {
		t.Errorf("onto b: %v", err)
	}
}

func TestReadHead(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f")
	write(t, p, "0123456789")
	if got, err := (Disk{}).ReadHead(context.Background(), p, 4); string(got) != "0123" || err != nil {
		t.Errorf("head: %q, %v", got, err)
	}
	if got, err := (Disk{}).ReadHead(context.Background(), p, 100); string(got) != "0123456789" || err != nil {
		t.Errorf("all: %q, %v", got, err)
	}
	if _, err := (Disk{}).ReadHead(context.Background(), dir, 4); err == nil {
		t.Error("a directory was read")
	}
	fifo := filepath.Join(dir, "fifo")
	if err := unix.Mkfifo(fifo, 0o600); err == nil {
		if _, err := (Disk{}).ReadHead(context.Background(), fifo, 4); err == nil {
			t.Error("a pipe was read")
		}
	}
}

// WriteNew writes a new file with the mode and time given, never over one
// there, and leaves nothing when the read fails.
func TestWriteNew(t *testing.T) {
	dir := t.TempDir()
	tmp := filepath.Join(dir, "tmp")
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	var n int64
	res, err := Disk{}.WriteNew(context.Background(), strings.NewReader("hello"), "a.zip:/x", tmp, 0o640, when, func(k int64) { n += k })
	if err != nil || len(res.Warnings) > 0 || n != 5 {
		t.Fatal(res, err, n)
	}
	fi, _ := os.Stat(tmp)
	if b, _ := os.ReadFile(tmp); string(b) != "hello" || fi.Mode().Perm() != 0o640 || !fi.ModTime().Equal(when) {
		t.Errorf("%q %v %v", b, fi.Mode(), fi.ModTime())
	}
	if _, err := (Disk{}).WriteNew(context.Background(), strings.NewReader("x"), "y", tmp, 0o644, when, func(int64) {}); !errors.Is(err, iofs.ErrExist) {
		t.Errorf("over a file there: %v", err)
	}
	bad := filepath.Join(dir, "bad")
	if _, err := (Disk{}).WriteNew(context.Background(), iotest.ErrReader(errors.New("broken")), "y", bad, 0o644, when, func(int64) {}); err == nil {
		t.Error("a failed read wrote")
	}
	if _, err := os.Lstat(bad); err == nil {
		t.Error("a failed write was left")
	}
}

// Without an exclusive rename, the placeholder taking a name is checked
// before the rename over it: a file another program put at the name in
// that moment is not replaced, and a rename that fails leaves nothing of
// the placeholder, nor of what another program wrote into it.
func TestPlaceholderTakenMeanwhile(t *testing.T) {
	noExclusive = true
	t.Cleanup(func() { noExclusive, placeholderAt = false, nil })
	for _, dir := range []bool{false, true} {
		root := t.TempDir()
		from, to := filepath.Join(root, "from"), filepath.Join(root, "to")
		mk := func() {
			if dir {
				if err := os.Mkdir(from, 0o755); err != nil {
					t.Fatal(err)
				}
				write(t, filepath.Join(from, "in"), "in")
			} else {
				write(t, from, "from")
			}
		}

		// Another file in the placeholder's place.
		mk()
		placeholderAt = func(step placeholderStep, to string) {
			if step == placeholderMade {
				_ = os.Remove(to)
				write(t, to, "theirs")
			}
		}
		if err := (Disk{}).Commit(from, to); !errors.Is(err, iofs.ErrExist) {
			t.Errorf("dir %v: committed over another file: %v", dir, err)
		}
		if _, err := os.Lstat(from); err != nil || read(t, to) != "theirs" {
			t.Errorf("dir %v: their file or the source was lost", dir)
		}
		_ = os.RemoveAll(to)
		_ = os.RemoveAll(from)

		// The source gone before the rename: the placeholder is removed.
		placeholderAt = func(step placeholderStep, _ string) {
			if step == placeholderChecked {
				_ = os.RemoveAll(from)
			}
		}
		mk()
		if err := (Disk{}).Commit(from, to); err == nil {
			t.Errorf("dir %v: committed a source that is gone", dir)
		}
		if _, err := os.Lstat(to); err == nil {
			t.Errorf("dir %v: the placeholder was left", dir)
		}

		// Written into by another program once checked, then the rename
		// fails: what they wrote stays.
		_ = os.RemoveAll(to)
		mk()
		placeholderAt = func(step placeholderStep, to string) {
			if step != placeholderChecked {
				return
			}
			_ = os.RemoveAll(from)
			if dir {
				write(t, filepath.Join(to, "theirs"), "theirs")
			} else if err := os.WriteFile(to, []byte("theirs"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := (Disk{}).Commit(from, to); err == nil || errors.Is(err, iofs.ErrExist) {
			t.Errorf("dir %v: not stopped by the rename: %v", dir, err)
		}
		got := to
		if dir {
			got = filepath.Join(to, "theirs")
		}
		if _, err := os.Lstat(got); err != nil || read(t, got) != "theirs" {
			t.Errorf("dir %v: what another program wrote was removed", dir)
		}
		placeholderAt = nil
	}
}
