package media

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// Kind is what a file is shown as.
type Kind string

// The kinds of stored file.
const (
	KindImage    Kind = "image"    // WebP, viewable
	KindVideo    Kind = "video"    // MP4 H.264, playable
	KindWebpage  Kind = "webpage"  // one self-contained HTML file, sandboxed
	KindDocument Kind = "document" // PDF
	KindOther    Kind = "other"    // download only
)

// Content types Cadenza stores. Anything else is stored as OctetStream.
const (
	TypeWebP = "image/webp"
	// TypeJPEG is accepted for the owner's photos from browsers that cannot
	// make WebP (older Safari). Agents never send it, and template image slots
	// refuse it.
	TypeJPEG = "image/jpeg"
	// TypePNG is a picture kept without loss, for accounts that keep theirs
	// sharp (spec.Pictures).
	TypePNG         = "image/png"
	TypeMP4         = "video/mp4"
	TypeHTML        = "text/html"
	TypePDF         = "application/pdf"
	TypeOctetStream = "application/octet-stream"
)

// Size and dimension limits for stored files.
const (
	MB = 1 << 20

	MaxImageSide   = 2560 // longest side of a stored image, in pixels
	PreviewSide    = 640  // longest side of the preview image
	MaxVideoHeight = 1080
	MaxVideoBytes  = 500 * MB
	MaxPageBytes   = 10 * MB
	MaxPDFBytes    = 25 * MB
	MaxOtherBytes  = 25 * MB

	// maxSide is more pixels than a side of any picture has.
	maxSide = 1_000_000
)

// KindOf maps a stored content type to its kind.
func KindOf(contentType string) Kind {
	switch contentType {
	case TypeWebP, TypeJPEG, TypePNG:
		return KindImage
	case TypeMP4:
		return KindVideo
	case TypeHTML:
		return KindWebpage
	case TypePDF:
		return KindDocument
	default:
		return KindOther
	}
}

// MaxBytes is the size limit for a stored content type.
func MaxBytes(contentType string) int64 {
	switch KindOf(contentType) {
	case KindVideo:
		return MaxVideoBytes
	case KindWebpage:
		return MaxPageBytes
	case KindDocument:
		return MaxPDFBytes
	case KindImage:
		return MaxOtherBytes
	default:
		return MaxOtherBytes
	}
}

// FileRef points at stored bytes by their SHA-256. It is what posts, replies
// and template data carry; the bytes live only in object storage.
type FileRef struct {
	Block *BlockUse `json:"block,omitempty"`

	Drawing *DrawingPictures `json:"drawing,omitempty"`
	SHA256  string           `json:"sha256"`
	Size    int64            `json:"size"`
	Type    string           `json:"type"`
	Name    string           `json:"name"`
	// PreviewSHA256 is set for images: a PreviewSide-pixel WebP.
	PreviewSHA256 string `json:"preview_sha256,omitempty"`
	// Width and Height are a picture's size in pixels as it is shown, so its
	// place is kept before it loads. Both are 0 when nobody said.
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
}

// BlockUse records the exact inputs of a filled web page.
type BlockUse struct {
	Name     string          `json:"name"`
	Title    string          `json:"title,omitempty"` // the block's title in that version
	Version  int             `json:"version"`
	Data     json.RawMessage `json:"data,omitempty"`
	Pictures []DrawingImage  `json:"pictures,omitempty"`
}

// ForViewer keeps the filled page but not the inputs to the form.
func (f FileRef) ForViewer() FileRef {
	if b := f.Block; b != nil {
		f.Block = &BlockUse{Name: b.Name, Title: b.Title, Version: b.Version}
	}
	return f
}

// DrawingImage is a file reference without nested drawing metadata.
type DrawingImage struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Type   string `json:"type"`
	Name   string `json:"name"`
	// PreviewSHA256 is set for images: a PreviewSide-pixel WebP.
	PreviewSHA256 string `json:"preview_sha256,omitempty"`
	// Width and Height are a picture's size in pixels as it is shown, so its
	// place is kept before it loads. Both are 0 when nobody said.
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
}

// DrawingPictures names the previews and source pictures of a drawing.
type DrawingPictures struct {
	SVG     string         `json:"svg,omitempty"`
	SVGDark string         `json:"svg_dark,omitempty"`
	PNG     string         `json:"png,omitempty"`
	Inside  []DrawingImage `json:"inside,omitempty"`
	Box     []float64      `json:"box,omitempty"`
	Shapes  int            `json:"shapes"`
}

// Validate checks a reference coming from an untrusted caller.
func (f FileRef) Validate() error {
	if err := f.validateBlock(); err != nil {
		return err
	}
	if f.Drawing != nil {
		return kernel.Invalid("send drawing pictures through the drawing editor")
	}
	if !ValidSHA256(f.SHA256) {
		return kernel.Invalid("file %q has a bad sha256", f.Name).WithFix("send the lowercase hex SHA-256 of the file")
	}
	if f.PreviewSHA256 != "" && !ValidSHA256(f.PreviewSHA256) {
		return kernel.Invalid("file %q has a bad preview sha256", f.Name)
	}
	if f.Width < 0 || f.Height < 0 || f.Width > maxSide || f.Height > maxSide {
		return kernel.Invalid("file %q can't be %dx%d pixels", f.Name, f.Width, f.Height).WithFix("leave out width and height")
	}
	if f.Size <= 0 {
		return kernel.Invalid("file %q is empty", f.Name)
	}
	if !Allowed(f.Type) {
		return kernel.Invalid("file %q has type %q, which is not stored", f.Name, f.Type).
			WithFix("use %s, %s, %s, %s or %s", TypeWebP, TypeMP4, TypeHTML, TypePDF, TypeOctetStream)
	}
	if limit := MaxBytes(f.Type); f.Size > limit {
		return kernel.Invalid("file %q %s", f.Name, OverLimit(f.Size, limit, KindOf(f.Type)))
	}
	if err := ValidName(f.Name); err != nil {
		return err
	}
	return nil
}

// storedTitle accepts what a block filled earlier may hold: a title from before
// today's rule for one.
func storedTitle(title string) bool {
	return title == "" || strings.TrimSpace(title) == title && kernel.StoredCatalogTitle(title) != ""
}

func (f FileRef) validateBlock() error {
	if b := f.Block; b != nil {
		if f.Type != TypeHTML || b.Version < 1 || len(b.Name) < 2 || len(b.Name) > 40 || len(b.Pictures) > 10 || len(b.Data) > 256<<10 || !json.Valid(b.Data) || bytes.TrimSpace(b.Data)[0] != '{' {
			return kernel.Invalid("invalid filled block")
		}
		if !storedTitle(b.Title) {
			return kernel.Invalid("invalid block title")
		}
		for _, p := range b.Pictures {
			if KindOf(p.Type) != KindImage || p.Ref().Validate() != nil {
				return kernel.Invalid("invalid block picture")
			}
		}
	}
	return nil
}

// Allowed reports whether Cadenza stores this content type.
func Allowed(contentType string) bool {
	switch contentType {
	case TypeWebP, TypeJPEG, TypePNG, TypeMP4, TypeHTML, TypePDF, TypeOctetStream:
		return true
	}
	return false
}

// ValidSHA256 reports whether s is 64 lowercase hex characters.
func ValidSHA256(s string) bool {
	if len(s) != 64 || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// maxNameBytes is the longest name most file systems take, so a downloaded
// file can keep it.
const maxNameBytes = 255

// ValidName checks a display file name: a base name, no path parts.
func ValidName(name string) error {
	if name == "" || name != filepath.Base(name) || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return kernel.Invalid("file name %q is not allowed", name).WithFix("use a plain file name without folders")
	}
	if !kernel.OneCleanLine(name) {
		return kernel.Invalid("the file name %q holds a line break, control or text direction character", name).
			WithFix("rename the file, then add it again")
	}
	if len(name) > maxNameBytes {
		return kernel.Invalid("file name %q is too long", name).
			WithFix("shorten it to %d bytes; a letter with an accent takes two or three", maxNameBytes)
	}
	return nil
}

// NameOnOneLine replaces line breaks, controls and direction overrides
// with underscores when showing an older name among other words.
func NameOnOneLine(name string) string { return replaceBreaks(name, '_') }

func replaceBreaks(name string, replacement rune) string {
	return strings.Map(func(r rune) rune {
		if kernel.BreaksPlainLine(r) {
			return replacement
		}
		return r
	}, name)
}

// ObjectKey is where the bytes live in object storage. Content addressing
// means the same file is stored once.
func ObjectKey(sha256 string) string { return "sha256/" + sha256 }

// OverLimit says how a size passes a limit, for messages such as `file "a.mp4"
// is 31.2 MB, over the 25 MB limit for videos`; a size that rounds to the
// limit is "just over" it.
func OverLimit(size, limit int64, kind Kind) string {
	what := map[Kind]string{KindVideo: "videos", KindWebpage: "web pages", KindDocument: "PDFs", KindImage: "images"}[kind]
	if what == "" {
		what = "files"
	}
	return Over(size, limit) + " for " + what
}

// Over is OverLimit for a limit that isn't one for a kind of file.
func Over(size, limit int64) string {
	if HumanSize(size) == HumanSize(limit) {
		return fmt.Sprintf("is just over the %s limit", HumanSize(limit))
	}
	return fmt.Sprintf("is %s, over the %s limit", HumanSize(size), HumanSize(limit))
}

// HumanSize is a size for people: "25 MB", "1.5 KB", "12 B".
func HumanSize(n int64) string {
	switch {
	case n >= MB:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/MB)) + " MB"
	case n >= 1<<10:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/(1<<10))) + " KB"
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func trimZero(s string) string { return strings.TrimSuffix(s, ".0") }
