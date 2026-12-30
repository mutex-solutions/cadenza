package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/blob/diskblob"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// blobTarget makes a SQLite target with one referenced blob and an optional
// unreferenced blob, returning the two hashes and the blob paths.
func blobTarget(t *testing.T) (Target, string, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	db := filepath.Join(dir, "cadenza.db")
	migrated.File(t, db)
	st, err := sqlite.Open(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	blobDir := filepath.Join(dir, "blobs")
	write := func(body string) (string, string) {
		sum := sha256.Sum256([]byte(body))
		sha := hex.EncodeToString(sum[:])
		p := filepath.Join(blobDir, "sha256", sha[:2], sha[2:])
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return sha, p
	}
	refSHA, refPath := write("referenced bytes")
	if err := st.Files().SaveFile(context.Background(), &files.Record{Owner: "o_1", SHA256: refSHA, Size: 16,
		Type: media.TypeOctetStream, Name: "a.bin", CreatedAt: time.Unix(0, 0).UTC()}); err != nil {
		t.Fatal(err)
	}
	otherSHA, otherPath := write("unreferenced bytes")
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	return Target{Database: "sqlite:" + db, BlobDir: blobDir, WorkDir: dir}, refSHA, refPath, otherSHA, otherPath
}

// A referenced blob that disappears after the database snapshot (as
// retention's DropUnused deletes one) fails the backup loudly.
func TestBackupFailsIfAReferencedFileDisappearsDuringBackup(t *testing.T) {
	target, sha, blob, _, _ := blobTarget(t)
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	_, err := create(context.Background(), target, out, "0.9.0", defaultLimits, func() {
		if err := os.Remove(blob); err != nil {
			t.Fatal(err)
		}
	})
	if err == nil || !strings.Contains(err.Error(), "incomplete") || !strings.Contains(err.Error(), sha) ||
		!strings.Contains(err.Error(), "run it again") {
		t.Fatalf("a backup missing a referenced file must fail: %v", err)
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Fatal("an incomplete backup must not be left behind")
	}
}

// A deletion sweep running after the database snapshot removes a file the
// snapshot references (files row and blob), exactly as retention does; the
// backup must fail loudly rather than omit it.
func TestBackupFailsWhenRetentionDeletesAReferencedFileDuringBackup(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db := filepath.Join(dir, "cadenza.db")
	migrated.File(t, db)
	st, err := sqlite.Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	blobDir := filepath.Join(dir, "blobs")
	clock := kernel.NewFakeClock(time.Now())
	blobs, err := diskblob.New(diskblob.Config{Dir: blobDir, BaseURL: "http://example.test", Secret: []byte(strings.Repeat("k", 32)), Clock: clock})
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("retention deletes this")
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	if err := blobs.WriteBlob(ctx, sha, int64(len(data)), strings.NewReader(string(data))); err != nil {
		t.Fatal(err)
	}
	owner := kernel.OwnerID("o_1")
	testkit.AddAccounts(t, st, owner)
	ref := media.FileRef{SHA256: sha, Size: int64(len(data)), Type: media.TypeOctetStream, Name: "a.bin"}
	if err := st.Files().SaveFile(ctx, &files.Record{Owner: owner, SHA256: sha, Size: ref.Size, Type: ref.Type, Name: ref.Name, CreatedAt: clock.Now()}); err != nil {
		t.Fatal(err)
	}
	fs := files.NewService(st.Files(), blobs, clock)
	lib := library.NewService(library.Deps{Store: st.Library(), Files: fs, Clock: clock, Publisher: eventlog.NewBus(0), BaseURL: "http://example.test"})
	out, err := lib.Upload(ctx, owner, library.UploadArtifactInput{Title: "Data", Files: []media.FileRef{ref}})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Delete(ctx, owner, out.ArtifactID); err != nil {
		t.Fatal(err)
	}
	target := Target{Database: "sqlite:" + db, BlobDir: blobDir, WorkDir: dir}
	backupPath := filepath.Join(t.TempDir(), "b.tar.gz")
	_, err = create(ctx, target, backupPath, "0.9.0", defaultLimits, func() {
		clock.Advance(library.DeleteGrace + time.Hour)
		if _, err := lib.Sweep(ctx); err != nil {
			t.Fatal(err)
		}
	})
	if err == nil || !strings.Contains(err.Error(), "incomplete") || !strings.Contains(err.Error(), sha) {
		t.Fatalf("a backup after retention deleted a referenced file must fail: %v", err)
	}
}

// A stored file whose bytes no longer hash to its name is corrupt and fails
// the backup instead of being archived under the wrong name.
func TestBackupFailsWhenAStoredFileDoesNotMatchItsHash(t *testing.T) {
	target, sha, blob, _, _ := blobTarget(t)
	if err := os.WriteFile(blob, []byte("corrupt bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	_, err := Create(context.Background(), target, out, "0.9.0")
	if err == nil || !strings.Contains(err.Error(), "does not match its hash") || !strings.Contains(err.Error(), sha) {
		t.Fatalf("a corrupt stored file must fail the backup: %v", err)
	}
}

// The incomplete error lists every missing hash and advice for both a race
// and a permanently missing file.
func TestBackupMissingErrorListsHashesAndBothCases(t *testing.T) {
	target, sha, blob, _, _ := blobTarget(t)
	if err := os.Remove(blob); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	_, err := Create(context.Background(), target, out, "0.9.0")
	if err == nil || !strings.Contains(err.Error(), sha) || !strings.Contains(err.Error(), "run it again") ||
		!strings.Contains(err.Error(), "restore them") {
		t.Fatalf("missing file error: %v", err)
	}
}

// A backup survives an unreferenced blob disappearing while it runs, and
// still includes every referenced file.
func TestBackupIgnoresAnUnreferencedFileDisappearing(t *testing.T) {
	target, sha, _, _, other := blobTarget(t)
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	m, err := create(context.Background(), target, out, "0.9.0", defaultLimits, func() {
		if err := os.Remove(other); err != nil {
			t.Fatal(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.Files != 1 {
		t.Fatalf("manifest files = %d, want the one referenced file", m.Files)
	}
	found := false
	for _, e := range m.Entries {
		if e.Path == filesDir+"sha256/"+sha[:2]+"/"+sha[2:] {
			found = true
		}
	}
	if !found {
		t.Fatalf("the referenced file %s is not in the backup: %+v", sha, m.Entries)
	}
}
