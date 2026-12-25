package prepare

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// pngChunk is one PNG chunk.
func pngChunk(name string, data []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(data))) //nolint:gosec // short test data
	b = append(append(b, name...), data...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
}

// withNotes is a PNG with a comment, a place, a colour profile and bytes
// after its end.
func withNotes(raw []byte) []byte {
	head := len(pngSignature) + 25 // after IHDR
	out := append([]byte{}, raw[:head]...)
	out = append(out, pngChunk("sRGB", []byte{0})...)
	out = append(out, pngChunk("tEXt", []byte("Author\x00Secret Person"))...)
	out = append(out, pngChunk("eXIf", []byte("GPS-PLACE"))...)
	return append(append(out, raw[head:]...), "cropped-away"...)
}

// sharpOpts keeps pictures sharp and counts how often it was asked.
func sharpOpts(keep bool, asked *int) Options {
	o := smallOpts
	o.KeepSharp = func(context.Context) (bool, error) {
		*asked++
		return keep, nil
	}
	return o
}

func TestSharpPNGKeepsEveryPixelAndNothingElse(t *testing.T) {
	asked := 0
	src := testImage(400, 100) // longer than the small size
	p, err := File(context.Background(), writeFile(t, "shot.PNG", withNotes(encodePNG(t, src))), sharpOpts(true, &asked))
	if err != nil {
		t.Fatal(err)
	}
	main := checkRef(t, p)
	if p.File.Type != media.TypePNG || p.File.Name != "shot.png" || len(p.Warnings) != 0 {
		t.Fatalf("got %+v %v", p.File, p.Warnings)
	}
	samePixels(t, main, src)
	for _, gone := range []string{"Secret Person", "GPS-PLACE", "cropped-away"} {
		if bytes.Contains(main, []byte(gone)) {
			t.Errorf("%q was stored with the picture", gone)
		}
	}
	if !bytes.Contains(main, []byte("sRGB")) {
		t.Error("the colours' description is gone")
	}
	if w, h := webpSize(t, p.Preview.Data); w != 50 || h != 12 || p.Preview.File.Type != media.TypeWebP {
		t.Errorf("preview is %dx%d %s", w, h, p.Preview.File.Type)
	}
	if asked != 1 {
		t.Errorf("asked %d times", asked)
	}
}

// samePixels fails unless raw is a PNG that shows exactly want.
func samePixels(t *testing.T, raw []byte, want image.Image) {
	t.Helper()
	got, err := png.Decode(bytes.NewReader(raw))
	if err != nil || got.Bounds() != want.Bounds() {
		t.Fatalf("stored picture: %v", err)
	}
	for y := range want.Bounds().Dy() {
		for x := range want.Bounds().Dx() {
			if rgba(got.At(x, y).RGBA()) != rgba(want.At(x, y).RGBA()) {
				t.Fatalf("pixel %d,%d changed", x, y)
			}
		}
	}
}

func rgba(r, g, b, a uint32) [4]uint32 { return [4]uint32{r, g, b, a} }

func TestSmallerFilesAndPhotosAreStillMadeSmaller(t *testing.T) {
	var jb, gb bytes.Buffer
	if err := errors.Join(jpeg.Encode(&jb, testImage(400, 100), nil), gif.Encode(&gb, testImage(400, 100), nil)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		data  []byte
		keep  bool
		asked int
	}{
		{"shot.png", encodePNG(t, testImage(400, 100)), false, 1},
		{"photo.jpg", jb.Bytes(), true, 0},
		{"photo-named.png", jb.Bytes(), true, 0}, // a JPEG, whatever its name says
		{"anim.gif", gb.Bytes(), true, 0},
	} {
		asked := 0
		p, err := File(context.Background(), writeFile(t, c.name, c.data), sharpOpts(c.keep, &asked))
		if err != nil {
			t.Fatal(c.name, err)
		}
		if w, h := webpSize(t, checkRef(t, p)); w != 200 || h != 50 || p.File.Type != media.TypeWebP {
			t.Errorf("%s: %dx%d %s", c.name, w, h, p.File.Type)
		}
		if asked != c.asked {
			t.Errorf("%s: asked %d times, want %d", c.name, asked, c.asked)
		}
	}
}

func TestSharpFailsWhenTheChoiceIsUnknown(t *testing.T) {
	o := smallOpts
	down := errors.New("down")
	o.KeepSharp = func(context.Context) (bool, error) { return false, down }
	if _, err := File(context.Background(), writeFile(t, "a.png", encodePNG(t, testImage(4, 4))), o); !errors.Is(err, down) {
		t.Fatalf("a picture was made smaller without knowing the choice: %v", err)
	}
}

func TestSharpPNGOverTheLimitSaysItWasMadeSmaller(t *testing.T) {
	raw := encodePNG(t, testImage(4, 4))
	end := len(raw) - 12 // before IEND
	big := append([]byte{}, raw[:end]...)
	big = append(big, pngChunk("iCCP", make([]byte, media.MaxOtherBytes))...)
	big = append(big, raw[end:]...)
	asked := 0
	got, warning, err := sharpImage(context.Background(), "big.png", big, sharpOpts(true, &asked))
	if err != nil || got != nil || !strings.Contains(warning, "big.png: made smaller, not kept sharp") || !strings.Contains(warning, "25 MB limit for images") {
		t.Fatalf("%d bytes, %q, %v", len(got), warning, err)
	}
}

func TestShownChunksRefusesACutPNG(t *testing.T) {
	raw := encodePNG(t, testImage(4, 4))
	for _, n := range []int{8, 20, 40, len(raw) - 1} {
		if _, ok := shownChunks(raw[:n]); ok {
			t.Errorf("%d of %d bytes accepted", n, len(raw))
		}
	}
	if got, ok := shownChunks(raw); !ok || !bytes.Equal(got, raw) {
		t.Error("a plain PNG changed")
	}
}

// turnedExif is EXIF with a place and the note "show it turned by 90 degrees
// clockwise", in either byte order.
func turnedExif(order binary.AppendByteOrder) []byte {
	b := []byte("MM")
	if order == binary.AppendByteOrder(binary.LittleEndian) {
		b = []byte("II")
	}
	b = order.AppendUint32(order.AppendUint16(b, 42), 8)
	b = order.AppendUint16(b, 2)
	b = append(order.AppendUint32(order.AppendUint16(order.AppendUint16(b, 0x8825), 4), 1), "GPS!"...)
	b = order.AppendUint32(order.AppendUint16(order.AppendUint16(b, 0x0112), 3), 1)
	return order.AppendUint16(order.AppendUint16(b, 6), 0)
}

func TestTurnedPNGStaysUpright(t *testing.T) {
	src := testImage(400, 100)
	raw := encodePNG(t, src)
	head := len(pngSignature) + 25 // after IHDR
	want := append(append(append([]byte{}, raw[:head]...), pngChunk("eXIf", []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00"))...), raw[head:]...)
	for _, order := range []binary.AppendByteOrder{binary.BigEndian, binary.LittleEndian} {
		turned := append(append(append([]byte{}, raw[:head]...), pngChunk("eXIf", turnedExif(order))...), raw[head:]...)
		path := writeFile(t, "turned.png", turned)
		asked := 0
		sharp, err := File(context.Background(), path, sharpOpts(true, &asked))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(sharp.Data, want) {
			t.Error("the picture kept sharp lost which way up it is, or kept more than that")
		}
		if w, h := webpSize(t, sharp.Preview.Data); w != 12 || h != 50 {
			t.Errorf("the preview is %dx%d: on its side", w, h)
		}
		small, err := File(context.Background(), path, sharpOpts(false, &asked))
		if err != nil {
			t.Fatal(err)
		}
		if w, h := webpSize(t, small.Data); w != 50 || h != 200 {
			t.Errorf("the smaller picture is %dx%d: on its side", w, h)
		}
	}
}

// A phone writes a photo as its sensor lies and notes how to turn it.
func TestTurnedJPEGStandsUpright(t *testing.T) {
	var plain bytes.Buffer
	if err := jpeg.Encode(&plain, testImage(400, 100), nil); err != nil {
		t.Fatal(err)
	}
	segment := func(marker byte, data []byte) []byte {
		return append(binary.BigEndian.AppendUint16([]byte{0xff, marker}, uint16(len(data)+2)), data...) //nolint:gosec // short test data
	}
	photo := func(segments ...[]byte) []byte {
		return append(append(plain.Bytes()[:2:2], bytes.Join(segments, nil)...), plain.Bytes()[2:]...)
	}
	jfif, xmp := segment(0xe0, []byte("JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00")), segment(0xe1, []byte("http://ns.adobe.com/xap/1.0/\x00<x/>"))
	exif := func(order binary.AppendByteOrder) []byte {
		return segment(0xe1, append([]byte("Exif\x00\x00"), turnedExif(order)...))
	}
	for name, c := range map[string]struct {
		raw  []byte
		w, h int
	}{
		"big endian":             {photo(exif(binary.BigEndian)), 50, 200},
		"little endian":          {photo(exif(binary.LittleEndian)), 50, 200},
		"after other notes":      {photo(jfif, xmp, exif(binary.BigEndian)), 50, 200},
		"after a fill byte":      {photo([]byte{0xff}, exif(binary.BigEndian)), 50, 200},
		"no EXIF":                {photo(jfif, xmp), 200, 50},
		"EXIF that says nothing": {photo(segment(0xe1, []byte("Exif\x00\x00MM"))), 200, 50},
	} {
		p, err := File(context.Background(), writeFile(t, "photo.jpg", c.raw), smallOpts)
		if err != nil {
			t.Fatal(name, err)
		}
		if w, h := webpSize(t, checkRef(t, p)); w != c.w || h != c.h {
			t.Errorf("%s: %dx%d, want %dx%d", name, w, h, c.w, c.h)
		}
		if w, h := webpSize(t, p.Preview.Data); (w < h) != (c.w < c.h) {
			t.Errorf("%s: the preview is %dx%d", name, w, h)
		}
	}
	for n := range 60 { // cut short anywhere, it is only not turned
		jpegExif(photo(jfif, exif(binary.BigEndian))[:n])
	}
}

func TestTurnedShowsEveryOrientation(t *testing.T) {
	// Two pixels wide, three high: 1 2 / 3 4 / 5 6.
	img := image.NewGray(image.Rect(0, 0, 2, 3))
	copy(img.Pix, []byte{1, 2, 3, 4, 5, 6})
	for turn, want := range map[byte][]byte{
		2: {2, 1, 4, 3, 6, 5},
		3: {6, 5, 4, 3, 2, 1},
		4: {5, 6, 3, 4, 1, 2},
		5: {1, 3, 5, 2, 4, 6},
		6: {5, 3, 1, 6, 4, 2},
		7: {6, 4, 2, 5, 3, 1},
		8: {2, 4, 6, 1, 3, 5},
	} {
		out := turned(img, turn)
		var got []byte
		for y := range out.Bounds().Dy() {
			for x := range out.Bounds().Dx() {
				r, _, _, _ := out.At(x, y).RGBA()
				got = append(got, byte(r>>8)) //nolint:gosec // 8 bits
			}
		}
		if !bytes.Equal(got, want) {
			t.Errorf("orientation %d shows %v, want %v", turn, got, want)
		}
	}
}
