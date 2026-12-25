package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// picture is a small PNG of its own colour for each number.
func picture(i int) []byte {
	const side = 24
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	for x := range side {
		for y := range side {
			img.Set(x, y, color.RGBA{R: uint8(i), G: uint8(i >> 8), B: uint8(x * y), A: 255}) //nolint:gosec // wrapping is fine for a colour
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
