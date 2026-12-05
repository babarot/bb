// Package policy decides what a file operation may do from facts alone:
// what is at the source and at the destination, as the file system said.
// It touches no file, so that every decision can be tested without one.
package policy

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/babarot/bb/internal/model"
)

// ErrExists is why a rename onto another file is refused: that file would
// be lost.
var ErrExists = errors.New("already exists")

// CheckName says why name cannot be a file's name, or nil when it can.
func CheckName(name string) error {
	switch {
	case name == "":
		return errors.New("a name is needed")
	case name == "." || name == "..":
		return fmt.Errorf("%q is not a name a file can have", name)
	case strings.ContainsAny(name, "/\x00"):
		return errors.New("a name cannot hold / or NUL")
	case path.Clean(name) != name:
		return fmt.Errorf("%q is not a name a file can have", name)
	}
	return nil
}

// ErrSpelling is why a rename that changes only the case or the Unicode
// form of a name is refused, on a volume whose exclusive rename takes the
// new spelling for the file itself: renaming without that check could
// replace a file.
var ErrSpelling = errors.New("this volume cannot change only the case or form of a name")

// Respelled reports whether to is from written another way: the same
// name but for its case and its Unicode form, which a volume that ignores
// them takes for one name.
func Respelled(from, to string) bool {
	return from != to && strings.EqualFold(norm.NFC.String(from), norm.NFC.String(to))
}

// Rename decides whether the file src, named from, may be renamed to the
// name to, where dst stands. It is refused onto another file, a hard link
// to src under another name among them. The rename itself is exclusive in
// every case, so that a file put at the destination after this was looked
// at is never replaced either.
func Rename(from, to string, src, dst model.Identity) error {
	switch {
	case !src.Exists:
		return errors.New("the file is gone")
	case !dst.Exists:
		return nil
	case src.Same(dst) && Respelled(from, to):
		return nil
	}
	return ErrExists
}
