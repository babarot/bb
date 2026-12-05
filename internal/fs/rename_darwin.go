package fs

import (
	"errors"
	"syscall"

	"golang.org/x/sys/unix"
)

func renameExclusive(from, to string) error {
	return unix.RenamexNp(from, to, unix.RENAME_EXCL)
}

func exchange(a, b string) error {
	return unix.RenamexNp(a, b, unix.RENAME_SWAP)
}

// clone copies src to the new file tmp by clonefile, which shares its
// blocks and keeps its extended attributes, mode and time. It reports
// false when the volume cannot, or the two are on different volumes, for
// the copy to be written instead.
func clone(src, tmp string) (bool, error) {
	err := unix.Clonefile(src, tmp, unix.CLONE_NOFOLLOW)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, syscall.EEXIST):
		return true, classify("clonefile", src, tmp, err)
	}
	return false, nil
}

func listxattrNoFollow(path string, dest []byte) (int, error) {
	return unix.Llistxattr(path, dest)
}
