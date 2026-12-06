package fs

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/babarot/tfx/internal/model"
)

func TestReadNames(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "b"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "a"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("b", filepath.Join(dir, "c")); err != nil {
		t.Fatal(err)
	}
	es, err := Disk{}.ReadNames(context.Background(), dir)
	want := []model.Entry{{Name: "a", Kind: model.KindDir}, {Name: "b", Kind: model.KindFile}, {Name: "c", Kind: model.KindSymlink}}
	if err != nil || len(es) != len(want) {
		t.Fatalf("%v %v", es, err)
	}
	for i := range want {
		if es[i] != want[i] {
			t.Errorf("%d: %+v, want %+v", i, es[i], want[i])
		}
	}
}
