package postgres

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

const lockOwner = kernel.OwnerID("o_1")

// An export is of one moment, while other connections write.
func TestExportSnapshot(t *testing.T) {
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	var last *Store // both stores of the test are in one database, in turn
	storetest.ExportSnapshot(t, func(t *testing.T) storetest.Store {
		if last != nil {
			must(t, last.Close())
		}
		reset(t, url)
		last = openForTest(t, url)
		return last
	})
}

// deletedWithFile is a store with a deleted artifact that is the last to use
// a file.
func deletedWithFile(t *testing.T) (s *Store, sha string) {
	t.Helper()
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	s, sha = openForTest(t, url), strings.Repeat("a", 64)
	ctx := context.Background()
	must(t, s.Files().SaveFile(ctx, &files.Record{Owner: lockOwner, SHA256: sha, Size: 3, Type: media.TypePNG, Name: "a.png", CreatedAt: time.UnixMilli(1)}))
	for _, q := range []string{
		`INSERT INTO artifact_files (owner_id, sha256, thread_id) VALUES ('o_1', '` + sha + `', 't_gone')`,
		`INSERT INTO deleted_artifacts (owner_id, artifact_id, kind, deleted_at) VALUES ('o_1', 't_gone', 'upload', 1)`,
	} {
		if _, err := s.p.Write.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	return s, sha
}

func purge(ctx context.Context, s *Store) (gone []string, err error) {
	err = s.Library().InTx(ctx, func(r library.Repo) error {
		gone, err = r.PurgeArtifact(ctx, lockOwner, "t_gone", library.ContentFiles{})
		return err
	})
	return gone, err
}

// A purge that meets a use not committed yet is put off at once, changing
// nothing; two uses of one file don't wait for each other.
func TestPurgeIsPutOffByAUse(t *testing.T) {
	s, sha := deletedWithFile(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	keep := func(r library.Repo) {
		if missing, err := r.KeepFiles(ctx, lockOwner, []string{sha}); err != nil || len(missing) != 0 {
			t.Errorf("keep: missing %v, %v", missing, err)
		}
	}
	must(t, s.Library().InTx(ctx, func(r library.Repo) error {
		keep(r)
		must(t, s.Library().InTx(ctx, func(other library.Repo) error { keep(other); return nil }))
		if _, err := purge(ctx, s); !kernel.Is(err, kernel.KindConflict) {
			t.Errorf("a purge during a use: %v, want a conflict", err)
		}
		return nil
	}))
	if gone, err := purge(ctx, s); err != nil || len(gone) != 1 {
		t.Fatalf("the next purge forgets %v, %v", gone, err)
	}
}

// A use that comes while a purge forgets the file waits for it, then finds
// the file gone.
func TestUseWaitsForAPurge(t *testing.T) {
	s, sha := deletedWithFile(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	type result struct {
		missing []string
		err     error
	}
	kept := make(chan result, 1)
	must(t, s.Library().InTx(ctx, func(r library.Repo) error {
		gone, err := r.PurgeArtifact(ctx, lockOwner, "t_gone", library.ContentFiles{})
		if err != nil || len(gone) != 1 {
			t.Errorf("purge: %v, %v", gone, err)
		}
		go func() {
			var res result
			res.err = s.Library().InTx(ctx, func(r library.Repo) error {
				var err error
				res.missing, err = r.KeepFiles(ctx, lockOwner, []string{sha})
				return err
			})
			kept <- res
		}()
		waitForLockWait(ctx, t, s)
		return nil
	}))
	if res := <-kept; res.err != nil || len(res.missing) != 1 {
		t.Fatalf("after the purge: missing %v, %v; want the file missing", res.missing, res.err)
	}
}

// An import that brings a file the account already has keeps it from a purge
// before the import is committed.
func TestPurgeIsPutOffByAnImport(t *testing.T) {
	s, sha := deletedWithFile(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := s.p.Write.BeginTx(ctx, nil)
	must(t, err)
	defer func() { _ = tx.Rollback() }()
	must(t, sqlstore.ImportRows(ctx, tx, dialect, lockOwner, []account.Table{{Name: "files", Rows: []account.Row{
		{"owner_id": "o_x", "sha256": sha, "size": json.Number("3"), "type": "image/png", "name": "b.png", "created_at": json.Number("1")}}}}, 1))
	if _, err := purge(ctx, s); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a purge during an import: %v, want a conflict", err)
	}
	must(t, tx.Commit())
}

func openEmpty(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("CADENZA_TEST_POSTGRES")
	if url == "" {
		t.Skip("CADENZA_TEST_POSTGRES not set")
	}
	reset(t, url)
	return openForTest(t, url)
}

// An artifact that can't be purged doesn't keep the others.
func TestPurgePastABadOne(t *testing.T) {
	s := openEmpty(t)
	storetest.PurgePastABadOne(t, s, func(id string) error {
		_, err := s.p.Write.ExecContext(context.Background(), `UPDATE deleted_artifacts SET snapshot = '{' WHERE artifact_id = $1`, id)
		return err
	})
}

// A copy removed inside an update's transaction stays removed.
func TestRemoveDuringUpdate(t *testing.T) { storetest.RemoveDuringUpdate(t, openEmpty(t)) }

// A reply with a photo and the deletion of its account don't deadlock.
func TestReplyDuringAccountDeletion(t *testing.T) {
	s := openEmpty(t)
	storetest.ReplyDuringAccountDeletion(t, s, func() { waitForLockWait(context.Background(), t, s) })
}

// Sending a copy and the deletion of the sender's account don't deadlock.
func TestSendDuringAccountDeletion(t *testing.T) {
	s := openEmpty(t)
	storetest.SendDuringAccountDeletion(t, s, func(ctx context.Context, del account.Deletion) error {
		_, err := deleteOnce(ctx, s, del)
		return err
	}, func() { waitForLockWait(context.Background(), t, s) })
}

// So don't a copy that makes its sender's handle live and that deletion.
func TestReceiveDuringAccountDeletion(t *testing.T) {
	s := openEmpty(t)
	storetest.ReceiveDuringAccountDeletion(t, s, func(ctx context.Context, del account.Deletion) error {
		_, err := deleteOnce(ctx, s, del)
		return err
	}, func() { waitForLockWait(context.Background(), t, s) })
}

// A machine paired while its account is being deleted goes too.
func TestPairDuringAccountDeletion(t *testing.T) {
	s := openEmpty(t)
	storetest.PairDuringAccountDeletion(t, s, func(ctx context.Context, del account.Deletion) error {
		_, err := deleteOnce(ctx, s, del)
		return err
	}, func() { waitForLockWait(context.Background(), t, s) })
}

// So does a key another server publishes with.
func TestHostKeyDuringAccountDeletion(t *testing.T) {
	s := openEmpty(t)
	storetest.HostKeyDuringAccountDeletion(t, s, func(ctx context.Context, del account.Deletion) error {
		_, err := deleteOnce(ctx, s, del)
		return err
	}, func() { waitForLockWait(context.Background(), t, s) })
}

// A file added while its account is being deleted goes too.
func TestFileDuringAccountDeletion(t *testing.T) {
	ctx, s := context.Background(), openEmpty(t)
	storetest.FileDuringAccountDeletion(t, s, func() func() {
		tx, err := s.p.Write.BeginTx(ctx, nil)
		must(t, err)
		_, err = tx.ExecContext(ctx, `SELECT 1 FROM attachments FOR UPDATE`)
		must(t, err)
		return func() { must(t, tx.Rollback()) }
	}, func() { waitForLockWait(ctx, t, s) })
}

// deleteOnce is DeleteAccount without its second try after a deadlock.
func deleteOnce(ctx context.Context, s *Store, del account.Deletion) ([]string, error) {
	return s.Archive().(interface {
		DeleteAccountOnce(context.Context, account.Deletion) ([]string, error)
	}).DeleteAccountOnce(ctx, del)
}
