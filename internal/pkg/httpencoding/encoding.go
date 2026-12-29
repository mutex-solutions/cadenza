// Package httpencoding checks which compressed responses a client accepts.
package httpencoding

import (
	"strconv"
	"strings"
)

// maxHeader is far more than any client lists. A longer header counts as none:
// the plain file is always a right answer.
const maxHeader = 1 << 10

// Accepts reports whether an Accept-Encoding header allows coding: listed by
// name with a quality above zero ("br", "br;q=0.5", not "br;q=0"). A bare
// "*" is not taken as consent: such a client gets the plain file.
func Accepts(header, coding string) bool {
	if len(header) > maxHeader {
		return false
	}
	for part := range strings.SplitSeq(header, ",") {
		name, params, _ := strings.Cut(part, ";")
		if !strings.EqualFold(strings.TrimSpace(name), coding) {
			continue
		}
		return quality(params) > 0
	}
	return false
}

// quality reads q from an Accept-Encoding entry's parameters: 1 when absent,
// 0 when unreadable, so a malformed header gets the uncompressed file.
func quality(params string) float64 {
	for _, p := range strings.Split(params, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(p), "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), "q") {
			continue
		}
		q, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0
		}
		return q
	}
	return 1
}
