// Package recording is what the demo runs tfx on: a made-up home directory,
// written to a directory of its own with fixed contents and times, and a
// file system that shows it at /home/demo, so that a recording shows the
// same screen every time and nothing of the machine it was made on.
package recording

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	bbfs "github.com/babarot/tfx/internal/fs"
	"github.com/babarot/tfx/internal/model"
)

// Home is where the made-up home directory is shown.
const Home = "/home/demo"

// FS is the disk under Root shown at Home: every path in and out is moved
// between the two, and the volume is always a local one. It has only the
// methods the engine needs, so that none reaches the disk unmoved.
type FS struct {
	disk bbfs.Disk
	// Root is the directory the made-up files are in.
	Root string
	// Now is the demo's clock, which dates the directories it makes;
	// the system's when nil.
	Now func() time.Time
}

// real is where path is on the disk: always under Root, whatever path
// holds; anything outside the made-up home is under Root/.outside, where
// nothing is.
func (f FS) real(path string) string {
	path = filepath.Clean("/" + path)
	if path == Home {
		return f.Root
	}
	if rest, ok := strings.CutPrefix(path, Home+"/"); ok {
		return filepath.Join(f.Root, rest)
	}
	return filepath.Join(f.Root, ".outside", path)
}

func (f FS) shown(path string) string {
	if path == f.Root {
		return Home
	}
	if rest, ok := strings.CutPrefix(path, f.Root+"/"); ok {
		return Home + "/" + rest
	}
	return path
}

func (f FS) ReadDir(ctx context.Context, path string) ([]model.Entry, error) {
	return f.disk.ReadDir(ctx, f.real(path))
}

func (f FS) Volume(string) (model.Volume, error) {
	return model.Volume{FSType: "apfs", MountPoint: "/"}, nil
}

// Mounts is the one made-up volume the home directory is on.
func (f FS) Mounts() ([]model.Volume, error) {
	return []model.Volume{{FSType: "apfs", MountPoint: "/", Disk: "disk1", Size: 494 << 30, Free: 245 << 30}}, nil
}

func (f FS) Watch(path string, entries int) (<-chan struct{}, func(), error) {
	return f.disk.Watch(f.real(path), entries)
}

func (f FS) Identify(path string) (model.Identity, error) { return f.disk.Identify(f.real(path)) }
func (f FS) Commit(from, to string) error                 { return f.disk.Commit(f.real(from), f.real(to)) }
func (f FS) CommitTemp(tmp, to string) error {
	return f.disk.CommitTemp(f.real(tmp), f.real(to))
}
func (f FS) Exchange(a, b string) error { return f.disk.Exchange(f.real(a), f.real(b)) }
func (f FS) Mkdir(path string) error {
	if err := f.disk.Mkdir(f.real(path)); err != nil || f.Now == nil {
		return err
	}
	t := f.Now()
	return os.Chtimes(f.real(path), t, t)
}
func (f FS) Symlink(target, path string) error {
	if filepath.IsAbs(target) {
		target = f.real(target)
	}
	return f.disk.Symlink(target, f.real(path))
}

func (f FS) Readlink(path string) (string, error) {
	t, err := f.disk.Readlink(f.real(path))
	if filepath.IsAbs(t) {
		t = f.shown(t)
	}
	return t, err
}
func (f FS) Remove(path string) error { return f.disk.Remove(f.real(path)) }
func (f FS) Rmdir(path string) error  { return f.disk.Rmdir(f.real(path)) }
func (f FS) RealPath(path string) (string, error) {
	p, err := f.disk.RealPath(f.real(path))
	return f.shown(p), err
}

func (f FS) CopyFile(ctx context.Context, src, tmp string, progress func(int64)) (model.CopyResult, error) {
	return f.disk.CopyFile(ctx, f.real(src), f.real(tmp), progress)
}

func (f FS) CopyMeta(src, dst string) (model.CopyResult, error) {
	return f.disk.CopyMeta(f.real(src), f.real(dst))
}

func (f FS) RemoveTree(ctx context.Context, path string, removed func(string, int64)) error {
	return f.disk.RemoveTree(ctx, f.real(path), func(p string, n int64) { removed(f.shown(p), n) })
}

func (f FS) XattrsKept(src, dst string) (bool, error) {
	return f.disk.XattrsKept(f.real(src), f.real(dst))
}

func (f FS) ReadHead(ctx context.Context, path string, n int) ([]byte, error) {
	return f.disk.ReadHead(ctx, f.real(path), n)
}

// Trash moves paths into the made-up home's .Trash.
func (f FS) Trash(_ context.Context, paths []string) error {
	dir := filepath.Join(f.Root, ".Trash")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, p := range paths {
		if err := os.Rename(f.real(p), filepath.Join(dir, filepath.Base(p))); err != nil {
			return err
		}
	}
	return nil
}
