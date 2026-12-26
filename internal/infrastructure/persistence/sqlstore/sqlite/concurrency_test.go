package sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

func openFile(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	migrated.File(t, path)
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

// Many concurrent transactions on a file all commit: writers queue in Go
// instead of failing with "database is locked", and none is lost.
func TestConcurrentTransactionsAllCommit(t *testing.T) {
	s, _ := openFile(t)
	ctx := context.Background()
	const writers, each = 16, 20
	var wg sync.WaitGroup
	for w := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range each {
				err := s.Account().InTx(ctx, func(r account.Repo) error {
					return r.SetSetting(ctx, fmt.Sprintf("k%d-%d", w, i), "v")
				})
				if err == nil {
					continue
				}
				t.Error(err)
				return
			}
		}()
	}
	wg.Wait()
	var n int
	if err := s.p.Read.QueryRowContext(ctx, `SELECT COUNT(*) FROM settings`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != writers*each {
		t.Fatalf("%d settings saved, want %d", n, writers*each)
	}
}

// A write transaction in progress does not hold up reads.
func TestReadsDoNotWaitForTheWriter(t *testing.T) {
	s, _ := openFile(t)
	ctx := context.Background()
	if err := s.Settings().SetSetting(ctx, "k", "before"); err != nil {
		t.Fatal(err)
	}
	inTx, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- s.Account().InTx(ctx, func(r account.Repo) error {
			if err := r.SetSetting(ctx, "k", "during"); err != nil {
				return err
			}
			close(inTx)
			<-release
			return nil
		})
	}()
	<-inTx
	// The writer holds the only write connection; the read still answers,
	// from the last commit.
	v, err := s.Settings().GetSetting(ctx, "k")
	close(release)
	if err != nil || v != "before" {
		t.Fatalf("read during a write: %q, %v", v, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if v, err := s.Settings().GetSetting(ctx, "k"); err != nil || v != "during" {
		t.Fatalf("read after the commit: %q, %v", v, err)
	}
}

// Readers cannot write, even by mistake.
func TestReadersAreQueryOnly(t *testing.T) {
	s, _ := openFile(t)
	if _, err := s.p.Read.ExecContext(context.Background(), `INSERT INTO settings (key, value) VALUES ('k', 'v')`); err == nil {
		t.Fatal("a reader connection wrote to the database")
	}
}
