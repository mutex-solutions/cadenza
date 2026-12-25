package prepare

import (
	"bytes"
	"context"
	"image"
	_ "image/gif" // register decoders for image.Decode
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/gen2brain/webp" // also registers the WebP decoder
	"golang.org/x/image/draw"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// prepareImage turns a PNG, JPEG, GIF (first frame) or WebP into a WebP whose
// longest side is at most Limits.ImageSide, plus a preview. A WebP that is
// already small enough is kept byte for byte, and so are a PNG's pixels when
// opts.KeepSharp says yes.
func prepareImage(ctx context.Context, path string, src media.Source, opts Options) (*Prepared, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, kernel.Internal(err, "cannot read %s", path)
	}
	img, err := decodeImage(filepath.Base(path), raw, opts.Limits.ImageSide)
	if err != nil {
		return nil, err
	}
	full := img.Bounds()
	img = upright(raw, img, opts.Limits.ImageSide)
	main, warning, err := sharpImage(ctx, filepath.Base(path), raw, opts)
	if err != nil {
		return nil, err
	}
	typ, ext := media.TypePNG, ".png"
	if main == nil {
		typ, ext = media.TypeWebP, ".webp"
		if main, img, err = smallImage(src, raw, img, opts); err != nil {
			return nil, err
		}
	}
	if int64(len(main)) > media.MaxBytes(typ) {
		return nil, tooBig(path, int64(len(main)), media.MaxBytes(typ), media.KindImage, "resize the image or lower its detail")
	}
	prev, err := encodeWebP(fit(img, opts.Limits.PreviewSide), opts)
	if err != nil {
		return nil, err
	}

	prevSum := hashBytes(prev)
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if typ == media.TypePNG {
		w, h = sharpSize(full, img.Bounds())
	}
	ref := media.FileRef{SHA256: hashBytes(main), Size: int64(len(main)), Type: typ, Name: replaceExt(path, ext), PreviewSHA256: prevSum,
		Width: w, Height: h}
	if err := ref.Validate(); err != nil {
		return nil, err
	}
	p := &Prepared{
		File: ref,
		Data: main,
		Preview: &Preview{
			File: media.FileRef{SHA256: prevSum, Size: int64(len(prev)), Type: media.TypeWebP, Name: replaceExt(path, ".preview.webp")},
			Data: prev,
		},
	}
	if warning != "" {
		p.Warnings = append(p.Warnings, warning)
	}
	return p, nil
}

// decodeImage reads raw, refusing one with too many pixels before decoding it.
func decodeImage(name string, raw []byte, side int) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, notImage(name, err)
	}
	if int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, kernel.Invalid("%s is %dx%d pixels; the limit is %d megapixels", name, cfg.Width, cfg.Height, MaxPixels/1_000_000).
			WithFix("resize the image to at most %d pixels on its longest side", side)
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, notImage(name, err)
	}
	return img, nil
}

// sharpSize is the size a PNG kept as it is shows in: all its pixels, turned
// the way shown is. A turned picture was made smaller before it was turned.
func sharpSize(full, shown image.Rectangle) (int, int) {
	if (full.Dx() > full.Dy()) != (shown.Dx() > shown.Dy()) {
		return full.Dy(), full.Dx()
	}
	return full.Dx(), full.Dy()
}

// smallImage is the WebP to store, and the image it shows.
func smallImage(src media.Source, raw []byte, img image.Image, opts Options) ([]byte, image.Image, error) {
	if src == media.SourceWebP && longest(img.Bounds()) <= opts.Limits.ImageSide && int64(len(raw)) <= media.MaxBytes(media.TypeWebP) {
		return raw, img, nil
	}
	img = fit(img, opts.Limits.ImageSide)
	main, err := encodeWebP(img, opts)
	return main, img, err
}

// notImage is the error for a file that should be an image and is not one.
func notImage(name string, why any) *kernel.Error {
	return kernel.Invalid("%s is not a readable image: %v", name, why).
		WithFix("export the image again as PNG or WebP")
}

// namedImage reports whether the file name says it is an image Cadenza shows.
func namedImage(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp":
		return true
	}
	return false
}

func longest(r image.Rectangle) int { return max(r.Dx(), r.Dy()) }

// fit scales img down so its longest side is at most side pixels, keeping
// the aspect ratio. It never scales up and returns img unchanged when it
// already fits.
func fit(img image.Image, side int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if max(w, h) <= side {
		return img
	}
	var nw, nh int
	if w >= h {
		nw, nh = side, max(1, int(int64(h)*int64(side)/int64(w)))
	} else {
		nw, nh = max(1, int(int64(w)*int64(side)/int64(h))), side
	}
	dst := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

// encodeWebP encodes img as lossy WebP with the configured quality and method.
func encodeWebP(img image.Image, opts Options) ([]byte, error) {
	q := opts.WebPQuality
	if q <= 0 {
		q = DefaultWebPQuality
	}
	m := opts.WebPMethod
	if m <= 0 {
		m = DefaultWebPMethod
	}
	var buf bytes.Buffer
	if err := webp.Encode(&buf, img, webp.Options{Quality: q, Method: m}); err != nil {
		return nil, kernel.Internal(err, "webp encode failed")
	}
	return buf.Bytes(), nil
}
