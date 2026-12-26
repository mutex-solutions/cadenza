package kernel

import "bytes"

// PlainJSON is encoded JSON with <, > and & as they are instead of the
// \u003c, \u003e and \u0026 Go writes for JSON inside a web page, also in
// JSON that was encoded before. It is the same JSON, for something that reads
// or copies the text: never put it into HTML.
func PlainJSON(b []byte) []byte {
	if !bytes.Contains(b, []byte(`\u00`)) {
		return b
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] != '\\' || i+1 == len(b) {
			out = append(out, b[i])
			continue
		}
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
