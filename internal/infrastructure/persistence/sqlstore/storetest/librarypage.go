package storetest

import (
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/searchtext"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testLibraryFilters runs every combination of the filter line on the
// fixture and compares each page walk and the counts with the Go model.
func testLibraryFilters(t *testing.T, s Store) {
	fx := buildLibraryFixture(t, s)
	alsos := [][]string{nil, {librarydomain.AlsoPublic}, {librarydomain.AlsoReadable}, {librarydomain.AlsoApproved}, {librarydomain.AlsoPublic, librarydomain.AlsoApproved},
		{librarydomain.AlsoReadable, librarydomain.AlsoApproved}, {librarydomain.AlsoPublic, librarydomain.AlsoReadable}, {librarydomain.AlsoPublic, librarydomain.AlsoReadable, librarydomain.AlsoApproved},
		{librarydomain.AlsoOnlyYou}, {librarydomain.AlsoOnlyYou, librarydomain.AlsoPublic}, {librarydomain.AlsoArchived}, {librarydomain.AlsoArchived, librarydomain.AlsoPublic}}
	n := 0
	for _, need := range []bool{false, true} {
		for _, star := range []bool{false, true} {
			for _, who := range []string{"", librarydomain.WhoYours, librarydomain.WhoAgents, librarydomain.WhoShared} {
				for _, machine := range append([]string{""}, fx.machines...) {
					for _, also := range alsos {
						for _, archived := range []bool{false, true} {
							f := library.Filter{NeedsYou: need, Starred: star, Who: who, MachineID: machine, Also: also, Archived: archived, Now: fx.now}
							n += checkFilter(t, s, fx, f)
						}
					}
				}
			}
		}
	}
	for _, session := range fx.sessions {
		n += checkFilter(t, s, fx, library.Filter{SessionID: session, Now: fx.now})
		n += checkFilter(t, s, fx, library.Filter{SessionID: session, NeedsYou: true, Archived: true, Now: fx.now})
	}
	for _, agent := range []string{"claude-code", "codex", "hermes", "nobody", "%"} {
		for _, also := range [][]string{nil, {librarydomain.AlsoOnlyYou}, {librarydomain.AlsoArchived}} {
			for _, who := range []string{"", librarydomain.WhoYours, librarydomain.WhoAgents, librarydomain.WhoShared} {
				n += checkFilter(t, s, fx, library.Filter{Agent: agent, Who: who, Also: also, Now: fx.now, Archived: slices.Contains(also, librarydomain.AlsoArchived)})
			}
			n += checkFilter(t, s, fx, library.Filter{Agent: agent, Also: also, Now: fx.now, Words: []string{"fix"}, MachineID: fx.machines[0], Archived: true})
		}
	}
	// Needs you forgets access requests as they run out.
	for _, now := range []int64{0, fx.now, fx.later} {
		n += checkFilter(t, s, fx, library.Filter{NeedsYou: true, Archived: true, Now: now})
	}
	checkFixtureCovers(t, fx)
	if n == 0 {
		t.Fatal("no combination matched anything: the fixture is wrong")
	}
}

// testLibrarySearch searches titles, block names, machines, agents and
// repos, alone and with filters, and never finds another owner's artifacts.
func testLibrarySearch(t *testing.T, s Store) {
	fx := buildLibraryFixture(t, s)
	searches := []string{"checkout", "CHEC", "fix checkout", "vm0", "vm", "macbook", "codex", "claude code", "acme", "shop",
		"infra-tools", "bug", "root", "root_cause", "cause", "screenshot", "png", "login", "nothing-like-this", "redesign 9", "9"}
	for _, q := range searches {
		matched := 0
		for _, need := range []bool{false, true} {
			for _, machine := range []string{"", fx.machines[0]} {
				for _, archived := range []bool{false, true} {
					f := library.Filter{Words: library.SearchWords(q), NeedsYou: need, MachineID: machine, Archived: archived}
					matched += checkFilter(t, s, fx, f)
				}
			}
		}
		if q != "nothing-like-this" && matched == 0 {
			t.Errorf("search %q found nothing in any combination", q)
		}
	}
	searchFollowsPlaces(t, s, fx)
}

// searchFollowsPlaces renames a machine and hands a thread to another
// session (as after /clear): search finds them by their new place only.
func searchFollowsPlaces(t *testing.T, s Store, fx *libraryFixture) {
	t.Helper()
	const renamed = "VM-MÜNCHEN"
	must(t, s.Access().RenameMachine(ctx, owner, fx.machines[1], renamed))
	th, err := s.Library().GetThread(ctx, owner, fx.threads[0].id) // claude-code in acme/shop on vm0
	must(t, err)
	th.SessionID = fx.sessions[1] // codex in acme/api, also on vm0
	must(t, s.Library().UpdateThread(ctx, th))
	for i := range fx.threads {
		r := &fx.threads[i]
		if r.id == th.ID {
			r.sessionID, r.agent, r.repo = th.SessionID, "codex", "acme/api"
		}
		if r.machineID == fx.machines[1] {
			r.machine = renamed
		}
	}
	for _, q := range []string{"münchen", "MÜNCHEN", "vm-mün", "ünch", "macbook", "codex", "api", "shop", "claude"} {
		checkFilter(t, s, fx, library.Filter{Words: library.SearchWords(q), Archived: true})
	}
	if ids := walk(t, s, resolve(t, s, library.Filter{Words: library.SearchWords("codex api"), Archived: true}), 50); !slices.Contains(ids, th.ID) {
		t.Fatal("a thread handed to another session is not found at its new place")
	}
}

// checkFilter walks every page of f three rows at a time and checks the
// rows and the counts. It returns how many rows matched.
func checkFilter(t *testing.T, s Store, fx *libraryFixture, f library.Filter) int {
	t.Helper()
	want, wantCounts := fx.expect(f)
	f = resolve(t, s, f)
	got := walk(t, s, f, 3)
	if !slices.Equal(got, want) {
		t.Fatalf("filter %+v: pages give %v, want %v", f, got, want)
	}
	rows, err := s.Library().LibraryCounts(ctx, owner, f)
	must(t, err)
	if c := library.FoldCounts(rows); !reflect.DeepEqual(c, wantCounts) {
		t.Fatalf("filter %+v: counts %+v, want %+v", f, c, wantCounts)
	}
	return len(want)
}

// resolve matches f's words against the owner's machines, agents and repos,
// as the service does before reading a page.
func resolve(t *testing.T, s Store, f library.Filter) library.Filter {
	t.Helper()
	if len(f.Words) > 0 {
		places, err := s.Library().LibraryPlaces(ctx, owner)
		must(t, err)
		f.Places = places.Match(f.Words, searchtext.Name, accessdomain.AgentLabel)
	}
	return f
}

// walk returns the ids of every page of f, failing on a repeated id.
func walk(t *testing.T, s Store, f library.Filter, limit int) []string {
	t.Helper()
	var ids []string
	var after *library.Cursor
	for range 1000 {
		rows, err := s.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: f, After: after, Limit: limit})
		must(t, err)
		for _, r := range rows {
			if slices.Contains(ids, r.ID) {
				t.Fatalf("filter %+v: %s on two pages", f, r.ID)
			}
			ids = append(ids, r.ID)
		}
		if len(rows) < limit {
			return ids
		}
		last := rows[len(rows)-1]
		after = &library.Cursor{UpdatedAt: kernel.Millis(last.UpdatedAt), ID: last.ID}
	}
	t.Fatal("pages never ended")
	return nil
}

// testLibraryRows checks what a row carries: the joins, the flags and the
// counts kept on the thread.
func testLibraryRows(t *testing.T, s Store) {
	fx := buildLibraryFixture(t, s)
	rows, err := s.Library().LibraryPage(ctx, owner, library.PageQuery{Filter: library.Filter{Archived: true, Now: fx.now}, Limit: 100})
	must(t, err)
	if len(rows) != len(fx.threads) {
		t.Fatalf("%d rows, want %d", len(rows), len(fx.threads))
	}
	for _, r := range rows {
		i := slices.IndexFunc(fx.threads, func(x refThread) bool { return x.id == r.ID })
		ref := fx.threads[i]
		want := rowFacts{owner, ref.machine, ref.agent, ref.repo, ref.sessionID, ref.status, ref.author,
			kernel.Millis(ref.updated), ref.open, ref.posts, ref.starred, ref.needsYou(fx.now)}
		got := rowFacts{r.Owner, r.MachineName, r.Agent, r.Repo, r.SessionID, r.Status, r.Author,
			kernel.Millis(r.UpdatedAt), r.OpenQuestions, r.Posts, r.Starred, r.NeedsYou}
		if got != want {
			t.Fatalf("row %s: %+v, want %+v", r.ID, got, want)
		}
	}
}

// rowFacts is what a page row says about its artifact, comparable at once.
type rowFacts struct {
	owner                                         kernel.OwnerID
	machine, agent, repo, session, status, author string
	updated                                       int64
	open, posts                                   int
	starred, needsYou                             bool
}

// testStars checks starring is idempotent, per owner, and leaves the
// artifact where it was.
func testStars(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "x", t0)
	must(t, r.CreateThread(ctx, th))
	for i, want := range []bool{true, false} {
		changed, err := r.AddStar(ctx, owner, th.ID, t0.Add(time.Duration(i)*time.Hour))
		must(t, err)
		if changed != want {
			t.Fatalf("star #%d changed = %v", i+1, changed)
		}
	}
	starred := library.Filter{Starred: true}
	if ids := walk(t, s, starred, 10); len(ids) != 1 {
		t.Fatalf("starred: %v", ids)
	}
	if ids, err := r.LibraryPage(ctx, "o_other", library.PageQuery{Filter: starred, Limit: 10}); err != nil || len(ids) != 0 {
		t.Fatalf("another owner sees the star: %v %v", ids, err)
	}
	got, err := r.GetThread(ctx, owner, th.ID)
	must(t, err)
	if !got.UpdatedAt.Equal(t0) {
		t.Fatal("starring must not move the artifact")
	}
	for i, want := range []bool{true, false} {
		changed, err := r.RemoveStar(ctx, owner, th.ID)
		must(t, err)
		if changed != want {
			t.Fatalf("unstar #%d changed = %v", i+1, changed)
		}
	}
	if ids := walk(t, s, starred, 10); len(ids) != 0 {
		t.Fatalf("still starred: %v", ids)
	}
}

// testLibraryPagesStable walks the library while agents keep posting: new
// artifacts arrive and old ones change between and during page reads. No
// artifact shows twice, and every one that did not change shows exactly
// once; changed and new ones move above the cursor (the live stream
// brings them).
func testLibraryPagesStable(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	a := library.Actor{Owner: owner, SessionID: sID, MachineID: mID}
	var all []*library.Thread
	for i := range 40 {
		th := library.NewThread(a, fmt.Sprintf("old %d", i), t0.Add(time.Duration(i/3)*time.Minute))
		must(t, r.CreateThread(ctx, th))
		all = append(all, th)
	}
	var mu sync.Mutex
	touched := map[string]bool{}
	clock := t0.Add(time.Hour)
	change := func(th *library.Thread) {
		mu.Lock()
		clock = clock.Add(time.Millisecond)
		th.Touch(clock)
		touched[th.ID] = true
		mu.Unlock()
		must(t, r.UpdateThread(ctx, th))
	}
	add := func(i int) error {
		mu.Lock()
		clock = clock.Add(time.Millisecond)
		th := library.NewThread(a, fmt.Sprintf("new %d", i), clock)
		touched[th.ID] = true
		mu.Unlock()
		return r.CreateThread(ctx, th)
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() { // a busy agent, during the whole walk
		defer close(done)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
				if err := add(1000 + i); err != nil {
					t.Error(err)
					return
				}
			}
		}
	}()
	var seen []string
	var after *library.Cursor
	for page := 0; ; page++ {
		rows, err := r.LibraryPage(ctx, owner, library.PageQuery{After: after, Limit: 7})
		must(t, err)
		for _, row := range rows {
			if slices.Contains(seen, row.ID) {
				t.Fatalf("%s shows on two pages", row.ID)
			}
			seen = append(seen, row.ID)
		}
		if len(rows) < 7 {
			break
		}
		last := rows[len(rows)-1]
		after = &library.Cursor{UpdatedAt: kernel.Millis(last.UpdatedAt), ID: last.ID}
		// Between pages: a new artifact, one already shown changes, one
		// not shown yet changes.
		must(t, add(page))
		change(all[page%len(all)])
		change(all[len(all)-1-page])
	}
	close(stop)
	<-done
	for _, th := range all {
		n := 0
		for _, id := range seen {
			if id == th.ID {
				n++
			}
		}
		if !touched[th.ID] && n != 1 {
			t.Fatalf("unchanged %s (%s) shows %d times", th.ID, th.Title, n)
		}
	}
}

// checkFixtureCovers fails when the fixture lacks a case the filters tell
// apart, so the model comparison can't pass on an empty set.
func checkFixtureCovers(t *testing.T, fx *libraryFixture) {
	t.Helper()
	var owners, readable, requests, expired, onlyYou int
	for _, r := range fx.threads {
		owners += b2i(r.author == permissiondomain.AuthorOwner)
		readable += b2i(r.readable)
		onlyYou += b2i(r.onlyYou)
		requests += b2i(r.open == 0 && r.needsYou(fx.now))
		expired += b2i(!r.request.IsZero() && !r.needsYou(fx.now))
	}
	if owners == 0 || readable == 0 || requests == 0 || expired == 0 || onlyYou == 0 {
		t.Fatalf("fixture: %d owner's, %d readable, %d needing you by a request only, %d with a run-out request, %d only yours",
			owners, readable, requests, expired, onlyYou)
	}
}
