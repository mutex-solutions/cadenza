package library_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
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
	ref := f.UploadAs(t, f.a, "page.html", media.TypeHTML, []byte("<p>hi</p>"))
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: threadID, NewThread: threadID == "", Title: title, Summary: "s",
		RetryID: kernel.NewID("r"), Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	return out.ThreadID
}

func (f *fixture) page(t *testing.T, q library.Query) library.Page {
	t.Helper()
	p, err := f.Library.Library(ctx, f.owner, q)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func ids(items []library.Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

// fiveThreads posts five threads and returns them newest first.
func (f *fixture) fiveThreads(t *testing.T) []string {
	t.Helper()
	var made []string
	for _, w := range []string{"alpha", "bravo", "charlie", "delta", "echo"} {
		made = append(made, f.post(t, "Fix checkout "+w))
	}
	slices.Reverse(made)
	return made
}

func TestLibraryFirstPageCounts(t *testing.T) {
	f := setup(t)
	made := f.fiveThreads(t)
	first := f.page(t, library.Query{Limit: 2})
	if !slices.Equal(ids(first.Items), made[:2]) || first.Next == "" || first.Counts == nil {
		t.Fatalf("first page %+v", first)
	}
	machine := library.GroupCount{Key: librarydomain.GroupMachinePrefix + f.a.MachineID, Name: "vm-03", Total: 5, Matching: 5}
	if c := first.Counts; c.Total != 5 || c.Matching != 5 || !slices.Equal(c.Clients, []library.GroupCount{machine}) {
		t.Fatalf("counts %+v", c)
	}
	it := first.Items[0]
	want := library.GroupKeys{Client: machine.Key, Author: librarydomain.GroupAgents}
	if it.Author != permissiondomain.AuthorAgent || it.Groups != want || it.Agent != "claude-code" || it.SessionID != f.a.SessionID {
		t.Fatalf("item %+v", it)
	}
}

func TestLibraryCursorPages(t *testing.T) {
	f := setup(t)
	made := f.fiveThreads(t)
	var got []string
	next := ""
	for page := 0; page == 0 || next != ""; page++ {
		p := f.page(t, library.Query{Limit: 2, Cursor: next})
		if (page == 0) != (p.Counts != nil) {
			t.Fatalf("page %d: counts %v; only the first page counts", page, p.Counts)
		}
		got = append(got, ids(p.Items)...)
		next = p.Next
	}
	if !slices.Equal(got, made) {
		t.Fatalf("pages %v, want %v", got, made)
	}
}

func TestLibrarySearchCounts(t *testing.T) {
	f := setup(t)
	made := f.fiveThreads(t)
	search := f.page(t, library.Query{Q: "checkout del"})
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
	first := f.page(t, library.Query{Limit: 2})
	seen := ids(first.Items)
	// The oldest artifact, not loaded yet, gets a post; a new one arrives.
	f.postTo(t, made[0], "old 0")
	fresh := f.post(t, "new")
	for next := first.Next; next != ""; {
		p := f.page(t, library.Query{Limit: 2, Cursor: next})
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

// A page counts the whole of each of its sessions when asked: rows further
// down are in the counts, filtered or not, and starred ones are not.
func TestLibrarySessionCounts(t *testing.T) {
	f := setup(t)
	made := f.fiveThreads(t)
	_, b := f.Session(t, f.mk, "session-2")
	first := f.a
	f.a = b
	f.post(t, "from the other session")
	f.a = first
	if err := f.Library.MarkRead(ctx, f.owner, made[4]); err != nil {
		t.Fatal(err)
	}
	if err := f.Library.Star(ctx, f.owner, made[3]); err != nil {
		t.Fatal(err)
	}
	other, own := library.SessionCount{ID: b.SessionID, Total: 1, Unread: 1}, library.SessionCount{ID: f.a.SessionID, Total: 4, Unread: 3}
	p := f.page(t, library.Query{Limit: 2, Sessions: true})
	if !slices.Equal(p.Sessions, []library.SessionCount{other, own}) {
		t.Fatalf("first page counts %+v", p.Sessions)
	}
	if p = f.page(t, library.Query{Limit: 2, Sessions: true, Cursor: p.Next}); !slices.Equal(p.Sessions, []library.SessionCount{own}) {
		t.Fatalf("second page counts %+v", p.Sessions)
	}
	if p = f.page(t, library.Query{Limit: 2, Sessions: true, Q: "alpha"}); !slices.Equal(p.Sessions, []library.SessionCount{own}) {
		t.Fatalf("a search changes the session's counts: %+v", p.Sessions)
	}
	if p = f.page(t, library.Query{}); p.Sessions != nil {
		t.Fatalf("counts nobody asked for: %+v", p.Sessions)
	}
}

func TestStarAndUnstar(t *testing.T) {
	f := setup(t)
	id := f.post(t, "keep")
	other := f.post(t, "other")
	sub := f.Bus.Subscribe(10)
	defer sub.Close()
	f.starTwice(t, id, true, sub)
	p := f.page(t, library.Query{Starred: true})
	if !slices.Equal(ids(p.Items), []string{id}) || !p.Items[0].Starred || p.Counts.Starred != 1 || p.Counts.Total != 2 {
		t.Fatalf("starred page %v counts %+v", ids(p.Items), p.Counts)
	}
	if all := f.page(t, library.Query{}); all.Items[0].ID != other {
		t.Fatal("a star must not move the artifact")
	}
	f.starTwice(t, id, false, sub)
	for _, err := range []error{f.Library.Star(ctx, f.owner, "t_missing"), f.Library.Star(ctx, "o_other", id)} {
		if !kernel.Is(err, kernel.KindNotFound) {
			t.Fatalf("want not found, got %v", err)
		}
	}
}

// starTwice stars or unstars twice: the first records one event, the
// second nothing.
func (f *fixture) starTwice(t *testing.T, id string, on bool, sub *eventlog.Subscription) {
	t.Helper()
	for range 2 {
		set := f.Library.Unstar
		if on {
			set = f.Library.Star
		}
		if err := set(ctx, f.owner, id); err != nil {
			t.Fatal(err)
		}
	}
	if e := <-sub.C; e.Kind != eventlogdomain.EventStarChanged || e.ThreadID != id {
		t.Fatalf("event %+v", e)
	}
	select {
	case e := <-sub.C:
		t.Fatalf("starring or unstarring again must record nothing, got %+v", e)
	default:
	}
}

func TestLibraryRejectsBadQueries(t *testing.T) {
	f := setup(t)
	for _, q := range []library.Query{{Cursor: "%%"}, {Limit: -1}, {Limit: 1000}, {Who: "mine"}, {Also: "secret"}} {
		if _, err := f.Library.Library(ctx, f.owner, q); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%+v: want invalid, got %v", q, err)
		}
	}
}

// A row is question-only when every post of its artifact is a decision or
// a post its own question made; one other post, even an earlier one, ends it.
func TestLibraryRowIsQuestionOnlyWhenEveryPostIsAQuestion(t *testing.T) {
	f := setup(t)
	decision := library.AttachmentInput{Template: library.DecisionTemplate, Data: []byte(`{"what":"Ship it?","why":"Tests pass."}`)}
	options := library.AttachmentInput{Template: "options",
		Data: []byte(`{"question":"Which layout?","options":[{"title":"One","text":"a"},{"title":"Two","text":"b"}]}`)}
	show := func(threadID, title string, a library.AttachmentInput) string {
		t.Helper()
		f.Clock.Advance(time.Second)
		out, err := f.Library.Show(ctx, f.a, library.ShowInput{ThreadID: threadID, NewThread: threadID == "", Title: title,
			RetryID: kernel.NewID("r"), Attachments: []library.AttachmentInput{a}})
		if err != nil {
			t.Fatal(err)
		}
		return out.ThreadID
	}
	onlyDecision := show("", "decision", decision)
	both := show("", "both", options)
	show(both, "both", decision)
	mixed := f.post(t, "mixed")
	show(mixed, "mixed", decision)
	want := map[string]bool{onlyDecision: true, both: true, mixed: false}
	for _, it := range f.page(t, library.Query{}).Items {
		w, ok := want[it.ID]
		if !ok {
			continue
		}
		if it.QuestionOnly == nil || *it.QuestionOnly != w {
			t.Errorf("%s: question only %v, want %v", it.Title, it.QuestionOnly, w)
		}
		delete(want, it.ID)
	}
	if len(want) != 0 {
		t.Fatalf("rows missing: %v", want)
	}
}
