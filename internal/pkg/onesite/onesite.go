package onesite

import (
	"net/netip"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// Same reports whether browsers count two hosts as one site: the same host,
// or names under one domain somebody registered. A public suffix (co.uk,
// github.io) is not such a domain; an address literal matches only itself.
// Safari asks for more: SameInSafari.
func Same(a, b string) bool {
	a, b = plain(a), plain(b)
	if a == b {
		return true
	}
	siteA, siteB := site(a), site(b)
	return siteA != "" && siteA == siteB
}

// SameInSafari is Same for Safari and every browser on an iPhone. They count
// two names as one site only when the ending is on the public suffix list,
// which home names (.lan, .local, .internal, .localhost) are not.
func SameInSafari(a, b string) bool {
	return Same(a, b) && (plain(a) == plain(b) || !Alone(a))
}

// Alone reports whether Safari counts no other name as one site with host: it
// is an address literal, a public suffix or a name with an unlisted ending.
func Alone(host string) bool {
	host = plain(host)
	return site(host) == "" || !listed(host)
}

// site is the registered domain a name is under; "" when there is none.
func site(host string) string {
	if _, err := netip.ParseAddr(host); err == nil {
		return ""
	}
	s, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return ""
	}
	return s
}

// ReadsAsAddress reports whether a mail program may make a link of name, or of
// its beginning: it has a "www.", or a dot before a top-level domain that
// exists, or it is an address of numbers. mai.tran is none of these. name is in
// small letters, digits, dots, dashes and underscores, as an @name is.
func ReadsAsAddress(name string) bool {
	if _, err := netip.ParseAddr(plain(name)); err == nil || strings.Contains(name, "www.") {
		return true
	}
	for _, label := range strings.Split(name, ".")[1:] {
		end, _, _ := strings.Cut(strings.ReplaceAll(label, "_", "-"), "-")
		if end != "" && listed("a."+end) {
			return true
		}
	}
	return false
}

// listed reports whether the list has a rule for the name's ending. For any
// other name the package answers with the last label, not as an ICANN one.
func listed(host string) bool {
	suffix, icann := publicsuffix.PublicSuffix(host)
	return icann || strings.Contains(suffix, ".")
}

func plain(h string) string { return strings.TrimSuffix(strings.ToLower(h), ".") }
