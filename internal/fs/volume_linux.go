package fs

import (
	"os"

	"github.com/babarot/bb/internal/model"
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
