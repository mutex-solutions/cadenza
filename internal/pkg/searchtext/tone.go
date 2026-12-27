package searchtext

import (
	"regexp"

	"golang.org/x/text/unicode/norm"
)

// Only Vietnamese open syllables ending in oa, oe or uy have two
// conventions for placing a tone. In qu the u belongs to the onset.
var tonePair = regexp.MustCompile("^((?:ch|kh|ng|nh|ph|th|tr|[bcdđghklmnrstvx])?)([ou])([\u0300\u0301\u0303\u0309\u0323]?)([aey])([\u0300\u0301\u0303\u0309\u0323]?)$")

// OtherTonePosition returns the other spelling of a lowercased index piece,
// or empty. Expand at query time so old indexes need no rewrite.
func OtherTonePosition(piece string) string {
	if len(piece) > 8 || ascii(piece) {
		return ""
	}
	m := tonePair.FindStringSubmatch(norm.NFD.String(piece))
	if m == nil || (m[2] == "u") != (m[4] == "y") || (m[3] == "") == (m[5] == "") {
		return ""
	}
	return norm.NFC.String(m[1] + m[2] + m[5] + m[4] + m[3])
}
