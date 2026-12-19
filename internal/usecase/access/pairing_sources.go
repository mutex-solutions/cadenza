package access

import (
	"crypto/sha256"
	"encoding/hex"
	"net/netip"
	"slices"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
)

// listedPerSource caps the live waiting-list rows one source has at once.
const listedPerSource = 3

// sourceHash is what a pairing stores of its source: a hash of sourceKey,
// so the database never holds the address itself.
func sourceHash(addr string) string {
	sum := sha256.Sum256([]byte("cadenza-pairing-source:" + sourceKey(addr)))
	return hex.EncodeToString(sum[:12])
}

// sourceKey groups an address with its neighbours: IPv6 hosts pick any
// address in their /64, so the whole /64 counts as one source.
func sourceKey(addr string) string {
	ip, err := netip.ParseAddr(addr)
	if err != nil {
		return addr
	}
	ip = ip.Unmap()
	if ip.Is4() {
		return ip.String()
	}
	return netip.PrefixFrom(ip, 64).Masked().String()
}

// fewerRowsFirst orders the waiting list by how many rows each source has,
// fewest first, keeping the store's order otherwise: a host that fills its
// share can't push a lone real machine down the list. Rows without a source
// (from before v0.2.7) count as their own.
func fewerRowsFirst(rows []accessdomain.Pairing) []accessdomain.Pairing {
	per := map[string]int{}
	for _, p := range rows {
		if p.Source != "" {
			per[p.Source]++
		}
	}
	weight := func(p accessdomain.Pairing) int {
		if p.Source == "" {
			return 1
		}
		return per[p.Source]
	}
	out := slices.Clone(rows)
	slices.SortStableFunc(out, func(a, b accessdomain.Pairing) int { return weight(a) - weight(b) })
	return out
}
