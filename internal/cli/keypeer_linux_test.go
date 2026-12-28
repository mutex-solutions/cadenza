package cli

import (
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

// Java and others reach 127.0.0.1 with a socket made for IPv6.
func TestAnIPv6SocketAtAnIPv4AddressHasItsUser(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	fd, err := unix.Socket(unix.AF_INET6, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Skip("no IPv6 here:", err)
	}
	defer unix.Close(fd)
	to := &unix.SockaddrInet6{Port: l.Addr().(*net.TCPAddr).Port, Addr: netip.MustParseAddr("::ffff:127.0.0.1").As16()}
	if err := unix.Connect(fd, to); err != nil {
		t.Fatal(err)
	}
	c, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if uid, err := peerUser(c); err != nil || int(uid) != os.Geteuid() {
		t.Errorf("%d, %v", uid, err)
	}
}

func TestDiagAnswer(t *testing.T) {
	at, to := netip.MustParseAddrPort("127.0.0.1:50001"), netip.MustParseAddrPort("127.0.0.1:40000")
	is := binary.NativeEndian
	answer := func(own, their uint16) []byte {
		b := make([]byte, diagAnswerSize)
		is.PutUint16(b[4:], sockDiagByFamily)
		binary.BigEndian.PutUint16(b[diagPorts:], own)
		binary.BigEndian.PutUint16(b[diagPorts+2:], their)
		is.PutUint32(b[diagUser:], 4242)
		return b
	}
	refused := func(code unix.Errno) []byte {
		b := make([]byte, unix.SizeofNlMsghdr+20)
		is.PutUint16(b[4:], unix.NLMSG_ERROR)
		is.PutUint32(b[unix.SizeofNlMsghdr:], -uint32(code)) //nolint:gosec // error numbers are small
		return b
	}
	if uid, err := diagAnswer(answer(50001, 40000), at, to); uid != 4242 || err != nil {
		t.Errorf("%d, %v", uid, err)
	}
	for about, b := range map[string][]byte{"a listener": answer(50001, 0), "another socket": answer(50002, 40000), "none": refused(unix.ENOENT)} {
		if _, err := diagAnswer(b, at, to); !errors.Is(err, errNoSocket) {
			t.Errorf("%s: %v", about, err)
		}
	}
	for about, b := range map[string][]byte{"empty": nil, "cut off": answer(50001, 40000)[:diagAnswerSize-1], "not allowed": refused(unix.EPERM), "another kind": make([]byte, diagAnswerSize)} {
		if uid, err := diagAnswer(b, at, to); err == nil || errors.Is(err, errNoSocket) || uid != 0 {
			t.Errorf("%s: %d, %v", about, uid, err)
		}
	}
}

func BenchmarkPeerUser(b *testing.B) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		b.Fatal(err)
	}
	defer l.Close()
	program, err := net.Dial("tcp4", l.Addr().String())
	if err != nil {
		b.Fatal(err)
	}
	defer program.Close()
	c, err := l.Accept()
	if err != nil {
		b.Fatal(err)
	}
	defer c.Close()
	for b.Loop() {
		if _, err := peerUser(c); err != nil {
			b.Fatal(err)
		}
	}
}
