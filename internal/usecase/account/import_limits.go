package account

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"path"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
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

// StartImport reserves an import for the account: one at a time per
// account, and a few on the whole server. Call release once the import
// ends, its upload included.
func (s *Service) StartImport(owner kernel.OwnerID) (release func(), err error) {
	s.importMu.Lock()
	defer s.importMu.Unlock()
	if s.importing[owner] {
		return nil, kernel.Conflict("an import into this account is already running").
			WithFix("wait for it to finish, then check what it added")
	}
	if len(s.importing) >= maxImportsAtOnce {
		return nil, kernel.Unavailable("the server is busy with other imports").WithFix("try again in a few minutes")
	}
	s.importing[owner] = true
	return func() {
		s.importMu.Lock()
		defer s.importMu.Unlock()
		delete(s.importing, owner)
	}, nil
}

// ImportLimit is the largest upload the account's import takes: its free
// storage plus room for the tables, within the server's cap.
func (s *Service) ImportLimit(ctx context.Context, owner kernel.OwnerID) (int64, error) {
	limit := int64(MaxImportBytes)
	if c := s.d.Config.ImportMaxBytes; c > 0 {
		limit = min(limit, c)
	}
	q := s.Limits(owner)
	if q.MaxBytes <= 0 {
		return limit, nil
	}
	u, err := s.d.Store.Usage(ctx, owner)
	if err != nil {
		return 0, err
	}
	return min(limit, max(q.MaxBytes-u.Bytes, 0)+importSlack), nil
}

// errDirectoryTooLarge stops archive/zip reading an oversized directory.
var errDirectoryTooLarge = errors.New("the ZIP directory is too large")

// budgetReaderAt fails reads once budget bytes or more than maxImportEntries
// entries in a row have been read, so zip.NewReader, which reads directory
// entries until one is malformed whatever count the archive declares, holds a
// bounded number of them. Reads are free again once the directory is read
// (spent).
type budgetReaderAt struct {
	ra      io.ReaderAt
	budget  int64
	spent   bool
	next    int64  // where a read goes on from the last one
	tail    []byte // the last bytes before next: an entry's mark can lie across
	entries int
}

// entryMark starts each entry of a ZIP directory.
var entryMark = []byte("PK\x01\x02")

func (b *budgetReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if !b.spent {
		if b.budget -= int64(len(p)); b.budget < 0 {
			return 0, errDirectoryTooLarge
		}
	}
	n, err := b.ra.ReadAt(p, off)
	if !b.spent && b.count(p[:n], off) > maxImportEntries {
		return 0, errDirectoryTooLarge
	}
	return n, err
}

// count is how many entries have been read in one go, up to the end of p.
func (b *budgetReaderAt) count(p []byte, off int64) int {
	if off != b.next {
		b.tail, b.entries = nil, 0
	}
	across := append(b.tail, p[:min(len(p), len(entryMark)-1)]...)
	b.entries += bytes.Count(across, entryMark) + bytes.Count(p, entryMark)
	if len(p) >= len(entryMark)-1 {
		across = p
	}
	b.tail = bytes.Clone(across[max(0, len(across)-len(entryMark)+1):])
	b.next = off + int64(len(p))
	return b.entries
}

// openExport reads the export's directory within its budgets and refuses,
// from the declared sizes alone, tables larger than an import decodes or
// a file larger than any stored. archive/zip holds each entry to its
// declared size, so nothing read later can be larger. It returns the
// declared bytes of the files, for the quota.
func openExport(ra io.ReaderAt, size int64) (*zip.Reader, int64, error) {
	br := &budgetReaderAt{ra: ra, budget: maxDirectoryBytes + 128<<10}
	zr, err := zip.NewReader(br, size)
	br.spent = true
	if errors.Is(err, errDirectoryTooLarge) {
		return nil, 0, errTooLarge()
	}
	if err != nil {
		return nil, 0, kernel.Invalid("this is not a Cadenza export (not a ZIP file)")
	}
	if len(zr.File) > maxImportEntries {
		return nil, 0, errTooLarge()
	}
	var tableBytes, fileBytes int64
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
				return nil, 0, err
			}
			fileBytes += n
		}
		if tableBytes > maxTableBytes {
			return nil, 0, errTooLarge()
		}
	}
	return zr, fileBytes, nil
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
