package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// manifestSize is the size of the manifest in the archive at file.
func manifestSize(t *testing.T, file string) int64 {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	for tr := tar.NewReader(gz); ; {
		h, err := tr.Next()
		if err != nil {
			t.Fatal(err)
		}
		if h.Name == manifestPath {
			return h.Size
		}
	}
}

// A backup whose manifest a restore would refuse fails and leaves nothing
// behind; one byte more room and it succeeds and restores.
func TestBackupSucceedsOnlyWhenItsManifestCanBeRead(t *testing.T) {
	ctx := context.Background()
	target, _, _, _, _ := blobTarget(t)
	dir := t.TempDir()
	first := filepath.Join(dir, "first.tar.gz")
	if _, err := Create(ctx, target, first, "0.9.0"); err != nil {
		t.Fatal(err)
	}
	// The time in the manifest drops trailing zeros, so its size can differ
	// by a few bytes from one backup to the next: test around this archive.
	size := manifestSize(t, first)
	if err := verify(ctx, first, limits{manifest: size}); err != nil {
		t.Fatalf("exactly at the limit: %v", err)
	}
	if err := verify(ctx, first, limits{manifest: size - 1}); err == nil {
		t.Fatal("one byte over the limit must fail")
	}
	out := filepath.Join(dir, "second.tar.gz")
	if _, err := create(ctx, target, out, "0.9.0", limits{manifest: size / 2}, nil); err == nil || !strings.Contains(err.Error(), "can't be read back") {
		t.Fatalf("a backup that can't be restored must not succeed: %v", err)
	}
	if left, _ := filepath.Glob(out + "*"); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
	if _, err := create(ctx, target, out, "0.9.0", limits{manifest: size + 16}, nil); err != nil {
		t.Fatal(err)
	}
}

// An archive with a file under a name a restore refuses is not a backup.
func TestBackupFailsOnAFileARestoreWouldRefuse(t *testing.T) {
	target, sha, blob, _, _ := blobTarget(t)
	odd := filepath.Join(target.BlobDir, "sha256", sha[:3], sha[3:])
	if err := os.Mkdir(filepath.Dir(odd), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(blob, odd); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(context.Background(), target, filepath.Join(t.TempDir(), "b.tar.gz"), "0.9.0"); err == nil {
		t.Fatal("a backup no restore accepts must not succeed")
	}
}

// The room for the manifest grows with the files before it, so an archive
// with any number of files is read, whatever the fixed part is.
func TestManifestRoomGrowsWithTheFiles(t *testing.T) {
	const n = 400
	files := map[string]string{}
	for i := range n {
		body := strconv.Itoa(i)
		sum := sha256.Sum256([]byte(body))
		sha := hex.EncodeToString(sum[:])
		files[sha[:2]+"/"+sha[2:]] = body
	}
	out := writeTestArchive(t, files)
	size := manifestSize(t, out)
	fixed := limits{manifest: 4 << 10} // what a bound that doesn't grow does
	if _, err := extract(context.Background(), out, t.TempDir(), fixed); err == nil {
		t.Fatalf("a manifest of %d bytes fits in %d", size, fixed.manifest)
	}
	m, err := extract(context.Background(), out, t.TempDir(), limits{manifest: 4 << 10, perEntry: defaultLimits.perEntry})
	if err != nil || m.Files != n {
		t.Fatalf("%d files: %v", m.Files, err)
	}
	longest, err := json.MarshalIndent(Manifest{Entries: []Entry{{Path: databaseDir + strings.Repeat("t", 63) + ".copy", Size: 1<<63 - 1,
		SHA256: strings.Repeat("a", 64)}}}, "", "  ")
	if err != nil || int64(len(longest)) > defaultLimits.perEntry {
		t.Fatalf("the longest entry takes %d bytes: %v", len(longest), err)
	}
}

// A manifest far larger than its files can need is refused before it is read
// into memory.
func TestRestoreRefusesAManifestLargerThanItsFilesNeed(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	size := defaultLimits.manifest + 1
	if err := tw.WriteHeader(&tar.Header{Name: manifestPath, Mode: 0o600, Size: size}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.CopyN(tw, spaces{}, size); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "b.tar.gz")
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := extract(context.Background(), p, t.TempDir(), defaultLimits); err == nil || !strings.Contains(err.Error(), "more than the") {
		t.Fatalf("%v", err)
	}
}

// An archive cut off in its last bytes, after everything in it was read, is
// not whole: neither the backup nor the restore takes it.
func TestAnArchiveWithoutItsEndIsRefused(t *testing.T) {
	out := writeTestArchive(t, map[string]string{helloSum[:2] + "/" + helloSum[2:]: "hello"})
	whole, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, cut := range []int{1, 8} {
		if err := os.WriteFile(out, whole[:len(whole)-cut], 0o600); err != nil { //nolint:gosec // a test file in a temp folder
			t.Fatal(err)
		}
		if err := verify(context.Background(), out, defaultLimits); err == nil {
			t.Errorf("without its last %d bytes: read back as whole", cut)
		}
		if _, err := extract(context.Background(), out, t.TempDir(), defaultLimits); err == nil {
			t.Errorf("without its last %d bytes: restored", cut)
		}
	}
}

// A backup that is stopped, while it copies or while it reads back, leaves no
// file and no work folder, and its name can be used again.
func TestAStoppedBackupLeavesNothing(t *testing.T) {
	target, _, _, _, _ := blobTarget(t)
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	ctx, stop := context.WithCancel(context.Background())
	if _, err := create(ctx, target, out, "0.9.0", defaultLimits, stop); !errors.Is(err, context.Canceled) {
		t.Fatalf("a stopped backup must fail: %v", err)
	}
	left, _ := filepath.Glob(out + "*")
	work, _ := filepath.Glob(filepath.Join(target.WorkDir, ".cadenza-backup-*"))
	if len(left)+len(work) != 0 {
		t.Fatalf("left behind: %v %v", left, work)
	}
	if _, err := Create(context.Background(), target, out, "0.9.0"); err != nil {
		t.Fatal(err)
	}
	if err := verify(ctx, out, defaultLimits); !errors.Is(err, context.Canceled) {
		t.Fatalf("reading back must stop too: %v", err)
	}
}

// What a killed backup left is named, with what to do about it.
func TestALeftoverOfAKilledBackupIsExplained(t *testing.T) {
	target, _, _, _, _ := blobTarget(t)
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	if err := os.WriteFile(out+".partial", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(context.Background(), target, out, "0.9.0"); err == nil || !strings.Contains(err.Error(), "delete that file") {
		t.Fatalf("%v", err)
	}
	if _, err := os.Stat(out + ".partial"); err != nil {
		t.Fatalf("another backup may be writing it: %v", err)
	}
}

type spaces struct{}

func (spaces) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}
	return len(p), nil
}
