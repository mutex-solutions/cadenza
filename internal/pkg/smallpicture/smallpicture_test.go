package smallpicture

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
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

// A picture that goes unchanged is read to its end as well: a model refuses a
// broken one, and with it the whole answer.
func TestASmallBrokenPictureIsRefused(t *testing.T) {
	raw := pngOf(t, image.NewGray(image.Rect(0, 0, 32, 32)))
	if data, typ, err := Make(raw[:len(raw)/2]); !errors.Is(err, ErrNotPicture) {
		t.Errorf("%d bytes of %s, %v", len(data), typ, err)
	}
}

// lying is a JPEG of img with the Exif mark turn.
func lying(t *testing.T, img image.Image, turn byte) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	mark := []byte{0xff, 0xe1, 0, 34, 'E', 'x', 'i', 'f', 0, 0, 'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, turn, 0, 0, 0, 0, 0, 0}
	return append(append(append([]byte{}, b.Bytes()[:2]...), mark...), b.Bytes()[2:]...)
}

// darkCorners names the dark corners of a JPEG, after its size.
func darkCorners(t *testing.T, data []byte) string {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	out := fmt.Sprintf("%dx%d", w, h)
	for _, c := range []struct {
		name string
		x, y int
	}{{"top left", 4, 4}, {"top right", w - 5, 4}, {"bottom left", 4, h - 5}, {"bottom right", w - 5, h - 5}} {
		if light, _, _, _ := img.At(c.x, c.y).RGBA(); light < 0x8000 {
			out += " " + c.name
		}
	}
	return out
}

// A camera stores a photo as the sensor lay, with a mark how to turn it. Made
// smaller the mark is gone, and a model doesn't follow it anyway: the pixels
// turn. The corner that is dark in the file is where the mark puts it.
func TestAPhotoWithARotationMarkIsTurned(t *testing.T) {
	photo := image.NewGray(image.Rect(0, 0, 64, 32)) // dark at the top left only
	for i := range photo.Pix {
		if photo.Pix[i] = 255; i%64 < 16 && i/64 < 16 {
			photo.Pix[i] = 0
		}
	}
	for turn, want := range map[byte]string{1: "64x32 top left", 2: "64x32 top right", 3: "64x32 bottom right", 4: "64x32 bottom left",
		5: "32x64 top left", 6: "32x64 top right", 7: "32x64 bottom right", 8: "32x64 bottom left"} {
		data, _, err := Make(lying(t, photo, turn))
		if err != nil {
			t.Fatal(err)
		}
		if got := darkCorners(t, data); got != want {
			t.Errorf("mark %d: %s, want %s", turn, got, want)
		}
	}
	data, _, err := Make(lying(t, image.NewGray(image.Rect(0, 0, 2*Side, Side)), 6))
	if err != nil {
		t.Fatal(err)
	}
	if w, h := sized(t, data); w != Side/2 || h != Side {
		t.Errorf("a large one became %dx%d", w, h)
	}
}

// A mark that is cut off or points outside itself is no mark.
func TestABrokenRotationMarkIsLeftOut(t *testing.T) {
	whole := lying(t, image.NewGray(image.Rect(0, 0, 8, 8)), 6)
	for at := 4; at < 38; at++ {
		raw := bytes.Clone(whole)
		raw[at] = 0xff
		marksOf(raw)
		marksOf(raw[:at])
	}
	if m := marksOf(whole); m.turn != 6 || m.progressive {
		t.Errorf("%+v", m)
	}
}

// A progressive JPEG holds every number of every pixel while it is read, four
// times what others take: it is refused at fewer pixels, before that.
func TestALargeProgressiveJPEGIsRefused(t *testing.T) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 2100, 2000)), nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Make(b.Bytes()); err != nil {
		t.Fatalf("a plain one of this size: %v", err)
	}
	frame := bytes.Index(b.Bytes(), []byte{0xff, 0xc0})
	b.Bytes()[frame+1] = 0xc2
	if _, _, err := Make(b.Bytes()); !errors.Is(err, ErrTooLarge) {
		t.Errorf("a progressive one: %v", err)
	}
}

func TestProgressiveFrameAfterPadding(t *testing.T) {
	for _, pad := range [][]byte{{0}, {0xff, 0}, {0xff, 0xd0}, {0xff}} {
		raw := append([]byte{0xff, 0xd8}, pad...)
		raw = append(raw, 0xff, 0xc2, 0, 2)
		if !marksOf(raw).progressive {
			t.Errorf("missed progressive frame after %x", pad)
		}
	}
}

// header is a JPEG that ends before its first pixel, of side by side pixels in
// the colours ids name.
func header(frame byte, side uint16, ids string) []byte {
	var colours byte
	for range ids {
		colours++
	}
	raw := []byte{0xff, 0xd8, 0xff, frame, 0, 8 + 3*colours, 8}
	raw = binary.BigEndian.AppendUint16(raw, side)
	raw = binary.BigEndian.AppendUint16(raw, side)
	raw = append(raw, colours)
	for _, id := range []byte(ids) {
		raw = append(raw, id, 0x11, 0)
	}
	return append(raw, 0xff, 0xda, 0, 2)
}

// A JPEG in CMYK or RGB is held twice while it is read, so it may have fewer
// pixels than others.
func TestAConvertedJPEGMayHaveFewerPixels(t *testing.T) {
	for name, c := range map[string]struct {
		raw  []byte
		want error
	}{
		"plain":                      {header(0xc0, 2900, "\x01\x02\x03"), ErrNotPicture},
		"CMYK":                       {header(0xc0, 2900, "\x01\x02\x03\x04"), ErrTooLarge},
		"RGB":                        {header(0xc0, 2900, "RGB"), ErrTooLarge},
		"progressive":                {header(0xc2, 2000, "\x01\x02\x03"), ErrNotPicture},
		"progressive CMYK":           {header(0xc2, 2000, "\x01\x02\x03\x04"), ErrTooLarge},
		"a smaller progressive CMYK": {header(0xc2, Side, "\x01\x02\x03\x04"), ErrNotPicture},
	} {
		if _, _, err := Make(c.raw); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
}
