package fs

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/babarot/tfx/internal/model"
)

// maxLinks is how many symbolic links resolving a path follows.
const maxLinks = 40

// volumeOf is the volume of path among mounts: the mount whose mount point
// holds path, symbolic links resolved, and is the longest. Nothing on a
// network volume is looked at: links are followed only while the path is
// still on a local one, since a stat on a mount that does not answer does
// not return. A link inside a network volume is taken as it is.
func volumeOf(path string, mounts []model.Volume) (model.Volume, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return model.Volume{}, err
	}
	isMount := map[string]bool{}
	for _, m := range mounts {
		isMount[m.MountPoint] = true
	}
	resolved := "/"
	rest := split(abs)
	links := 0
	for len(rest) > 0 {
		comp := rest[0]
		rest = rest[1:]
		if comp == ".." {
			resolved = filepath.Dir(resolved)
			continue
		}
		if v, ok := mountOf(resolved, mounts); ok && v.Network {
			resolved = filepath.Join(append([]string{resolved, comp}, rest...)...)
			break
		}
		next := filepath.Join(resolved, comp)
		if isMount[next] {
			// A mount point is a directory, and stat on it would reach
			// the volume mounted there.
			resolved = next
			continue
		}
		fi, err := os.Lstat(next)
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			// What is not there or cannot be read is taken as it is.
			resolved = next
			continue
		}
		if links++; links > maxLinks {
			return model.Volume{}, errors.New(path + ": too many symbolic links")
		}
		target, err := os.Readlink(next)
		if err != nil {
			resolved = next
			continue
		}
		if filepath.IsAbs(target) {
			resolved = "/"
		}
		rest = append(split(target), rest...)
	}
	v, ok := mountOf(resolved, mounts)
	if !ok {
		return model.Volume{}, errors.New("no mount holds " + path)
	}
	return v, nil
}

// split is the names of path, "." dropped.
func split(path string) []string {
	var names []string
	for n := range strings.SplitSeq(path, "/") {
		if n != "" && n != "." {
			names = append(names, n)
		}
	}
	return names
}

// mountOf is the mount among mounts whose mount point holds path, an
// absolute and clean path, and is the longest.
func mountOf(path string, mounts []model.Volume) (model.Volume, bool) {
	var best model.Volume
	found := false
	for _, m := range mounts {
		if under(path, m.MountPoint) && (!found || len(m.MountPoint) > len(best.MountPoint)) {
			best, found = m, true
		}
	}
	return best, found
}

// under reports whether path is mount or inside it.
func under(path, mount string) bool {
	if mount == "/" || path == mount {
		return true
	}
	return strings.HasPrefix(path, mount+"/")
}

// wholeDisk matches the name of a disk at the start of a device's name, its
// partition or volume number left out: disk3 of disk3s1s1 on macOS, and on
// Linux nvme0n1 of nvme0n1p2, mmcblk0 of mmcblk0p1, sda of sda1.
var wholeDisk = regexp.MustCompile(`^(disk[0-9]+|nvme[0-9]+n[0-9]+|mmcblk[0-9]+|[hsv]d[a-z]+|xvd[a-z]+)`)

// diskOf is the disk a volume mounted from dev is on, or "" when dev is not
// a disk of this machine (a share, a pseudo file system).
func diskOf(dev string) string {
	name, ok := strings.CutPrefix(dev, "/dev/")
	if !ok {
		return ""
	}
	return wholeDisk.FindString(name)
}
