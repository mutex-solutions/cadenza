package prepare

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// Defaults used when the matching Options field is zero.
const (
	DefaultWebPQuality = 80
	DefaultWebPMethod  = 4
	// MaxInlineBytes is the largest text source (Mermaid, Vega, Markdown)
	// returned for inlining.
	MaxInlineBytes = 1 * media.MB
	// MaxScanBytes is how much of a text file uploaded as it is gets checked
	// for secret-looking text: as much as a page, so it stays quick.
	MaxScanBytes = media.MaxPageBytes
	// MaxPixels guards against decompression bombs: images with more pixels
	// than this are refused before they are decoded.
	MaxPixels = 100_000_000
)

// Limits are the size limits File enforces. A zero field means the
// media package default. Tests set small values to stay fast.
type Limits struct {
	ImageSide   int   // longest side of the stored image (media.MaxImageSide)
	PreviewSide int   // longest side of the preview (media.PreviewSide)
	VideoHeight int   // tallest stored video (media.MaxVideoHeight)
	VideoBytes  int64 // media.MaxVideoBytes
	PageBytes   int64 // media.MaxPageBytes
	PDFBytes    int64 // media.MaxPDFBytes
	OtherBytes  int64 // media.MaxOtherBytes
	InlineBytes int64 // MaxInlineBytes
	ScanBytes   int64 // MaxScanBytes
}

func (l Limits) withDefaults() Limits {
	def := func(v *int64, d int64) {
		if *v <= 0 {
			*v = d
		}
	}
	if l.ImageSide <= 0 {
		l.ImageSide = media.MaxImageSide
	}
	if l.PreviewSide <= 0 {
		l.PreviewSide = media.PreviewSide
	}
	if l.VideoHeight <= 0 {
		l.VideoHeight = media.MaxVideoHeight
	}
	def(&l.VideoBytes, media.MaxVideoBytes)
	def(&l.PageBytes, media.MaxPageBytes)
	def(&l.PDFBytes, media.MaxPDFBytes)
	def(&l.OtherBytes, media.MaxOtherBytes)
	def(&l.InlineBytes, MaxInlineBytes)
	def(&l.ScanBytes, MaxScanBytes)
	return l
}

// Runner runs an external command. It exists so tests can replace ffmpeg.
type Runner func(ctx context.Context, name string, args []string) error

// Options tune File. The zero value is ready to use.
type Options struct {
	// TempDir is where converted files are written. Empty means os.TempDir().
	TempDir string
	// WebPQuality is 1-100. Zero means DefaultWebPQuality.
	WebPQuality int
	// WebPMethod is 1-6: higher is smaller and slower. Zero means
	// DefaultWebPMethod.
	WebPMethod int
	// AllowFFmpeg lets File convert videos that are not H.264 MP4 by
	// running ffmpeg. Without it such videos are refused with the command.
	AllowFFmpeg bool
	// FFmpeg runs ffmpeg. Nil means the ffmpeg found on PATH.
	FFmpeg Runner
	// KeepSharp says whether PNG images are kept without loss. It is asked
	// once per PNG, never for other files. Nil means no.
	KeepSharp func(ctx context.Context) (bool, error)
	Limits    Limits
}

// Preview is the small WebP shown in lists and timelines.
type Preview struct {
	File media.FileRef
	Data []byte
}

// Prepared is a file ready to upload, or text the caller must inline.
type Prepared struct {
	// Source is what the original file was detected as.
	Source media.Source
	// File describes the bytes to upload. It is zero when Inline is true.
	File media.FileRef
	// Path holds the bytes to upload when Data is nil: the original file, or
	// a converted file in a temp folder.
	Path string
	// Data holds the bytes to upload when they were made in memory
	// (converted images, redacted pages).
	Data []byte
	// Preview is set for images.
	Preview *Preview
	// Inline is true for Mermaid, Vega and text sources: they are not
	// uploaded, the caller puts Text into the post instead.
	Inline bool
	// Text is the inline text, with secret-looking parts redacted.
	Text string
	// Warnings are problems that did not stop the file, e.g. external links
	// in a page, redacted secrets, or secrets left in a file that is uploaded
	// as it is. Show them to the agent.
	Warnings []string

	tempDir string
}

// Open returns the bytes to upload.
func (p *Prepared) Open() (io.ReadCloser, error) {
	if p.Inline {
		return nil, kernel.Invalid("%s is inline text, not a file to upload", p.Source)
	}
	if p.Data != nil {
		return io.NopCloser(bytes.NewReader(p.Data)), nil
	}
	return os.Open(p.Path)
}

// Cleanup removes temp files made for this file. It is safe to call twice.
func (p *Prepared) Cleanup() error {
	if p.tempDir == "" {
		return nil
	}
	err := os.RemoveAll(p.tempDir)
	p.tempDir = ""
	return err
}

// File checks and converts one local file. The returned error is a
// *kernel.Error; KindInvalid errors carry the exact fix in Fix. Call
// Cleanup on the result when the upload is done.
func File(ctx context.Context, path string, opts Options) (*Prepared, error) {
	if err := ctx.Err(); err != nil {
		return nil, kernel.Internal(err, "prepare %s cancelled", path)
	}
	st, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, kernel.NotFound("file %q does not exist", path).WithFix("check the path; it is relative to the current folder")
		}
		return nil, kernel.Internal(err, "cannot read %s", path)
	}
	if st.IsDir() {
		return nil, kernel.Invalid("%s is a folder, not a file", path).
			WithFix("make it one file: bundle the folder into a single self-contained HTML file, or pass each file by name")
	}
	if st.Size() == 0 {
		return nil, kernel.Invalid("file %s is empty", path)
	}
	head, err := readHead(path, 512)
	if err != nil {
		return nil, err
	}
	readings := append(media.WideText(head).Texts(head), head)
	if err := CheckSecrets(path, bytes.Join(readings, []byte("\n"))); err != nil {
		return nil, err
	}
	opts.Limits = opts.Limits.withDefaults()

	src := media.Detect(filepath.Base(path), head)
	var p *Prepared
	switch src {
	case media.SourceRaster, media.SourceWebP:
		p, err = prepareImage(ctx, path, src, opts)
	case media.SourceMP4, media.SourceVideo:
		p, err = prepareVideo(ctx, path, src, st.Size(), opts)
	case media.SourceHTML:
		p, err = prepareHTML(path, st.Size(), opts.Limits.PageBytes)
	case media.SourcePDF:
		p, err = preparePassThrough(path, st.Size(), media.TypePDF, opts.Limits.PDFBytes)
	case media.SourceMermaid, media.SourceVega, media.SourceText:
		p, err = prepareInline(path, st.Size(), opts.Limits.InlineBytes)
	default:
		p, err = prepareOther(path, st.Size(), opts.Limits)
	}
	if err != nil {
		return nil, err
	}
	p.Source = src
	return p, nil
}

func readHead(path string, n int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, kernel.Internal(err, "cannot open %s", path)
	}
	defer f.Close()
	buf := make([]byte, n)
	m, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, kernel.Internal(err, "cannot read %s", path)
	}
	return buf[:m], nil
}

// tooBig is the error for a file over its limit.
func tooBig(path string, size, limit int64, kind media.Kind, fix string) *kernel.Error {
	return kernel.Invalid("file %s %s", filepath.Base(path), media.OverLimit(size, limit, kind)).
		WithFix("%s", fix)
}

// prepareOther keeps any other file as it is, to download. One named as an
// image whose bytes are not an image is refused: it would never show as one.
// Hiding text could break code or data, so secret-looking text only warns.
func prepareOther(path string, size int64, l Limits) (*Prepared, error) {
	if namedImage(path) {
		return nil, notImage(filepath.Base(path), "it does not start as a PNG, JPEG, GIF or WebP file")
	}
	p, err := preparePassThrough(path, size, media.TypeOctetStream, l.OtherBytes)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, kernel.Internal(err, "cannot read %s", path)
	}
	name := filepath.Base(path)
	long := int64(len(b)) > l.ScanBytes
	if long {
		b = b[:l.ScanBytes]
	}
	texts, ok := textsOf(b)
	if !ok {
		return p, nil
	}
	if long {
		p.Warnings = append(p.Warnings, fmt.Sprintf("%s: only the first %d MB were checked for secrets", name, l.ScanBytes/media.MB))
	}
	var found []media.Finding
	for _, text := range texts {
		found = append(found, media.ScanText(string(text))...)
	}
	if len(found) > 0 {
		p.Warnings = append(p.Warnings, fmt.Sprintf("%s: found %s and did not hide them, because this file is uploaded as it is; "+
			"if they are real, change those secrets and ask your human to delete this post", name, secretCount(found)))
	}
	return p, nil
}

// textsOf is what to look for secrets in: a text file's bytes, those of UTF-16
// and UTF-32 as UTF-8 in each way they can be read, and false for any other
// file. Text in an older encoding stays as it is: what the rules look for is
// ASCII, the same in all of them.
func textsOf(b []byte) ([][]byte, bool) {
	wide := media.WideText(b)
	if wide.Sure() || bytes.IndexByte(b, 0) >= 0 {
		return wide.Texts(b), wide.Possible()
	}
	whole := b
	// A cut at the scan limit may split the last character.
	for cut := 0; cut < utf8.UTFMax && !utf8.Valid(whole); cut++ {
		whole = whole[:len(whole)-1]
	}
	return [][]byte{b}, utf8.Valid(whole) || bytes.IndexFunc(b, notInText) < 0
}

// notInText is a control character no text file has: not a space, a line or
// page end, a backspace or the escape that starts a terminal's colours.
func notInText(r rune) bool {
	return (r < ' ' || r == 0x7f) && !strings.ContainsRune("\t\n\v\f\r\b\x1b", r)
}

// readText reads a page or note within limit. One saved as UTF-16 comes back
// as UTF-8 with decoded true, and has to fit the limit in that form too.
func readText(path string, size, limit int64, kind media.Kind, fix string) (text string, decoded bool, err error) {
	if size > limit {
		return "", false, tooBig(path, size, limit, kind, fix)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false, kernel.Internal(err, "cannot read %s", path)
	}
	order := media.UTF16Order(b)
	if order == nil {
		return string(b), false, nil
	}
	t := media.FromUTF16(b, order)
	if n := int64(len(t)); n > limit {
		return "", false, tooBig(path, n, limit, kind, fix)
	}
	return string(t), true, nil
}

func preparePassThrough(path string, size int64, contentType string, limit int64) (*Prepared, error) {
	if size > limit {
		return nil, tooBig(path, size, limit, media.KindOther, "make the file smaller, or link to it instead of attaching it")
	}
	sum, n, err := HashFile(path)
	if err != nil {
		return nil, err
	}
	ref := media.FileRef{SHA256: sum, Size: n, Type: contentType, Name: filepath.Base(path)}
	if err := ref.Validate(); err != nil {
		return nil, err
	}
	return &Prepared{File: ref, Path: path}, nil
}

func prepareInline(path string, size, limit int64) (*Prepared, error) {
	text, _, err := readText(path, size, limit, media.KindOther, "make the text shorter or split it into several files, or post it as a PDF or one HTML page")
	if err != nil {
		return nil, err
	}
	p := &Prepared{Inline: true, Text: text}
	if found := media.ScanText(p.Text); len(found) > 0 {
		p.Text = media.Redact(p.Text)
		p.Warnings = append(p.Warnings, redactedWarning(filepath.Base(path), found))
	}
	if strings.EqualFold(filepath.Ext(path), ".txt") {
		p.Text = keepLines(p.Text)
	}
	return p, nil
}

// keepLines ends each line of a plain text file as Markdown's line break
// (two spaces): text is shown as Markdown, which joins lines without one.
// Text the added spaces would push over the limit stays as it is.
func keepLines(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := range len(lines) - 1 {
		if strings.TrimSpace(lines[i]) != "" && strings.TrimSpace(lines[i+1]) != "" {
			lines[i] = strings.TrimRight(lines[i], " \t") + "  "
		}
	}
	kept := strings.Join(lines, "\n")
	if utf8.RuneCountInString(kept) > template.MaxTextChars {
		return text
	}
	return kept
}

func redactedWarning(name string, found []media.Finding) string {
	return fmt.Sprintf("%s: hid %s", name, secretCount(found))
}

// secretCount is how many spans were found and by which rules, such as
// "2 secret-looking value(s) (jwt, assignment)".
func secretCount(found []media.Finding) string {
	rules := make([]string, 0, len(found))
	seen := map[string]bool{}
	for _, f := range found {
		if !seen[f.Rule] {
			seen[f.Rule] = true
			rules = append(rules, f.Rule)
		}
	}
	return fmt.Sprintf("%d secret-looking value(s) (%s)", len(found), strings.Join(rules, ", "))
}

// replaceExt returns the base name of path with its extension set to ext.
func replaceExt(path, ext string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base)) + ext
}
