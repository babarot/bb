// Package store keeps what tfx remembers between runs, in files of its own
// under $XDG_STATE_HOME/tfx: where the panes were split, and the places
// the list of volumes shows.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// Layout is where the screen is split, as shares of the screen, so that
// it keeps its proportions when the terminal is resized. 0 is the default.
type Layout struct {
	// Left is the share of the width the left pane takes.
	Left float64 `json:"left,omitempty"`
	// Split is the share of the body a preview below both panes takes.
	Split float64 `json:"split,omitempty"`
}

// LayoutPath is where the layout is kept: $XDG_STATE_HOME/tfx/layout.json,
// or ~/.local/state/tfx/layout.json.
func LayoutPath() string { return statePath("layout.json") }

// PlacesPath is where the places are kept: $XDG_STATE_HOME/tfx/places.json,
// or ~/.local/state/tfx/places.json.
func PlacesPath() string { return statePath("places.json") }

func statePath(name string) string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "tfx", name)
}

// LoadLayout reads the layout at path: the default when there is none, and
// a share out of (0, 1) is dropped for its default.
func LoadLayout(path string) (Layout, error) {
	var l Layout
	if err := load(path, &l); err != nil {
		return Layout{}, err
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
func SaveLayout(path string, l Layout) error { return save(path, l) }

// places is the file of the places: directories a person goes to often,
// by their absolute paths, in the order they were added.
type places struct {
	Places []string `json:"places"`
}

// LoadPlaces reads the places at path: none when there is no file. A path
// that is not absolute and clean, or comes a second time, is dropped, and
// how many were is returned with them.
func LoadPlaces(path string) (ps []string, dropped int, err error) {
	var f places
	if err := load(path, &f); err != nil {
		return nil, 0, err
	}
	for _, p := range f.Places {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p || slices.Contains(ps, p) {
			dropped++
			continue
		}
		ps = append(ps, p)
	}
	return ps, dropped, nil
}

// SavePlaces writes ps to path as SaveLayout writes a layout.
func SavePlaces(path string, ps []string) error {
	return save(path, places{Places: append([]string{}, ps...)})
}

// load reads the JSON file at path into v, leaving v as it is when there
// is no file.
func load(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// save writes v to path as JSON, whole or not at all.
func save(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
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
