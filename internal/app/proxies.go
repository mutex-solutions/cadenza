package app

import (
	"fmt"
	"net/netip"
)

// parseProxies reads CADENZA_TRUSTED_PROXIES: comma-separated addresses or
// CIDR ranges of the reverse proxies in front of the server. Empty (the
// default) trusts none, so X-Forwarded-For is never read.
func parseProxies(v string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, item := range splitList(v) {
		if p, err := netip.ParsePrefix(item); err == nil {
			out = append(out, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(item)
		if err != nil {
			return nil, fmt.Errorf("CADENZA_TRUSTED_PROXIES: %q is not an address or CIDR range such as 10.0.0.0/8", item)
		}
		a = a.Unmap()
		out = append(out, netip.PrefixFrom(a, a.BitLen()))
	}
	return out, nil
}
