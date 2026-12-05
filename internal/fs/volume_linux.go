package fs

import (
	"os"
	"path/filepath"

	"github.com/babarot/bb/internal/model"
)

// Volume says what path is on, from the mount it is under in
// /proc/self/mountinfo: Linux's statfs gives only a number for the file
// system, not its name.
func (Disk) Volume(path string) (model.Volume, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return model.Volume{}, err
	}
	f, err := os.Open("/proc/self/mountinfo")
	if err != nil {
		return model.Volume{}, err
	}
	defer f.Close()
	return volumeIn(f, abs)
}
