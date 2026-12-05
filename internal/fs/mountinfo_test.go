package fs

import (
	"strings"
	"testing"
)

const mountinfo = `22 1 8:2 / / rw,relatime shared:1 - ext4 /dev/sda2 rw
25 22 0:22 / /proc rw,nosuid shared:12 - proc proc rw
40 22 0:35 / /mnt/nas rw,relatime shared:20 - cifs //nas/share rw,vers=3.0
41 40 0:36 / /mnt/nas/inner rw,relatime shared:21 - ext4 /dev/sdb1 rw
42 22 0:37 / /home/me/remote\040box rw,nosuid shared:22 - fuse.sshfs me@box: rw
43 22 0:38 / /srv/nfs rw shared:23 master:5 - nfs4 server:/export rw
44 22 0:39 / /media/usb rw shared:24 - fuseblk /dev/sdc1 rw
`

func TestVolumeIn(t *testing.T) {
	tests := []struct {
		path, mount, fstype string
		network             bool
	}{
		{"/home/me", "/", "ext4", false},
		{"/", "/", "ext4", false},
		{"/mnt/nas", "/mnt/nas", "cifs", true},
		{"/mnt/nas/photos/2026", "/mnt/nas", "cifs", true},
		{"/mnt/nas/inner/x", "/mnt/nas/inner", "ext4", false},
		{"/mnt/nasty", "/", "ext4", false},
		{"/home/me/remote box/a", "/home/me/remote box", "fuse.sshfs", true},
		{"/srv/nfs/a", "/srv/nfs", "nfs4", true},
		{"/media/usb/a", "/media/usb", "fuseblk", false},
	}
	for _, tt := range tests {
		v, err := volumeIn(strings.NewReader(mountinfo), tt.path)
		if err != nil {
			t.Errorf("%s: %v", tt.path, err)
			continue
		}
		if v.MountPoint != tt.mount || v.FSType != tt.fstype || v.Network != tt.network {
			t.Errorf("%s: %+v, want %s %s network=%v", tt.path, v, tt.mount, tt.fstype, tt.network)
		}
	}
	if _, err := volumeIn(strings.NewReader("garbage\n"), "/x"); err == nil {
		t.Error("no mount and no error")
	}
}
