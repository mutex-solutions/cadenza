package account

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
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
	if s.d.Archive == nil || s.d.Blobs == nil {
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
	blobs := fileEntries(zr)
	tables = keepFilesWithBytes(tables, blobs)
	blobs = sizeFromBytes(tables, blobs)
	if err := CheckRefs(tables); err != nil {
		return ImportOutput{}, err
	}
	if err := s.checkImportQuota(ctx, owner, tables); err != nil {
		return ImportOutput{}, err
	}
	if err := s.putFiles(ctx, blobs); err != nil {
		return ImportOutput{}, err
	}
	if err := s.d.Archive.ImportRows(ctx, owner, tables); err != nil {
		return ImportOutput{}, err
	}
	return ImportOutput{Artifacts: len(rowsOf(tables, "threads")), Files: len(rowsOf(tables, "files"))}, nil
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
func readTables(zr *zip.Reader) ([]Table, error) {
	var out []Table
	left := &budget{bytes: maxTableBytes, rows: maxRows, fields: maxFields}
	for _, f := range zr.File {
		name, ok := strings.CutPrefix(f.Name, tablesDir)
		if !ok || !strings.HasSuffix(name, ".jsonl") || strings.Contains(name, "/") {
			continue
		}
		rows, err := readRows(f, left)
		if err != nil {
			return nil, err
		}
		out = append(out, Table{Name: strings.TrimSuffix(name, ".jsonl"), Rows: rows})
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

// fileEntries are the files/<sha256> entries with a well-formed name.
func fileEntries(zr *zip.Reader) map[string]*zip.File {
	out := map[string]*zip.File{}
	for _, f := range zr.File {
		dir, sha := path.Split(f.Name)
		if dir == filesDir && media.ValidSHA256(sha) {
			out[sha] = f
		}
	}
	return out
}

// keepFilesWithBytes drops file rows whose bytes the export lacks: owning a
// file means bringing it, never just naming its hash.
func keepFilesWithBytes(tables []Table, blobs map[string]*zip.File) []Table {
	for i := range tables {
		if tables[i].Name != "files" {
			continue
		}
		kept := tables[i].Rows[:0]
		for _, r := range tables[i].Rows {
			if sha, _ := r["sha256"].(string); blobs[sha] != nil {
				kept = append(kept, r)
			}
		}
		tables[i].Rows = kept
	}
	return tables
}

// sizeFromBytes sets each file row's size to its bytes in the export, so the
// quota counts what is stored, not what a row claims, and keeps only the
// entries a row names: nothing else is written.
func sizeFromBytes(tables []Table, blobs map[string]*zip.File) map[string]*zip.File {
	used := map[string]*zip.File{}
	for _, r := range rowsOf(tables, "files") {
		sha, _ := r["sha256"].(string)
		f := blobs[sha]
		r["size"] = json.Number(strconv.FormatUint(f.UncompressedSize64, 10))
		used[sha] = f
	}
	return used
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
	for _, r := range rowsOf(tables, "files") {
		if n, ok := r["size"].(json.Number); ok {
			v, _ := n.Int64()
			bytes += v
		}
	}
	if err := s.AllowBytes(ctx, owner, bytes); err != nil {
		return err
	}
	return s.allowArtifacts(ctx, owner, int64(len(rowsOf(tables, "threads"))))
}

// putFiles stores each file's bytes; storage checks they match the hash.
func (s *Service) putFiles(ctx context.Context, blobs map[string]*zip.File) error {
	for sha, f := range blobs {
		if f.UncompressedSize64 > uint64(media.MaxVideoBytes) {
			return kernel.Invalid("file %s in the export is too large", sha)
		}
		rc, err := f.Open()
		if err != nil {
			return kernel.Invalid("the export is damaged: %s", f.Name)
		}
		err = s.d.Blobs.WriteBlob(ctx, sha, int64(f.UncompressedSize64), rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
