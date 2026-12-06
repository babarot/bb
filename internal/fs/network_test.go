package fs

import (
	"context"
	"errors"
	iofs "io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// networkDir is a directory on a network volume to measure and check on,
// from TFX_NETWORK_DIR: the tests below write only in a directory of their
// own under it, and remove only that. They are skipped when it is not set.
func networkDir(t *testing.T) string {
	t.Helper()
	d := os.Getenv("TFX_NETWORK_DIR")
	if d == "" {
		t.Skip("TFX_NETWORK_DIR is not set")
	}
	return d
}

// ownDir is a new directory under the network directory, removed after.
func ownDir(t *testing.T) string {
	t.Helper()
	d := filepath.Join(networkDir(t), "tfx-test-"+strconv.FormatInt(time.Now().UnixNano(), 36))
	if err := os.Mkdir(d, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := (Disk{}).RemoveTree(context.Background(), d, func(string, int64) {}); err != nil {
			t.Errorf("%s left: %v", d, err)
		}
	})
	return d
}

// How long a directory of many files takes to read, in bulk and file by
// file, from TFX_NETWORK_DIR/many when it is there.
func TestNetworkRead(t *testing.T) {
	d := filepath.Join(networkDir(t), "many")
	v, err := Disk{}.Volume(d)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("volume: %+v", v)
	if !v.Network {
		t.Errorf("%s is not taken as a network volume", d)
	}
	start := time.Now()
	es, err := Disk{}.ReadDir(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	bulk := time.Since(start)
	start = time.Now()
	names, err := os.ReadDir(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if _, err := os.Lstat(filepath.Join(d, n.Name())); err != nil {
			t.Fatal(err)
		}
	}
	each := time.Since(start)
	t.Logf("%d entries: tfx %v, ReadDir and Lstat each %v", len(es), bulk, each)
	if len(es) != len(names) {
		t.Errorf("tfx read %d entries, ReadDir %d", len(es), len(names))
	}
}

// What the writes of the jobs do on the network volume: an exclusive
// rename, a rename onto an empty directory or file held for the name, and
// whether a file keeps its inode.
func TestNetworkWrites(t *testing.T) {
	d := ownDir(t)
	write := func(name string) string {
		p := filepath.Join(d, name)
		if err := os.WriteFile(p, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	a, b := write("a"), write("b")

	err := Disk{}.Commit(a, b)
	switch {
	case errors.Is(err, errors.ErrUnsupported):
		t.Log("exclusive rename: not supported")
	case errors.Is(err, iofs.ErrExist):
		t.Log("exclusive rename: refuses a name taken")
	default:
		t.Errorf("exclusive rename onto b: %v", err)
	}
	if got, _ := os.ReadFile(b); string(got) != "b" {
		t.Fatal("b was replaced")
	}
	if err := (Disk{}).Commit(a, filepath.Join(d, "c")); err != nil {
		t.Errorf("commit to a free name: %v", err)
	}

	// The way of a volume without an exclusive rename: a name held by an
	// empty file or directory, renamed onto.
	noExclusive = true
	t.Cleanup(func() { noExclusive = false })
	e := write("e")
	if err := (Disk{}).Commit(e, filepath.Join(d, "f")); err != nil {
		t.Errorf("commit through a held name: %v", err)
	} else {
		t.Log("commit through a held name: works")
	}
	g, h := write("g"), write("h")
	if err := (Disk{}).Commit(g, h); !errors.Is(err, iofs.ErrExist) {
		t.Errorf("commit through a held name onto h: %v", err)
	}
	if got, _ := os.ReadFile(h); string(got) != "h" {
		t.Fatal("h was replaced")
	}
	noExclusive = false
	dirA := filepath.Join(d, "dirA")
	if err := os.Mkdir(dirA, 0o700); err != nil {
		t.Fatal(err)
	}
	held := filepath.Join(d, "held")
	if err := os.Mkdir(held, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dirA, held); err != nil {
		t.Logf("rename of a directory onto an empty directory: refused (%v)", err)
	} else {
		t.Log("rename of a directory onto an empty directory: works")
	}

	err = Disk{}.Exchange(write("x"), write("y"))
	t.Logf("exchange: %v", err)

	// Inodes: the same file read again, after a rename, and after its
	// directory is listed again.
	p := write("ino")
	first, _ := Disk{}.Identify(p)
	again, _ := Disk{}.Identify(p)
	moved := filepath.Join(d, "ino2")
	if err := os.Rename(p, moved); err != nil {
		t.Fatal(err)
	}
	after, _ := Disk{}.Identify(moved)
	if _, err := (Disk{}).ReadDir(context.Background(), d); err != nil {
		t.Fatal(err)
	}
	listed, _ := Disk{}.Identify(moved)
	t.Logf("inode: %d, again %d, after a rename %d, after a listing %d", first.Ino, again.Ino, after.Ino, listed.Ino)
	if first.Ino != again.Ino || first.Ino != after.Ino || first.Ino != listed.Ino {
		t.Error("the inode of a file changes")
	}
}
