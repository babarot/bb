//go:build darwin || linux

package fs

import (
	"errors"
	iofs "io/fs"
	"os"
	"syscall"

	"github.com/babarot/bb/internal/model"
)

// Identify says what is at path, without following a link there: nothing
// (Exists false, no error), or its kind, device and inode.
func (Disk) Identify(path string) (model.Identity, error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, iofs.ErrNotExist) {
		return model.Identity{}, nil
	}
	if err != nil {
		return model.Identity{}, err
	}
	id := model.Identity{Exists: true, Kind: kindOf(fi.Mode())}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		id.Dev = uint64(st.Dev) //nolint:unconvert,gosec // int32 on darwin; a device number is not negative
		id.Ino = uint64(st.Ino) //nolint:unconvert // uint32 on some systems
	}
	return id, nil
}

// RenameExclusive renames from to to only when nothing is at to, in one
// step the system checks: an entry that appears at to in between is never
// overwritten. It returns an error that is fs.ErrExist when something is
// at to, and errors.ErrUnsupported when the volume cannot rename so.
func (Disk) RenameExclusive(from, to string) error {
	err := renameExclusive(from, to)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, syscall.EEXIST):
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: iofs.ErrExist}
	case errors.Is(err, syscall.ENOTSUP), errors.Is(err, syscall.EINVAL), errors.Is(err, syscall.ENOSYS):
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: errors.ErrUnsupported}
	}
	return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
}

// Rename renames from to to, replacing what is at to. bb uses it only
// where to is from itself under another spelling (its case or its Unicode
// form changed), which an exclusive rename refuses as there.
func (Disk) Rename(from, to string) error {
	return os.Rename(from, to)
}
