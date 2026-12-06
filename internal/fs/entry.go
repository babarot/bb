//go:build darwin || linux

package fs

import (
	iofs "io/fs"
	"syscall"

	"github.com/babarot/tfx/internal/model"
)

// entryOf is the entry of name from what Lstat says of it.
func entryOf(name string, fi iofs.FileInfo) model.Entry {
	e := model.Entry{
		Name:    name,
		Kind:    kindOf(fi.Mode()),
		Size:    fi.Size(),
		ModTime: fi.ModTime(),
		Perm:    fi.Mode().Perm(),
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		e.Inode = uint64(st.Ino) //nolint:unconvert // uint32 on some systems
	}
	return e
}

func kindOf(m iofs.FileMode) model.Kind {
	switch m.Type() {
	case 0:
		return model.KindFile
	case iofs.ModeDir:
		return model.KindDir
	case iofs.ModeSymlink:
		return model.KindSymlink
	}
	return model.KindOther
}
