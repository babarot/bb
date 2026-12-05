package policy

import (
	"errors"
	"testing"

	"github.com/babarot/bb/internal/model"
)

func TestRename(t *testing.T) {
	file := func(dev, ino uint64) model.Identity {
		return model.Identity{Exists: true, Kind: model.KindFile, Dev: dev, Ino: ino}
	}
	none := model.Identity{}
	for _, tt := range []struct {
		name     string
		from, to string
		src, dst model.Identity
		err      error
	}{
		{"to a free name", "a", "b", file(1, 10), none, nil},
		{"to itself in another case", "a", "A", file(1, 10), file(1, 10), nil},
		{"to itself in NFC", "\u304b\u3099", "\u304c", file(1, 10), file(1, 10), nil},
		{"onto another file", "a", "b", file(1, 10), file(1, 11), ErrExists},
		{"onto a hard link of it", "a", "h", file(1, 10), file(1, 10), ErrExists},
		{"onto another file in another case", "a", "A", file(1, 10), file(1, 11), ErrExists},
		{"onto the same inode on another device", "a", "A", file(1, 10), file(2, 10), ErrExists},
	} {
		if err := Rename(tt.from, tt.to, tt.src, tt.dst); !errors.Is(err, tt.err) {
			t.Errorf("%s: Rename = %v, want %v", tt.name, err, tt.err)
		}
	}
	if err := Rename("a", "b", none, none); err == nil {
		t.Error("a source that is gone was renamed")
	}
}

func TestCheckName(t *testing.T) {
	for _, ok := range []string{"a.txt", "日本語", ".hidden", "a b", "...", "^[[31m"} {
		if err := CheckName(ok); err != nil {
			t.Errorf("CheckName(%q) = %v", ok, err)
		}
	}
	for _, bad := range []string{"", ".", "..", "a/b", "a\x00b", "/"} {
		if CheckName(bad) == nil {
			t.Errorf("CheckName(%q) = nil", bad)
		}
	}
}
