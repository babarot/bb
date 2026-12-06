package fs

import (
	"bufio"
	"io"
	"strings"

	"github.com/babarot/bb/internal/model"
)

// networkTypes are the file systems of /proc/self/mountinfo that are
// reached over the network, besides every fuse.* one.
var networkTypes = map[string]bool{"cifs": true, "smb3": true, "smbfs": true, "nfs": true, "nfs4": true}

// mountsIn are the mounts of mountinfo, the text of /proc/self/mountinfo.
func mountsIn(mountinfo io.Reader) ([]model.Volume, error) {
	var mounts []model.Volume
	sc := bufio.NewScanner(mountinfo)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		mount, fstype, source, ok := parseMountLine(sc.Text())
		if !ok {
			continue
		}
		mounts = append(mounts, model.Volume{
			MountPoint: mount, FSType: fstype, Disk: diskOf(source),
			Network: networkTypes[fstype] || strings.HasPrefix(fstype, "fuse."),
		})
	}
	return mounts, sc.Err()
}

// parseMountLine reads a line of mountinfo: the fifth field is the mount
// point, and the fields after the lone "-" the file system type and what
// is mounted.
func parseMountLine(line string) (mount, fstype, source string, ok bool) {
	fields := strings.Fields(line)
	if len(fields) < 5 {
		return "", "", "", false
	}
	for i := 5; i < len(fields)-1; i++ {
		if fields[i] == "-" {
			if i+2 < len(fields) {
				source = unescapeMount(fields[i+2])
			}
			return unescapeMount(fields[4]), fields[i+1], source, true
		}
	}
	return "", "", "", false
}

// hiddenMount says whether a mount is kept out of the list of volumes on
// Linux, which has no mark for it as macOS has: shown are /, what is
// mounted for a person under /media, /run/media, /mnt or their home (not
// under a dot directory), and network volumes outside the system's own
// directories; hidden are the rest, the pseudo file systems among them.
func hiddenMount(mount string, network bool, home string) bool {
	switch {
	case mount == "/":
		return false
	case under(mount, "/media"), under(mount, "/run/media"), under(mount, "/mnt"):
		return false
	case home != "" && home != "/" && under(mount, home):
		return strings.Contains(strings.TrimPrefix(mount, home), "/.")
	case network:
		for _, sys := range []string{"/proc", "/sys", "/dev", "/run", "/boot", "/snap", "/var", "/tmp"} {
			if under(mount, sys) {
				return true
			}
		}
		return false
	}
	return true
}

// unescapeMount undoes the octal escapes mountinfo writes for a space, a
// tab, a newline and a backslash in a path.
func unescapeMount(s string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(s)
}
