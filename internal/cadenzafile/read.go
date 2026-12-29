package cadenzafile

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"math"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/zipdir"
)

// maxEntryName is room for one entry in the ZIP's directory: its longest name
// has 70 bytes, and the rest of it takes about as many.
const maxEntryName = 512

// File is an opened, verified .cadenza file. Its files are read from the
// ZIP on demand, each checked against its SHA-256 as it is read.
type File struct {
	Manifest Manifest
	Body     string
	entries  map[string]*zip.File
	lim      Limits
}

// refused is the error for any file that is not a well-formed, signed
// .cadenza file within the limits.
func refused(format string, args ...any) error {
	return kernel.Invalid("not a valid Cadenza file: "+format, args...).
		WithFix("ask the sender to export it again; a file changed after export is refused")
}

// Open reads and verifies a .cadenza file of size bytes: names, counts and
// sizes within lim, the signature over the manifest, and content.md against
// the manifest. Nothing about the sender is trusted before this passes.
func Open(r io.ReaderAt, size int64, lim Limits) (*File, error) {
	if size > lim.MaxFileBytes {
		return nil, refused("it is %s; the limit is %s", media.HumanSize(size), media.HumanSize(lim.MaxFileBytes))
	}
	z, err := zipdir.Open(r, size, int64(lim.MaxEntries)*maxEntryName, lim.MaxEntries)
	if errors.Is(err, zipdir.ErrTooLarge) {
		return nil, refused("it has more than %d entries", lim.MaxEntries)
	}
	if err != nil {
		return nil, refused("not a ZIP file")
	}
	entries, err := index(z.File, lim)
	if err != nil {
		return nil, err
	}
	f := &File{entries: entries, lim: lim}
	if err := f.verify(); err != nil {
		return nil, err
	}
	return f, nil
}

// index checks every entry's name and the declared sizes.
func index(zf []*zip.File, lim Limits) (map[string]*zip.File, error) {
	entries := make(map[string]*zip.File, len(zf))
	var total int64
	for _, e := range zf {
		if !knownName(e.Name) {
			return nil, refused("unexpected entry %q", e.Name)
		}
		if entries[e.Name] != nil {
			return nil, refused("entry %q appears twice", e.Name)
		}
		entries[e.Name] = e
		size := entrySize(e)
		if size < 0 || size > lim.MaxUnpacked-total {
			return nil, refused("it unpacks to more than %s", media.HumanSize(lim.MaxUnpacked))
		}
		total += size
	}
	return entries, nil
}

// entrySize is an entry's declared unpacked size, or -1 past what int64
// holds (index refuses those).
func entrySize(e *zip.File) int64 {
	if e.UncompressedSize64 > math.MaxInt64 {
		return -1
	}
	return int64(e.UncompressedSize64)
}

// knownName reports whether name is one the format defines. Only these are
// ever read, so no name can point outside the file.
func knownName(name string) bool {
	switch name {
	case nameManifest, nameSignature, nameContent, namePage:
		return true
	}
	sha, ok := strings.CutPrefix(name, filesDir)
	return ok && media.ValidSHA256(sha)
}

func (f *File) verify() error {
	manifest, err := f.small(nameManifest)
	if err != nil {
		return err
	}
	sig, err := f.small(nameSignature)
	if err != nil {
		return err
	}
	var m Manifest
	if err := json.Unmarshal(manifest, &m); err != nil {
		return refused("its manifest is not valid JSON")
	}
	if m.Format < 1 || m.Format > FormatVersion {
		return kernel.Invalid("this Cadenza file uses format %d; this server reads up to %d", m.Format, FormatVersion).
			WithFix("update Cadenza, then open it again")
	}
	if err := checkSignature(m.Sender.Key, manifest, sig); err != nil {
		return err
	}
	body, err := f.small(nameContent)
	if err != nil {
		return err
	}
	if sum := sha256.Sum256(body); hex.EncodeToString(sum[:]) != m.Content {
		return refused("its content does not match the manifest")
	}
	// Verify the bytes as signed before adapting older display names.
	media.CleanStoredNames(m.Artifact.Files)
	media.CleanStoredNames(m.Artifact.BlockFiles)
	if err := f.checkFiles(m.Artifact); err != nil {
		return err
	}
	f.Manifest, f.Body = m, string(body)
	return nil
}

func checkSignature(key string, manifest, sig []byte) error {
	pub, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return refused("its sender key is malformed")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || !ed25519.Verify(pub, manifest, raw) {
		return refused("its signature does not match")
	}
	return nil
}

// checkFiles requires every listed file to be valid and present, and its
// size in the ZIP to be the one listed. No list may be longer than the ZIP
// can have files: listing one again and again makes work for whoever reads it.
func (f *File) checkFiles(a Artifact) error {
	if max(len(a.Files), len(a.Blocks), len(a.BlockFiles)) > f.lim.MaxEntries {
		return refused("it lists more than %d files", f.lim.MaxEntries)
	}
	for _, ref := range a.packed() {
		if err := ref.Validate(); err != nil {
			return refused("%s", err.Error())
		}
		e := f.entries[filesDir+ref.SHA256]
		if e == nil || entrySize(e) != ref.Size {
			return refused("file %q is missing or of another size", ref.Name)
		}
		if ref.PreviewSHA256 != "" && f.entries[filesDir+ref.PreviewSHA256] == nil {
			return refused("the preview of %q is missing", ref.Name)
		}
	}
	return nil
}

// small reads a required entry of at most MaxManifest bytes.
func (f *File) small(name string) ([]byte, error) {
	e := f.entries[name]
	if e == nil {
		return nil, refused("%s is missing", name)
	}
	rc, err := e.Open()
	if err != nil {
		return nil, refused("%s cannot be read", name)
	}
	defer rc.Close()
	b, err := io.ReadAll(io.LimitReader(rc, f.lim.MaxManifest+1))
	if err != nil {
		return nil, refused("%s cannot be read", name)
	}
	if int64(len(b)) > f.lim.MaxManifest {
		return nil, refused("%s is larger than %s", name, media.HumanSize(f.lim.MaxManifest))
	}
	return b, nil
}

// Hashes is every file the opened artifact keeps and its preview, once
// each: its own files and the ones its filled templates point to.
func (f *File) Hashes() []string { return hashes(f.Manifest.Artifact.kept()) }

// Files are the refs of the files the opened artifact keeps.
func (f *File) Files() []media.FileRef { return f.Manifest.Artifact.kept() }

// View reads one filled template's view. Its size is the one the manifest
// lists, within the limit for small entries.
func (f *File) View(b Block) ([]byte, error) {
	if b.View.Size > f.lim.MaxManifest {
		return nil, refused("a filled template is larger than %s", media.HumanSize(f.lim.MaxManifest))
	}
	rc, err := f.OpenFile(b.View.SHA256)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// Size is the unpacked size of the file with this SHA-256.
func (f *File) Size(sha string) int64 {
	if e := f.entries[filesDir+sha]; e != nil {
		return entrySize(e)
	}
	return 0
}

// OpenFile reads one file's bytes. The reader fails at its end when the
// bytes do not hash to sha, or are longer than listed.
func (f *File) OpenFile(sha string) (io.ReadCloser, error) {
	e := f.entries[filesDir+sha]
	if e == nil {
		return nil, kernel.NotFound("no file %s in this Cadenza file", sha)
	}
	rc, err := e.Open()
	if err != nil {
		return nil, refused("file %s cannot be read", sha)
	}
	n := entrySize(e)
	return &checked{rc: rc, r: io.LimitReader(rc, n+1), want: sha, left: n, h: sha256.New()}, nil
}

// checked hashes what is read and fails at the end on a mismatch.
type checked struct {
	rc   io.ReadCloser
	r    io.Reader
	h    hash.Hash
	want string
	left int64
}

func (c *checked) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.h.Write(p[:n])
	c.left -= int64(n)
	if c.left < 0 {
		return n, refused("file %s is longer than listed", c.want)
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return n, fmt.Errorf("%w: %w", refused("file %s cannot be read", c.want), err)
	}
	if errors.Is(err, io.EOF) && hex.EncodeToString(c.h.Sum(nil)) != c.want {
		return n, refused("file %s does not match its SHA-256", c.want)
	}
	return n, err
}

func (c *checked) Close() error { return c.rc.Close() }

// String names the artifact and sender, for logs and the console.
func (f *File) String() string {
	return fmt.Sprintf("%q v%d from %s (%s)", f.Manifest.Artifact.Title, f.Manifest.Artifact.Version, f.Manifest.Sender.Name,
		f.Manifest.Sender.Fingerprint())
}
