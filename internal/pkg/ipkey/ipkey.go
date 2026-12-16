package ipkey

import "net/netip"

// Key returns the rate-limit key for ip. IPv4 addresses are returned
// unmapped and canonical; IPv6 addresses become their /64 network prefix.
// Anything that is not an address is returned unchanged.
func Key(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap()
	if !addr.Is6() {
		return addr.String()
	}
	return netip.PrefixFrom(addr, 64).Masked().String()
}
