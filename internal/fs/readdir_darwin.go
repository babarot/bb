package fs

import (
	"context"
	"encoding/binary"
	"errors"
	iofs "io/fs"
	"os"
	"syscall"
	"time"

	"github.com/babarot/tfx/internal/model"
)

// The attributes getattrlistbulk(2) is asked for, from sys/attr.h. They
// come back in the order of their bits, common attributes first.
const (
	attrCmnName          = 0x00000001
	attrCmnObjType       = 0x00000008
	attrCmnModTime       = 0x00000400
	attrCmnAccessMask    = 0x00020000
	attrCmnFileID        = 0x02000000
	attrCmnError         = 0x20000000
	attrCmnReturnedAttrs = 0x80000000
	attrFileDataLength   = 0x00000200
	attrBitMapCount      = 5
)

// The object types of sys/vnode.h.
const (
	vReg = 1
	vDir = 2
	vLnk = 5
)

// attrlist is struct attrlist of sys/attr.h.
type attrlist struct {
	bitmapcount, reserved                            uint16
	commonattr, volattr, dirattr, fileattr, forkattr uint32
}

// bulkBuffer is how much one call fills: a few hundred entries.
const bulkBuffer = 256 << 10

// ReadDir reads the entries of the directory at path with
// getattrlistbulk(2), sorted by name. It reads many entries in one call,
// where a stat for each would take one round trip each on a network
// volume, and its attributes are those of Lstat: a symbolic link is not
// followed.
func (Disk) ReadDir(ctx context.Context, path string) ([]model.Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	al := attrlist{
		bitmapcount: attrBitMapCount,
		commonattr:  attrCmnReturnedAttrs | attrCmnName | attrCmnError | attrCmnObjType | attrCmnModTime | attrCmnAccessMask | attrCmnFileID,
		fileattr:    attrFileDataLength,
	}
	buf := make([]byte, bulkBuffer)
	var es []model.Entry
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n, err := getattrlistbulk(f.Fd(), &al, buf)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			return nil, &iofs.PathError{Op: "getattrlistbulk", Path: path, Err: err}
		}
		if n == 0 {
			break
		}
		p := buf
		for range int(n) {
			e, length, err := parseRecord(p)
			if err != nil {
				return nil, &iofs.PathError{Op: "getattrlistbulk", Path: path, Err: err}
			}
			if e.Name != "" {
				es = append(es, e)
			}
			p = p[length:]
		}
	}
	sortByName(es)
	return es, nil
}

var errShortRecord = errors.New("a record is cut short")

// parseRecord reads the entry at the start of p, a record of
// getattrlistbulk's buffer, and says how long the record is. An entry the
// system could not read the attributes of is returned with its name and
// KindOther.
func parseRecord(p []byte) (model.Entry, int, error) {
	le := binary.NativeEndian
	if len(p) < 4 {
		return model.Entry{}, 0, errShortRecord
	}
	length := int(le.Uint32(p))
	if length < 24 || length > len(p) {
		return model.Entry{}, 0, errShortRecord
	}
	rec := p[:length]
	common := le.Uint32(rec[4:])
	file := le.Uint32(rec[4+12:])
	off := 24
	// read returns the next n bytes of the record, or nil past its end.
	read := func(n int) []byte {
		if off+n > len(rec) {
			return nil
		}
		b := rec[off : off+n]
		off += n
		return b
	}
	var e model.Entry
	failed := false
	if common&attrCmnError != 0 {
		b := read(4)
		if b == nil {
			return e, 0, errShortRecord
		}
		failed = le.Uint32(b) != 0
	}
	if common&attrCmnName != 0 {
		at := off
		b := read(8)
		if b == nil {
			return e, 0, errShortRecord
		}
		start := at + int(int32(le.Uint32(b)))
		n := int(le.Uint32(b[4:]))
		if n < 1 || start < 0 || start+n > len(rec) {
			return e, 0, errShortRecord
		}
		e.Name = string(rec[start : start+n-1]) // without the NUL
	}
	if failed {
		e.Kind = model.KindOther
		return e, length, nil
	}
	if common&attrCmnObjType != 0 {
		b := read(4)
		if b == nil {
			return e, 0, errShortRecord
		}
		switch le.Uint32(b) {
		case vReg:
			e.Kind = model.KindFile
		case vDir:
			e.Kind = model.KindDir
		case vLnk:
			e.Kind = model.KindSymlink
		default:
			e.Kind = model.KindOther
		}
	}
	if common&attrCmnModTime != 0 {
		b := read(16)
		if b == nil {
			return e, 0, errShortRecord
		}
		e.ModTime = time.Unix(int64(le.Uint64(b)), int64(le.Uint64(b[8:])))
	}
	if common&attrCmnAccessMask != 0 {
		b := read(4)
		if b == nil {
			return e, 0, errShortRecord
		}
		e.Perm = iofs.FileMode(le.Uint32(b)) & iofs.ModePerm
	}
	if common&attrCmnFileID != 0 {
		b := read(8)
		if b == nil {
			return e, 0, errShortRecord
		}
		e.Inode = le.Uint64(b)
	}
	if file&attrFileDataLength != 0 {
		b := read(8)
		if b == nil {
			return e, 0, errShortRecord
		}
		e.Size = int64(le.Uint64(b))
	}
	return e, length, nil
}
