//go:build !linux && !darwin

package cli

import "net/netip"

func socketUser(netip.AddrPort, netip.AddrPort) (uint32, error) { return 0, errPeerUser }
