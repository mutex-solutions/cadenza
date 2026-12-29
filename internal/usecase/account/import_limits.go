package account

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"path"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/pkg/zipdir"
	"github.com/mutex-solutions/cadenza/internal/template"
)

// Limits on one import beyond the row budget in import.go. An export is
// untrusted, and one request must not hold the server's memory, CPU or
// temporary disk.
const (
	// MaxImportBytes is the largest upload an import takes when neither a
	// quota nor CADENZA_IMPORT_MAX_MB sets a lower one.
	MaxImportBytes = 4 << 30
	// importSlack is what an upload may hold beyond the account's free
	// storage: the tables, the manifest and the ZIP's own headers.
	importSlack = maxTableBytes + 16<<20
	// maxDirectoryBytes bounds the ZIP directory read into memory, and so
	// the entries it can name (at least 46 bytes each).
	maxDirectoryBytes = 32 << 20
	// maxManifestBytes fits a manifest that lists as many missing files as an
	// export may have.
	maxManifestBytes = 16 << 20
	// maxImportEntries is entries in one export: a few tables and one per
	// file.
	maxImportEntries = 200_000
	// maxImportedText is the most characters of Markdown in one rendered
	// field, except the owner's own posts, whose text is a canvas's body
	// (library.MaxCanvasBody).
	maxImportedText = 20_000
	// maxViewSource is the largest view without its HTML that is rendered
	// again: the most data a template takes, with room for its labels.
	maxViewSource = 2 * template.MaxDocumentBytes
	// maxRenderedBytes bounds the HTML an import renders and holds.
	maxRenderedBytes = 128 << 20
	// importCheckTime bounds reading, checking and rendering an export,
	// which no legitimate export comes close to.
	importCheckTime = 2 * time.Minute
	// maxImportsAtOnce is imports running on the server at once; each holds
	// a spooled upload on disk and its rows in memory.
	maxImportsAtOnce = 2
)

// ImportUpload is an export on its way here, which holds a place meanwhile.
type ImportUpload interface {
	// GiveWay ends the upload if it is still arriving and is a slow one, and
	// reports whether it did.
	GiveWay() bool
}

// importPlace is a running import.
type importPlace struct{ up ImportUpload }

// StartImport reserves an import for the account: one at a time per
// account, and a few on the whole server. Call release once the import
// ends, its upload included. When all places are taken, a slow upload (up)
// loses its place: it may take hours, and nobody else could import meanwhile.
func (s *Service) StartImport(owner kernel.OwnerID, up ImportUpload) (release func(), err error) {
	s.importMu.Lock()
	defer s.importMu.Unlock()
	if s.importing[owner] != nil {
		return nil, kernel.Conflict("an import into this account is already running").
			WithFix("wait for it to finish, then check what it added")
	}
	if len(s.importing) >= maxImportsAtOnce && !s.takeSlowPlace() {
		return nil, kernel.Unavailable("the server is busy with other imports").WithFix("try again in a few minutes")
	}
	place := &importPlace{up: up}
	s.importing[owner] = place
	return func() {
		s.importMu.Lock()
		defer s.importMu.Unlock()
		if s.importing[owner] == place {
			delete(s.importing, owner)
		}
	}, nil
}

// takeSlowPlace frees the place of one slow upload. The caller holds importMu.
func (s *Service) takeSlowPlace() bool {
	for owner, p := range s.importing {
		if p.up != nil && p.up.GiveWay() {
			delete(s.importing, owner)
			return true
		}
	}
	return false
}

// ImportLimit is the largest upload the account's import takes: its free
// storage plus room for the tables, within the server's cap.
func (s *Service) ImportLimit(ctx context.Context, owner kernel.OwnerID) (int64, error) {
	limit := s.importCap()
	q := s.Limits(owner)
	if q.MaxBytes <= 0 {
		return limit, nil
	}
	u, err := s.d.Store.Usage(ctx, owner)
	if err != nil {
		return 0, err
	}
	return min(limit, max(q.MaxBytes-(u.Bytes-u.Definitions), 0)+importSlack), nil
}

// importCap is the server's own limit on an import.
func (s *Service) importCap() int64 {
	if c := s.d.Config.ImportMaxBytes; c > 0 {
		return min(c, MaxImportBytes)
	}
	return MaxImportBytes
}

// openExport reads the export's directory within its budgets and refuses,
// from the declared sizes alone, tables larger than an import decodes, a file
// larger than any stored, or files larger than maxFiles together: an export
// holds its files as they are, so they take no more unpacked than uploaded. archive/zip holds each entry to its
// declared size, so nothing read later can be larger. It returns the
// declared bytes of each file by its hash, for the quota.
func openExport(ra io.ReaderAt, size, maxFiles int64) (*zip.Reader, map[string]int64, error) {
	zr, err := zipdir.Open(ra, size, maxDirectoryBytes, maxImportEntries)
	if errors.Is(err, zipdir.ErrTooLarge) {
		return nil, nil, errTooLarge()
	}
	if err != nil {
		return nil, nil, kernel.Invalid("this is not a Cadenza export (not a ZIP file)")
	}
	var tableBytes, fileBytes int64
	sizes := map[string]int64{}
	for _, f := range zr.File {
		n := int64(MaxImportBytes)
		if f.UncompressedSize64 < MaxImportBytes {
			n = int64(f.UncompressedSize64)
		}
		dir, base := path.Split(f.Name)
		switch {
		case dir == tablesDir && strings.HasSuffix(base, ".jsonl"):
			tableBytes += n
		case dir == filesDir && media.ValidSHA256(base):
			if _, err := zipFileSize(f); err != nil {
				return nil, nil, err
			}
			fileBytes += n
			sizes[base] = n
		}
		if tableBytes > maxTableBytes || fileBytes > maxFiles {
			return nil, nil, errTooLarge()
		}
	}
	return zr, sizes, nil
}

// checking bounds the check-and-render stage of an import by
// importCheckTime.
func (s *Service) checking(ctx context.Context) (context.Context, context.CancelFunc) {
	d := importCheckTime
	if s.importCheckTime != 0 {
		d = s.importCheckTime
	}
	return context.WithTimeout(ctx, d)
}

// stopped is the error for an import whose checks ran out of time, or
// whose request ended.
func stopped(ctx context.Context) error {
	err := ctx.Err()
	if errors.Is(err, context.DeadlineExceeded) {
		return kernel.Invalid("the export took too long to check").
			WithFix("export it again from the server it came from; if it keeps failing, import it into a server with more room")
	}
	return err
}

func errTooLarge() error {
	return kernel.Invalid("the export is too large to import here").WithFix("import it into a server with more room, or export less")
}
