package storetest

// SQLite writes an artifact's row of the word index a moment after its text
// (sqlstore/searchwaiting.go). Every search test runs before that; here they
// run after it too, and a search is the same on both sides.

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// SearchWritten runs the search cases with every row written before each search.
func SearchWritten(t *testing.T, open func(t *testing.T) Store) {
	Search(t, func(t *testing.T) Store { return written{open(t), &sync.Mutex{}} })
}

type written struct {
	Store
	one *sync.Mutex // CatchUp is for one caller at a time
}

func (w written) Library() library.Store { return writtenLibrary{w.Store.Library(), w} }

func (w written) catchUp(ctx context.Context) error {
	w.one.Lock()
	defer w.one.Unlock()
	return w.SearchFill().CatchUp(ctx, slog.New(slog.DiscardHandler))
}

type writtenLibrary struct {
	library.Store
	w written
}

func (l writtenLibrary) LibraryPage(ctx context.Context, o kernel.OwnerID, q library.PageQuery) ([]library.PageRow, error) {
	if err := l.w.catchUp(ctx); err != nil {
		return nil, err
	}
	return l.Store.LibraryPage(ctx, o, q)
}

func (l writtenLibrary) LibraryCounts(ctx context.Context, o kernel.OwnerID, f library.Filter) ([]library.CountRow, error) {
	if err := l.w.catchUp(ctx); err != nil {
		return nil, err
	}
	return l.Store.LibraryCounts(ctx, o, f)
}

// waitingMarks counts the artifacts whose row is still to be written.
func waitingMarks(t *testing.T, x sqlstore.Querier) int {
	t.Helper()
	rows, err := x.QueryContext(ctx, `SELECT count(*) FROM search_read WHERE thread_id LIKE 'waiting:%'`)
	must(t, err)
	defer rows.Close()
	var n int
	for rows.Next() {
		must(t, rows.Scan(&n))
	}
	must(t, rows.Err())
	return n
}

// SearchWaits changes an artifact whose row is written: until the row is
// written again a search finds the new text and not the old, and the same
// afterwards. again closes the store and opens it as a restart does. It runs
// inside synctest.Test, where time passes only while all is quiet.
func SearchWaits(t *testing.T, s Store, again func() (Store, sqlstore.Querier)) {
	c := newContent(t, s, owner, "Plan")
	c.version("harbour", `{"body": "会议室"}`)
	c.reply(librarydomain.ReplyNote, "", "pilot")
	other := newContent(t, s, owner, "Other")
	other.version("quay", `{}`)
	catchUp(t, s)
	must(t, s.Library().InTx(ctx, func(r library.Repo) error {
		return r.CreatePost(ctx, &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: c.th.ID, Seq: 9, SessionID: c.th.SessionID,
			RetryID: kernel.NewID("retry"), Summary: "lighthouse 北京站", CreatedAt: t0})
	}))
	check := func(when string) {
		t.Helper()
		t.Log(when)
		for q, want := range map[string]map[string][]string{
			"harbour": {}, "会议": {}, "会议室": {}, "harbour pilot": {}, "quay pilot": {}, "京北": {},
			"lighthouse": {"Plan": {librarydomain.FoundText}}, "北京": {"Plan": {librarydomain.FoundText}}, "北京站": {"Plan": {librarydomain.FoundText}},
			"pilot": {"Plan": {librarydomain.FoundAnswer}}, "plan": {"Plan": {}}, "quay": {"Other": {librarydomain.FoundText}},
			"plan lighthouse pilot": {"Plan": {librarydomain.FoundAnswer, librarydomain.FoundText}}, // in the order they were stored
		} {
			wantPlaces(t, s, owner, q, want)
		}
	}
	check("right after the write")
	s, x := again()
	if n := waitingMarks(t, x); n != 1 {
		t.Errorf("after a restart %d artifacts wait, want 1", n)
	}
	check("after a restart")
	run, stop := context.WithCancel(ctx)
	ended := make(chan struct{})
	go func() { defer close(ended); s.SearchFill().Run(run, slog.New(slog.DiscardHandler)) }()
	defer func() { stop(); <-ended }()
	waits := func(when string, want int) {
		t.Helper()
		synctest.Wait()
		if n := waitingMarks(t, x); n != want {
			t.Fatalf("%s %d artifacts wait, want %d", when, n, want)
		}
	}
	time.Sleep(time.Second)
	waits("a second after the start", 0)
	check("when the row is written")
	// A change while the server runs is written without anybody asking.
	must(t, s.Library().InTx(ctx, func(r library.Repo) error {
		return r.CreateReply(ctx, &library.Reply{ID: kernel.NewID("r"), Owner: owner, ThreadID: other.th.ID, SessionID: other.th.SessionID,
			Kind: librarydomain.ReplyNote, Text: "pontoon", Seq: 77, CreatedAt: t0})
	}))
	wantPlaces(t, s, owner, "pontoon", map[string][]string{"Other": {librarydomain.FoundAnswer}})
	waits("right after a write", 1)
	time.Sleep(time.Second)
	waits("a second after a write", 0)
	wantPlaces(t, s, owner, "pontoon", map[string][]string{"Other": {librarydomain.FoundAnswer}})
}
