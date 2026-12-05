package fs

import (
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
	return vs, nil
}
