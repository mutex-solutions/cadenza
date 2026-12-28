package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type tarFile struct{ name, body string }

// archiveOf writes a backup with these files in this order and a manifest that
// matches them, whatever their names are.
func archiveOf(t *testing.T, files ...tarFile) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	m := Manifest{Format: Format, Engine: "sqlite", Storage: StorageDisk}
	put := func(name string, body []byte) {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range files {
		put(f.name, []byte(f.body))
		sum := sha256.Sum256([]byte(f.body))
		m.Entries = append(m.Entries, Entry{Path: f.name, Size: int64(len(f.body)), SHA256: hex.EncodeToString(sum[:])})
		if strings.HasPrefix(f.name, filesDir) {
			m.Files++
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	put(manifestPath, b)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return writeBytes(t, buf.Bytes())
}

func writeBytes(t *testing.T, b []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "b.tar.gz")
	if err := os.WriteFile(p, b, 0o600); err != nil { //nolint:gosec // a test file in a temp folder
		t.Fatal(err)
	}
	return p
}

// A file is unpacked only when its name is the place the server keeps a file
// with that hash; nothing else under files/ reaches the disk.
func TestRestoreTakesOnlyTheNamesTheServerGivesFiles(t *testing.T) {
	place := helloSum[:2] + "/" + helloSum[2:]
	db := tarFile{sqliteFile, "db"}
	if _, err := extract(context.Background(), archiveOf(t, db, tarFile{"files/sha256/" + place, "hello"}), t.TempDir(), defaultLimits); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"files/sha256", "files/SHA256/" + place, "files/Sha256/" + place, "files/sha256/" + strings.ToUpper(place),
		"files/sha256/" + place + "/x", "files/other", "files/.. /.. /x"} {
		work := t.TempDir()
		_, err := extract(context.Background(), archiveOf(t, db, tarFile{name, "hello"}), work, defaultLimits)
		if err == nil || !strings.Contains(err.Error(), "does not hold the file its name says") {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := os.Lstat(filepath.Join(work, "files")); err == nil {
			t.Errorf("%s: something was unpacked", name)
		}
	}
}

// No server has thousands of tables, so an archive with that many database
// files is refused while it is read, before its manifest at the end.
func TestRestoreRefusesMoreDatabaseFilesThanAnyServerHas(t *testing.T) {
	var files []tarFile
	for i := range 5000 {
		files = append(files, tarFile{fmt.Sprintf("%st%d.copy", databaseDir, i), ""})
	}
	work := t.TempDir()
	_, err := extract(context.Background(), archiveOf(t, files...), work, defaultLimits)
	if err == nil || !strings.Contains(err.Error(), "database files") {
		t.Errorf("%v", err)
	}
	if left, _ := os.ReadDir(filepath.Join(work, "database")); len(left) > 1000 {
		t.Errorf("%d files were unpacked", len(left))
	}
}

// Some programs pad the end of an archive; more than that after its end is
// refused without unpacking it all.
func TestRestoreReadsLittleAfterTheEndOfTheArchive(t *testing.T) {
	whole, err := os.ReadFile(archiveOf(t, tarFile{sqliteFile, "db"}))
	if err != nil {
		t.Fatal(err)
	}
	with := func(n int) string {
		var more bytes.Buffer
		gz := gzip.NewWriter(&more)
		if _, err := gz.Write(make([]byte, n)); err != nil {
			t.Fatal(err)
		}
		if err := gz.Close(); err != nil {
			t.Fatal(err)
		}
		return writeBytes(t, append(bytes.Clone(whole), more.Bytes()...))
	}
	if err := verify(context.Background(), with(10<<10), defaultLimits); err != nil {
		t.Errorf("padding: %v", err)
	}
	if err := verify(context.Background(), with(8<<20), defaultLimits); err == nil || !strings.Contains(err.Error(), "after its end") {
		t.Errorf("8 MB after the end: %v", err)
	}
}

// sparseEntry is a tar entry that takes no room in the archive and says it
// unpacks to size bytes.
func sparseEntry(t *testing.T, name string, size uint64) []byte {
	t.Helper()
	var records string
	for _, r := range []string{fmt.Sprintf("GNU.sparse.size=%d", size), "GNU.sparse.numblocks=1", "GNU.sparse.map=0,0"} {
		n := len(r) + 2 // the space and the newline
		for n != len(r)+2+len(fmt.Sprint(n)) {
			n = len(r) + 2 + len(fmt.Sprint(n))
		}
		records += fmt.Sprintf("%d %s\n", n, r)
	}
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	if err := tw.WriteHeader(&tar.Header{Name: "pax", Mode: 0o600, Size: int64(len(records))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(records)); err != nil {
		t.Fatal(err)
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600}); err != nil {
		t.Fatal(err)
	}
	b := out.Bytes()
	b[156] = tar.TypeXHeader
	copy(b[148:156], "        ")
	sum := 0
	for _, c := range b[:512] {
		sum += int(c)
	}
	copy(b[148:156], fmt.Sprintf("%06o\x00 ", sum))
	return b
}

// Sizes that add up to more than a number holds are not taken for a small
// backup.
func TestRestoreSpaceCountsSizesThatOverflow(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	for i, size := range []uint64{1<<63 - 1, 1<<63 - 1, 2} {
		if _, err := gz.Write(sparseEntry(t, fmt.Sprintf("files/%d", i), size)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := gz.Write(make([]byte, 1024)); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	total, database, err := measure(writeBytes(t, buf.Bytes()))
	if err == nil {
		t.Errorf("measured %d bytes, %d of them the database", total, database)
	} else if !strings.Contains(err.Error(), "more than") {
		t.Errorf("refused for another reason: %v", err)
	}
	if err := checkSpace(1<<63-1, 1<<63-1, 1<<62, nil); err == nil {
		t.Error("more than is free must fail")
	}
}

// A database file lies directly in database/, as every backup writes it; one
// in a folder below is refused before a folder is made for it.
func TestRestoreTakesDatabaseFilesOnlyAtTheTopOfTheirFolder(t *testing.T) {
	if _, err := extract(context.Background(), archiveOf(t, tarFile{databaseDir + "posts.copy", "rows"}), t.TempDir(), defaultLimits); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{databaseDir + "a/posts.copy", databaseDir + strings.Repeat("a/", 200) + sqliteName} {
		work := t.TempDir()
		_, err := extract(context.Background(), archiveOf(t, tarFile{name, "rows"}), work, defaultLimits)
		if err == nil || !strings.Contains(err.Error(), "unexpected entry") {
			t.Errorf("%.30s: %v", name, err)
		}
		if _, err := os.Lstat(filepath.Join(work, "database")); err == nil {
			t.Errorf("%.30s: something was unpacked", name)
		}
	}
}
