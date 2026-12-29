package account_test

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// openArchive has rows of text that don't compress, and knows whether it is
// still being read.
type openArchive struct {
	account.Archive
	reading bool
	err     error
}

func (a *openArchive) Export(_ context.Context, _ kernel.OwnerID, row func(string, account.Row) error, _ func(account.Row) error) error {
	a.reading = true
	defer func() { a.reading = false }()
	for range 100 {
		b := make([]byte, 5000)
		_, _ = rand.Read(b)
		if err := row("threads", account.Row{"title": hex.EncodeToString(b)}); err != nil {
			return err
		}
	}
	return a.err
}

// client takes an export and notes whether it had to while the database was read.
type client struct {
	bytes.Buffer
	from  *openArchive
	early bool
	gone  error
}

func (c *client) Write(b []byte) (int, error) {
	c.early = c.early || c.from.reading
	if c.gone != nil {
		return 0, c.gone
	}
	return c.Buffer.Write(b)
}

// However slowly a client reads its export, the database is read and let go
// before: a long read keeps SQLite's log from starting over.
func TestExportWaitsForTheClientOnlyAfterReadingTheDatabase(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	gone, broken := errors.New("the client went away"), errors.New("the database went away")
	for _, tc := range []struct{ gone, broken error }{{}, {gone: gone}, {broken: broken}} {
		from := &openArchive{err: tc.broken}
		to := &client{from: from, gone: tc.gone}
		s := account.NewService(account.Deps{Store: e.Store.Account(), Archive: from, Blobs: e.Blobs, Clock: e.Clock})
		err := s.Export(ctx, owner, to)
		if want := cmp.Or(tc.gone, tc.broken); !errors.Is(err, want) {
			t.Errorf("got %v, want %v", err, want)
		}
		if to.early {
			t.Errorf("%+v: the client was written to while the database was read", tc)
		}
		if err == nil && bytes.Count(zipEntry(t, to.Bytes(), "tables/threads.jsonl"), []byte("\n")) != 100 {
			t.Error("the export lacks rows")
		}
		if left, _ := os.ReadDir(dir); len(left) != 0 {
			t.Errorf("%+v: left behind: %v", tc, left)
		}
	}
}

// A server that can't write temporary files exports as before.
func TestExportWithoutATemporaryFolder(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir()+"/missing")
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	from := &openArchive{}
	to := &client{from: from}
	must(t, account.NewService(account.Deps{Store: e.Store.Account(), Archive: from, Blobs: e.Blobs, Clock: e.Clock}).Export(ctx, owner, to))
	if bytes.Count(zipEntry(t, to.Bytes(), "tables/threads.jsonl"), []byte("\n")) != 100 {
		t.Error("the export lacks rows")
	}
}
