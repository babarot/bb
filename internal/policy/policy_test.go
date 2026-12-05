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
		src, dst model.Identity
		how      How
		err      error
	}{
		{"to a free name", file(1, 10), none, Exclusive, nil},
		{"to itself in another case", file(1, 10), file(1, 10), InPlace, nil},
		{"onto another file", file(1, 10), file(1, 11), 0, ErrExists},
		{"onto the same inode on another device", file(1, 10), file(2, 10), 0, ErrExists},
	} {
		how, err := Rename(tt.src, tt.dst)
		if how != tt.how || !errors.Is(err, tt.err) {
			t.Errorf("%s: Rename = %v, %v; want %v, %v", tt.name, how, err, tt.how, tt.err)
		}
	}
	if _, err := Rename(none, none); err == nil {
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
