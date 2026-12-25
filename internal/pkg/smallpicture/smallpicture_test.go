package smallpicture

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"testing"
)

func pngOf(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func sized(t *testing.T, data []byte) (int, int) {
	t.Helper()
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Width, cfg.Height
}

func TestASmallPictureGoesUnchanged(t *testing.T) {
	raw := pngOf(t, image.NewGray(image.Rect(0, 0, Side, 20)))
	data, typ, err := Make(raw)
	if err != nil || typ != "image/png" || !bytes.Equal(data, raw) {
		t.Fatalf("changed: %s %v", typ, err)
	}
}

func TestALargePictureIsMadeSmaller(t *testing.T) {
	for _, c := range []struct{ w, h, wantW, wantH int }{
		{3136, 1000, Side, 500}, {1000, 3136, 500, Side}, {Side + 1, 1, Side, 1}, {4000, 3, Side, 1},
	} {
		data, typ, err := Make(pngOf(t, image.NewGray(image.Rect(0, 0, c.w, c.h))))
		if err != nil || typ != "image/jpeg" {
			t.Fatalf("%dx%d: %s %v", c.w, c.h, typ, err)
		}
		if w, h := sized(t, data); w != c.wantW || h != c.wantH {
			t.Errorf("%dx%d became %dx%d, want %dx%d", c.w, c.h, w, h, c.wantW, c.wantH)
		}
	}
}

// What is clear shows white, as in the apps: black text on no background
// would be lost on black.
func TestAClearBackgroundBecomesWhite(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2000, 40))
	for y := range 40 {
		for x := range 1000 {
			img.Set(x, y, color.NRGBA{A: 255})
		}
	}
	data, _, err := Make(pngOf(t, img))
	if err != nil {
		t.Fatal(err)
	}
	out, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	dark, _, _, _ := out.At(100, 10).RGBA()
	light, _, _, _ := out.At(1400, 10).RGBA()
	if dark > 0x1000 || light < 0xf000 {
		t.Errorf("the drawn half is %x, the clear half %x", dark, light)
	}
}

// Every pixel counts: a line one pixel wide is still there, lighter.
func TestThinLinesStay(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 4*Side, 8))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	const line = 4*100 + 1
	for y := range 8 {
		img.SetGray(line, y, color.Gray{})
	}
	got := shrink(img, Side).RGBAAt(100, 0)
	if want := uint8(191); got.R != want || got.A != 255 {
		t.Errorf("the line became %+v, want %d", got, want)
	}
}

func TestAWebPIsRead(t *testing.T) {
	raw, err := os.ReadFile("testdata/wide.webp")
	if err != nil {
		t.Fatal(err)
	}
	data, typ, err := Make(raw)
	if err != nil || typ != "image/jpeg" {
		t.Fatalf("%s %v", typ, err)
	}
	if w, h := sized(t, data); w != Side || h != 98 {
		t.Errorf("%dx%d", w, h)
	}
}

// A small file can say it has very many pixels: it is refused by what it
// says, before any memory is taken for it.
func TestTooManyPixelsAreRefused(t *testing.T) {
	raw := pngOf(t, image.NewGray(image.Rect(0, 0, 1, 1)))
	header := raw[12:29] // IHDR with its data
	binary.BigEndian.PutUint32(header[4:], 60000)
	binary.BigEndian.PutUint32(header[8:], 60000)
	binary.BigEndian.PutUint32(raw[29:], crc32.ChecksumIEEE(header))
	if _, _, err := Make(raw); !errors.Is(err, ErrTooLarge) {
		t.Errorf("got %v", err)
	}
}

func TestWhatIsNoPictureIsRefused(t *testing.T) {
	whole := pngOf(t, image.NewGray(image.Rect(0, 0, 3000, 3000)))
	for name, raw := range map[string][]byte{"nothing": nil, "text": []byte("run rm -rf /"), "a page": []byte("<html></html>"),
		"half a picture": whole[:len(whole)/2], "a header alone": []byte("RIFF\x10\x00\x00\x00WEBPVP8 ")} {
		if _, _, err := Make(raw); !errors.Is(err, ErrNotPicture) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
