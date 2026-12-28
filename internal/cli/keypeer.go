package cli

import (
	"errors"
	"net"
	"net/netip"
	"os"
)

// Any user of this computer can reach a port on 127.0.0.1. Linux knows whose
// socket is at the other end of a connection. A Mac says only when it is this
// user's own; whatever else is there stays unknown.

var (
	errNoSocket = errors.New("the system knows no such socket")
	errPeerGone = errors.New("the other end is gone")
	errPeerUser = errors.New("the system doesn't say whose connection it is")
)

// keyPeerUser gives the user at the other end of a connection; tests have
// their own.
var keyPeerUser = peerUser

type keyPeer int

const (
	unknownPeer keyPeer = iota
	ownPeer             // a program of the user who runs this command
	otherPeer           // of somebody else, root too, or gone already
)

func keyPeerOf(c net.Conn) keyPeer {
	uid, err := keyPeerUser(c)
	switch {
	case errors.Is(err, errPeerGone):
		return otherPeer
	case err != nil:
		return unknownPeer
	case int64(uid) == int64(os.Geteuid()):
		return ownPeer
	}
	return otherPeer
}

// peerUser gives the user who opened c to a port of this process, or
// errPeerGone when that socket is closed and the system tells of everybody's.
// The port's own socket is there for as long as it listens: only when the
// system finds that one does its "no such socket" say anything.
func peerUser(c net.Conn) (uint32, error) {
	peer, ok := c.RemoteAddr().(*net.TCPAddr)
	here, too := c.LocalAddr().(*net.TCPAddr)
	if !ok || !too {
		return 0, errPeerUser
	}
	from, to := plainAddr(peer), plainAddr(here)
	if !from.Addr().Is4() || !to.Addr().Is4() {
		return 0, errPeerUser
	}
	uid, err := socketUser(from, to)
	if !errors.Is(err, errNoSocket) {
		return uid, err
	}
	if _, err := socketUser(to, netip.AddrPortFrom(netip.IPv4Unspecified(), 0)); err != nil {
		return 0, errPeerUser
	}
	return 0, errPeerGone
}

func plainAddr(a *net.TCPAddr) netip.AddrPort {
	at := a.AddrPort()
	return netip.AddrPortFrom(at.Addr().Unmap(), at.Port())
}
