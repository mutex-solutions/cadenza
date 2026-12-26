package backup

import (
	"fmt"
	"strings"
	"time"
)

// Format is the version of the archive layout; Restore refuses others.
const Format = 1

// Paths inside the archive.
const (
	manifestPath = "manifest.json"
	databaseDir  = "database/"
	filesDir     = "files/"
	sqliteName   = "cadenza.sqlite"
	sqliteFile   = databaseDir + sqliteName
)

// Storage kinds a manifest names.
const (
	StorageDisk = "disk"
	StorageS3   = "s3"
)

// Manifest describes a backup. It is the archive's last entry, so it can
// list a checksum for every entry before it.
type Manifest struct {
	SecretsWrapped bool      `json:"secrets_wrapped"`
	KeyFingerprint string    `json:"key_fingerprint,omitempty"`
	Format         int       `json:"format"`
	CadenzaVersion string    `json:"cadenza_version"`
	CreatedAt      time.Time `json:"created_at"`
	Engine         string    `json:"engine"` // "sqlite" or "postgres"
	SchemaVersion  int64     `json:"schema_version"`
	// Tables are the Postgres tables in load order.
	Tables []string `json:"tables,omitempty"`
	// Storage is where the server kept files: "disk" (included under
	// files/) or "s3" (not included; back the bucket up separately).
	Storage string  `json:"storage"`
	Files   int     `json:"files"`
	Entries []Entry `json:"entries"`

	// KeptAside is where a forced Restore put the database it replaced, which
	// the archive doesn't know: "sqlite:<file>", or "search_path=<schema>" to
	// add to the database's address. Empty: there was none.
	KeptAside string `json:"-"`
}

// Entry is one file in the archive and its checksum.
type Entry struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// check verifies that the extracted entries are exactly the ones the
// manifest lists, each once, with the same sizes and checksums, and that it
// counts the stored files right: a restore goes by that count.
func (m Manifest) check(got map[string]Entry) error {
	if m.Format != Format {
		return fmt.Errorf("this backup has format %d; this cadenza-server reads format %d", m.Format, Format)
	}
	listed := make(map[string]bool, len(m.Entries))
	files := 0
	for _, e := range m.Entries {
		if listed[e.Path] {
			return fmt.Errorf("the manifest lists %s twice: the backup is damaged", e.Path)
		}
		listed[e.Path] = true
		if strings.HasPrefix(e.Path, filesDir) {
			files++
		}
		g, ok := got[e.Path]
		if !ok {
			return fmt.Errorf("the backup is missing %s", e.Path)
		}
		if g.Size != e.Size || g.SHA256 != e.SHA256 {
			return fmt.Errorf("%s does not match its checksum: the backup is damaged", e.Path)
		}
	}
	if len(got) != len(m.Entries) {
		return fmt.Errorf("the backup holds %d files but its manifest lists %d", len(got), len(m.Entries))
	}
	if files != m.Files || files > 0 && m.Storage != StorageDisk {
		return fmt.Errorf("the backup holds %d stored files, but its manifest says %d in %q storage: the backup is damaged", files, m.Files, m.Storage)
	}
	return nil
}

// checkDatabase checks the database entries against the engine: SQLite
// has exactly its one file; Postgres lists each table once, with one copy
// file each and no other files.
func (m Manifest) checkDatabase() error {
	want := map[string]bool{}
	switch m.Engine {
	case "sqlite":
		want[sqliteFile] = true
	case "postgres":
		for _, t := range m.Tables {
			p := databaseDir + t + ".copy"
			if want[p] || !allowedPath(p) || strings.Contains(t, "/") {
				return fmt.Errorf("the manifest lists table %q twice or under an unusable name: the backup is damaged", t)
			}
			want[p] = true
		}
	default:
		return fmt.Errorf("the manifest names an unknown engine %q", m.Engine)
	}
	have := 0
	for _, e := range m.Entries {
		if !strings.HasPrefix(e.Path, databaseDir) {
			continue
		}
		if !want[e.Path] {
			return fmt.Errorf("the backup holds %s, which its manifest's tables do not account for", e.Path)
		}
		have++
	}
	if have != len(want) {
		return fmt.Errorf("the backup holds %d database files where its manifest needs %d", have, len(want))
	}
	return nil
}

// allowedPath reports whether an archive entry may be extracted: a relative
// path under database/ or files/, with no way out of the staging folder.
func allowedPath(p string) bool {
	if !strings.HasPrefix(p, databaseDir) && !strings.HasPrefix(p, filesDir) {
		return false
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return !strings.ContainsAny(p, `\:`)
}
