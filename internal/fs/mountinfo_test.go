package fs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/babarot/tfx/internal/model"
)

const mountinfo = `22 1 8:2 / / rw,relatime shared:1 - ext4 /dev/sda2 rw
25 22 0:22 / /proc rw,nosuid shared:12 - proc proc rw
40 22 0:35 / /mnt/nas rw,relatime shared:20 - cifs //nas/share rw,vers=3.0
41 40 0:36 / /mnt/nas/inner rw,relatime shared:21 - ext4 /dev/sdb1 rw
42 22 0:37 / /home/me/remote\040box rw,nosuid shared:22 - fuse.sshfs me@box: rw
43 22 0:38 / /srv/nfs rw shared:23 master:5 - nfs4 server:/export rw
44 22 0:39 / /media/usb rw shared:24 - fuseblk /dev/sdc1 rw
`

func TestMountsIn(t *testing.T) {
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
		mounts, err := mountsIn(strings.NewReader(mountinfo))
		if err != nil {
			t.Fatal(err)
		}
		v, ok := mountOf(tt.path, mounts)
		if !ok {
			t.Errorf("%s: no mount", tt.path)
			continue
		}
		if v.MountPoint != tt.mount || v.FSType != tt.fstype || v.Network != tt.network {
			t.Errorf("%s: %+v, want %s %s network=%v", tt.path, v, tt.mount, tt.fstype, tt.network)
		}
	}
	if mounts, _ := mountsIn(strings.NewReader("garbage\n")); len(mounts) != 0 {
		t.Errorf("mounts from garbage: %v", mounts)
	}
	if _, err := volumeOf("/x", nil); err == nil {
		t.Error("no mount and no error")
	}
}

// A link on a local volume is followed into a network one; nothing inside
// the network one is looked at, a link there included.
func TestVolumeOfLinks(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	net := filepath.Join(dir, "net")
	for _, d := range []string{net, filepath.Join(dir, "local")} {
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	links := map[string]string{
		"to-net":       "net/photos",
		"net/to-local": "../local",
		"abs":          net,
		"loop":         "loop",
	}
	for name, target := range links {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	mounts := []model.Volume{{MountPoint: "/", FSType: "apfs"}, {MountPoint: net, FSType: "smbfs", Network: true}}
	for path, network := range map[string]bool{
		filepath.Join(dir, "to-net", "2026"):     true,
		filepath.Join(dir, "abs"):                true,
		filepath.Join(dir, "net", "to-local"):    true,
		filepath.Join(dir, "local"):              false,
		filepath.Join(dir, "net", "..", "local"): false,
		filepath.Join(dir, "gone", "x"):          false,
	} {
		v, err := volumeOf(path, mounts)
		if err != nil || v.Network != network {
			t.Errorf("%s: %+v %v, want network=%v", path, v, err, network)
		}
	}
	if _, err := volumeOf(filepath.Join(dir, "loop"), mounts); err == nil {
		t.Error("a loop of links resolved")
	}
}

// A volume's disk is the disk of what is mounted, its partition left out;
// what is not a disk of this machine has none.
func TestDiskOf(t *testing.T) {
	for dev, want := range map[string]string{
		"/dev/disk3s1s1": "disk3", "/dev/disk12s2": "disk12", "/dev/sda2": "sda", "/dev/nvme0n1p2": "nvme0n1",
		"/dev/mmcblk0p1": "mmcblk0", "/dev/vdb": "vdb", "//me@nas/share": "", "proc": "", "/dev/mapper/vg-root": "",
		"map auto_home": "",
	} {
		if got := diskOf(dev); got != want {
			t.Errorf("diskOf(%q) = %q; want %q", dev, got, want)
		}
	}
	mounts, _ := mountsIn(strings.NewReader(mountinfo))
	for _, m := range mounts {
		want := map[string]string{"/": "sda", "/mnt/nas/inner": "sdb", "/media/usb": "sdc"}[m.MountPoint]
		if m.Disk != want {
			t.Errorf("%s: disk %q; want %q", m.MountPoint, m.Disk, want)
		}
	}
}

// On Linux the list shows /, what is mounted for a person, and network
// volumes outside the system's directories.
func TestHiddenMount(t *testing.T) {
	tests := []struct {
		mount   string
		network bool
		hidden  bool
	}{
		{"/", false, false},
		{"/media/usb", false, false},
		{"/run/media/me/SD", false, false},
		{"/mnt/nas", true, false},
		{"/home/me/remote box", true, false},
		{"/home/me/.cache/doc", true, true},
		{"/srv/nfs", true, false},
		{"/run/user/1000/gvfs", true, true},
		{"/proc", false, true},
		{"/boot/efi", false, true},
		{"/home", false, true},
		{"/snap/core/1", false, true},
	}
	for _, tt := range tests {
		if got := hiddenMount(tt.mount, tt.network, "/home/me"); got != tt.hidden {
			t.Errorf("hiddenMount(%q) = %v; want %v", tt.mount, got, tt.hidden)
		}
	}
}

// statfs is called only where it cannot reach a network volume: not on an
// automount point, where the share is mounted over autofs, nor under a
// share; stacked mounts are listed once, as the last mounted.
func TestSizable(t *testing.T) {
	const table = `22 1 8:2 / / rw - ext4 /dev/sda2 rw
40 22 0:35 / /mnt/nas rw - cifs //nas/share rw
41 40 0:36 / /mnt/nas/inner rw - ext4 /dev/sdb1 rw
50 22 0:40 / /mnt/auto rw - autofs systemd-1 rw
51 50 0:41 / /mnt/auto rw - nfs4 server:/x rw
60 22 0:42 / /mnt/idle rw - autofs systemd-1 rw
70 22 8:33 / /media/usb rw - vfat /dev/sdc1 rw
`
	mounts, err := mountsIn(strings.NewReader(table))
	if err != nil {
		t.Fatal(err)
	}
	ok := sizable(mounts)
	for mp, want := range map[string]bool{"/": true, "/mnt/nas": false, "/mnt/nas/inner": false, "/mnt/auto": false, "/mnt/idle": false, "/media/usb": true} {
		if ok[mp] != want {
			t.Errorf("sizable %s = %v; want %v", mp, ok[mp], want)
		}
	}
	top := topmost(mounts)
	if len(top) != 6 {
		t.Fatalf("topmost: %+v", top)
	}
	for _, m := range top {
		if m.MountPoint == "/mnt/auto" && m.FSType != "nfs4" {
			t.Errorf("the automount point is listed as %s; want the share over it", m.FSType)
		}
	}
}
