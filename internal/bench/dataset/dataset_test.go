package dataset

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func small() Shape {
	return Shape{Artifacts: 80, Machines: 3, SessionsPerMachine: 2, Received: 20, Seed: 7}
}

func buildMem(t *testing.T, shape Shape) (*sqlite.Store, Manifest) {
	t.Helper()
	st, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	m, err := Build(context.Background(), st, shape)
	if err != nil {
		t.Fatal(err)
	}
	return st, m
}

func TestBuildMakesARealisticLibrary(t *testing.T) {
	t.Parallel()
	st, m := buildMem(t, small())
	checkManifest(t, m)
	// What the services stored is what the manifest says.
	ctx := context.Background()
	owner := ownerOf(t, st)
	rows, err := st.Library().ListThreads(ctx, owner, "", true, 1000)
	if err != nil || len(rows) != 80 {
		t.Fatalf("stored threads %d, %v", len(rows), err)
	}
	statuses := map[string]int{}
	for _, r := range rows {
		statuses[r.Status]++
	}
	if statuses[librarydomain.ThreadArchived] == 0 || statuses[librarydomain.ThreadApproved] == 0 || statuses[librarydomain.ThreadActive] == 0 {
		t.Fatalf("statuses %v", statuses)
	}
	if _, err := st.Files().GetFile(ctx, owner, m.Files[0].SHA256); err != nil {
		t.Fatalf("sampled file not stored: %v", err)
	}
}

// The standard library covers months: a session goes on in the same session
// after weeks without use, and still gets the owner's answers.
func TestALibraryOfManyWeeksBuilds(t *testing.T) {
	t.Parallel()
	st, m := buildMem(t, Shape{Artifacts: 700, Machines: 1, SessionsPerMachine: 2, Seed: 1})
	rows, err := st.Library().ListThreads(context.Background(), ownerOf(t, st), "", true, 1000)
	if err != nil || len(rows) != 700 || m.Counts.Answers == 0 {
		t.Fatalf("%d threads, %d answers, %v", len(rows), m.Counts.Answers, err)
	}
	first, last, sessions := rows[0].CreatedAt, rows[0].CreatedAt, map[string]bool{}
	for _, r := range rows {
		sessions[r.SessionID] = true
		if r.CreatedAt.Before(first) {
			first = r.CreatedAt
		}
		if r.CreatedAt.After(last) {
			last = r.CreatedAt
		}
	}
	if last.Sub(first) < accessdomain.SessionKeyIdleTTL {
		t.Fatalf("the library covers only %s", last.Sub(first))
	}
	if len(sessions) != 2 {
		t.Fatalf("%d sessions made the artifacts, want 2", len(sessions))
	}
}

func checkManifest(t *testing.T, m Manifest) {
	t.Helper()
	c := m.Counts
	if c.Threads != 80 || c.Posts <= c.Threads || c.Questions == 0 || c.Answers == 0 || c.Replies == 0 || c.Files == 0 {
		t.Fatalf("counts %+v", c)
	}
	if len(m.Machines) != 3 || len(m.Sessions) != 6 || len(m.Threads) != 80 || len(m.Files) == 0 || m.Schema == "" {
		t.Fatalf("manifest machines %d sessions %d threads %d files %d", len(m.Machines), len(m.Sessions), len(m.Threads), len(m.Files))
	}
}

func TestTheOwnerReceivesCopies(t *testing.T) {
	t.Parallel()
	st, m := buildMem(t, small())
	if m.Counts.Copies != 22 { // 20 artifacts, two of them sent twice
		t.Fatalf("%d copies", m.Counts.Copies)
	}
	ctx := context.Background()
	owner := ownerOf(t, st)
	rows, err := st.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: library.Filter{Who: librarydomain.WhoShared}, Limit: 100})
	if err != nil || len(rows) != 20 {
		t.Fatalf("the library shows %d received artifacts: %v", len(rows), err)
	}
	// They are spread over the library's life, not all at its end.
	mixed, err := st.Library().LibraryPage(ctx, owner, library.PageQuery{Limit: 25})
	if err != nil {
		t.Fatal(err)
	}
	shared := 0
	for _, r := range mixed {
		if r.SharedSlug != "" {
			shared++
		}
	}
	if shared == 0 || shared > 12 {
		t.Fatalf("%d of the %d newest rows are received", shared, len(mixed))
	}
}

// Received copies change nothing about what the owner's agents made, so
// results from before them stay comparable.
func TestReceivedCopiesLeaveTheRestOfTheLibraryAsItIs(t *testing.T) {
	t.Parallel()
	with := small()
	without := small()
	without.Received = 0
	_, a := buildMem(t, with)
	_, b := buildMem(t, without)
	a.Counts.Copies = 0
	if a.Counts != b.Counts || len(a.Notes) != len(b.Notes) {
		t.Fatalf("with copies %+v, without %+v", a.Counts, b.Counts)
	}
}

func ownerOf(t *testing.T, st *sqlite.Store) kernel.OwnerID {
	t.Helper()
	o, err := st.Access().GetOwner(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return o.ID
}

func TestBuildIsDeterministicForASeed(t *testing.T) {
	t.Parallel()
	_, a := buildMem(t, small())
	_, b := buildMem(t, small())
	if a.Counts != b.Counts || len(a.Notes) != len(b.Notes) {
		t.Fatalf("same seed, different libraries: %+v vs %+v", a.Counts, b.Counts)
	}
	for i := range a.Threads {
		if len(a.Threads[i].Posts) != len(b.Threads[i].Posts) || a.Threads[i].Session != b.Threads[i].Session {
			t.Fatalf("thread %d differs", i)
		}
	}
	other := small()
	other.Seed = 8
	_, c := buildMem(t, other)
	if c.Counts == a.Counts {
		t.Fatal("a different seed gave the same library")
	}
}

func TestScaledKeepsProportions(t *testing.T) {
	s := Standard().Scaled(1000)
	if s.Artifacts != 1000 || s.Machines != 2 || s.SessionsPerMachine != 2 || s.Received != 60 || s.Seed != Standard().Seed {
		t.Fatalf("scaled %+v", s)
	}
	if Standard().Scaled(10000) != Standard() {
		t.Fatal("scaling to the standard size changed it")
	}
}

func TestEnsureBuildsOnceThenReusesTheCache(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ctx := context.Background()
	shape := Shape{Artifacts: 20, Machines: 2, SessionsPerMachine: 1, Seed: 3}
	first, err := Ensure(ctx, dir, shape)
	if err != nil || !first.Built {
		t.Fatalf("first: %+v %v", first, err)
	}
	second, err := Ensure(ctx, dir, shape)
	if err != nil || second.Built || second.DB != first.DB || second.Manifest.Counts != first.Manifest.Counts {
		t.Fatalf("second: %+v %v", second, err)
	}
	// A copy opens as a working database with the same library.
	dst := filepath.Join(t.TempDir(), "run", "cadenza.db")
	if err := CopyDB(second.DB, dst); err != nil {
		t.Fatal(err)
	}
	st, err := sqlite.Open(ctx, dst)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rows, err := st.Library().ListThreads(ctx, ownerOf(t, st), "", true, 100)
	if err != nil || len(rows) != 20 {
		t.Fatalf("copied threads %d %v", len(rows), err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("cache holds %d entries, want 1 (no leftover build folders)", len(entries))
	}
}

func TestKeyChangesWithTheShape(t *testing.T) {
	a, _ := Key(Standard())
	b, _ := Key(Standard().Scaled(1000))
	if a == b || a == "" {
		t.Fatalf("keys %q %q", a, b)
	}
}

func TestCacheDir(t *testing.T) {
	d, err := CacheDir(func(k string) string { return map[string]string{"CADENZA_BENCH_CACHE": "/x"}[k] })
	if err != nil || d != "/x" {
		t.Fatalf("%q %v", d, err)
	}
	d, err = CacheDir(func(string) string { return "" })
	if err != nil || filepath.Base(d) != "bench" {
		t.Fatalf("%q %v", d, err)
	}
}
