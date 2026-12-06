package fs

import (
	"testing"

	"github.com/babarot/tfx/internal/model"
)

// A share reached through the data volume is the share, and nothing in it
// is looked at on the way.
func TestDataAliases(t *testing.T) {
	mounts := withDataAliases([]model.Volume{
		{MountPoint: "/", FSType: "apfs"},
		{MountPoint: dataVolume, FSType: "apfs"},
		{MountPoint: "/Volumes/no-such-share-tfx", FSType: "smbfs", Network: true},
	})
	v, err := volumeOf(dataVolume+"/Volumes/no-such-share-tfx/a", mounts)
	if err != nil || !v.Network || v.MountPoint != dataVolume+"/Volumes/no-such-share-tfx" {
		t.Errorf("%+v %v", v, err)
	}
	back := withDataAliases([]model.Volume{{MountPoint: "/", FSType: "apfs"}, {MountPoint: dataVolume + "/Volumes/s", FSType: "smbfs", Network: true}})
	if v, err := volumeOf("/Volumes/s/a", back); err != nil || !v.Network {
		t.Errorf("mounted through the data volume: %+v %v", v, err)
	}
	if len(mounts) != 4 {
		t.Errorf("aliases of / or the data volume itself: %+v", mounts)
	}
}

// The list of volumes holds each mount once, as the mount table has it,
// with the sizes the table knows: / is on a disk and has a size.
func TestMounts(t *testing.T) {
	vs, err := Disk{}.Mounts()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var root *model.Volume
	for i, v := range vs {
		if seen[v.MountPoint] {
			t.Errorf("%s listed twice", v.MountPoint)
		}
		seen[v.MountPoint] = true
		if v.MountPoint == "/" {
			root = &vs[i]
		}
	}
	if root == nil || root.Hidden || root.Network || root.Size == 0 || root.Free > root.Size || root.Disk == "" {
		t.Errorf("/: %+v", root)
	}
	if v := seen[dataVolume]; v {
		for _, x := range vs {
			if x.MountPoint == dataVolume && !x.Hidden {
				t.Errorf("the data volume is shown: %+v", x)
			}
		}
	}
}
