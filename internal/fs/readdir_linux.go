package fs

import (
	"context"
	"errors"
	iofs "io/fs"
	"os"
	"path/filepath"

	"github.com/babarot/tfx/internal/model"
)

// ReadDir reads the entries of the directory at path with one Lstat each,
// sorted by name. An entry removed between the two is left out.
func (Disk) ReadDir(ctx context.Context, path string) ([]model.Entry, error) {
	des, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	es := make([]model.Entry, 0, len(des))
	for _, de := range des {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fi, err := os.Lstat(filepath.Join(path, de.Name()))
		if errors.Is(err, iofs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		es = append(es, entryOf(de.Name(), fi))
	}
	sortByName(es)
	return es, nil
}

// ReadNames reads the names and kinds of the entries of the directory at
// path, sorted by name, with no call per entry: what ReadDir gives in one
// call each, on a network volume, comes later.
func (Disk) ReadNames(_ context.Context, path string) ([]model.Entry, error) {
	des, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	es := make([]model.Entry, 0, len(des))
	for _, de := range des {
		es = append(es, model.Entry{Name: de.Name(), Kind: kindOf(de.Type())})
	}
	sortByName(es)
	return es, nil
}
