package kernel

import (
	"strings"
	"unicode/utf8"
)

// Limits on text that names something in a request.
const (
	// MaxIDBytes is the longest id, name or hash a path or query may carry.
	MaxIDBytes = 128
	// MaxParamBytes is the longest query string value (a search, a list).
	MaxParamBytes = 1024
)

// CheckText refuses text no store can hold or compare: invalid UTF-8 (which
// Postgres rejects with an error of its own), NUL bytes, or more than limit
// bytes. field names it in the error.
func CheckText(field, v string, limit int) error {
	switch {
	case !utf8.ValidString(v):
		return Invalid("%s is not valid UTF-8", field).WithFix("send %s as UTF-8 text", field)
	case strings.IndexByte(v, 0) >= 0:
		return Invalid("%s contains a NUL byte", field).WithFix("remove the NUL byte from %s", field)
	case len(v) > limit:
		return Invalid("%s is %d bytes; the limit is %d", field, len(v), limit)
	}
	return nil
}
