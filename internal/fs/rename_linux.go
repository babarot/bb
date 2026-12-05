package fs

import "golang.org/x/sys/unix"

func renameExclusive(from, to string) error {
	return unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
}

func exchange(a, b string) error {
	return unix.Renameat2(unix.AT_FDCWD, a, unix.AT_FDCWD, b, unix.RENAME_EXCHANGE)
}

// clone reports false: the copy is written.
func clone(string, string) (bool, error) { return false, nil }

func listxattrNoFollow(path string, dest []byte) (int, error) {
	return unix.Llistxattr(path, dest)
}
