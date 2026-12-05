package fs

import (
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/babarot/bb/internal/model"
)

// Volume says what path is on, from the mounts getfsstat knows without
// asking them (MNT_NOWAIT): statfs on the path would wait on a mount that
// does not answer. A volume is a network one when it is not marked local:
// that covers SMB, NFS, and FUSE file systems such as sshfs and macFUSE,
// without listing their names.
func (Disk) Volume(path string) (model.Volume, error) {
	mounts, err := mounts()
	if err != nil {
		return model.Volume{}, err
	}
	return volumeOf(path, mounts)
}

func mounts() ([]model.Volume, error) {
	var buf []unix.Statfs_t
	for {
		n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
		if err != nil {
			return nil, err
		}
		// Room for a mount that comes between the two calls.
		buf = make([]unix.Statfs_t, n+4)
		got, err := unix.Getfsstat(buf, unix.MNT_NOWAIT)
		if err != nil {
			return nil, err
		}
		if got < len(buf) {
			buf = buf[:got]
			break
		}
	}
	vs := make([]model.Volume, 0, len(buf))
	for _, st := range buf {
		vs = append(vs, model.Volume{
			Network:    st.Flags&unix.MNT_LOCAL == 0,
			FSType:     unix.ByteSliceToString(st.Fstypename[:]),
			MountPoint: unix.ByteSliceToString(st.Mntonname[:]),
		})
	}
	return withDataAliases(vs), nil
}

// dataVolume is where macOS mounts the data volume; the folders of / that
// hold what can be written, /Volumes and /Users among them, are firmlinks
// into it.
const dataVolume = "/System/Volumes/Data"

// withDataAliases adds to mounts each one also as it is reached the other
// way, through the data volume or not (/System/Volumes/Data/Volumes/share
// for /Volumes/share, and back): a path given the other way would not be
// seen to enter the mount.
func withDataAliases(mounts []model.Volume) []model.Volume {
	out := slices.Clone(mounts)
	for _, m := range mounts {
		alias := m
		switch {
		case m.MountPoint == "/" || m.MountPoint == dataVolume:
			continue
		case under(m.MountPoint, dataVolume):
			alias.MountPoint = strings.TrimPrefix(m.MountPoint, dataVolume)
		default:
			alias.MountPoint = dataVolume + m.MountPoint
		}
		out = append(out, alias)
	}
	return out
}
