package cli

import (
	"encoding/binary"
	"errors"
	"net/netip"

	"golang.org/x/sys/unix"
)

// From linux/sock_diag.h and linux/inet_diag.h.
const (
	sockDiagByFamily = 20
	diagRequestSize  = unix.SizeofNlMsghdr + 56
	diagAnswerSize   = unix.SizeofNlMsghdr + 72
	diagPorts        = unix.SizeofNlMsghdr + 4  // in the answer: the socket's own, then the other one
	diagUser         = unix.SizeofNlMsghdr + 64 // in the answer
)

// socketUser asks for the one IPv4 socket at an address and connected to
// another; to port 0 is one that listens. The kernel looks up just that one,
// however many there are.
func socketUser(at, to netip.AddrPort) (uint32, error) {
	fd, err := unix.Socket(unix.AF_NETLINK, unix.SOCK_RAW|unix.SOCK_CLOEXEC, unix.NETLINK_SOCK_DIAG)
	if err != nil {
		return 0, err
	}
	defer unix.Close(fd)
	if err := unix.Sendto(fd, diagRequest(at, to), 0, &unix.SockaddrNetlink{Family: unix.AF_NETLINK}); err != nil {
		return 0, err
	}
	answer := make([]byte, 4<<10)
	n, _, err := unix.Recvfrom(fd, answer, unix.MSG_DONTWAIT) // it is there when Sendto returns
	if err != nil {
		return 0, err
	}
	return diagAnswer(answer[:n], at, to)
}

func diagRequest(at, to netip.AddrPort) []byte {
	is := binary.NativeEndian
	b := make([]byte, 0, diagRequestSize)
	b = is.AppendUint32(b, diagRequestSize)
	b = is.AppendUint16(b, sockDiagByFamily)
	b = is.AppendUint16(b, unix.NLM_F_REQUEST)
	b = append(b, make([]byte, 8)...) // no number, and from whoever sends it
	b = append(b, unix.AF_INET, unix.IPPROTO_TCP, 0, 0)
	b = is.AppendUint32(b, ^uint32(0)) // in any state
	b = binary.BigEndian.AppendUint16(b, at.Port())
	b = binary.BigEndian.AppendUint16(b, to.Port())
	for _, a := range []netip.Addr{at.Addr(), to.Addr()} {
		four := a.As4()
		b = append(append(b, four[:]...), make([]byte, 12)...)
	}
	b = is.AppendUint32(b, 0)             // on any interface
	return is.AppendUint64(b, ^uint64(0)) // no cookie
}

func diagAnswer(b []byte, at, to netip.AddrPort) (uint32, error) {
	is := binary.NativeEndian
	if len(b) >= unix.SizeofNlMsghdr+4 && is.Uint16(b[4:]) == unix.NLMSG_ERROR {
		if code := unix.Errno(-is.Uint32(b[unix.SizeofNlMsghdr:])); code != unix.ENOENT {
			return 0, code
		}
		return 0, errNoSocket
	}
	if len(b) < diagAnswerSize || is.Uint16(b[4:]) != sockDiagByFamily {
		return 0, errors.New("not an answer this program knows")
	}
	// Without the connection the kernel gives whatever listens at that address.
	if binary.BigEndian.Uint16(b[diagPorts:]) != at.Port() || binary.BigEndian.Uint16(b[diagPorts+2:]) != to.Port() {
		return 0, errNoSocket
	}
	return is.Uint32(b[diagUser:]), nil
}
