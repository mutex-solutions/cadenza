package cli

import (
	"encoding/binary"
	"net/netip"
	"os"
	"syscall"
	"unsafe"
)

// The calls of Apple's libproc.h, from the library every program on a Mac has.
// They are reached without C, the way golang.org/x/sys/unix reaches others:
// keypeer_darwin.s has the other half.

//go:cgo_import_dynamic libc_proc_listpids proc_listpids "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_proc_pidinfo proc_pidinfo "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_proc_pidfdinfo proc_pidfdinfo "/usr/lib/libSystem.B.dylib"

var procListPidsAddr, procPidInfoAddr, procPidFDInfoAddr uintptr

//go:linkname libraryCall syscall.syscall6
func libraryCall(fn, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2 uintptr, err syscall.Errno)

// From sys/proc_info.h.
const (
	procUIDOnly    = 4 // processes that run as this user
	procListFDs    = 1
	procFDSize     = 8 // a file's number, then its kind
	procFDSocket   = 2
	procSocketInfo = 3
	procMostBytes  = 4 << 20 // of one list
)

var macSockets = &socketFinder{system: &libproc{info: make([]byte, sockInfoSize)}}

// socketUser finds the one IPv4 socket at an address and connected to another
// among those of this user. Nobody knows whose any other is, or whether it is
// there: that is never errNoSocket here.
func socketUser(at, to netip.AddrPort) (uint32, error) {
	if to.Port() == 0 || !macSockets.find(at, to) {
		return 0, errPeerUser
	}
	return uint32(os.Geteuid()), nil //nolint:gosec // never negative on a Mac
}

// libproc is this Mac. Only one look at a time uses it.
type libproc struct{ list, info []byte }

func (p *libproc) processes() []int32 {
	b := p.whole(func(b []byte) int {
		n, _, _ := libraryCall(procListPidsAddr, procUIDOnly, uintptr(os.Geteuid()), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0, 0)
		return int(int32(n)) //nolint:gosec // G115: a C int
	})
	var pids []int32
	for ; len(b) >= 4; b = b[4:] {
		if pid := int32(binary.LittleEndian.Uint32(b)); pid > 0 { //nolint:gosec // G115: a C int
			pids = append(pids, pid)
		}
	}
	return pids
}

func (p *libproc) sockets(pid int32) []int32 {
	b := p.whole(func(b []byte) int {
		n, _, _ := libraryCall(procPidInfoAddr, uintptr(pid), procListFDs, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0) //nolint:gosec // G103: the call's buffer
		return int(int32(n))                                                                                                      //nolint:gosec // G115: a C int
	})
	var numbers []int32
	for ; len(b) >= procFDSize; b = b[procFDSize:] {
		if binary.LittleEndian.Uint32(b[4:]) == procFDSocket {
			numbers = append(numbers, int32(binary.LittleEndian.Uint32(b))) //nolint:gosec // G115: a C int
		}
	}
	return numbers
}

func (p *libproc) socket(pid, number int32) []byte {
	n, _, _ := libraryCall(procPidFDInfoAddr, uintptr(pid), uintptr(number), procSocketInfo, uintptr(unsafe.Pointer(&p.info[0])), uintptr(len(p.info)), 0) //nolint:gosec // G103: the call's buffer
	if int32(n) != sockInfoSize {                                                                                                                          //nolint:gosec // G115: a C int
		return nil
	}
	return p.info
}

// whole calls read with more room until something is left of it: the calls cut
// a list that doesn't fit, and don't say so. They give 0 for a failure.
func (p *libproc) whole(read func([]byte) int) []byte {
	if p.list == nil {
		p.list = make([]byte, 16<<10)
	}
	for {
		n := read(p.list)
		if n <= 0 {
			return nil
		}
		if n < len(p.list) || len(p.list) >= procMostBytes {
			return p.list[:min(n, len(p.list))]
		}
		p.list = make([]byte, 2*len(p.list))
	}
}
