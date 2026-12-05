package fs

import (
	"testing"

	"github.com/babarot/bb/internal/model"
)

// A share reached through the data volume is the share, and nothing in it
// is looked at on the way.
func TestDataAliases(t *testing.T) {
	mounts := withDataAliases([]model.Volume{
		{MountPoint: "/", FSType: "apfs"},
		{MountPoint: dataVolume, FSType: "apfs"},
		{MountPoint: "/Volumes/no-such-share-bb", FSType: "smbfs", Network: true},
	})
	v, err := volumeOf(dataVolume+"/Volumes/no-such-share-bb/a", mounts)
	if err != nil || !v.Network || v.MountPoint != dataVolume+"/Volumes/no-such-share-bb" {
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
