//go:build darwin || linux

package fs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/unix"
)

// RemoveTree deletes the file, link or directory at path, and what is in
// a directory, one item at a time. It walks by open directories, never by
// path: a directory in the tree swapped for a link meanwhile is not
// followed, so nothing outside the tree is deleted. removed is told of
// each item deleted, with its size. A directory that does not empty, as
// when a file is added to it meanwhile, fails it, as does a directory
// that is not the one looked at.
func (Disk) RemoveTree(ctx context.Context, path string, removed func(path string, size int64)) error {
	dir, base := filepath.Split(filepath.Clean(path))
	if dir == "" {
		dir = "."
	}
	dfd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return classify("open", dir, "", err)
	}
	defer unix.Close(dfd)
	return removeAt(ctx, dfd, base, path, removed, 0)
}

// maxTreeDepth is the deepest RemoveTree goes.
const maxTreeDepth = 256

func removeAt(ctx context.Context, dfd int, name, path string, removed func(string, int64), depth int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if depth > maxTreeDepth {
		return fmt.Errorf("%s: deeper than %d directories", path, maxTreeDepth)
	}
	var st unix.Stat_t
	if err := unix.Fstatat(dfd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		if errors.Is(err, syscall.ENOENT) {
			return nil
		}
		return classify("lstat", path, "", err)
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR {
		if err := unix.Unlinkat(dfd, name, 0); err != nil {
			return classify("unlink", path, "", err)
		}
		removed(path, st.Size)
		return nil
	}
	fd, err := unix.Openat(dfd, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return classify("open", path, "", err)
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	var now unix.Stat_t
	if err := unix.Fstat(fd, &now); err != nil {
		return classify("stat", path, "", err)
	}
	if now.Dev != st.Dev || now.Ino != st.Ino {
		return fmt.Errorf("%s: changed while it was deleted", path)
	}
	names, err := f.Readdirnames(-1)
	if err != nil {
		return classify("readdir", path, "", err)
	}
	for _, n := range names {
		if err := removeAt(ctx, fd, n, filepath.Join(path, n), removed, depth+1); err != nil {
			return err
		}
	}
	if err := unix.Unlinkat(dfd, name, unix.AT_REMOVEDIR); err != nil {
		return classify("rmdir", path, "", err)
	}
	removed(path, 0)
	return nil
}

// XattrsKept reports whether every extended attribute of src that holds
// content, one the system does not keep for itself, is on dst with the
// same value: when not, a move that would take src away keeps it. When
// they cannot be read, it reports false with the error.
func (Disk) XattrsKept(src, dst string) (bool, error) {
	names, err := listxattr(src)
	if err != nil {
		return false, classify("listxattr", src, "", err)
	}
	for _, n := range names {
		if systemXattr(n) {
			continue
		}
		a, err := getxattr(src, n)
		if err != nil {
			return false, classify("getxattr", src, "", err)
		}
		b, err := getxattr(dst, n)
		if err != nil || !bytes.Equal(a, b) {
			return false, nil
		}
	}
	return true, nil
}
