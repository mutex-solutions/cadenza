package media

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

const sha = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"

func TestFileRefValidate(t *testing.T) {
	ok := FileRef{SHA256: sha, Size: 1000, Type: TypeWebP, Name: "after.webp"}
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid ref rejected: %v", err)
	}
	cases := map[string]FileRef{
		"bad sha":      {SHA256: "xyz", Size: 1, Type: TypeWebP, Name: "a"},
		"upper sha":    {SHA256: strings.ToUpper(sha), Size: 1, Type: TypeWebP, Name: "a"},
		"empty":        {SHA256: sha, Size: 0, Type: TypeWebP, Name: "a"},
		"bad type":     {SHA256: sha, Size: 1, Type: "image/gif", Name: "a.gif"},
		"video limit":  {SHA256: sha, Size: MaxVideoBytes + 1, Type: TypeMP4, Name: "a.mp4"},
		"page limit":   {SHA256: sha, Size: MaxPageBytes + 1, Type: TypeHTML, Name: "a.html"},
		"path in name": {SHA256: sha, Size: 1, Type: TypePDF, Name: "../a.pdf"},
		"no name":      {SHA256: sha, Size: 1, Type: TypePDF, Name: ""},
		"minus wide":   {SHA256: sha, Size: 1, Type: TypeWebP, Name: "a", Width: -1, Height: 1},
		"far too high": {SHA256: sha, Size: 1, Type: TypeWebP, Name: "a", Width: 1, Height: maxSide + 1},
		"bad preview":  {SHA256: sha, Size: 1, Type: TypeWebP, Name: "a", PreviewSHA256: "nope"},
	}
	for name, ref := range cases {
		if err := ref.Validate(); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: want invalid, got %v", name, err)
		}
	}
}

func TestPNGFixMessage(t *testing.T) {
	err := FileRef{SHA256: sha, Size: 1, Type: "image/gif", Name: "a.gif"}.Validate()
	if !strings.Contains(err.Error(), "fix: use image/webp") {
		t.Fatalf("missing exact fix: %v", err)
	}
}

func TestOwnerPhotoFallbackTypes(t *testing.T) {
	for _, typ := range []string{TypeJPEG, TypePNG} {
		ref := FileRef{SHA256: sha, Size: 1000, Type: typ, Name: "photo"}
		if err := ref.Validate(); err != nil || KindOf(typ) != KindImage {
			t.Errorf("%s: owner photos from browsers without WebP must be stored as images: %v", typ, err)
		}
	}
}

func TestKindsAndLimits(t *testing.T) {
	if KindOf(TypeWebP) != KindImage || KindOf(TypeMP4) != KindVideo || KindOf(TypeHTML) != KindWebpage ||
		KindOf(TypePDF) != KindDocument || KindOf("x/y") != KindOther {
		t.Fatal("KindOf wrong")
	}
	if MaxBytes(TypeMP4) != 500*MB || MaxBytes(TypeHTML) != 10*MB || MaxBytes(TypePDF) != 25*MB || MaxBytes(TypeOctetStream) != 25*MB {
		t.Fatal("MaxBytes wrong")
	}
	if ObjectKey(sha) != "sha256/"+sha {
		t.Fatal("ObjectKey wrong")
	}
	if HumanSize(512) != "512 B" || HumanSize(2048) != "2 KB" || HumanSize(3*MB) != "3 MB" {
		t.Fatal("HumanSize wrong")
	}
}

func TestDetect(t *testing.T) {
	ftyp := func(brand string) []byte { return append([]byte{0, 0, 0, 0x20}, []byte("ftyp"+brand)...) }
	cases := []struct {
		name string
		head []byte
		want Source
	}{
		{"a.webp", []byte("RIFF\x00\x00\x00\x00WEBPVP8 "), SourceWebP},
		{"a.png", []byte("\x89PNG\r\n\x1a\nxxxx"), SourceRaster},
		{"a.jpg", []byte{0xFF, 0xD8, 0xFF, 0xE0}, SourceRaster},
		{"a.gif", []byte("GIF89a......"), SourceRaster},
		{"a.pdf", []byte("%PDF-1.7"), SourcePDF},
		{"a.mp4", ftyp("isom"), SourceMP4},
		{"clip", ftyp("mp42"), SourceMP4},
		{"a.mov", ftyp("qt  "), SourceVideo},
		{"a.webm", []byte{0x1A, 0x45, 0xDF, 0xA3, 0, 0, 0, 0}, SourceVideo},
		{"report.html", []byte("<!doctype html>"), SourceHTML},
		{"flow.mmd", []byte("graph TD"), SourceMermaid},
		{"chart.vl.json", []byte("{"), SourceVega},
		{"notes.md", []byte("# hi"), SourceText},
		{"data.bin", []byte{1, 2, 3}, SourceOther},
		{"lying.png", []byte("%PDF-1.4"), SourcePDF}, // magic wins
	}
	for _, c := range cases {
		if got := Detect(c.name, c.head); got != c.want {
			t.Errorf("Detect(%q) = %s, want %s", c.name, got, c.want)
		}
	}
}

// Size-limit messages never read "is 25 MB; the limit is 25 MB".
func TestOverLimit(t *testing.T) {
	cases := map[string]string{
		OverLimit(25*MB+1, 25*MB, KindOther):         "is just over the 25 MB limit for files",
		OverLimit(31*MB+MB/5, 25*MB, KindVideo):      "is 31.2 MB, over the 25 MB limit for videos",
		OverLimit(3*MB, 2*MB, KindWebpage):           "is 3 MB, over the 2 MB limit for web pages",
		HumanSize(1536) + " / " + HumanSize(256<<10): "1.5 KB / 256 KB",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

// A name can be too long though it has no folders; the message says which.
func TestALongNameIsCalledLong(t *testing.T) {
	if err := ValidName(strings.Repeat("ế", 85)); err != nil {
		t.Errorf("255 bytes: %v", err)
	}
	err := ValidName(strings.Repeat("ế", 86))
	if err == nil || !strings.Contains(err.Error(), "too long") {
		t.Errorf("258 bytes: %v, want too long", err)
	}
	if err := ValidName("a/" + strings.Repeat("b", 300)); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Errorf("a path: %v, want not allowed", err)
	}
}
