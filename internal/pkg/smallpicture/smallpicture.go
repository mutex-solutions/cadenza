package smallpicture

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"math"
	"net/http"

	"golang.org/x/image/webp"
)

const (
	// Side is the longest side of a picture given to a model, in pixels:
	// models make larger ones smaller themselves.
	Side = 1568
	// asItIs is the most bytes a picture within Side may have to go unchanged.
	asItIs = 1 << 20
	// maxDecoded is the most memory a decoded picture may take. Its size is
	// known before anything is decoded.
	maxDecoded = 64 << 20
	quality    = 85
	// progressiveBytes is what a pixel of a progressive JPEG takes at most: its
	// numbers, four bytes for each of three colours, beside the picture.
	progressiveBytes = 16
	// convertedBytes is what a pixel of a JPEG in CMYK or RGB takes: its colours
	// are read first and then written into a second picture. A progressive one
	// has the numbers of up to four colours as well.
	convertedBytes            = 8
	convertedProgressiveBytes = 24
)

var (
	// ErrNotPicture says the bytes are no JPEG, PNG or WebP that can be read.
	ErrNotPicture = errors.New("not a picture that can be read")
	// ErrTooLarge says the picture has more pixels than are decoded here.
	ErrTooLarge = errors.New("the picture has too many pixels")
)

// Make returns raw within Side pixels and its type: unchanged when it is small
// already, whole and upright, else as a JPEG on white. The type is what the
// bytes are, whatever the file was called.
func Make(raw []byte) (data []byte, contentType string, err error) {
	contentType = http.DetectContentType(raw)
	var config func([]byte) (image.Config, error)
	var decode func([]byte) (image.Image, error)
	switch contentType {
	case "image/jpeg":
		config = func(b []byte) (image.Config, error) { return jpeg.DecodeConfig(bytes.NewReader(b)) }
		decode = func(b []byte) (image.Image, error) { return jpeg.Decode(bytes.NewReader(b)) }
	case "image/png":
		config = func(b []byte) (image.Config, error) { return png.DecodeConfig(bytes.NewReader(b)) }
		decode = func(b []byte) (image.Image, error) { return png.Decode(bytes.NewReader(b)) }
	case "image/webp":
		config = func(b []byte) (image.Config, error) { return webp.DecodeConfig(bytes.NewReader(b)) }
		decode = func(b []byte) (image.Image, error) { return webp.Decode(bytes.NewReader(b)) }
	default:
		return nil, "", ErrNotPicture
	}
	cfg, err := config(raw)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, "", ErrNotPicture
	}
	var m marks
	perPixel := pixelBytes(cfg.ColorModel)
	if contentType == "image/jpeg" {
		m = marksOf(raw)
		perPixel = jpegBytes(cfg.ColorModel, m.progressive)
	}
	if int64(cfg.Width)*int64(cfg.Height)*perPixel > maxDecoded {
		return nil, "", ErrTooLarge
	}
	// Also when it goes unchanged: a header alone doesn't say it can be read.
	img, err := decode(raw)
	if err != nil {
		return nil, "", ErrNotPicture
	}
	if max(cfg.Width, cfg.Height) <= Side && len(raw) <= asItIs && m.turn <= 1 {
		return raw, contentType, nil
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, upright(shrink(img, Side), m.turn), &jpeg.Options{Quality: quality}); err != nil {
		return nil, "", err
	}
	return out.Bytes(), "image/jpeg", nil
}

func jpegBytes(m color.Model, progressive bool) int64 {
	converted := m == color.CMYKModel || m == color.RGBAModel
	switch {
	case converted && progressive:
		return convertedProgressiveBytes
	case converted:
		return convertedBytes
	case progressive:
		return progressiveBytes
	}
	return pixelBytes(m)
}

func pixelBytes(m color.Model) int64 {
	switch m {
	case color.NRGBA64Model, color.RGBA64Model, color.Gray16Model:
		return 8
	}
	return 4
}

// shrink draws img on white, its longest side at most side. Each pixel is the
// average of those it stands for, so thin lines and small text stay readable.
// It holds one row of img at a time beside the result.
func shrink(img image.Image, side int) *image.RGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	scale := min(1, float64(side)/float64(max(w, h)))
	dw, dh := max(1, int(math.Round(float64(w)*scale))), max(1, int(math.Round(float64(h)*scale)))
	out := image.NewRGBA(image.Rect(0, 0, dw, dh))
	row := image.NewRGBA(image.Rect(0, 0, w, 1))
	sum := make([]float64, dw*3)
	perX, perY := float64(w)/float64(dw), float64(h)/float64(dh)
	next := -1 // the row of img that row holds
	for y := range dh {
		clear(sum)
		top, bottom := float64(y)*perY, float64(y+1)*perY
		for sy := int(top); sy < h && float64(sy) < bottom; sy++ {
			if sy != next {
				draw.Draw(row, row.Rect, image.White, image.Point{}, draw.Src)
				draw.Draw(row, row.Rect, img, image.Pt(b.Min.X, b.Min.Y+sy), draw.Over)
				next = sy
			}
			addRow(sum, row.Pix, perX, overlap(sy, top, bottom))
		}
		for x := range dw {
			at := out.PixOffset(x, y)
			for c := range 3 {
				out.Pix[at+c] = uint8(min(255, math.Round(sum[x*3+c]/(perX*perY))))
			}
			out.Pix[at+3] = 255
		}
	}
	return out
}

// addRow adds one row of pixels to the sums of the narrower row, each by how
// much of it lies in that pixel.
func addRow(sum []float64, pix []uint8, perX, weight float64) {
	for x := range len(sum) / 3 {
		left, right := float64(x)*perX, float64(x+1)*perX
		for sx := int(left); sx*4 < len(pix) && float64(sx) < right; sx++ {
			part := weight * overlap(sx, left, right)
			for c := range 3 {
				sum[x*3+c] += part * float64(pix[sx*4+c])
			}
		}
	}
}

// overlap is how much of the pixel at i lies between from and to.
func overlap(i int, from, to float64) float64 {
	return min(float64(i+1), to) - max(float64(i), from)
}
