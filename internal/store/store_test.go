package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLayout(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tfx", "layout.json")
	if l, err := LoadLayout(path); err != nil || l != (Layout{}) {
		t.Fatalf("none: %+v %v", l, err)
	}
	if err := SaveLayout(path, Layout{Left: 0.3, Split: 0.6}); err != nil {
		t.Fatal(err)
	}
	if l, err := LoadLayout(path); err != nil || l != (Layout{Left: 0.3, Split: 0.6}) {
		t.Errorf("saved: %+v %v", l, err)
	}
	if es, _ := os.ReadDir(filepath.Dir(path)); len(es) != 1 {
		t.Errorf("left beside it: %v", es)
	}
	if err := os.WriteFile(path, []byte(`{"left": 1.5, "split": -1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if l, err := LoadLayout(path); err != nil || l != (Layout{}) {
		t.Errorf("out of range: %+v %v", l, err)
	}
	if err := os.WriteFile(path, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadLayout(path); err == nil {
		t.Error("a broken file was read")
	}
}

func TestPlaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tfx", "places.json")
	if ps, n, err := LoadPlaces(path); err != nil || ps != nil || n != 0 {
		t.Fatalf("none: %v %d %v", ps, n, err)
	}
	if err := SavePlaces(path, []string{"/a", "/b c"}); err != nil {
		t.Fatal(err)
	}
	if ps, n, err := LoadPlaces(path); err != nil || n != 0 || len(ps) != 2 || ps[0] != "/a" || ps[1] != "/b c" {
		t.Errorf("saved: %v %d %v", ps, n, err)
	}
	if err := os.WriteFile(path, []byte(`{"places": ["/a", "rel", "/a", "/b/../c", "/d/"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if ps, n, err := LoadPlaces(path); err != nil || n != 4 || len(ps) != 1 || ps[0] != "/a" {
		t.Errorf("dropped: %v %d %v", ps, n, err)
	}
	if err := os.WriteFile(path, []byte(`[`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadPlaces(path); err == nil {
		t.Error("a broken file was read")
	}
}
