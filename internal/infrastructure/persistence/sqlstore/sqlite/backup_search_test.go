package sqlite

import (
	"context"
	"database/sql"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A copy whose search index disagrees with its threads is damaged: restore
// refuses it rather than bring back a library that searches wrong.
func TestRestoreChecksTheSearchIndex(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	migrated.File(t, path)
	st, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	th := library.NewThread(library.Actor{Owner: "o", SessionID: "s", MachineID: "m"}, "Fix checkout", time.Now())
	if err := st.Library().CreateThread(ctx, th); err != nil {
		t.Fatal(err)
	}
	if err := st.SearchFill().CatchUp(ctx, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	cp := filepath.Join(t.TempDir(), "copy.sqlite")
	v, _, err := Snapshot(ctx, path, cp)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checkCopy(ctx, cp); err != nil {
		t.Fatalf("a whole copy must pass: %v", err)
	}
	// The index forgets the thread's words, as a crash mid-write or a hand
	// edit could leave it.
	db, err := sql.Open("sqlite", cp)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`DELETE FROM threads_search WHERE rowid = 1`)
	if cerr := db.Close(); err != nil || cerr != nil {
		t.Fatal(err, cerr)
	}
	_, err = Restore(ctx, cp, filepath.Join(t.TempDir(), "x.db"), v, false, nil)
	if err == nil || !strings.Contains(err.Error(), "search index") {
		t.Fatalf("a copy with a broken search index must fail: %v", err)
	}
}

// The same for the words of the content: a copy whose index has only an
// artifact's title is refused.
func TestRestoreChecksTheContentIndex(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "cadenza.db")
	st, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	th := library.NewThread(library.Actor{Owner: "o", SessionID: "s", MachineID: "m"}, "Fix checkout", time.Now())
	if err := st.Library().CreateThread(ctx, th); err != nil {
		t.Fatal(err)
	}
	if err := st.Library().CreatePost(ctx, &library.Post{ID: "p_1", Owner: "o", ThreadID: th.ID, Seq: 1, SessionID: "s", RetryID: "r",
		Summary: "harbour lighthouse", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	// A copy made before the row is written is whole too: the mark says so.
	if _, _, err := Snapshot(ctx, path, filepath.Join(t.TempDir(), "waiting.sqlite")); err != nil {
		t.Fatalf("a copy whose index is late: %v", err)
	}
	if err := st.SearchFill().CatchUp(ctx, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	cp := filepath.Join(t.TempDir(), "copy.sqlite")
	v, _, err := Snapshot(ctx, path, cp)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checkCopy(ctx, cp); err != nil {
		t.Fatalf("a whole copy must pass: %v", err)
	}
	db, err := sql.Open("sqlite", cp)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`DELETE FROM threads_search;
INSERT INTO threads_search (rowid, words) SELECT search_key, title_words FROM threads`)
	if cerr := db.Close(); err != nil || cerr != nil {
		t.Fatal(err, cerr)
	}
	_, err = Restore(ctx, cp, filepath.Join(t.TempDir(), "x.db"), v, false, nil)
	if err == nil || !strings.Contains(err.Error(), "search index disagrees with its artifacts") {
		t.Fatalf("a copy with a broken content index must fail: %v", err)
	}
}
