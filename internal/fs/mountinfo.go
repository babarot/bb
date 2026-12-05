package fs

import (
	"bufio"
	"errors"
	"io"
	"strings"

	"github.com/babarot/bb/internal/model"
)

// networkTypes are the file systems of /proc/self/mountinfo that are
// reached over the network, besides every fuse.* one.
var networkTypes = map[string]bool{"cifs": true, "smb3": true, "smbfs": true, "nfs": true, "nfs4": true}

// volumeIn is the volume of path, an absolute and clean path, from
// mountinfo, the text of /proc/self/mountinfo: the mount whose mount point
// holds path and is the longest.
func volumeIn(mountinfo io.Reader, path string) (model.Volume, error) {
	var best model.Volume
	found := false
	sc := bufio.NewScanner(mountinfo)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		mount, fstype, ok := parseMountLine(sc.Text())
		if !ok || !under(path, mount) {
			continue
		}
		if !found || len(mount) > len(best.MountPoint) {
			best = model.Volume{MountPoint: mount, FSType: fstype, Network: networkTypes[fstype] || strings.HasPrefix(fstype, "fuse.")}
			found = true
		}
	}
	if err := sc.Err(); err != nil {
		return model.Volume{}, err
	}
	if !found {
		return model.Volume{}, errors.New("no mount holds " + path)
	}
	return best, nil
}

// parseMountLine reads a line of mountinfo: the fifth field is the mount
// point, and the field after the lone "-" the file system type.
func parseMountLine(line string) (mount, fstype string, ok bool) {
	fields := strings.Fields(line)
	if len(fields) < 5 {
		return "", "", false
	}
	for i := 5; i < len(fields)-1; i++ {
		if fields[i] == "-" {
			return unescapeMount(fields[4]), fields[i+1], true
		}
	}
	return "", "", false
}

// unescapeMount undoes the octal escapes mountinfo writes for a space, a
// tab, a newline and a backslash in a path.
func unescapeMount(s string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(s)
}

// under reports whether path is mount or inside it.
func under(path, mount string) bool {
	if mount == "/" || path == mount {
		return true
	}
	return strings.HasPrefix(path, mount+"/")
}
