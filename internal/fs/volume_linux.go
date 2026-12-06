package fs

import (
	"os"

	"golang.org/x/sys/unix"

	"github.com/babarot/tfx/internal/model"
)

// Volume says what path is on, from the mounts in /proc/self/mountinfo:
// Linux's statfs gives only a number for the file system, not its name,
// and would wait on a mount that does not answer.
func (Disk) Volume(path string) (model.Volume, error) {
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return model.Volume{}, err
	}
	defer f.Close()
	mounts, err := mountsIn(f)
	if err != nil {
		return model.Volume{}, err
	}
	return volumeOf(path, mounts)
}

// Mounts are the volumes mounted, from /proc/self/mountinfo, which holds no
// sizes: a volume shown gets its size from statfs only when that cannot
// reach a network mount (see sizable), and none otherwise, since statfs
// would wait on a mount that does not answer.
func (Disk) Mounts() ([]model.Volume, error) {
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	mounts, err := mountsIn(f)
	if err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	ask := sizable(mounts)
	mounts = topmost(mounts)
	for i := range mounts {
		v := &mounts[i]
		v.Hidden = hiddenMount(v.MountPoint, v.Network, home)
		if v.Hidden || !ask[v.MountPoint] {
			continue
		}
		var st unix.Statfs_t
		if unix.Statfs(v.MountPoint, &st) == nil {
			v.Size, v.Free = st.Blocks*uint64(st.Bsize), st.Bavail*uint64(st.Bsize)
		}
	}
	return mounts, nil
}
