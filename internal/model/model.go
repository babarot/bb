// Package model holds the values passed between packages: a directory's
// entries as they were read, and the volume they are on. It has no
// behavior and imports nothing of tfx's, so every layer can use it.
package model

import (
	"errors"
	"io/fs"
	"strings"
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
	// smbfs, ext4, cifs. It is for the log and the list of volumes.
	FSType string
	// MountPoint is where the volume is mounted.
	MountPoint string
	// ReadOnly is true for what nothing is written to, as the inside of
	// an archive.
	ReadOnly bool

	// What the list of volumes shows, as the mount table holds it; a
	// volume looked up for a path leaves them unset.
	//
	// Size and Free are the volume's bytes, all and free to use; 0 when
	// not known.
	Size, Free uint64
	// Disk names the disk the volume is on, as the system calls it
	// (disk3, nvme0n1); "" when it is not a disk of this machine.
	Disk string
	// Hidden is true for a volume the system keeps out of the places a
	// person goes to, as Finder does: the system's own volumes, and
	// those that are not file systems of files.
	Hidden bool
}

// Listing is a directory as it was read. It is not changed once it is
// handed over: a new read makes a new one.
type Listing struct {
	Path    string
	Volume  Volume
	Entries []Entry
	ReadAt  time.Time
	// Partial is a listing of names and kinds alone, sent first where
	// reading the rest takes one call per entry: sizes, times and the rest
	// follow in the listing after it.
	Partial bool
}

// Identity is what tells one file from another: the device and the inode
// of a path, as Lstat says, and its kind. Exists is false when nothing is
// at the path.
type Identity struct {
	Exists   bool
	Kind     Kind
	Dev, Ino uint64
	// Size, ModTime and Perm are what tell that a file was changed since
	// it was looked at.
	Size    int64
	ModTime time.Time
	Perm    fs.FileMode
}

// Same reports whether a and b are the same file.
func (a Identity) Same(b Identity) bool {
	return a.Exists && b.Exists && a.Dev == b.Dev && a.Ino == b.Ino
}

// Unchanged reports whether b is the file a was, as it was: the same file,
// of the same size, last written at the same time. It is what is checked
// before a file is replaced or deleted, so that one changed or put in its
// place since it was looked at is not lost.
func (a Identity) Unchanged(b Identity) bool {
	return a.Same(b) && a.Kind == b.Kind && a.Size == b.Size && a.ModTime.Equal(b.ModTime)
}

// The errors the file system says, as the engine and the policy read them,
// without knowing the system calls behind them. A file in the way is
// io/fs.ErrExist, and a volume that cannot do something errors.ErrUnsupported.
var (
	// ErrCrossDevice says a rename crosses volumes: a move is a copy then.
	ErrCrossDevice = errors.New("on another volume")
	// ErrMaybeDone says an operation failed in a way that does not tell
	// whether it took effect, such as a timeout or a lost connection: on a
	// network volume, the server may have done it and the answer been
	// lost. Nothing is cleaned up or tried again after it.
	ErrMaybeDone = errors.New("may have taken effect")
)

// CopyResult is what a copy says beyond its error.
type CopyResult struct {
	// Warnings are what was not copied that does not make the copy fail:
	// a mode, a time, an extended attribute the system keeps for itself.
	Warnings []string
	// Lost is true when an extended attribute that holds content, such as
	// a resource fork, could not be copied: a move then keeps the source.
	Lost bool
}

// PathsError is a failure of an operation on several paths at once, such
// as one run of the trash command.
type PathsError struct {
	Paths []string
	Err   error
}

func (e *PathsError) Error() string { return e.Err.Error() }
func (e *PathsError) Unwrap() error { return e.Err }

// ArchiveMark follows the path of a zip file to name its inside, which is
// shown as a directory: /d/a.zip: is its top, /d/a.zip:/x/y.txt a file in
// it. filepath.Dir and filepath.Join work on these paths as on others.
const ArchiveMark = ":"

// SplitArchive splits a path inside a zip into the path of the zip and the
// path in it ("" for its top); ok is false for a path on the disk. Only
// the first zip counts: a zip in a zip is a file.
func SplitArchive(path string) (zip, inner string, ok bool) {
	lower := strings.ToLower(path)
	for i := 0; ; {
		j := strings.Index(lower[i:], ".zip"+ArchiveMark)
		if j < 0 {
			return "", "", false
		}
		end := i + j + len(".zip")
		rest := path[end+len(ArchiveMark):]
		if rest == "" || rest[0] == '/' {
			return path[:end], strings.TrimPrefix(rest, "/"), true
		}
		i = end
	}
}

// IsZip reports whether name is that of a zip file, which opens as a
// directory.
func IsZip(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".zip")
}
