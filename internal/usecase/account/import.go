package account

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

// Import limits: an export is untrusted input, and its rows are decoded in
// memory, where a short line can become many map entries (H9).
const (
	maxRowBytes   = 8 << 20   // one JSON line
	maxTableBytes = 128 << 20 // all rows together, uncompressed
	maxRows       = 500_000   // rows in all tables
	maxFields     = 4_000_000 // values in all rows, nested ones included
)

// budget is what is left of the import limits while rows are read.
type budget struct {
	bytes  int64
	rows   int
	fields int
}

// Import adds an export to the account (R75): its files first, then its rows
// in one transaction. Rows keep their ids, so the same export can't be
// imported twice into one server; machines and sessions come as names only.
func (s *Service) Import(ctx context.Context, owner kernel.OwnerID, ra io.ReaderAt, size int64) (ImportOutput, error) {
	if s.d.Archive == nil || s.d.Blobs == nil || s.d.Sweeper == nil {
		return ImportOutput{}, kernel.Unavailable("import is not available on this server")
	}
	zr, err := zip.NewReader(ra, size)
	if err != nil {
		return ImportOutput{}, kernel.Invalid("this is not a Cadenza export (not a ZIP file)")
	}
	if err := readManifest(zr); err != nil {
		return ImportOutput{}, err
	}
	tables, err := readTables(zr)
	if err != nil {
		return ImportOutput{}, err
	}
	blobs, err := fileEntries(zr)
	if err != nil {
		return ImportOutput{}, err
	}
	tables = keepFilesWithBytes(tables, blobs)
	blobs, err = sizeFromBytes(tables, blobs)
	if err != nil {
		return ImportOutput{}, err
	}
	if err := CheckRefs(tables); err != nil {
		return ImportOutput{}, err
	}
	s.renderImported(tables)
	if err := s.checkImportQuota(ctx, owner, tables); err != nil {
		return ImportOutput{}, err
	}
	// Hold the dropper's file locks until the rows are committed (or the
	// import failed), so a concurrent import or sweep cannot delete the bytes
	// between writing them and recording their holder.
	unlock := s.d.Sweeper.LockFiles(blobHashes(blobs))
	written, putErr := s.putFiles(ctx, blobs)
	var rowsErr error
	if putErr == nil {
		rowsErr = s.d.Archive.ImportRows(ctx, owner, tables)
	}
	unlock()
	if err := errors.Join(putErr, rowsErr); err != nil {
		return ImportOutput{}, errors.Join(err, s.dropBlobs(ctx, written))
	}
	return ImportOutput{Artifacts: len(rowsOf(tables, "threads")), Files: len(rowsOf(tables, "files"))}, nil
}

func blobHashes(blobs map[string]*zip.File) []string {
	out := make([]string, 0, len(blobs))
	for sha := range blobs {
		out = append(out, sha)
	}
	return out
}

func readManifest(zr *zip.Reader) error {
	f, err := zr.Open(manifestName)
	if err != nil {
		return kernel.Invalid("this is not a Cadenza export (no manifest.json)")
	}
	defer f.Close()
	var m Manifest
	if err := json.NewDecoder(io.LimitReader(f, 1<<20)).Decode(&m); err != nil || m.Format != FormatName {
		return kernel.Invalid("this is not a Cadenza export")
	}
	if m.Version > FormatVersion {
		return kernel.Invalid("this export comes from a newer Cadenza (format %d)", m.Version).WithFix("upgrade this server first")
	}
	return nil
}

// readTables reads every tables/<name>.jsonl, in the order they are stored.
// A table name may appear only once: two files tables would let a second
// one name a file whose bytes and quota were never checked.
func readTables(zr *zip.Reader) ([]Table, error) {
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
		rows, err := readRows(f, left)
		if err != nil {
			return nil, err
		}
		out = append(out, Table{Name: name, Rows: rows})
	}
	return out, nil
}

// readRows reads one table, spending left as it goes: each line's bytes,
// each row, and the values a line holds, counted before it is decoded.
func readRows(f *zip.File, left *budget) ([]Row, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, kernel.Invalid("the export is damaged: %s", f.Name)
	}
	defer rc.Close()
	sc := bufio.NewScanner(io.LimitReader(rc, left.bytes+1))
	sc.Buffer(make([]byte, 64<<10), maxRowBytes)
	var rows []Row
	for sc.Scan() {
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
		if err := dec.Decode(&r); err != nil {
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
// reference to those files, so an export whose storage was missing a file
// (its manifest lists it) still imports what is left. Owning a file means
// bringing it, never just naming its hash.
func keepFilesWithBytes(tables []Table, blobs map[string]*zip.File) []Table {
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
	if len(missing) == 0 {
		return tables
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
	return tables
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

// pruneAttachments removes an attachment that was only a missing file, and
// strips missing file references from template data and views.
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

// pruneFileLists filters a JSON list of file references (drafts and
// replies), leaving it empty when none remain.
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

// pruneJSONText strips file references to missing files from a JSON value.
// It returns the encoded value and whether the whole value was one missing
// file reference.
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

// pruneValue drops maps that are file references to missing files and
// preview references to missing previews. removed reports that the whole
// value was such a reference; changed reports that anything was dropped.
func pruneValue(v any, missing map[string]bool) (out any, removed, changed bool) {
	switch x := v.(type) {
	case map[string]any:
		if sha, ok := x["sha256"].(string); ok && missing[sha] {
			return nil, true, true
		}
		if prev, ok := x["preview_sha256"].(string); ok && missing[prev] {
			delete(x, "preview_sha256")
			changed = true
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

// checkImportQuota refuses an import that takes the account over its limits.
func (s *Service) checkImportQuota(ctx context.Context, owner kernel.OwnerID, tables []Table) error {
	var bytes int64
	for _, t := range tables {
		if t.Name != "files" {
			continue
		}
		for _, r := range t.Rows {
			if n, ok := r["size"].(json.Number); ok {
				v, err := n.Int64()
				if err != nil {
					return kernel.Invalid("the export is damaged: files size %v", n)
				}
				bytes += v
			}
		}
	}
	if err := s.AllowBytes(ctx, owner, bytes); err != nil {
		return err
	}
	return s.allowArtifacts(ctx, owner, int64(len(rowsOf(tables, "threads"))))
}

func zipFileSize(f *zip.File) (int64, error) {
	if f.UncompressedSize64 > uint64(media.MaxVideoBytes) {
		return 0, kernel.Invalid("file %s in the export is too large", f.Name)
	}
	return int64(f.UncompressedSize64), nil
}

// checkZipFile reads one files/<sha> entry and refuses bytes that do not
// match its name and declared size, whatever the storage backend checks.
func checkZipFile(f *zip.File, sha string) error {
	size, err := zipFileSize(f)
	if err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return kernel.Invalid("the export is damaged: %s", f.Name)
	}
	defer rc.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(rc, size+1))
	if err != nil {
		return kernel.Invalid("the export is damaged: %s: %v", f.Name, err)
	}
	if n != size || hex.EncodeToString(h.Sum(nil)) != sha {
		return kernel.Invalid("file %s in the export does not match its hash", sha)
	}
	return nil
}

// putFiles stores each file's bytes; every entry is checked against its
// hash here and by storage. It returns the hashes it newly wrote, so a
// failed import can remove them.
func (s *Service) putFiles(ctx context.Context, blobs map[string]*zip.File) ([]string, error) {
	var written []string
	for sha, f := range blobs {
		if err := checkZipFile(f, sha); err != nil {
			return written, err
		}
		size, err := zipFileSize(f)
		if err != nil {
			return written, err
		}
		_, exists, err := s.d.Blobs.Stat(ctx, sha)
		if err != nil {
			return written, err
		}
		rc, err := f.Open()
		if err != nil {
			return written, kernel.Invalid("the export is damaged: %s", f.Name)
		}
		if !exists {
			written = append(written, sha)
		}
		err = s.d.Blobs.WriteBlob(ctx, sha, size, rc)
		rc.Close()
		if err != nil {
			return written, err
		}
	}
	return written, nil
}

// dropBlobs removes the bytes an import wrote when its rows did not go in,
// but only those no owner holds any more: blobs are content-addressed and
// shared across accounts, so another account may keep the same file.
func (s *Service) dropBlobs(ctx context.Context, shas []string) error {
	if len(shas) == 0 {
		return nil
	}
	return s.d.Sweeper.DropUnused(context.WithoutCancel(ctx), shas)
}
