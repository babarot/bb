package fs

import (
	"golang.org/x/sys/unix"

	"github.com/babarot/bb/internal/model"
)

// Volume says what path is on. A volume is a network one when statfs does
// not mark it local: that covers SMB, NFS, and FUSE file systems such as
// sshfs and macFUSE, without listing their names.
func (Disk) Volume(path string) (model.Volume, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(path, &st); err != nil {
		return model.Volume{}, err
	}
	return model.Volume{
		Network:    st.Flags&unix.MNT_LOCAL == 0,
		FSType:     unix.ByteSliceToString(st.Fstypename[:]),
		MountPoint: unix.ByteSliceToString(st.Mntonname[:]),
	}, nil
}
