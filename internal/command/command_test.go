package command

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/babarot/tfx/internal/model"
)

func TestBatches(t *testing.T) {
	got, err := Batches([]string{"trash", "-v", "{paths}", "--"}, []string{"aaaa", "bbbb", "cccc"}, 22)
	if err != nil {
		t.Fatal(err)
	}
	// fixed: "trash " "-v " "-- " = 12; each path takes 5.
	want := [][]string{{"trash", "-v", "aaaa", "bbbb", "--"}, {"trash", "-v", "cccc", "--"}}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("Batches = %q", got)
	}
	if _, err := Batches([]string{"trash"}, []string{"a"}, 100); err == nil {
		t.Error("a command without {paths} was taken")
	}
	if _, err := Batches([]string{"trash", "{paths}"}, []string{strings.Repeat("x", 100)}, 50); err == nil {
		t.Error("a path too long was taken")
	}
}

// Each path is one argument, as it is on disk, with no shell between.
func TestRunPaths(t *testing.T) {
	dir := t.TempDir()
	odd := filepath.Join(dir, "a b; $(echo x) 'q'")
	if err := os.WriteFile(odd, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RunPaths(context.Background(), []string{"rm", "--", "{paths}"}, []string{odd}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(odd); !errors.Is(err, os.ErrNotExist) {
		t.Error("not removed")
	}
	err := RunPaths(context.Background(), []string{"rm", "--", "{paths}"}, []string{filepath.Join(dir, "none")})
	var pe *model.PathsError
	if !errors.As(err, &pe) || len(pe.Paths) != 1 || !strings.Contains(err.Error(), "rm") {
		t.Errorf("a failed run: %v", err)
	}
}
