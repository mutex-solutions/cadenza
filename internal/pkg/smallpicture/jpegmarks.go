package smallpicture

import (
	"encoding/binary"
	"image"
)

// marks is what a JPEG says of itself before its pixels.
type marks struct {
	// progressive: every pixel's numbers are held until the last scan is read.
	progressive bool
	// turn is how the picture lies, as Exif counts: 1 is upright, 6 has to be
	// turned right. 0 when it doesn't say.
	turn int
}

// marksOf reads the segments of a JPEG up to its first scan. It stops at what
// it can't read: the decoder says what is wrong with that.
func marksOf(raw []byte) marks {
	var m marks
	for at := 2; at+4 <= len(raw); {
		// Like image/jpeg, skip padding, escaped bytes and stray restart markers.
		if raw[at] != 0xff {
			at++
			continue
		}
		kind := raw[at+1]
		if kind == 0xff { // a fill byte
			at++
			continue
		}
		if kind == 0 || kind >= 0xd0 && kind <= 0xd7 {
			at += 2
			continue
		}
		if kind == 0xd9 {
			break
		}
		size := int(binary.BigEndian.Uint16(raw[at+2:]))
		if kind == 0xda || size < 2 || at+2+size > len(raw) {
			break
		}
		switch body := raw[at+4 : at+2+size]; {
		case kind == 0xc2:
			m.progressive = true
		case kind == 0xe1 && m.turn == 0:
			m.turn = exifTurn(body)
		}
		at += 2 + size
	}
	return m
}

// exifTurn is the orientation an Exif segment gives, 0 for none.
func exifTurn(b []byte) int {
	const head = "Exif\x00\x00"
	if len(b) < len(head)+8 || string(b[:len(head)]) != head {
		return 0
	}
	b = b[len(head):]
	var order binary.ByteOrder = binary.BigEndian
	if b[0] == 'I' {
		order = binary.LittleEndian
	}
	dir := int64(order.Uint32(b[4:]))
	if dir+2 > int64(len(b)) {
		return 0
	}
	entries := b[dir+2:]
	for range order.Uint16(b[dir:]) {
		if len(entries) < 12 {
			return 0
		}
		if order.Uint16(entries) == 0x0112 {
			if v := int(order.Uint16(entries[8:])); v >= 1 && v <= 8 {
				return v
			}
			return 0
		}
		entries = entries[12:]
	}
	return 0
}

// upright is img, which lies as turn says, the right way up.
func upright(img *image.RGBA, turn int) *image.RGBA {
	if turn <= 1 {
		return img
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	size := image.Rect(0, 0, w, h)
	if turn >= 5 {
		size = image.Rect(0, 0, h, w)
	}
	out := image.NewRGBA(size)
	for y := range h {
		for x := range w {
			tx, ty := x, y
			switch turn {
			case 2:
				tx = w - 1 - x
			case 3:
				tx, ty = w-1-x, h-1-y
			case 4:
				ty = h - 1 - y
			case 5:
				tx, ty = y, x
			case 6:
				tx, ty = h-1-y, x
			case 7:
				tx, ty = h-1-y, w-1-x
			case 8:
				tx, ty = y, w-1-x
			}
			copy(out.Pix[out.PixOffset(tx, ty):], img.Pix[img.PixOffset(x, y):][:4])
		}
	}
	return out
}
