//go:build discovery_smoke && linux

package transport

import (
	"net"
	"net/netip"
	"testing"
)

// TestSmokeLoopbackSecondAddressStaysJoined joins the group on lo through
// 127.0.0.1, then sees lo again under 127.0.0.2 with no remembered join (as
// after a restart of the bookkeeping): the kernel answers EADDRINUSE and the
// interface must stay listed.
func TestSmokeLoopbackSecondAddressStaysJoined(t *testing.T) {
	lo, err := net.InterfaceByName("lo")
	if err != nil {
		t.Skip("no loopback interface named lo")
	}
	pc, err := net.ListenPacket("udp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	tr := &udpTransport{conn: pc.(*net.UDPConn)}
	defer tr.Close()
	addr := prefix("127.0.0.1", 8)
	m := memberships{list: func() ([]netInterface, error) {
		return []netInterface{{index: lo.Index, prefixes: []netip.Prefix{addr}}}, nil
	}, join: tr.joinGroup}
	if got := m.refresh(); len(got) != 1 {
		t.Skipf("cannot join the group on lo: %v", got)
	}
	m.joined = nil
	addr = prefix("127.0.0.2", 8)
	if got := m.refresh(); len(got) != 1 || got[0] != addr {
		t.Fatalf("second loopback address = %v, want lo kept as joined", got)
	}
}
