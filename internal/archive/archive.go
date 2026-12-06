// Package archive reads zip files, whose inside tfx shows as a read-only
// directory: what entries a directory in one holds, and the content of a
// file in one. Names are made safe first: an entry whose path is absolute
// or goes up out of the zip is left out, and a name written in Shift_JIS
// by a system that does not mark UTF-8 (Windows) is read as Shift_JIS.
package archive

import (
	"archive/zip"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/japanese"

	"github.com/babarot/tfx/internal/model"
)

// ErrReadOnly is a write inside an archive.
var ErrReadOnly = errors.New("an archive is read only")

// node is a file or a directory in a zip.
type node struct {
	name     string
	dir      bool
	link     bool
	size     int64
	modTime  time.Time
	perm     fs.FileMode
	ino      uint64
	file     *zip.File
	children map[string]*node
}

// Archive is a zip file as it was read: its tree of entries, and the open
// file their content is read from.
type Archive struct {
	path    string
	size    int64
	modTime time.Time
	dev     uint64
	root    *node
	// Skipped is how many entries were left out for their names.
	Skipped int

	mu      sync.Mutex
	f       *os.File
	refs    int
	evicted bool
}

// read reads the zip at p.
func read(p string) (*Archive, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	zr, err := zip.NewReader(f, fi.Size())
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("%s: %w", path.Base(p), err)
	}
	h := fnv.New64a()
	h.Write([]byte(p))
	a := &Archive{path: p, size: fi.Size(), modTime: fi.ModTime(), dev: h.Sum64() | 1<<63, f: f}
	a.root = &node{dir: true, modTime: fi.ModTime(), perm: 0o755, ino: 1, children: map[string]*node{}}
	next := uint64(2)
	for _, zf := range zr.File {
		name, ok := entryName(zf)
		if !ok {
			a.Skipped++
			continue
		}
		dir := strings.HasSuffix(zf.Name, "/") || zf.Mode().IsDir()
		parts := strings.Split(name, "/")
		cur := a.root
		for i, part := range parts {
			last := i == len(parts)-1
			c, ok := cur.children[part]
			switch {
			case !ok:
				c = &node{name: part, ino: next, modTime: fi.ModTime(), perm: 0o755}
				next++
				cur.children[part] = c
				if !last || dir {
					c.dir, c.children = true, map[string]*node{}
				}
			case !c.dir && (!last || dir):
				// A file and a directory of one name: the directory
				// wins, as more is in it.
				a.Skipped++
				c.dir, c.file, c.children = true, nil, map[string]*node{}
			case last && !dir:
				a.Skipped++ // a second entry of a name
				continue
			}
			if last {
				c.modTime = zf.Modified
				if c.modTime.IsZero() {
					c.modTime = fi.ModTime()
				}
				// Windows zips say 0666 and 0777: no one else may
				// write what tfx extracts.
				if perm := zf.Mode().Perm() &^ 0o022; perm != 0 {
					c.perm = perm
				} else if !c.dir {
					c.perm = 0o644
				}
				if !c.dir {
					c.file, c.size = zf, int64(zf.UncompressedSize64)
					c.link = zf.Mode()&fs.ModeSymlink != 0
				}
			}
			cur = c
		}
	}
	return a, nil
}

// entryName is the path of an entry as tfx shows it, cleaned, and false
// when it must be left out: absolute, going up out of the zip, or empty.
func entryName(zf *zip.File) (string, bool) {
	n := zf.Name
	if zf.NonUTF8 && !utf8.ValidString(n) {
		if d, err := japanese.ShiftJIS.NewDecoder().String(n); err == nil {
			// Windows writes \ between the directories.
			n = strings.ReplaceAll(d, `\`, "/")
		}
	}
	if strings.ContainsRune(n, 0) || strings.HasPrefix(n, "/") || strings.HasPrefix(n, `\`) || (len(n) > 1 && n[1] == ':') {
		return "", false
	}
	n = path.Clean(n)
	if n == "." || n == ".." || strings.HasPrefix(n, "../") {
		return "", false
	}
	return n, true
}

// find is the node at inner, a path in the zip.
func (a *Archive) find(inner string) (*node, error) {
	cur := a.root
	if inner == "" {
		return cur, nil
	}
	for part := range strings.SplitSeq(inner, "/") {
		if !cur.dir {
			return nil, fs.ErrNotExist
		}
		c, ok := cur.children[part]
		if !ok {
			return nil, fs.ErrNotExist
		}
		cur = c
	}
	return cur, nil
}

func (a *Archive) entry(n *node) model.Entry {
	e := model.Entry{Name: n.name, Kind: model.KindFile, Size: n.size, Perm: n.perm, ModTime: n.modTime, Inode: n.ino}
	switch {
	case n.dir:
		e.Kind, e.Size = model.KindDir, 0
	case n.link:
		e.Kind = model.KindSymlink
	}
	return e
}

// ReadDir is the entries of the directory at inner, sorted by name.
func (a *Archive) ReadDir(inner string) ([]model.Entry, error) {
	n, err := a.find(inner)
	if err != nil {
		return nil, err
	}
	if !n.dir {
		return nil, fmt.Errorf("%s: not a directory", inner)
	}
	es := make([]model.Entry, 0, len(n.children))
	for _, c := range n.children {
		es = append(es, a.entry(c))
	}
	slices.SortFunc(es, func(x, y model.Entry) int { return strings.Compare(x.Name, y.Name) })
	return es, nil
}

// Identify says what is at inner. A link in a zip is not made on the disk:
// it is told as model.KindOther, which nothing copies.
func (a *Archive) Identify(inner string) (model.Identity, error) {
	n, err := a.find(inner)
	if errors.Is(err, fs.ErrNotExist) {
		return model.Identity{}, nil
	}
	if err != nil {
		return model.Identity{}, err
	}
	e := a.entry(n)
	if n.link {
		e.Kind = model.KindOther
	}
	return model.Identity{Exists: true, Kind: e.Kind, Dev: a.dev, Ino: n.ino, Size: e.Size, ModTime: e.ModTime, Perm: e.Perm}, nil
}

// Open opens the file at inner for reading. The content is checked
// against the zip's checksum as it is read.
func (a *Archive) Open(inner string) (io.ReadCloser, error) {
	n, err := a.find(inner)
	if err != nil {
		return nil, err
	}
	if n.dir || n.file == nil {
		return nil, fmt.Errorf("%s: not a file", inner)
	}
	if n.link {
		return nil, fmt.Errorf("%s: a link in an archive is not read", inner)
	}
	r, err := n.file.Open()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", inner, err)
	}
	return r, nil
}

// release lets go of a, which closes once evicted and unused.
func (a *Archive) release() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.refs--
	if a.evicted && a.refs == 0 {
		a.f.Close()
	}
}

// Cache keeps the zips read last, read again when their size or time
// changes. It is safe to use at once from goroutines.
type Cache struct {
	// Read, when set, is told of each zip read, with how many entries
	// were left out for their names.
	Read func(path string, skipped int)

	mu   sync.Mutex
	kept []*Archive
}

// keep is how many zips a Cache keeps open.
const keep = 4

// Use calls f with the zip at p as it is now.
func (c *Cache) Use(p string, f func(a *Archive) error) error {
	a, err := c.get(p)
	if err != nil {
		return err
	}
	defer a.release()
	return f(a)
}

func (c *Cache) get(p string) (*Archive, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	for i, a := range c.kept {
		if a.path != p {
			continue
		}
		if a.size == fi.Size() && a.modTime.Equal(fi.ModTime()) {
			c.kept = append(append([]*Archive{a}, c.kept[:i]...), c.kept[i+1:]...)
			a.mu.Lock()
			a.refs++
			a.mu.Unlock()
			c.mu.Unlock()
			return a, nil
		}
		c.kept = slices.Delete(c.kept, i, i+1)
		c.evict(a)
		break
	}
	c.mu.Unlock()
	a, err := read(p)
	if err != nil {
		return nil, err
	}
	if c.Read != nil {
		c.Read(p, a.Skipped)
	}
	a.refs = 1
	c.mu.Lock()
	c.kept = append([]*Archive{a}, c.kept...)
	for len(c.kept) > keep {
		c.evict(c.kept[len(c.kept)-1])
		c.kept = c.kept[:len(c.kept)-1]
	}
	c.mu.Unlock()
	return a, nil
}

func (c *Cache) evict(a *Archive) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.evicted = true
	if a.refs == 0 {
		a.f.Close()
	}
}
