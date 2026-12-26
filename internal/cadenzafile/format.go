package cadenzafile

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"

	"github.com/mutex-solutions/cadenza/internal/media"
)

// FormatVersion is the format this package writes; it reads it and older.
const FormatVersion = 2

// Ext is the file name extension; MediaType is the content type phones map
// to Cadenza.
const (
	Ext       = ".cadenza"
	MediaType = "application/vnd.cadenza+zip"
)

// Entry names inside the ZIP.
const (
	nameManifest  = "manifest.json"
	nameSignature = "manifest.sig"
	nameContent   = "content.md"
	namePage      = "index.html"
	filesDir      = "files/"
)

// Manifest says what a .cadenza file holds.
type Manifest struct {
	Format    int      `json:"format"`
	Artifact  Artifact `json:"artifact"`
	Sender    Sender   `json:"sender"`
	CreatedAt int64    `json:"created_at"` // Unix milliseconds
	// Content is the SHA-256 of content.md, so the signature covers it.
	Content string `json:"content"`
}

// Artifact is the one artifact in the file, at one version.
type Artifact struct {
	Lang    string `json:"lang,omitempty"`
	ID      string `json:"id"` // on the sender's server; informational
	Title   string `json:"title"`
	Kind    string `json:"kind"`
	Version int    `json:"version"`
	// Files are the artifact's files, previews included in their refs. Each
	// one's bytes are at files/<sha256>, with its preview's.
	Files []media.FileRef `json:"files"`
	// Blocks are the artifact's filled templates; BlockFiles are the files
	// those point to, pictures and the like. Their bytes are at
	// files/<sha256> too.
	Blocks     []Block         `json:"blocks,omitempty"`
	BlockFiles []media.FileRef `json:"block_files,omitempty"`
}

// Block is one filled template: its place among the artifact's attachments
// and its view, the template's layout with its data, as a JSON file.
type Block struct {
	Index int           `json:"index"`
	View  media.FileRef `json:"view"`
}

// kept are the files an opened artifact keeps: its own and its blocks'.
func (a Artifact) kept() []media.FileRef {
	return append(append([]media.FileRef{}, a.Files...), a.BlockFiles...)
}

// packed is every file whose bytes the .cadenza file holds.
func (a Artifact) packed() []media.FileRef {
	out := a.kept()
	for _, b := range a.Blocks {
		out = append(out, b.View)
	}
	return out
}

// Sender is who exported the file: a name they chose and their public key.
type Sender struct {
	Name string `json:"name"`
	Key  string `json:"key"` // base64 of the Ed25519 public key
}

// Fingerprint is a short, readable form of the sender's key, shown next to
// their name so two senders of one name can be told apart.
func (s Sender) Fingerprint() string {
	sum := sha256.Sum256([]byte(s.Key))
	h := hex.EncodeToString(sum[:6])
	return h[:4] + "-" + h[4:8] + "-" + h[8:]
}

// PublicKey encodes a public key as Sender.Key does.
func PublicKey(k ed25519.PublicKey) string { return base64.StdEncoding.EncodeToString(k) }

// Limits bound what reading a file may cost.
type Limits struct {
	MaxFileBytes int64 // the .cadenza file itself
	MaxEntries   int   // entries in the ZIP
	MaxUnpacked  int64 // all entries unpacked
	MaxManifest  int64 // manifest.json, manifest.sig and content.md each
}

// DefaultLimits fit the largest artifact a server stores: 20 attachments,
// each a file with a preview or a filled template with its pictures, plus
// the four fixed entries.
var DefaultLimits = Limits{
	MaxFileBytes: 1 << 30,
	MaxEntries:   2048,
	MaxUnpacked:  1 << 30,
	MaxManifest:  4 * media.MB,
}
