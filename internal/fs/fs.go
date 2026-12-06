// Package fs reads the file system: the entries of a directory, and what
// volume a path is on. It is the only package that makes system calls;
// the engine reaches it through an interface it defines, so that its
// tests can give a made-up one.
package fs

import (
	"cmp"
	"slices"

	"github.com/babarot/tfx/internal/model"
)

// Disk is the file system of this machine.
type Disk struct{}

// sortByName puts entries in the order of their names' bytes, so that two
// reads of one directory compare entry by entry.
func sortByName(es []model.Entry) {
	slices.SortFunc(es, func(a, b model.Entry) int { return cmp.Compare(a.Name, b.Name) })
}
