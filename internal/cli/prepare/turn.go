package prepare

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
)

// A PNG or a JPEG can say that it is to be shown turned, by EXIF's
// orientation: 1 is as it is, 2 to 8 are the turns and mirrors. Phones write
// their photos so.

// turnOf reads the orientation from EXIF data: 2 to 8, or 1 when it says
// nothing else that can be read.
func turnOf(exif []byte) byte {
	if len(exif) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.BigEndian
	if exif[0] == 'I' {
		order = binary.LittleEndian
	}
	at := int64(order.Uint32(exif[4:]))
	if at+2 > int64(len(exif)) {
		return 1
	}
	entries := exif[at+2:]
	for range order.Uint16(exif[at:]) {
		if len(entries) < 12 {
			return 1
		}
		if order.Uint16(entries) == 0x0112 {
			if o := order.Uint16(entries[8:]); o >= 2 && o <= 8 {
				return byte(o)
			}
			return 1
		}
		entries = entries[12:]
	}
	return 1
}

// turnChunk is a PNG chunk with EXIF that holds this orientation alone;
// nothing for 1.
func turnChunk(turn byte) []byte {
	if turn == 1 {
		return nil
	}
	b := []byte("\x00\x00\x00\x1aeXIfMM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x00\x00\x00\x00\x00\x00\x00")
	b[27] = turn
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
}

// upright is the picture as its file says to show it. One that is turned is
// first made to fit side, the longest that is kept: a photo has many pixels.
func upright(raw []byte, img image.Image, side int) image.Image {
	turn := byte(1)
	if bytes.HasPrefix(raw, []byte(pngSignature)) {
		eachChunk(raw, func(name string, chunk []byte) {
			if name == "eXIf" {
				turn = turnOf(chunk[8 : len(chunk)-4])
			}
		})
	} else {
		turn = turnOf(jpegExif(raw))
	}
	if turn == 1 {
		return img
	}
	return turned(fit(img, side), turn)
}

// jpegExif is the EXIF data of a JPEG, nothing when it has none or raw is no
// JPEG. It stands in a segment before the picture itself.
func jpegExif(raw []byte) []byte {
	const (
		startOfImage, startOfScan, app1 = 0xd8, 0xda, 0xe1
		header                          = "Exif\x00\x00"
	)
	if len(raw) < 2 || raw[0] != 0xff || raw[1] != startOfImage {
		return nil
	}
	for at := 2; at+4 <= len(raw) && raw[at] == 0xff; {
		if raw[at+1] == 0xff { // a fill byte before the marker
			at++
			continue
		}
		// Marker, then the length of what follows, its own two bytes included.
		end := at + 2 + int(binary.BigEndian.Uint16(raw[at+2:]))
		if raw[at+1] == startOfScan || end < at+4 || end > len(raw) {
			return nil
		}
		if data := raw[at+4 : end]; raw[at+1] == app1 && bytes.HasPrefix(data, []byte(header)) {
			return data[len(header):]
		}
		at = end
	}
	return nil
}

// turned draws img as an orientation from 2 to 8 shows it.
func turned(img image.Image, turn byte) image.Image {
	b := img.Bounds()
	size := image.Rect(0, 0, b.Dx(), b.Dy())
	swap := turn >= 5
	if swap {
		size = image.Rect(0, 0, b.Dy(), b.Dx())
	}
	fromRight := turn == 2 || turn == 3 || turn == 7 || turn == 8
	fromBottom := turn == 3 || turn == 4 || turn == 6 || turn == 7
	out := image.NewNRGBA(size)
	for y := range size.Dy() {
		for x := range size.Dx() {
			sx, sy := x, y
			if swap {
				sx, sy = y, x
			}
			if fromRight {
				sx = b.Dx() - 1 - sx
			}
			if fromBottom {
				sy = b.Dy() - 1 - sy
			}
			out.Set(x, y, img.At(b.Min.X+sx, b.Min.Y+sy))
		}
	}
	return out
}
