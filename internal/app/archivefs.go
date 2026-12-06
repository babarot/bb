package app

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"sync"

	"github.com/babarot/tfx/internal/archive"
	"github.com/babarot/tfx/internal/engine"
	bbfs "github.com/babarot/tfx/internal/fs"
	"github.com/babarot/tfx/internal/model"
)

// archiveFS is the disk, with the inside of a zip (a path with
// model.ArchiveMark after the zip's) read from the zip as a read-only
// directory. The engine and its jobs then read an archive as any
// directory, and a copy out of one is a copy as any other.
type archiveFS struct {
	bbfs.Disk
	zips archive.Cache
}

var _ engine.FS = (*archiveFS)(nil)

// in calls f with the archive and the path in it when path is inside a
// zip, and reports whether it is.
func (a *archiveFS) in(path string, f func(z *archive.Archive, inner string) error) (bool, error) {
	zip, inner, ok := model.SplitArchive(path)
	if !ok {
		return false, nil
	}
	return true, a.zips.Use(zip, func(z *archive.Archive) error { return f(z, inner) })
}

// inside reports whether any of paths is inside a zip.
func inside(paths ...string) bool {
	for _, p := range paths {
		if _, _, ok := model.SplitArchive(p); ok {
			return true
		}
	}
	return false
}

func (a *archiveFS) ReadDir(ctx context.Context, path string) ([]model.Entry, error) {
	var es []model.Entry
	if ok, err := a.in(path, func(z *archive.Archive, inner string) (err error) {
		es, err = z.ReadDir(inner)
		return err
	}); ok {
		return es, err
	}
	return a.Disk.ReadDir(ctx, path)
}

func (a *archiveFS) Volume(path string) (model.Volume, error) {
	zip, _, ok := model.SplitArchive(path)
	if !ok {
		return a.Disk.Volume(path)
	}
	v, err := a.Disk.Volume(zip)
	v.FSType, v.ReadOnly = "zip", true
	return v, err
}

// Watch never tells of a change inside a zip: it is read as it was.
func (a *archiveFS) Watch(path string, entries int) (<-chan struct{}, func(), error) {
	if inside(path) {
		ch := make(chan struct{})
		var once sync.Once
		return ch, func() { once.Do(func() { close(ch) }) }, nil
	}
	return a.Disk.Watch(path, entries)
}

func (a *archiveFS) Identify(path string) (model.Identity, error) {
	var id model.Identity
	if ok, err := a.in(path, func(z *archive.Archive, inner string) (err error) {
		id, err = z.Identify(inner)
		return err
	}); ok {
		return id, err
	}
	return a.Disk.Identify(path)
}

func (a *archiveFS) RealPath(path string) (string, error) {
	zip, inner, ok := model.SplitArchive(path)
	if !ok {
		return a.Disk.RealPath(path)
	}
	real, err := a.Disk.RealPath(zip)
	if err != nil {
		return "", err
	}
	return filepath.Join(real+model.ArchiveMark, inner), nil
}

func (a *archiveFS) ReadHead(ctx context.Context, path string, n int) ([]byte, error) {
	var b []byte
	if ok, err := a.in(path, func(z *archive.Archive, inner string) error {
		r, err := z.Open(inner)
		if err != nil {
			return err
		}
		defer r.Close()
		b, err = io.ReadAll(io.LimitReader(r, int64(n)))
		return err
	}); ok {
		return b, err
	}
	return a.Disk.ReadHead(ctx, path, n)
}

// CopyFile writes a file of a zip as the disk writes a file.
func (a *archiveFS) CopyFile(ctx context.Context, src, tmp string, progress func(int64)) (model.CopyResult, error) {
	if inside(tmp) {
		return model.CopyResult{}, archive.ErrReadOnly
	}
	var res model.CopyResult
	if ok, err := a.in(src, func(z *archive.Archive, inner string) error {
		id, err := z.Identify(inner)
		if err != nil {
			return err
		}
		r, err := z.Open(inner)
		if err != nil {
			return err
		}
		defer r.Close()
		res, err = a.WriteNew(ctx, r, src, tmp, id.Perm, id.ModTime, progress)
		return err
	}); ok {
		return res, err
	}
	return a.Disk.CopyFile(ctx, src, tmp, progress)
}

func (a *archiveFS) CopyMeta(src, dst string) (model.CopyResult, error) {
	if inside(dst) {
		return model.CopyResult{}, archive.ErrReadOnly
	}
	var res model.CopyResult
	if ok, err := a.in(src, func(z *archive.Archive, inner string) error {
		id, err := z.Identify(inner)
		if err == nil {
			res = a.SetMeta(dst, src, id.Perm, id.ModTime)
		}
		return err
	}); ok {
		return res, err
	}
	return a.Disk.CopyMeta(src, dst)
}

// XattrsKept is true for a file of a zip, which has none.
func (a *archiveFS) XattrsKept(src, dst string) (bool, error) {
	if inside(src) {
		return true, nil
	}
	return a.Disk.XattrsKept(src, dst)
}

func (a *archiveFS) Readlink(path string) (string, error) {
	if inside(path) {
		return "", fmt.Errorf("%s: a link in an archive is not made", filepath.Base(path))
	}
	return a.Disk.Readlink(path)
}

// The writes refuse a path inside a zip.

func (a *archiveFS) Commit(from, to string) error {
	if inside(from, to) {
		return archive.ErrReadOnly
	}
	return a.Disk.Commit(from, to)
}

func (a *archiveFS) CommitTemp(tmp, to string) error {
	if inside(tmp, to) {
		return archive.ErrReadOnly
	}
	return a.Disk.CommitTemp(tmp, to)
}

func (a *archiveFS) Exchange(x, y string) error {
	if inside(x, y) {
		return archive.ErrReadOnly
	}
	return a.Disk.Exchange(x, y)
}

func (a *archiveFS) Mkdir(path string) error {
	if inside(path) {
		return archive.ErrReadOnly
	}
	return a.Disk.Mkdir(path)
}

func (a *archiveFS) Symlink(target, path string) error {
	if inside(path) {
		return archive.ErrReadOnly
	}
	return a.Disk.Symlink(target, path)
}

func (a *archiveFS) Remove(path string) error {
	if inside(path) {
		return archive.ErrReadOnly
	}
	return a.Disk.Remove(path)
}

func (a *archiveFS) Rmdir(path string) error {
	if inside(path) {
		return archive.ErrReadOnly
	}
	return a.Disk.Rmdir(path)
}

func (a *archiveFS) RemoveTree(ctx context.Context, path string, removed func(string, int64)) error {
	if inside(path) {
		return archive.ErrReadOnly
	}
	return a.Disk.RemoveTree(ctx, path, removed)
}
