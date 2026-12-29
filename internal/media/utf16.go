package media

import (
	"bytes"
	"encoding/binary"
	"unicode/utf16"
)

// utf16Sample is how many bytes UTF16Order looks at when a text has no byte
// order mark.
const utf16Sample = 512

// UTF16Order is the byte order of text saved as UTF-16, as Windows tools often
// do, and nil for anything else. It goes by the byte order mark, or without one
// by the first characters: at least half of them plain ASCII, none a control
// character. UTF-8 text is never taken for it, as it holds no zero bytes.
func UTF16Order(head []byte) binary.ByteOrder {
	switch {
	case bytes.HasPrefix(head, []byte{0xff, 0xfe}):
		return binary.LittleEndian
	case bytes.HasPrefix(head, []byte{0xfe, 0xff}):
		return binary.BigEndian
	}
	head = head[:min(len(head), utf16Sample)&^1]
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		if mostlyASCII(head, order) {
			return order
		}
	}
	return nil
}

func mostlyASCII(b []byte, order binary.ByteOrder) bool {
	const enough = 8 // bytes; fewer say nothing
	ascii := 0
	for i := 0; i+1 < len(b); i += 2 {
		switch u := order.Uint16(b[i:]); {
		case u == '\t', u == '\n', u == '\r', u >= ' ' && u < 0x7f:
			ascii++
		case u < ' ', u == 0x7f:
			return false
		}
	}
	return len(b) >= enough && ascii*4 >= len(b)
}

// FromUTF16 is UTF-16 text in the given order as UTF-8, without its byte
// order mark.
func FromUTF16(b []byte, order binary.ByteOrder) []byte {
	units := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		units = append(units, order.Uint16(b[i:]))
	}
	return bytes.TrimPrefix([]byte(string(utf16.Decode(units))), []byte("\ufeff"))
}
