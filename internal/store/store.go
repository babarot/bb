// Package store keeps what bb remembers between runs, in files of its own
// under $XDG_STATE_HOME/bb: where the panes were split.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Layout is where the screen is split, as shares of the screen, so that
// it keeps its proportions when the terminal is resized. 0 is the default.
type Layout struct {
	// Left is the share of the width the left pane takes.
	Left float64 `json:"left,omitempty"`
	// Split is the share of the body a preview below both panes takes.
	Split float64 `json:"split,omitempty"`
}

// LayoutPath is where the layout is kept: $XDG_STATE_HOME/bb/layout.json,
// or ~/.local/state/bb/layout.json.
func LayoutPath() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "bb", "layout.json")
}

// LoadLayout reads the layout at path: the default when there is none, and
// a share out of (0, 1) is dropped for its default.
func LoadLayout(path string) (Layout, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Layout{}, nil
	}
	if err != nil {
		return Layout{}, err
	}
	var l Layout
	if err := json.Unmarshal(b, &l); err != nil {
		return Layout{}, fmt.Errorf("%s: %w", path, err)
	}
	for _, v := range []*float64{&l.Left, &l.Split} {
		if *v <= 0 || *v >= 1 {
			*v = 0
		}
	}
	return l, nil
}

// SaveLayout writes l to path, whole or not at all: it is written under
// another name, then renamed over the one there.
func SaveLayout(path string, l Layout) error {
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".layout-*.json")
	if err != nil {
		return err
	}
	_, werr := f.Write(append(b, '\n'))
	if err := errors.Join(werr, f.Close()); err != nil {
		os.Remove(f.Name())
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		os.Remove(f.Name())
		return err
	}
	return nil
}
