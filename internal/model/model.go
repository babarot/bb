// Package model holds the values passed between packages: a directory's
// entries as they were read, and the volume they are on. It has no
// behavior and imports nothing of bb's, so every layer can use it.
package model

import (
	"io/fs"
	"time"
)

// Kind is what an entry is, as the directory says, without following a
// symbolic link.
type Kind uint8

const (
	KindFile Kind = iota
	KindDir
	KindSymlink
	// KindOther is a device, a socket, a named pipe, or what the system
	// could not say.
	KindOther
)

func (k Kind) String() string {
	switch k {
	case KindFile:
		return "file"
	case KindDir:
		return "dir"
	case KindSymlink:
		return "symlink"
	}
	return "other"
}

// Entry is one name in a directory.
type Entry struct {
	// Name is the name as the disk has it, bytes unchanged: it is what
	// opens the file. The screen makes its own name to show.
	Name string
	Kind Kind
	// Size is the size in bytes of a file, and of what a symbolic link
	// holds; the system's number for anything else.
	Size    int64
	ModTime time.Time
	// Perm is the permission bits.
	Perm fs.FileMode
	// Inode is the file's number on its volume; 0 when unknown.
	Inode uint64
}

// Volume is what a path is on.
type Volume struct {
	// Network is true for a volume reached over the network (SMB, NFS) or
	// through FUSE: reads can take seconds, and changes are not always
	// announced.
	Network bool
	// FSType is the file system's name, as the system writes it: apfs,
	// smbfs, ext4, cifs. It is for the log.
	FSType string
	// MountPoint is where the volume is mounted.
	MountPoint string
}

// Listing is a directory as it was read. It is not changed once it is
// handed over: a new read makes a new one.
type Listing struct {
	Path    string
	Volume  Volume
	Entries []Entry
	ReadAt  time.Time
}

// Identity is what tells one file from another: the device and the inode
// of a path, as Lstat says, and its kind. Exists is false when nothing is
// at the path.
type Identity struct {
	Exists   bool
	Kind     Kind
	Dev, Ino uint64
}

// Same reports whether a and b are the same file.
func (a Identity) Same(b Identity) bool {
	return a.Exists && b.Exists && a.Dev == b.Dev && a.Ino == b.Ino
}
