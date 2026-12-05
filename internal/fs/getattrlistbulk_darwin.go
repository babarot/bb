package fs

import (
	"syscall"
	"unsafe"
)

// getattrlistbulk is called through libSystem, as golang.org/x/sys/unix
// calls the system on macOS: Apple keeps the library's functions stable,
// not the numbers of the system calls behind them. The address of the
// library's function is filled in by the trampoline in the .s files.

//go:cgo_import_dynamic libc_getattrlistbulk getattrlistbulk "/usr/lib/libSystem.B.dylib"

var getattrlistbulkTrampolineAddr uintptr

//go:linkname syscall6 syscall.syscall6
func syscall6(fn, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2 uintptr, err syscall.Errno)

// getattrlistbulk fills buf with the attributes al asks for of the next
// entries of the directory open as fd, and says how many it filled: 0 at
// the end.
func getattrlistbulk(fd uintptr, al *attrlist, buf []byte) (int, error) {
	n, _, errno := syscall6(getattrlistbulkTrampolineAddr, fd, uintptr(unsafe.Pointer(al)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0)
	if errno != 0 {
		return 0, errno
	}
	return int(n), nil
}
