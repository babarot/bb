// Package policy decides what a file operation may do from facts alone:
// what is at the source and at the destination, as the file system said.
// It touches no file, so that every decision can be tested without one.
package policy

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/babarot/bb/internal/model"
)

// How is how a rename is done.
type How int

const (
	// Exclusive renames only if nothing is at the destination, checked by
	// the system in the same step.
	Exclusive How = iota
	// InPlace renames a file to itself under another spelling: its case or
	// its Unicode form changed, on a volume that takes the two for one
	// name. An exclusive rename would refuse it, as the destination is
	// there: it is the source.
	InPlace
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

// Rename decides how the file src is renamed to where dst stands, from
// what is at each.
func Rename(src, dst model.Identity) (How, error) {
	switch {
	case !src.Exists:
		return 0, errors.New("the file is gone")
	case !dst.Exists:
		return Exclusive, nil
	case src.Same(dst):
		return InPlace, nil
	}
	return 0, ErrExists
}
