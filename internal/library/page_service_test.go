package library_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// post makes a new thread with one post and moves the clock on, so every
// thread has its own change time.
func (f *fixture) post(t *testing.T, title string) string {
	t.Helper()
	return f.postTo(t, "", title)
}

// postTo posts one small HTML file to a thread, or to a new one.
func (f *fixture) postTo(t *testing.T, threadID, title string) string {
	t.Helper()
	f.Clock.Advance(time.Second)
	ref := f.Upload("page.html", media.TypeHTML, []byte("<p>hi</p>"))
	out, err := f.Library.Show(ctx, f.a, spec.ShowInput{ThreadID: threadID, NewThread: threadID == "", Title: title, Summary: "s",
		RetryID: kernel.NewID("r"), Attachments: []spec.Attachment{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	return out.ThreadID
}

func (f *fixture) page(t *testing.T, q spec.LibraryQuery) spec.LibraryPage {
	t.Helper()
	p, err := f.Library.Library(ctx, f.owner, q)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func ids(items []spec.LibraryItem) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

func TestLibraryPagesAndCounts(t *testing.T) {
	f := setup(t)
	var made []string
	for i := range 5 {
		made = append(made, f.post(t, "Fix checkout "+[]string{"alpha", "bravo", "charlie", "delta", "echo"}[i]))
	}
	slices.Reverse(made) // newest first
	first := f.page(t, spec.LibraryQuery{Limit: 2})
	if !slices.Equal(ids(first.Items), made[:2]) || first.Next == "" || first.Counts == nil {
		t.Fatalf("first page %+v", first)
	}
	c := first.Counts
	if c.Total != 5 || c.Matching != 5 || len(c.Machines) != 1 || c.Machines[0].Name != "vm-03" || c.Machines[0].Total != 5 {
		t.Fatalf("counts %+v", c)
	}
	if it := first.Items[0]; it.Author != spec.AuthorAgent || it.Groups.Machine != spec.GroupMachinePrefix+f.a.MachineID ||
		it.Agent != "claude-code" || it.SessionID != f.a.SessionID {
		t.Fatalf("item %+v", it)
	}
	second := f.page(t, spec.LibraryQuery{Limit: 2, Cursor: first.Next})
	third := f.page(t, spec.LibraryQuery{Limit: 2, Cursor: second.Next})
	if second.Counts != nil || third.Counts != nil {
		t.Fatal("only the first page counts")
	}
	if !slices.Equal(ids(second.Items), made[2:4]) || !slices.Equal(ids(third.Items), made[4:]) || third.Next != "" {
		t.Fatalf("later pages %v %v next %q", ids(second.Items), ids(third.Items), third.Next)
	}
	search := f.page(t, spec.LibraryQuery{Q: "checkout del"})
	if !slices.Equal(ids(search.Items), []string{made[1]}) || search.Counts.Matching != 1 || search.Counts.Total != 5 {
		t.Fatalf("search %v counts %+v", ids(search.Items), search.Counts)
	}
}

// A client that loads the first page, then follows the events after AsOf
// while it loads the rest, sees every artifact: what changed moved above
// the cursor and arrives as an event.
func TestLibraryAsOfCoversChangesDuringPaging(t *testing.T) {
	f := setup(t)
	var made []string
	for i := range 6 {
		made = append(made, f.post(t, fmt.Sprintf("old %d", i)))
	}
	first := f.page(t, spec.LibraryQuery{Limit: 2})
	seen := ids(first.Items)
	// The oldest artifact, not loaded yet, gets a post; a new one arrives.
	f.postTo(t, made[0], "old 0")
	fresh := f.post(t, "new")
	for next := first.Next; next != ""; {
		p := f.page(t, spec.LibraryQuery{Limit: 2, Cursor: next})
		seen = append(seen, ids(p.Items)...)
		next = p.Next
	}
	evs, err := f.Store.Events().ListEvents(ctx, f.owner, first.AsOf, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		if !slices.Contains(seen, e.ThreadID) {
			seen = append(seen, e.ThreadID)
		}
	}
	for _, id := range append(made, fresh) {
		if !slices.Contains(seen, id) {
			t.Fatalf("%s is neither on a page nor in the events after as_of", id)
		}
	}
}

func TestStarAndUnstar(t *testing.T) {
	f := setup(t)
	id := f.post(t, "keep")
	other := f.post(t, "other")
	sub := f.Bus.Subscribe(10)
	defer sub.Close()
	for range 2 {
		if err := f.Library.Star(ctx, f.owner, id); err != nil {
			t.Fatal(err)
		}
	}
	if e := <-sub.C; e.Kind != spec.EventStarChanged || e.ThreadID != id {
		t.Fatalf("event %+v", e)
	}
	p := f.page(t, spec.LibraryQuery{Starred: true})
	if !slices.Equal(ids(p.Items), []string{id}) || !p.Items[0].Starred || p.Counts.Starred != 1 || p.Counts.Total != 2 {
		t.Fatalf("starred page %v counts %+v", ids(p.Items), p.Counts)
	}
	if all := f.page(t, spec.LibraryQuery{}); all.Items[0].ID != other {
		t.Fatal("a star must not move the artifact")
	}
	for range 2 {
		if err := f.Library.Unstar(ctx, f.owner, id); err != nil {
			t.Fatal(err)
		}
	}
	if e := <-sub.C; e.Kind != spec.EventStarChanged {
		t.Fatalf("unstar event %+v", e)
	}
	select {
	case e := <-sub.C:
		t.Fatalf("starring or unstarring again must record nothing, got %+v", e)
	default:
	}
	for _, err := range []error{f.Library.Star(ctx, f.owner, "t_missing"), f.Library.Star(ctx, "o_other", id)} {
		if !kernel.Is(err, kernel.KindNotFound) {
			t.Fatalf("want not found, got %v", err)
		}
	}
}

func TestLibraryRejectsBadQueries(t *testing.T) {
	f := setup(t)
	for _, q := range []spec.LibraryQuery{{Cursor: "%%"}, {Limit: -1}, {Limit: 1000}, {Who: "mine"}, {Also: "secret"}} {
		if _, err := f.Library.Library(ctx, f.owner, q); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%+v: want invalid, got %v", q, err)
		}
	}
}
