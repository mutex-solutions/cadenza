package account

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Import limits: an export is untrusted input, and its rows are decoded in
// memory, where a short line can become many map entries.
const (
	maxRowBytes   = 8 << 20   // one JSON line
	maxTableBytes = 128 << 20 // all rows together, uncompressed
	maxRows       = 500_000   // rows in all tables
	maxFields     = 4_000_000 // values in all rows, nested ones included
)

type budget struct {
	bytes  int64
	rows   int
	fields int
}

// Import adds an export to the account: its files first, then its rows in
// one transaction. Rows keep their ids, so an export imports once per
// server. expected, when set, is the account the caller meant: an import
// whose session now belongs to another account is refused, since it replaces
// that account's settings.
func (s *Service) Import(ctx context.Context, owner, expected kernel.OwnerID, ra io.ReaderAt, size int64) (ImportOutput, error) {
	if expected != "" && expected != owner {
		return ImportOutput{}, kernel.Conflict("this import was meant for another account than the one signed in now").
			WithFix("check which account you are signed in to, then choose the file again")
	}
	if s.d.Archive == nil || s.d.Blobs == nil || s.d.Sweeper == nil {
		return ImportOutput{}, kernel.Unavailable("import is not available on this server")
	}
	tables, blobs, missing, err := s.checkExport(ctx, owner, ra, size)
	if err != nil {
		return ImportOutput{}, err
	}
	if written, err := s.storeImport(ctx, owner, tables, blobs); err != nil {
		return ImportOutput{}, errors.Join(err, s.dropBlobs(ctx, written))
	}
	if handle := exportedHandle(ra, size); handle != "" && s.onHandle != nil {
		if err := s.onHandle(ctx, owner, handle); err != nil {
			s.d.Log.WarnContext(ctx, "offering an imported handle failed", "error", err) // everything else is in
		}
	}
	return ImportOutput{Artifacts: len(rowsOf(tables, "threads")), Files: len(rowsOf(tables, "files")), Missing: missing}, nil
}

// checkExport reads, checks and renders an export within importCheckTime:
// its directory and declared sizes first, then the account's storage, and
// only then its rows. missing is how many files the export lacks.
func (s *Service) checkExport(ctx context.Context, owner kernel.OwnerID, ra io.ReaderAt, size int64) (tables []Table, blobs map[string]*zip.File, missing int, err error) {
	ctx, cancel := s.checking(ctx)
	defer cancel()
	zr, fileBytes, err := openExport(ra, size)
	if err != nil {
		return nil, nil, 0, err
	}
	if err := s.AllowBytes(ctx, owner, fileBytes); err != nil {
		return nil, nil, 0, err
	}
	tables, blobs, err = readExport(ctx, zr)
	if err != nil {
		return nil, nil, 0, err
	}
	tables, missing = keepFilesWithBytes(tables, blobs)
	blobs, err = sizeFromBytes(tables, blobs)
	if err != nil {
		return nil, nil, 0, err
	}
	if err := CheckRefs(tables); err != nil {
		return nil, nil, 0, err
	}
	if err := checkOrigins(tables); err != nil {
		return nil, nil, 0, err
	}
	if err := checkAttached(tables); err != nil {
		return nil, nil, 0, err
	}
	renameDrafts(tables)
	if err := s.renderImported(ctx, tables); err != nil {
		return nil, nil, 0, err
	}
	if err := checkFiles(tables, broughtFiles(tables)); err != nil {
		return nil, nil, 0, err
	}
	if err := s.checkImportQuota(ctx, s.d.Store, owner, tables); err != nil {
		return nil, nil, 0, err
	}
	return tables, blobs, missing, nil
}

// readExport reads an export's tables and file entries, refusing one whose
// manifest counts differ from what it holds or whose settings a settings
// change would refuse.
func readExport(ctx context.Context, zr *zip.Reader) ([]Table, map[string]*zip.File, error) {
	man, err := readManifest(zr)
	if err != nil {
		return nil, nil, err
	}
	tables, err := readTables(ctx, zr)
	if err != nil {
		return nil, nil, err
	}
	blobs, err := fileEntries(zr)
	if err != nil {
		return nil, nil, err
	}
	for _, sha := range man.Damaged {
		delete(blobs, sha)
	}
	if err := checkCounts(man, tables, blobs); err != nil {
		return nil, nil, err
	}
	return tables, blobs, checkSettings(tables)
}

// exportedHandle is the handle an export's first sharing record says its owner
// had, or "".
func exportedHandle(ra io.ReaderAt, size int64) string {
	zr, err := zip.NewReader(ra, size)
	if err != nil {
		return ""
	}
	f, err := zr.Open(sharingName)
	if err != nil {
		return "" // an export from before sharing records
	}
	defer f.Close()
	var row struct{ Kind, Handle string }
	if err := json.NewDecoder(io.LimitReader(f, maxManifestBytes)).Decode(&row); err != nil || row.Kind != "profile" {
		return ""
	}
	return row.Handle
}

func blobHashes(blobs map[string]*zip.File) []string {
	out := make([]string, 0, len(blobs))
	for sha := range blobs {
		out = append(out, sha)
	}
	return out
}

func readManifest(zr *zip.Reader) (Manifest, error) {
	f, err := zr.Open(manifestName)
	if err != nil {
		return Manifest{}, kernel.Invalid("this is not a Cadenza export (no manifest.json)")
	}
	defer f.Close()
	var m Manifest
	if err := json.NewDecoder(io.LimitReader(f, maxManifestBytes)).Decode(&m); err != nil || m.Format != FormatName {
		return Manifest{}, kernel.Invalid("this is not a Cadenza export")
	}
	if m.Version > FormatVersion {
		return Manifest{}, kernel.Invalid("this export comes from a newer Cadenza (format %d)", m.Version).WithFix("upgrade this server first")
	}
	return m, nil
}

// readTables reads every tables/<name>.jsonl. A name may appear only once:
// a second files table could name a file whose bytes and quota were never
// checked.
func readTables(ctx context.Context, zr *zip.Reader) ([]Table, error) {
	var out []Table
	seen := map[string]bool{}
	left := &budget{bytes: maxTableBytes, rows: maxRows, fields: maxFields}
	for _, f := range zr.File {
		name, ok := strings.CutPrefix(f.Name, tablesDir)
		if !ok || !strings.HasSuffix(name, ".jsonl") || strings.Contains(name, "/") {
			continue
		}
		name = strings.TrimSuffix(name, ".jsonl")
		if seen[name] {
			return nil, kernel.Invalid("the export has two %s tables", name).
				WithFix("export it again from the server it came from")
		}
		seen[name] = true
		rows, err := readRows(ctx, f, left)
		if err != nil {
			return nil, err
		}
		out = append(out, Table{Name: name, Rows: rows})
	}
	return out, nil
}

// readRows reads one table, spending left as it goes: each line's bytes,
// each row, and the values a line holds, counted before it is decoded.
func readRows(ctx context.Context, f *zip.File, left *budget) ([]Row, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, kernel.Invalid("the export is damaged: %s", f.Name)
	}
	defer rc.Close()
	sc := bufio.NewScanner(io.LimitReader(rc, left.bytes+1))
	sc.Buffer(make([]byte, 64<<10), maxRowBytes)
	var rows []Row
	for sc.Scan() {
		if ctx.Err() != nil {
			return nil, stopped(ctx)
		}
		line := sc.Bytes()
		left.bytes -= int64(len(line)) + 1
		left.rows--
		left.fields -= countValues(line)
		if left.bytes < 0 || left.rows < 0 || left.fields < 0 {
			return nil, errTooLarge()
		}
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.UseNumber()
		var r Row
		if err := dec.Decode(&r); err != nil || r == nil { // null decodes to no row
			return nil, kernel.Invalid("the export is damaged: %s line %d", f.Name, len(rows)+1)
		}
		rows = append(rows, r)
	}
	if err := sc.Err(); err != nil {
		return nil, kernel.Invalid("the export is damaged: %s: %v", f.Name, err)
	}
	return rows, nil
}

// countValues is an upper bound on the values a JSON line decodes to: one
// per separator or opening bracket, plus one.
func countValues(line []byte) int {
	return bytes.Count(line, []byte{','}) + bytes.Count(line, []byte{':'}) + bytes.Count(line, []byte{'['}) +
		bytes.Count(line, []byte{'{'}) + 1
}

func errTooLarge() error {
	return kernel.Invalid("the export is too large to import here").WithFix("import it into a server with more room, or export less")
}

// fileEntries are the files/<sha256> entries with a well-formed name. Each
// hash may appear only once, so the bytes checked are the bytes used.
func fileEntries(zr *zip.Reader) (map[string]*zip.File, error) {
	out := map[string]*zip.File{}
	for _, f := range zr.File {
		dir, sha := path.Split(f.Name)
		if dir != filesDir || !media.ValidSHA256(sha) {
			continue
		}
		if _, dup := out[sha]; dup {
			return nil, kernel.Invalid("the export has two files entries for %s", sha).
				WithFix("export it again from the server it came from")
		}
		out[sha] = f
	}
	return out, nil
}

// keepFilesWithBytes drops file rows whose bytes the export lacks and every
// reference to a file it doesn't bring, so an export whose storage was missing
// a file (its manifest lists it) still imports what is left. Owning a file
// means bringing it, never just naming its hash. It also returns how many files
// that were.
func keepFilesWithBytes(tables []Table, blobs map[string]*zip.File) ([]Table, int) {
	missing := map[string]bool{}
	for i := range tables {
		if tables[i].Name != "files" {
			continue
		}
		kept := tables[i].Rows[:0]
		for _, r := range tables[i].Rows {
			if sha, _ := r["sha256"].(string); blobs[sha] != nil {
				kept = append(kept, r)
			} else if sha != "" {
				missing[sha] = true
			}
		}
		tables[i].Rows = kept
	}
	brought := broughtFiles(tables)
	for _, t := range tables {
		for _, r := range t.Rows {
			cleanRowFiles(t.Name, r) // first: it may write the references again
			for _, sha := range lacking(t.Name, r, brought) {
				missing[sha] = true
			}
		}
	}
	if len(missing) == 0 {
		return tables, 0
	}
	for i := range tables {
		switch tables[i].Name {
		case "artifact_files":
			tables[i].Rows = pruneRows(tables[i].Rows, func(r Row) bool {
				sha, _ := r["sha256"].(string)
				return missing[sha]
			})
		case "attachments":
			tables[i].Rows = pruneAttachments(tables[i].Rows, missing)
		case "drafts", "replies":
			tables[i].Rows = pruneFileLists(tables[i].Rows, missing)
		}
	}
	return tables, len(missing)
}

func pruneRows(rows []Row, drop func(Row) bool) []Row {
	kept := rows[:0]
	for _, r := range rows {
		if !drop(r) {
			kept = append(kept, r)
		}
	}
	return kept
}

func pruneAttachments(rows []Row, missing map[string]bool) []Row {
	kept := rows[:0]
	for _, r := range rows {
		raw, _ := r["file"].(string)
		file, removed := pruneJSONText(raw, missing, true)
		tmpl, _ := r["template"].(string)
		if removed && tmpl == "" {
			continue
		}
		if file != raw {
			r["file"] = file
		}
		for _, col := range []string{"data", "view"} {
			if s, ok := r[col].(string); ok && s != "" {
				if out, _ := pruneJSONText(s, missing, false); out != s {
					r[col] = out
				}
			}
		}
		kept = append(kept, r)
	}
	return kept
}

func pruneFileLists(rows []Row, missing map[string]bool) []Row {
	for _, r := range rows {
		s, ok := r["files"].(string)
		if !ok || s == "" {
			continue
		}
		out, _ := pruneJSONText(s, missing, false)
		if out == "[]" {
			out = ""
		}
		r["files"] = out
	}
	return rows
}

// pruneJSONText also reports whether the whole value was one missing file
// reference.
func pruneJSONText(s string, missing map[string]bool, wholeRef bool) (string, bool) {
	if s == "" {
		return s, false
	}
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return s, false
	}
	out, removed, changed := pruneValue(v, missing)
	if removed {
		if wholeRef {
			return "", true
		}
		return s, false
	}
	if !changed {
		return s, false
	}
	b, err := json.Marshal(out)
	if err != nil {
		return s, false
	}
	return string(b), false
}

// pruneValue drops maps that are file references to missing files and, from
// those it keeps, missing previews and pictures of a drawing. Keys count
// whatever their case, as in encoding/json, which reads the references.
// removed reports that the whole value was such a reference; changed reports
// that anything was dropped.
func pruneValue(v any, missing map[string]bool) (out any, removed, changed bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			sha, _ := child.(string)
			if !missing[sha] {
				continue
			}
			if strings.EqualFold(k, "sha256") {
				return nil, true, true
			}
			if slices.ContainsFunc(sideHashes, func(side string) bool { return strings.EqualFold(k, side) }) {
				delete(x, k)
				changed = true
			}
		}
		for k, child := range x {
			val, drop, diff := pruneValue(child, missing)
			if drop {
				delete(x, k)
				changed = true
			} else if diff {
				x[k] = val
				changed = true
			}
		}
		return x, false, changed
	case []any:
		out := make([]any, 0, len(x))
		for _, child := range x {
			val, drop, diff := pruneValue(child, missing)
			if drop {
				changed = true
				continue
			}
			if diff {
				changed = true
			}
			out = append(out, val)
		}
		return out, false, changed
	default:
		return v, false, false
	}
}

// sizeFromBytes sets every file row's size to its bytes in the export, so
// the quota counts what is stored, not what a row claims, and keeps only
// the entries a row names: nothing else is written.
func sizeFromBytes(tables []Table, blobs map[string]*zip.File) (map[string]*zip.File, error) {
	used := map[string]*zip.File{}
	for _, t := range tables {
		if t.Name != "files" {
			continue
		}
		for _, r := range t.Rows {
			sha, _ := r["sha256"].(string)
			f := blobs[sha]
			if f == nil {
				return nil, kernel.Invalid("the export is damaged: files row names %s, which it does not bring", sha)
			}
			size, err := zipFileSize(f)
			if err != nil {
				return nil, err
			}
			r["size"] = json.Number(strconv.FormatInt(size, 10))
			used[sha] = f
		}
	}
	return used, nil
}

func rowsOf(tables []Table, name string) []Row {
	for _, t := range tables {
		if t.Name == name {
			return t.Rows
		}
	}
	return nil
}

// Check before writing files and again under the account lock when adding rows.
func (s *Service) checkImportQuota(ctx context.Context, r Repo, owner kernel.OwnerID, tables []Table) error {
	add := Usage{Artifacts: int64(len(rowsOf(tables, "threads")))}
	for _, draft := range rowsOf(tables, "drafts") {
		if id, _ := draft["artifact_id"].(string); id == "" {
			add.Artifacts++
		}
	}
	for _, file := range rowsOf(tables, "files") {
		if n, ok := file["size"].(json.Number); ok {
			v, err := n.Int64()
			if err != nil {
				return kernel.Invalid("the export is damaged: files size %v", n)
			}
			add.Bytes += v
		}
	}
	return s.allowUsage(ctx, r, owner, add)
}
