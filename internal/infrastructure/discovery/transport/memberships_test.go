package transport

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"syscall"
	"testing"
)

// fakeJoins mimics the kernel: membership is per interface, so a second
// join on an interface that is already a member fails with EADDRINUSE.
type fakeJoins struct {
	ifaceOf map[netip.Addr]int
	member  map[int]bool
	calls   []netip.Addr
	fail    map[netip.Addr]error
}

func (f *fakeJoins) join(addr [4]byte) error {
	ip := netip.AddrFrom4(addr)
	f.calls = append(f.calls, ip)
	if err := f.fail[ip]; err != nil {
		return err
	}
	index := f.ifaceOf[ip]
	if f.member[index] {
		return syscall.EADDRINUSE
	}
	f.member[index] = true
	return nil
}

func TestMembershipsKeepAnInterfaceWhoseAddressChanges(t *testing.T) {
	joins := &fakeJoins{member: map[int]bool{}, ifaceOf: map[netip.Addr]int{
		netip.MustParseAddr("192.168.1.5"): 2, netip.MustParseAddr("192.168.1.9"): 2, netip.MustParseAddr("10.0.0.4"): 2,
	}}
	current := []netInterface{{index: 2, prefixes: []netip.Prefix{prefix("192.168.1.5", 24)}}}
	m := memberships{list: func() ([]netInterface, error) { return current, nil }, join: joins.join}
	if got := m.refresh(); !slices.Equal(got, []netip.Prefix{prefix("192.168.1.5", 24)}) {
		t.Fatalf("first refresh = %v", got)
	}
	// DHCP hands out a new address, then a second one, on the same interface.
	current = []netInterface{{index: 2, prefixes: []netip.Prefix{prefix("192.168.1.9", 24), prefix("10.0.0.4", 8)}}}
	got := m.refresh()
	if !slices.Equal(got, []netip.Prefix{prefix("10.0.0.4", 8), prefix("192.168.1.9", 24)}) {
		t.Fatalf("after address change = %v, want both new addresses", got)
	}
	if len(joins.calls) != 1 {
		t.Fatalf("joins = %v, want one join for the one interface", joins.calls)
	}
}

func TestMembershipsTreatAddressInUseAsJoined(t *testing.T) {
	joins := &fakeJoins{member: map[int]bool{3: true}, ifaceOf: map[netip.Addr]int{netip.MustParseAddr("192.168.1.9"): 3}}
	current := []netInterface{{index: 3, prefixes: []netip.Prefix{prefix("192.168.1.9", 24)}}}
	m := memberships{list: func() ([]netInterface, error) { return current, nil }, join: joins.join}
	if got := m.refresh(); len(got) != 1 {
		t.Fatalf("an interface already in the group was dropped: %v", got)
	}
}

func TestMembershipsRejoinAfterInterfaceReturns(t *testing.T) {
	joins := &fakeJoins{member: map[int]bool{}, ifaceOf: map[netip.Addr]int{netip.MustParseAddr("192.168.1.5"): 4}}
	current := []netInterface{{index: 4, prefixes: []netip.Prefix{prefix("192.168.1.5", 24)}}}
	m := memberships{list: func() ([]netInterface, error) { return current, nil }, join: joins.join}
	m.refresh()
	current = nil
	if got := m.refresh(); len(got) != 0 {
		t.Fatalf("gone interface still listed: %v", got)
	}
	delete(joins.member, 4) // the kernel drops membership with the interface
	current = []netInterface{{index: 4, prefixes: []netip.Prefix{prefix("192.168.1.5", 24)}}}
	if got := m.refresh(); len(got) != 1 || len(joins.calls) != 2 {
		t.Fatalf("returned interface = %v after joins %v, want it joined again", got, joins.calls)
	}
}

func TestMembershipsSkipAnInterfaceThatCannotJoin(t *testing.T) {
	bad, good := netip.MustParseAddr("10.0.0.4"), netip.MustParseAddr("192.168.1.5")
	joins := &fakeJoins{member: map[int]bool{}, ifaceOf: map[netip.Addr]int{bad: 5, good: 6},
		fail: map[netip.Addr]error{bad: syscall.ENODEV}}
	m := memberships{list: func() ([]netInterface, error) {
		return []netInterface{{index: 5, prefixes: []netip.Prefix{prefix("10.0.0.4", 8)}}, {index: 6, prefixes: []netip.Prefix{prefix("192.168.1.5", 24)}}}, nil
	}, join: joins.join}
	if got := m.refresh(); !slices.Equal(got, []netip.Prefix{prefix("192.168.1.5", 24)}) {
		t.Fatalf("refresh = %v, want only the joinable interface", got)
	}
	m.list = func() ([]netInterface, error) { return nil, errors.New("netlink down") }
	if got := m.refresh(); !slices.Equal(got, []netip.Prefix{prefix("192.168.1.5", 24)}) {
		t.Fatalf("listing failure = %v, want the previous interfaces kept", got)
	}
}

func TestMembershipsListingFailureBeforeAnySuccessIsEmpty(t *testing.T) {
	m := memberships{list: func() ([]netInterface, error) { return nil, errors.New("netlink down") },
		join: func([4]byte) error { return nil }}
	if got := m.refresh(); len(got) != 0 {
		t.Fatalf("first refresh with a listing failure = %v, want nothing", got)
	}
}

func TestInterfaceAddrsSkipsUnreadableInterface(t *testing.T) {
	ifaces := []net.Interface{
		{Index: 1, Name: "broken", Flags: net.FlagUp | net.FlagMulticast},
		{Index: 2, Name: "down", Flags: net.FlagMulticast},
		{Index: 3, Name: "eth0", Flags: net.FlagUp | net.FlagMulticast},
	}
	addrs := func(i net.Interface) ([]net.Addr, error) {
		if i.Name == "broken" {
			return nil, fmt.Errorf("addresses of %s: permission denied", i.Name)
		}
		return []net.Addr{&net.IPNet{IP: net.ParseIP("192.168.1.5"), Mask: net.CIDRMask(24, 32)},
			&net.IPNet{IP: net.ParseIP("fd00::5"), Mask: net.CIDRMask(64, 128)}}, nil
	}
	got := interfaceAddrs(ifaces, addrs)
	if len(got) != 1 || got[0].index != 3 || !slices.Equal(got[0].prefixes, []netip.Prefix{prefix("192.168.1.5", 24)}) {
		t.Fatalf("interfaces = %+v, want only eth0 with its IPv4 address", got)
	}
}
