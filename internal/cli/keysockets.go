package cli

import (
	"encoding/binary"
	"net/netip"
	"slices"
	"sync"
	"time"
)

// A Mac tells a program about no other program's sockets in its list of all.
// Of the processes of one's own user it tells everything, down to each socket.
// So a connection's other end is looked for there: found, it is this user's
// for certain. Not found says nothing about whose it is. This file is for
// every system so that its tests are too.

// From macOS's sys/proc_info.h, places in struct socket_fdinfo. Numbers are
// little-endian on every Mac, but for ports.
const (
	sockInfoSize  = 792
	sockKind      = 256
	sockTheirPort = 264
	sockOwnPort   = 268
	sockVersion   = 288
	sockTheirIPv4 = 308 // the last four bytes of the room for an IPv6 one
	sockOwnIPv4   = 324
	sockState     = 344

	sockKindTCP   = 2
	sockIPv4      = 0x1 // also a socket made for IPv6 at an IPv4 address
	sockListens   = 1   // the state; 0 is closed
	sockLingering = 10  // nobody's any more: another one may take its address
)

const (
	socketLooks = 2                     // for one connection
	socketPause = 20 * time.Millisecond // between them
)

// socketSystem tells of this user's processes. What ended meanwhile, or may
// not be read, has nothing.
type socketSystem interface {
	processes() []int32
	sockets(pid int32) []int32
	socket(pid, number int32) []byte // may be overwritten by the next call
}

// socketFinder looks through this user's processes, once for all who ask at
// the same time: a crowd of connections costs no more than one after another.
type socketFinder struct {
	system socketSystem

	mu      sync.Mutex
	waiting []*socketAsk // for the next look
	looking bool

	last int32 // the process found last, for the look alone
}

type socketAsk struct {
	at, to netip.AddrPort
	found  chan bool // takes one answer without a reader
}

// find is whether a process of this user has the IPv4 socket at an address and
// connected to another. The second look is for a socket that one process was
// just handing to the next.
func (f *socketFinder) find(at, to netip.AddrPort) bool {
	for i := range socketLooks {
		if i > 0 {
			time.Sleep(socketPause)
		}
		if <-f.ask(at, to) {
			return true
		}
	}
	return false
}

// ask has the answer of a look that begins after it.
func (f *socketFinder) ask(at, to netip.AddrPort) <-chan bool {
	a := &socketAsk{at: at, to: to, found: make(chan bool, 1)}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.waiting = append(f.waiting, a)
	if !f.looking {
		f.looking = true
		go f.run()
	}
	return a.found
}

// run looks until nobody waits.
func (f *socketFinder) run() {
	for {
		f.mu.Lock()
		asks := f.waiting
		f.waiting, f.looking = nil, len(asks) > 0
		f.mu.Unlock()
		if len(asks) == 0 {
			return
		}
		for _, a := range f.look(asks) {
			a.found <- false
		}
	}
}

// look tells whoever is found at once, and gives the others. It begins with
// the process found last and goes on with the newest: a program that opens
// many connections is found with a few calls.
func (f *socketFinder) look(asks []*socketAsk) []*socketAsk {
	pids := f.system.processes()
	slices.SortFunc(pids, func(a, b int32) int {
		switch {
		case a == b:
			return 0
		case a == f.last || b != f.last && a > b:
			return -1
		}
		return 1
	})
	for _, pid := range pids {
		for _, number := range f.system.sockets(pid) {
			at, to, ok := connectionOf(f.system.socket(pid, number))
			if !ok {
				continue
			}
			asks = slices.DeleteFunc(asks, func(a *socketAsk) bool {
				if a.at != at || a.to != to {
					return false
				}
				f.last = pid
				a.found <- true
				return true
			})
			if len(asks) == 0 {
				return nil
			}
		}
	}
	return asks
}

// connectionOf reads both ends of a connection over IPv4, the socket's own
// first; false for every other socket and for one whose connection is over.
func connectionOf(b []byte) (at, to netip.AddrPort, ok bool) {
	is := binary.LittleEndian
	if len(b) != sockInfoSize || is.Uint32(b[sockKind:]) != sockKindTCP || b[sockVersion]&sockIPv4 == 0 {
		return at, to, false
	}
	if state := is.Uint32(b[sockState:]); state <= sockListens || state >= sockLingering {
		return at, to, false
	}
	end := func(ip, port int) netip.AddrPort {
		return netip.AddrPortFrom(netip.AddrFrom4([4]byte(b[ip:])), binary.BigEndian.Uint16(b[port:]))
	}
	return end(sockOwnIPv4, sockOwnPort), end(sockTheirIPv4, sockTheirPort), true
}
