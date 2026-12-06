//go:build darwin || linux

package fs

import (
	"context"
	"errors"
	"fmt"
	"io"
	iofs "io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/babarot/tfx/internal/model"
)

// The writes tfx makes, each in one way that never replaces a file it was
// not told to: a file is written under a temporary name and given its
// name only by a step the system checks (Commit), a file is replaced only
// by swapping it out and keeping it until it is checked (Exchange), and a
// file is removed one at a time, never a tree at once.

// Identify says what is at path, without following a link there: nothing
// (Exists false, no error), or what tells the file and its state.
func (Disk) Identify(path string) (model.Identity, error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, iofs.ErrNotExist) {
		return model.Identity{}, nil
	}
	if err != nil {
		return model.Identity{}, classify("lstat", path, "", err)
	}
	return identityOf(fi), nil
}

func identityOf(fi iofs.FileInfo) model.Identity {
	id := model.Identity{Exists: true, Kind: kindOf(fi.Mode()), Size: fi.Size(), ModTime: fi.ModTime(), Perm: fi.Mode().Perm()}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		id.Dev = uint64(st.Dev) //nolint:unconvert,gosec // int32 on darwin; a device number is not negative
		id.Ino = uint64(st.Ino) //nolint:unconvert // uint32 on some systems
	}
	return id
}

// Commit gives the file or directory at from the name to, only if nothing
// is there: never replacing what is, even what appears there meanwhile.
// It is how a file is moved or renamed on one volume. It returns an error
// that is io/fs.ErrExist when something is at to, model.ErrCrossDevice
// when to is on another volume, and errors.ErrUnsupported when the volume
// has no way to do it.
//
// It uses the system's exclusive rename. On a volume without one, it
// takes the name first with an empty file or directory, made only if
// nothing is there, checks that it is still the empty one it made, and
// renames over it: the one window where another program could lose a
// file runs from taking the name to the rename, and covers only a file
// it put at that name in that moment. Each step moves from in one step, so a file
// another program puts at from meanwhile is never taken for it.
func (Disk) Commit(from, to string) error {
	err := exclusive(from, to)
	if err == nil || !unsupported(err) {
		return classify("rename", from, to, err)
	}
	fi, lerr := os.Lstat(from)
	if lerr != nil {
		return classify("lstat", from, "", lerr)
	}
	return commitOverPlaceholder(from, to, fi.IsDir())
}

// CommitTemp is Commit for a file tfx wrote under a temporary name, which
// no other program takes: on a volume without an exclusive rename it also
// links the file to its name and unlinks the temporary one, which fails
// when the name is taken. It is not for any other file: between the link
// and the unlink, a file another program put at from would be unlinked.
func (Disk) CommitTemp(tmp, to string) error {
	err := exclusive(tmp, to)
	if err == nil || !unsupported(err) {
		return classify("rename", tmp, to, err)
	}
	fi, lerr := os.Lstat(tmp)
	if lerr != nil {
		return classify("lstat", tmp, "", lerr)
	}
	if !fi.IsDir() && fi.Mode()&iofs.ModeSymlink == 0 {
		err = unix.Linkat(unix.AT_FDCWD, tmp, unix.AT_FDCWD, to, 0)
		if err == nil {
			return classify("unlink", tmp, "", unix.Unlink(tmp))
		}
		if !unsupported(err) && !errors.Is(err, syscall.EPERM) {
			return classify("link", tmp, to, err)
		}
	}
	return commitOverPlaceholder(tmp, to, fi.IsDir())
}

// exclusive renames from to to only if nothing is there; ENOTSUP where
// the volume, or a test, has no exclusive rename.
func exclusive(from, to string) error {
	if noExclusive {
		return syscall.ENOTSUP
	}
	return renameExclusive(from, to)
}

// commitOverPlaceholder takes the name to with an empty file or directory,
// made only if nothing is there, and renames from over it once it is
// checked to be still that empty one.
func commitOverPlaceholder(from, to string, dir bool) error {
	var made model.Identity
	if dir {
		if err := unix.Mkdir(to, 0o700); err != nil {
			return classify("mkdir", to, "", err)
		}
	} else {
		f, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return classify("create", to, "", err)
		}
		if err := f.Close(); err != nil {
			return classify("close", to, "", err)
		}
	}
	fi, err := os.Lstat(to)
	if err != nil {
		return classify("lstat", to, "", err)
	}
	made = identityOf(fi)
	if placeholderAt != nil {
		placeholderAt(placeholderMade, to)
	}
	// unmake removes the placeholder only while it is still the empty one
	// made here.
	unmake := func() {
		if fi, err := os.Lstat(to); err == nil && identityOf(fi).Unchanged(made) && empty(to, dir) {
			if dir {
				_ = unix.Rmdir(to)
			} else {
				_ = unix.Unlink(to)
			}
		}
	}
	fi, err = os.Lstat(to)
	if err != nil || !identityOf(fi).Unchanged(made) || !empty(to, dir) {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: iofs.ErrExist}
	}
	if placeholderAt != nil {
		placeholderAt(placeholderChecked, to)
	}
	// rename(2), not os.Rename, which refuses any directory at to before
	// the system is asked, empty or not.
	if err := unix.Rename(from, to); err != nil {
		unmake()
		// A volume that will not rename a directory over the empty one
		// cannot move it this way: telling it as a taken name would only
		// send the caller round again.
		if dir && (errors.Is(err, unix.EEXIST) || errors.Is(err, unix.ENOTEMPTY)) {
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: errors.ErrUnsupported}
		}
		return classify("rename", from, to, err)
	}
	return nil
}

// empty reports whether the file or directory at path holds nothing.
func empty(path string, dir bool) bool {
	if !dir {
		fi, err := os.Lstat(path)
		return err == nil && fi.Size() == 0
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	names, err := f.Readdirnames(1)
	return len(names) == 0 && errors.Is(err, io.EOF)
}

// Exchange swaps the files at a and b in one step: each name then has the
// other's file. It returns an error that is errors.ErrUnsupported when the
// volume cannot.
func (Disk) Exchange(a, b string) error {
	return classify("exchange", a, b, exchange(a, b))
}

// Mkdir makes the directory path, failing with io/fs.ErrExist when
// something is there.
func (Disk) Mkdir(path string) error {
	return classify("mkdir", path, "", unix.Mkdir(path, 0o755))
}

// Symlink makes a symbolic link at path to target, failing with
// io/fs.ErrExist when something is there.
func (Disk) Symlink(target, path string) error {
	return classify("symlink", target, path, unix.Symlink(target, path))
}

// Readlink is where the symbolic link at path points.
func (Disk) Readlink(path string) (string, error) {
	t, err := os.Readlink(path)
	return t, classify("readlink", path, "", err)
}

// Remove removes the file or symbolic link at path, never a directory.
func (Disk) Remove(path string) error {
	return classify("unlink", path, "", unix.Unlink(path))
}

// Rmdir removes the directory at path, only when it is empty.
func (Disk) Rmdir(path string) error {
	return classify("rmdir", path, "", unix.Rmdir(path))
}

// CopyResult is what a copy says beyond its error.
type CopyResult = model.CopyResult

func warn(r *CopyResult, format string, args ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, args...))
}

// RealPath is path with every symbolic link in it resolved.
func (Disk) RealPath(path string) (string, error) {
	p, err := filepath.EvalSymlinks(path)
	return p, classify("realpath", path, "", err)
}

// CopyFile writes the file at src to the new file tmp, which must not be
// there, with its extended attributes, mode and modification time. Writing
// is checked to the end, Sync and Close included, since a network volume
// or a disk may tell of a failed write only there. progress is told of the
// bytes written as they are. When ctx ends or anything fails, tmp is
// removed.
func (Disk) CopyFile(ctx context.Context, src, tmp string, progress func(int64)) (res CopyResult, err error) {
	fi, err := os.Lstat(src)
	if err != nil {
		return res, classify("lstat", src, "", err)
	}
	if !noClone {
		if cloned, err := clone(src, tmp); cloned {
			if err != nil {
				return res, err
			}
			progress(fi.Size())
			return res, nil
		}
	}
	in, err := os.OpenFile(src, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return res, classify("open", src, "", err)
	}
	defer in.Close()
	if err := writeNew(ctx, in, src, tmp, progress); err != nil {
		return res, err
	}
	res = copyMeta(src, tmp, fi)
	return res, nil
}

// WriteNew writes what r reads to the new file tmp, telling progress of
// the bytes written, and gives it perm and modTime; tmp is removed on
// failure. from names where r reads from, in the errors.
func (Disk) WriteNew(ctx context.Context, r io.Reader, from, tmp string, perm iofs.FileMode, modTime time.Time, progress func(int64)) (res CopyResult, err error) {
	if err := writeNew(ctx, r, from, tmp, progress); err != nil {
		return res, err
	}
	return Disk{}.SetMeta(tmp, from, perm, modTime), nil
}

// SetMeta gives path perm and modTime, telling what could not be set as
// warnings; from names what they come from.
func (Disk) SetMeta(path, from string, perm iofs.FileMode, modTime time.Time) CopyResult {
	var res CopyResult
	if err := os.Chmod(path, perm); err != nil {
		warn(&res, "mode of %s not set: %v", filepath.Base(from), err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		warn(&res, "time of %s not set: %v", filepath.Base(from), err)
	}
	return res
}

// writeNew writes what in reads to the new file tmp, synced; tmp is
// removed on failure.
func writeNew(ctx context.Context, in io.Reader, src, tmp string, progress func(int64)) (err error) {
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return classify("create", tmp, "", err)
	}
	ok := false
	defer func() {
		if !ok {
			out.Close()
			if uerr := unix.Unlink(tmp); uerr != nil {
				err = fmt.Errorf("%w; %s was left: %w", err, tmp, uerr)
			}
		}
	}()
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				return classify("write", tmp, "", err)
			}
			progress(int64(n))
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			return classify("read", src, "", rerr)
		}
	}
	if err := out.Sync(); err != nil {
		return classify("sync", tmp, "", err)
	}
	if err := out.Close(); err != nil {
		return classify("close", tmp, "", err)
	}
	ok = true
	return nil
}

// placeholderAt, when set by a test, runs at each step of committing over
// a placeholder where another program could act on the name: once it is
// made, and once it is checked, right before the rename.
var placeholderAt func(step placeholderStep, to string)

type placeholderStep int

const (
	placeholderMade placeholderStep = iota
	placeholderChecked
)

// noExclusive makes Commit take the way of a volume without an exclusive
// rename, for the tests.
var noExclusive = false

// noClone makes CopyFile write every copy, for the tests to run the
// write on a volume that clones.
var noClone = false

// CopyMeta copies the extended attributes, mode and modification time of
// src to dst, as a directory gets them once what is in it is written: a
// mode that took writing away first would stop it.
func (Disk) CopyMeta(src, dst string) (CopyResult, error) {
	fi, err := os.Lstat(src)
	if err != nil {
		return CopyResult{}, classify("lstat", src, "", err)
	}
	return copyMeta(src, dst, fi), nil
}

// copyMeta copies what describes src to dst: extended attributes first,
// before a mode can forbid setting them, then the mode, then the time,
// last since the others change it.
func copyMeta(src, dst string, fi iofs.FileInfo) CopyResult {
	var res CopyResult
	names, err := listxattr(src)
	if err != nil {
		// What they hold is not known to be copied: a move keeps the
		// source.
		warn(&res, "extended attributes of %s not read: %v", filepath.Base(src), err)
		res.Lost = true
	}
	for _, n := range names {
		v, err := getxattr(src, n)
		if err == nil {
			err = unix.Setxattr(dst, n, v, 0)
		}
		if err != nil {
			warn(&res, "extended attribute %s of %s not copied: %v", n, filepath.Base(src), err)
			if !systemXattr(n) {
				res.Lost = true
			}
		}
	}
	if err := os.Chmod(dst, fi.Mode().Perm()|fi.Mode()&(iofs.ModeSetuid|iofs.ModeSetgid|iofs.ModeSticky)); err != nil {
		warn(&res, "mode of %s not copied: %v", filepath.Base(src), err)
	}
	if err := os.Chtimes(dst, time.Now(), fi.ModTime()); err != nil {
		warn(&res, "time of %s not copied: %v", filepath.Base(src), err)
	}
	return res
}

// systemXattrs are the extended attributes the system keeps for itself:
// one that cannot be copied is told of, but a move does not stop for it,
// as some of them no program can set (com.apple.rootless) and many files
// have one. Any other holds content, as a resource fork does.
var systemXattrs = []string{
	"com.apple.provenance", "com.apple.macl", "com.apple.quarantine", "com.apple.rootless",
	"com.apple.lastuseddate#PS", "com.apple.metadata:kMDItemWhereFroms", "com.apple.FinderInfo",
	"security.selinux", "system.posix_acl_access", "system.posix_acl_default",
}

func systemXattr(name string) bool {
	return slices.Contains(systemXattrs, name) || strings.HasPrefix(name, "com.apple.metadata:")
}

func listxattr(path string) ([]string, error) {
	sz, err := listxattrNoFollow(path, nil)
	if err != nil || sz == 0 {
		return nil, ignoreNoXattr(err)
	}
	buf := make([]byte, sz)
	sz, err = listxattrNoFollow(path, buf)
	if err != nil {
		return nil, ignoreNoXattr(err)
	}
	var names []string
	for n := range strings.SplitSeq(string(buf[:sz]), "\x00") {
		if n != "" {
			names = append(names, n)
		}
	}
	return names, nil
}

func getxattr(path, name string) ([]byte, error) {
	sz, err := unix.Getxattr(path, name, nil)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, sz)
	sz, err = unix.Getxattr(path, name, buf)
	return buf[:sz], err
}

// ignoreNoXattr is nil for a file system without extended attributes.
func ignoreNoXattr(err error) error {
	if unsupported(err) {
		return nil
	}
	return err
}

// unsupported reports whether err says the volume cannot do what was
// asked, as opposed to failing at it.
func unsupported(err error) bool {
	return errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EOPNOTSUPP) ||
		errors.Is(err, syscall.EINVAL) || errors.Is(err, syscall.ENOSYS)
}

// maybeDone are the errors that do not tell whether the operation took
// effect: the answer was lost, not the request refused.
var maybeDone = []error{
	syscall.ETIMEDOUT, syscall.EIO, syscall.ESTALE, syscall.ENOTCONN, syscall.ECONNRESET,
	syscall.ECONNABORTED, syscall.EHOSTDOWN, syscall.EHOSTUNREACH, syscall.ENETDOWN, syscall.ENETUNREACH,
}

// classify turns a system error into one the engine reads without
// syscall: a file in the way, a volume that cannot, another volume, or an
// outcome not known. nil stays nil.
func classify(op, path, to string, err error) error {
	if err == nil {
		return nil
	}
	var kind error
	switch {
	case errors.Is(err, syscall.EEXIST), errors.Is(err, syscall.ENOTEMPTY):
		kind = iofs.ErrExist
	case errors.Is(err, syscall.EXDEV):
		kind = model.ErrCrossDevice
	case unsupported(err):
		kind = errors.ErrUnsupported
	case slices.ContainsFunc(maybeDone, func(e error) bool { return errors.Is(err, e) }):
		kind = model.ErrMaybeDone
	}
	if kind != nil {
		err = fmt.Errorf("%w (%w)", kind, err)
	}
	if to != "" {
		return &os.LinkError{Op: op, Old: path, New: to, Err: err}
	}
	return &os.PathError{Op: op, Path: path, Err: err}
}

// ReadHead reads at most n bytes from the start of the file at path,
// following a link: what a preview shows. It refuses what is not a
// regular file, whose reading could block, as a pipe's.
func (Disk) ReadHead(ctx context.Context, path string, n int) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, classify("open", path, "", err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, classify("stat", path, "", err)
	}
	if !fi.Mode().IsRegular() {
		return nil, &os.PathError{Op: "read", Path: path, Err: errors.New("not a regular file")}
	}
	buf := make([]byte, min(int64(n), fi.Size()))
	got := 0
	for got < len(buf) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		m, err := f.Read(buf[got:min(got+1<<20, len(buf))])
		got += m
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, classify("read", path, "", err)
		}
	}
	return buf[:got], nil
}
