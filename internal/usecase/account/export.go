package account

import (
	"archive/zip"
	"cmp"
	"context"
	"encoding/json"
	"html"
	"io"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The export format: a ZIP with
//
//	manifest.json          what this is: format, version, account, counts
//	sharing.jsonl          people and copy references, not imported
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
	sharingNote   = sharingName + " lists your handle, contacts, blocks and copy references. It is not imported because these belong to the original server."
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
	Files      int             `json:"files"`
	Missing    []string        `json:"missing_files,omitempty"`
	Notes      []string        `json:"notes"`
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
	s.setExport(owner, id, ExportStatus{State: ExportRunning})
	man, err := s.export(ctx, owner, w)
	if err != nil {
		s.setExport(owner, id, ExportStatus{State: ExportFailed})
		return err
	}
	s.setExport(owner, id, ExportStatus{State: ExportDone, Files: man.Files, Missing: len(man.Missing)})
	return nil
}

// ExportStatus is how the account's download with this id goes. Only the last
// one is remembered, until the server stops.
func (s *Service) ExportStatus(owner kernel.OwnerID, id string) ExportStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if last := s.exports[owner]; id != "" && last.id == id {
		return last.ExportStatus
	}
	return ExportStatus{State: ExportUnknown}
}

type lastExport struct {
	id string
	ExportStatus
}

// setExport remembers a download's status, unless a later one has begun.
func (s *Service) setExport(owner kernel.OwnerID, id string, st ExportStatus) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" || st.State != ExportRunning && s.exports[owner].id != id {
		return
	}
	s.exports[owner] = lastExport{id, st}
}

func (s *Service) export(ctx context.Context, owner kernel.OwnerID, w io.Writer) (Manifest, error) {
	if s.d.Archive == nil || s.d.Blobs == nil {
		return Manifest{}, kernel.Unavailable("export is not available on this server")
	}
	a, err := s.d.Store.GetAccount(ctx, owner)
	if err != nil {
		return Manifest{}, err
	}
	zw := zip.NewWriter(w)
	ex := &exporter{zw: zw, man: Manifest{Format: FormatName, Version: FormatVersion, ExportedAt: kernel.Millis(s.d.Clock.Now()),
		Account: ManifestAccount{Email: a.Email, Name: a.Name}, Tables: map[string]int{},
		Notes: []string{"Clients (CLIs, phones and browsers) are not exported: connect them again after moving.", sharingNote}}}
	if err := s.d.Archive.Export(ctx, owner, ex.row, ex.sharing); err != nil {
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
	lost   []string // names of the files that could not be read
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
	b, err := json.Marshal(r)
	if err != nil {
		return kernel.Internal(err, "encode %s row", table)
	}
	if _, err := e.cur.Write(append(b, '\n')); err != nil {
		return kernel.Internal(err, "write export")
	}
	e.man.Tables[table]++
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

// files adds each file's bytes; a file missing from storage is listed.
func (e *exporter) files(ctx context.Context, blobs Blobs) error {
	for _, f := range e.stored {
		sha := f.sha
		rc, err := blobs.ReadBlob(ctx, sha)
		if kernel.Is(err, kernel.KindNotFound) {
			e.man.Missing = append(e.man.Missing, sha)
			e.lost = append(e.lost, cmp.Or(f.name, sha))
			continue
		}
		if err != nil {
			return err
		}
		err = e.copyFile(sha, rc)
		rc.Close()
		if err != nil {
			return err
		}
		e.man.Files++
	}
	return nil
}

func (e *exporter) copyFile(sha string, r io.Reader) error {
	w, err := e.zw.CreateHeader(&zip.FileHeader{Name: filesDir + sha, Method: zip.Store, Modified: time.Unix(0, 0).UTC()})
	if err != nil {
		return kernel.Internal(err, "write export")
	}
	if _, err := io.Copy(w, r); err != nil {
		return kernel.Unavailable("reading file %s failed", sha)
	}
	return nil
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
		b.WriteString("<h2>Missing files</h2>\n<p>The server could not read these files, so they are not in this export:</p>\n<ul>\n")
		list(lost)
	}
	return b.String()
}
