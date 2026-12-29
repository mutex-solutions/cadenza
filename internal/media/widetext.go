package media

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode"
	"unicode/utf16"
)

// wideSample is how many bytes WideText looks at when a text has no byte order
// mark.
const wideSample = 64 << 10

// WideText is how to read text saved with two or four bytes a character as
// UTF-8, going by its first bytes, and nil for anything else. It takes more for
// text than UTF16Order, which says what a page is shown as: this is for looking
// for secrets, where text not read is a secret not found. A part of the text
// has to be a multiple of four bytes long, except the last.
func WideText(head []byte) func([]byte) []byte {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		if len(head) >= 4 && order.Uint32(head) == '\ufeff' {
			return func(b []byte) []byte { return fromUTF32(b, order) }
		}
	}
	if order := UTF16Order(head); order != nil {
		return func(b []byte) []byte { return FromUTF16(b, order) }
	}
	head = head[:min(len(head), wideSample)&^3]
	if bytes.IndexByte(head, 0) < 0 {
		return nil // UTF-8, or an older encoding: what the rules look for is the same in it
	}
	var best func([]byte) []byte
	most := 0
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		for _, read := range []func([]byte) []byte{
			func(b []byte) []byte { return fromUTF32(b, order) },
			func(b []byte) []byte { return FromUTF16(b, order) },
		} {
			if n := asciiInText(read(head)); n > most {
				best, most = read, n
			}
		}
	}
	return best
}

// asciiInText is how many ASCII characters a text has, and 0 for what is not
// text: it has a control character, or more than a few that nobody can see.
func asciiInText(b []byte) int {
	all, ascii, odd := 0, 0, 0
	for _, r := range string(b) {
		all++
		switch {
		case r < ' ' && !strings.ContainsRune("\t\n\v\f\r\b\x1b", r), r == 0x7f:
			return 0
		case r < 0x7f:
			ascii++
		case r == unicode.ReplacementChar, !unicode.IsPrint(r) && !unicode.IsSpace(r) && !unicode.Is(unicode.Cf, r):
			odd++
		}
	}
	if odd*20 > all {
		return 0
	}
	return ascii
}

// fromUTF32 is UTF-32 text in the given order as UTF-8, without its byte order
// mark.
func fromUTF32(b []byte, order binary.ByteOrder) []byte {
	out := make([]byte, 0, len(b)/2)
	for i := 0; i+3 < len(b); i += 4 {
		r := unicode.ReplacementChar
		if u := order.Uint32(b[i:]); u <= unicode.MaxRune && !utf16.IsSurrogate(rune(u)) {
			r = rune(u)
		}
		out = append(out, string(r)...)
	}
	return bytes.TrimPrefix(out, []byte("\ufeff"))
}
