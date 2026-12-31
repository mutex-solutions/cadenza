package account

import (
	"archive/zip"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// The export format: a ZIP with
//
//	manifest.json          what this is: format, version, account, counts
//	sharing.jsonl          people and copy references, not imported but for the handle, which is offered
//	index.html             a readable list for people without Cadenza
//	tables/<table>.jsonl   the account's rows, one JSON object per line
//	files/<sha256>         each file's bytes
//
// Machines and agent sessions come only as names, so history still says who
// made what; they can't connect and are paired again after moving.
const (
	FormatName    = "cadenza-export"
	FormatVersion = 1
	manifestName  = "manifest.json"
	sharingName   = "sharing.jsonl"
	sharingNote   = sharingName + " lists your handle, contacts, blocks and copy references. The server you import this to offers you the handle; the rest is not imported because it belongs to the original server."
	tablesDir     = "tables/"
	filesDir      = "files/"
)

// Manifest describes an export.
type Manifest struct {
	Format     string          `json:"format"`
	Version    int             `json:"version"`
	ExportedAt int64           `json:"exported_at"`
	Account    ManifestAccount `json:"account"`
	Tables     map[string]int  `json:"tables"`
	// Files counts the whole ones. Missing files have no bytes here. Damaged
	// ones are here with other bytes than their name says: this is written last,
	// when they can't be taken out any more, and an import leaves them out.
	Files   int      `json:"files"`
	Missing []string `json:"missing_files,omitempty"`
	Damaged []string `json:"damaged_files,omitempty"`
	Notes   []string `json:"notes"`
}

// ManifestAccount is who the export came from.
type ManifestAccount struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

// Export writes everything the account owns to w as one ZIP.
func (s *Service) Export(ctx context.Context, owner kernel.OwnerID, w io.Writer) error {
	_, err := s.export(ctx, owner, w)
	return err
}

// ExportAs is Export for a download the client can ask about by id: a browser
// that saves the file doesn't tell the page how it went.
func (s *Service) ExportAs(ctx context.Context, owner kernel.OwnerID, id string, w io.Writer) error {
	ended := s.beginExport(owner, id)
	man, err := s.export(ctx, owner, w)
	if err != nil {
		ended(ExportStatus{State: ExportFailed})
		return err
	}
	ended(ExportStatus{State: ExportDone, Files: man.Files, Missing: len(man.Missing) + len(man.Damaged)})
	return nil
}

// ExportStatus is how the account's download with this id goes. The last few
// are remembered, until the server stops.
func (s *Service) ExportStatus(owner kernel.OwnerID, id string) ExportStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range s.exports[owner] {
		if e.id == id {
			return e.ExportStatus
		}
	}
	return ExportStatus{State: ExportUnknown}
}

// keptExports is how many downloads per account ExportStatus knows: enough
// for every tab that exports at once to hear how its own went.
const keptExports = 8

type lastExport struct {
	id string
	ExportStatus
}

// remember keeps how a download goes, in place of an earlier one with its id
// and of the oldest that isn't running. The caller holds mu.
func (s *Service) remember(owner kernel.OwnerID, id, state string) *lastExport {
	this := &lastExport{id, ExportStatus{State: state}}
	kept := slices.DeleteFunc(s.exports[owner], func(e *lastExport) bool { return e.id == id })
	if len(kept) >= keptExports {
		oldest := slices.IndexFunc(kept, func(e *lastExport) bool { return e.State != ExportRunning })
		kept = slices.Delete(kept, max(oldest, 0), max(oldest, 0)+1)
	}
	s.exports[owner] = append(kept, this)
	return this
}

// beginExport remembers a download. How it ended counts only while it is
// remembered: another may have begun since with the same id.
func (s *Service) beginExport(owner kernel.OwnerID, id string) (ended func(ExportStatus)) {
	if id == "" {
		return func(ExportStatus) {}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	this := s.remember(owner, id, ExportRunning)
	return func(st ExportStatus) {
		s.mu.Lock()
		defer s.mu.Unlock()
		this.ExportStatus = st
	}
}

func (s *Service) export(ctx context.Context, owner kernel.OwnerID, w io.Writer) (Manifest, error) {
	if s.d.Archive == nil || s.d.Blobs == nil {
		return Manifest{}, kernel.Unavailable("export is not available on this server")
	}
	a, err := s.d.Store.GetAccount(ctx, owner)
	if err != nil {
		return Manifest{}, err
	}
	held := hold(ctx, w, s.d.Log)
	defer held.drop()
	zw := zip.NewWriter(held)
	ex := &exporter{zw: zw, used: map[string]string{}, man: Manifest{Format: FormatName, Version: FormatVersion, ExportedAt: kernel.Millis(s.d.Clock.Now()),
		Account: ManifestAccount{Email: a.Email, Name: a.Name}, Tables: map[string]int{},
		Notes: []string{"Clients (CLIs, phones and browsers) are not exported: connect them again after moving.", sharingNote}}}
	if err := s.d.Archive.Export(ctx, owner, ex.row, ex.sharing); err != nil {
		return Manifest{}, err
	}
	if err := held.release(); err != nil {
		return Manifest{}, err
	}
	if err := ex.openSharing(); err != nil {
		return Manifest{}, err
	}
	if err := ex.files(ctx, s.d.Blobs); err != nil {
		return Manifest{}, err
	}
	if err := ex.finish(); err != nil {
		return Manifest{}, err
	}
	return ex.man, zw.Close()
}

type exporter struct {
	zw     *zip.Writer
	man    Manifest
	table  string
	cur    io.Writer
	people *json.Encoder // sharing.jsonl, once open
	stored []exportedFile
	used   map[string]string // the files the rows point to, by hash, with a name
	lost   []string          // names of the files that are missing or damaged
	titles []string
}

type exportedFile struct{ sha, name string }

func (e *exporter) row(table string, r Row) error {
	if table != e.table {
		w, err := e.zw.Create(tablesDir + table + ".jsonl")
		if err != nil {
			return kernel.Internal(err, "write export")
		}
		e.table, e.cur = table, w
	}
	refs := cleanRowFiles(table, r)
	b, err := json.Marshal(r)
	if err != nil {
		return kernel.Internal(err, "encode %s row", table)
	}
	if _, err := e.cur.Write(append(b, '\n')); err != nil {
		return kernel.Internal(err, "write export")
	}
	e.man.Tables[table]++
	for _, f := range refs {
		e.used[f.SHA256] = cmp.Or(e.used[f.SHA256], f.Name)
	}
	switch table {
	case "files":
		if sha, ok := r["sha256"].(string); ok {
			name, _ := r["name"].(string)
			e.stored = append(e.stored, exportedFile{sha, name})
		}
	case "threads":
		if t, ok := r["title"].(string); ok {
			e.titles = append(e.titles, t)
		}
	}
	return nil
}

func (e *exporter) sharing(r Row) error {
	if err := e.openSharing(); err != nil {
		return err
	}
	if err := e.people.Encode(r); err != nil {
		return kernel.Internal(err, "write sharing records")
	}
	return nil
}

// openSharing starts sharing.jsonl, which is there even when it is empty.
func (e *exporter) openSharing() error {
	if e.people != nil {
		return nil
	}
	header := &zip.FileHeader{Name: sharingName, Method: zip.Deflate}
	header.SetMode(0444)
	w, err := e.zw.CreateHeader(header)
	if err != nil {
		return kernel.Internal(err, "write sharing records")
	}
	e.people = json.NewEncoder(w)
	return nil
}

// files adds each file's bytes. It lists the files missing from storage, the
// damaged ones, and those that rows point to and the server has no record of.
func (e *exporter) files(ctx context.Context, blobs Blobs) error {
	for _, f := range e.stored {
		sha := f.sha
		delete(e.used, sha)
		rc, err := blobs.ReadBlob(ctx, sha)
		if kernel.Is(err, kernel.KindNotFound) {
			e.lose(sha, f.name)
			continue
		}
		if err != nil {
			return err
		}
		whole, err := e.copyFile(sha, rc)
		rc.Close()
		if err != nil {
			return err
		}
		if whole {
			e.man.Files++
			continue
		}
		e.man.Damaged = append(e.man.Damaged, sha)
		e.lost = append(e.lost, cmp.Or(f.name, sha))
	}
	for _, sha := range slices.Sorted(maps.Keys(e.used)) {
		e.lose(sha, e.used[sha])
	}
	return nil
}

func (e *exporter) lose(sha, name string) {
	e.man.Missing = append(e.man.Missing, sha)
	e.lost = append(e.lost, cmp.Or(name, sha))
}

// copyFile adds a file's bytes and reports whether they are the ones its hash
// stands for. It stops at the most an import takes, which only a damaged file
// passes.
func (e *exporter) copyFile(sha string, r io.Reader) (whole bool, err error) {
	w, err := e.zw.CreateHeader(&zip.FileHeader{Name: filesDir + sha, Method: zip.Store, Modified: time.Unix(0, 0).UTC()})
	if err != nil {
		return false, kernel.Internal(err, "write export")
	}
	h := sha256.New()
	stored := &storedFile{r: r}
	if _, err := io.Copy(io.MultiWriter(w, h), io.LimitReader(stored, media.MaxVideoBytes)); err != nil {
		if stored.err == nil {
			return false, kernel.Internal(err, "write export") // the client stopped reading
		}
		failed := kernel.Unavailable("reading file %s failed", sha)
		failed.Err = stored.err
		return false, failed
	}
	return hex.EncodeToString(h.Sum(nil)) == sha, nil
}

// storedFile notes why reading a file failed, so that isn't mixed up with a
// client that no longer takes the export.
type storedFile struct {
	r   io.Reader
	err error
}

func (f *storedFile) Read(b []byte) (int, error) {
	n, err := f.r.Read(b)
	if err != nil && err != io.EOF {
		f.err = err
	}
	return n, err
}

func (e *exporter) finish() error {
	w, err := e.zw.Create(manifestName)
	if err != nil {
		return kernel.Internal(err, "write export")
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(e.man); err != nil {
		return kernel.Internal(err, "write export")
	}
	w, err = e.zw.Create("index.html")
	if err != nil {
		return kernel.Internal(err, "write export")
	}
	_, err = io.WriteString(w, indexPage(e.titles, e.lost))
	return err
}

// indexPage lists the artifacts, and the files the export lacks, for someone
// reading the ZIP without Cadenza.
func indexPage(titles, lost []string) string {
	var b strings.Builder
	b.WriteString("<!doctype html><meta charset=\"utf-8\"><title>Cadenza export</title>\n<h1>Cadenza export</h1>\n")
	b.WriteString("<p>" + sharingNote + "</p>\n")
	b.WriteString("<p>Open the ZIP in Cadenza (Settings → Account → Export and import → Import an export) to restore these artifacts:</p>\n<ul>\n")
	list := func(names []string) {
		for _, n := range names {
			b.WriteString("<li>" + html.EscapeString(n) + "</li>\n")
		}
		b.WriteString("</ul>\n")
	}
	list(titles)
	if len(lost) > 0 {
		b.WriteString("<h2>Missing files</h2>\n<p>The server did not have these files, or had them damaged. An import leaves them out:</p>\n<ul>\n")
		list(lost)
	}
	return b.String()
}
