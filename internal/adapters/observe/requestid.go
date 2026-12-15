// Package observe is how the server reports on itself: a request id on
// every request, one structured log line per request, and the request
// metrics that /metrics exposes in the Prometheus text format. It never
// records a request's content, query string, headers or credentials: only
// the method, the route pattern (no ids from the path), the status, the
// duration and the size of the response.
package observe

import (
	"crypto/rand"
	"encoding/hex"
)

// maxRequestIDLen bounds an id taken from a proxy, so a client cannot fill
// the logs through it.
const maxRequestIDLen = 64

// acceptableID reports whether id, sent by a proxy or a client, may be kept
// as the request's id: short, and only letters, digits and . _ - : so it
// cannot break a log line or a header.
func acceptableID(id string) bool {
	if id == "" || len(id) > maxRequestIDLen {
		return false
	}
	for _, c := range []byte(id) {
		ok := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-' || c == ':'
		if !ok {
			return false
		}
	}
	return true
}

// newID returns 16 random hex characters.
func newID() string {
	var b [8]byte
	rand.Read(b[:]) // never fails (crypto/rand)
	return hex.EncodeToString(b[:])
}
