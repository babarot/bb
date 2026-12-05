package fs

import (
	"context"
	"errors"
	iofs "io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/babarot/bb/internal/model"
)

// Every entry read agrees with what Lstat says of it, in name order, for
// every kind of entry and for names the screen has to be careful with.
func TestReadDirAgreesWithLstat(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	write("b.txt", "hello")
	write("a.txt", "")
	// がぎぐ decomposed (NFD), as a SMB share may return it.
	write("\u304b\u3099\u304d\u3099\u304f\u3099.txt", "x")
	write("ctrl\x1b[31m.txt", "x")
	write("space name", "xx")
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("b.txt", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("nowhere", filepath.Join(dir, "dangling")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "fifo"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2001, 2, 3, 4, 5, 6, 7000, time.UTC)
	if err := os.Chtimes(filepath.Join(dir, "a.txt"), old, old); err != nil {
		t.Fatal(err)
	}

	es, err := Disk{}.ReadDir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	checkAgainstLstat(t, dir, es)
	kinds := map[string]model.Kind{}
	for _, e := range es {
		kinds[e.Name] = e.Kind
	}
	want := map[string]model.Kind{"a.txt": model.KindFile, "sub": model.KindDir, "link": model.KindSymlink, "dangling": model.KindSymlink, "fifo": model.KindOther}
	for name, k := range want {
		if kinds[name] != k {
			t.Errorf("%s is %v, want %v", name, kinds[name], k)
		}
	}
	if len(es) != 9 {
		t.Errorf("%d entries, want 9", len(es))
	}
}

// A directory with more entries than one call of the system returns is
// read whole.
func TestReadDirMany(t *testing.T) {
	dir := t.TempDir()
	const n = 3000
	long := strings.Repeat("x", 120)
	for i := range n {
		name := filepath.Join(dir, long+string(rune('a'+i%26))+strings.Repeat("y", i%7)+"-"+itoa(i))
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	es, err := Disk{}.ReadDir(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != n {
		t.Fatalf("%d entries, want %d", len(es), n)
	}
	checkAgainstLstat(t, dir, es)
}

func TestReadDirErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := (Disk{}).ReadDir(context.Background(), filepath.Join(dir, "none")); !errors.Is(err, iofs.ErrNotExist) {
		t.Errorf("a directory that is not there: %v", err)
	}
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (Disk{}).ReadDir(context.Background(), file); err == nil {
		t.Error("a file read as a directory")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (Disk{}).ReadDir(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled read: %v", err)
	}
}

func TestVolumeOfATempDir(t *testing.T) {
	v, err := Disk{}.Volume(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if v.FSType == "" || v.MountPoint == "" {
		t.Errorf("volume = %+v", v)
	}
	if v.Network && os.Getenv("CI") != "" {
		t.Errorf("a temp dir in CI is on a network volume: %+v", v)
	}
}

func checkAgainstLstat(t *testing.T, dir string, es []model.Entry) {
	t.Helper()
	for i, e := range es {
		if i > 0 && es[i-1].Name >= e.Name {
			t.Errorf("not in name order: %q then %q", es[i-1].Name, e.Name)
		}
		fi, err := os.Lstat(filepath.Join(dir, e.Name))
		if err != nil {
			t.Errorf("%q: %v", e.Name, err)
			continue
		}
		want := entryOf(e.Name, fi)
		if e.Kind != want.Kind || !e.ModTime.Equal(want.ModTime) || e.Perm != want.Perm || e.Inode != want.Inode {
			t.Errorf("%q:\n got %+v\nwant %+v", e.Name, e, want)
		}
		if e.Kind != model.KindDir && e.Size != want.Size {
			t.Errorf("%q: size %d, want %d", e.Name, e.Size, want.Size)
		}
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for ; i > 0; i /= 10 {
		b = append([]byte{byte('0' + i%10)}, b...)
	}
	return string(b)
}

// A watched directory tells of an entry made in it, and of nothing once
// stopped.
func TestWatch(t *testing.T) {
	dir := t.TempDir()
	changes, stop, err := Disk{}.Watch(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "new"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-changes:
	case <-time.After(5 * time.Second):
		t.Fatal("no change told")
	}
	stop()
	if _, _, err := (Disk{}).Watch(filepath.Join(dir, "none"), 0); err == nil {
		t.Error("a directory that is not there was watched")
	}
}

// A watch whose directory is removed ends by itself.
func TestWatchEndsWhenTheDirectoryGoes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "d")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	changes, stop, err := Disk{}.Watch(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(5 * time.Second)
	for {
		select {
		case _, ok := <-changes:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("the watch did not end")
		}
	}
}

// An exclusive rename never replaces what is at the destination; a rename
// in place changes only the spelling.
func TestRenameExclusive(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, []byte(p), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	err := Disk{}.RenameExclusive(a, b)
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip("no exclusive rename here")
	}
	if !errors.Is(err, iofs.ErrExist) {
		t.Fatalf("onto b: %v", err)
	}
	if got, _ := os.ReadFile(b); string(got) != b {
		t.Fatal("b was replaced")
	}
	c := filepath.Join(dir, "c")
	if err := (Disk{}).RenameExclusive(a, c); err != nil {
		t.Fatal(err)
	}
	ida, _ := Disk{}.Identify(a)
	idc, _ := Disk{}.Identify(c)
	if ida.Exists || !idc.Exists || idc.Kind != model.KindFile {
		t.Errorf("after the rename: a %+v, c %+v", ida, idc)
	}
	// A volume that ignores case takes a change of case alone.
	if err := (Disk{}).RenameExclusive(c, filepath.Join(dir, "C")); err != nil && !errors.Is(err, iofs.ErrExist) {
		t.Fatal(err)
	}
}
