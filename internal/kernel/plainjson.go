package kernel

import "bytes"

// PlainJSON is encoded JSON with <, > and & as they are instead of the
// \u003c, \u003e and \u0026 Go writes for JSON inside a web page, also in
// JSON that was encoded before. It is the same JSON, for something that reads
// or copies the text: never put it into HTML. It rewrites b in place.
func PlainJSON(b []byte) []byte {
	if !bytes.Contains(b, []byte(`\u00`)) {
		return b
	}
	// Escapes only shrink, so the output never overwrites unread input.
	out := b[:0]
	for i := 0; i < len(b); i++ {
		n := bytes.IndexByte(b[i:], '\\')
		if n < 0 || i+n+1 == len(b) {
			return append(out, b[i:]...)
		}
		out = append(out, b[i:i+n]...)
		i += n
		if i+6 <= len(b) {
			switch string(b[i : i+6]) {
			case `\u003c`, `\u003C`:
				out, i = append(out, '<'), i+5
				continue
			case `\u003e`, `\u003E`:
				out, i = append(out, '>'), i+5
				continue
			case `\u0026`:
				out, i = append(out, '&'), i+5
				continue
			}
		}
		// Any other escape, a backslash too, is copied whole.
		out = append(out, b[i], b[i+1])
		i++
	}
	return out
}
