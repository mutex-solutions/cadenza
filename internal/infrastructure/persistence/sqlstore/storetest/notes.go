package storetest

import (
	"bytes"
	"database/sql"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Canvases that save themselves: what the store keeps of a live draft, and
// that drafts from before are never among those the server keeps.

func noteTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"NoteKeptAfterAPause":  testNoteKeptAfterAPause,
		"NoteLateSave":         testNoteLateSave,
		"NoteFirstSaveAgain":   testNoteFirstSaveAgain,
		"NoteDeletedAndBack":   testNoteDeletedAndBack,
		"NoteExportedImported": testNoteExportedAndImported,
		"NoteDraftsToKeep":     testNoteDraftsToKeep,
		"NoteTitled":           testNoteTitled,
	}
}

// typed is a save by an app without Publish, made from revision from.
func (w *draftWorld) typed(id, body string, from int64) (library.DraftOutput, error) {
	w.clock.Advance(time.Second)
	return w.lib.SaveDraft(ctx, owner, library.DraftInput{ID: id, Title: "Plan", Body: body, Revision: &from, Live: true})
}

func (w *draftWorld) rest(d time.Duration) {
	w.t.Helper()
	w.clock.Advance(d)
	_, err := w.lib.KeepResting(ctx)
	must(w.t, err)
}

func (w *draftWorld) versions(canvas string) []string {
	w.t.Helper()
	posts, err := w.s.Library().ListPosts(ctx, owner, canvas)
	must(w.t, err)
	out := make([]string, 0, len(posts))
	for _, p := range posts {
		out = append(out, p.Summary)
	}
	return out
}

func testNoteKeptAfterAPause(t *testing.T, s Store) {
	w := newDraftWorld(t, s)
	d, err := w.typed("", "one", 0)
	must(t, err)
	// state is the draft's canvas ("-" for none) and what the store says of it.
	state := func() (string, []any) {
		t.Helper()
		got, err := s.Library().GetDraft(ctx, owner, d.ID)
		must(t, err)
		return got.ArtifactID, []any{got.ArtifactID != "", got.Live, got.Dirty(), got.KeptRevision, got.Revision, got.BaseVersion}
	}
	w.rest(library.KeepAfter - 2*time.Second)
	_, before := state()
	same(t, "before the pause is over", before, []any{false, true, true, int64(0), d.Revision, 0})
	w.rest(2 * time.Second)
	canvas, after := state()
	same(t, "after the pause the draft names its canvas and has nothing left to keep", after,
		[]any{true, true, false, d.Revision, d.Revision, 1})
	n, err := s.Library().CountDrafts(ctx, owner)
	must(t, err)
	same(t, "a draft with a canvas counts to no limit", n, 0)
	list, err := s.Library().ListDrafts(ctx, owner)
	must(t, err)
	same(t, "the list knows that it is live and kept", []any{len(list), list[0].Live, list[0].Dirty(), list[0].Revision},
		[]any{1, true, false, d.Revision})

	d2, err := w.typed(d.ID, "two", d.Revision)
	must(t, err)
	out, err := w.lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID, Revision: d2.Revision, Keep: true})
	must(t, err)
	same(t, "keep now", []any{out.Version, out.ArtifactID}, []any{2, canvas})
	w.rest(time.Hour)
	same(t, "the versions", w.versions(canvas), []string{"one", "two"})
}

// same fails unless got is want.
func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: got %+v, want %+v", what, got, want)
	}
}

// Two saves made from the same revision at once: one is taken, the other
// refused, and nothing is lost.
func testNoteLateSave(t *testing.T, s Store) {
	w := newDraftWorld(t, s)
	d, err := w.typed("", "start", 0)
	must(t, err)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	bodies := []string{"from the phone", "from the laptop"}
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = w.lib.SaveDraft(ctx, owner, library.DraftInput{ID: d.ID, Title: "Plan", Body: bodies[i], Revision: &d.Revision, Live: true})
		})
	}
	wg.Wait()
	won := 0
	if errs[0] != nil {
		won = 1
	}
	if errs[won] != nil || !kernel.Is(errs[1-won], kernel.KindConflict) {
		t.Fatalf("two saves from one revision: %v, want one taken and one conflict", errs)
	}
	got, err := s.Library().GetDraft(ctx, owner, d.ID)
	must(t, err)
	if got.Body != bodies[won] || got.ArtifactID == "" || got.Dirty() {
		t.Fatalf("the draft holds the save that won, kept before the other was refused: %+v", got)
	}
	if v := w.versions(got.ArtifactID); len(v) != 1 || v[0] != bodies[won] {
		t.Fatalf("versions %q, want the text the late save would have covered", v)
	}
}

// A first save of a note that arrived without its answer comes again, twice at
// once: its text stays in the draft, and the note gets no version of it.
func testNoteFirstSaveAgain(t *testing.T, s Store) {
	w := newDraftWorld(t, s)
	d, err := w.typed("", "one", 0)
	must(t, err)
	w.rest(library.KeepAfter)
	kept, err := s.Library().GetDraft(ctx, owner, d.ID)
	must(t, err)
	must(t, discarded(w.lib.DiscardDraft(ctx, owner, d.ID, 0)))
	in := library.DraftInput{NewID: kernel.NewID("d"), ArtifactID: kept.ArtifactID, Title: "Plan", Body: "one two", Revision: new(int64(0)), Live: true, BaseVersion: 1}
	w.clock.Advance(time.Second)
	made, err := w.lib.SaveDraft(ctx, owner, in)
	must(t, err)
	w.clock.Advance(time.Second)
	in.Body = "one two three"
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() { _, errs[i] = w.lib.SaveDraft(ctx, owner, in) })
	}
	wg.Wait()
	for _, err := range errs {
		if !kernel.Is(err, kernel.KindConflict) {
			t.Fatalf("the first save again: %v, want a conflict", err)
		}
	}
	got, err := s.Library().GetDraft(ctx, owner, in.NewID)
	must(t, err)
	if got.Body != "one two" || got.Revision != made.Revision || !got.Dirty() {
		t.Fatalf("the draft is as the first save left it: %+v", got)
	}
	if v := w.versions(kept.ArtifactID); len(v) != 1 || v[0] != "one" {
		t.Fatalf("versions %q, want only the first", v)
	}
}

func testNoteDeletedAndBack(t *testing.T, s Store) {
	w := newDraftWorld(t, s)
	d, err := w.typed("", "one", 0)
	must(t, err)
	w.rest(library.KeepAfter)
	d2, err := w.typed(d.ID, "two, not kept yet", d.Revision)
	must(t, err)
	must(t, w.lib.Delete(ctx, owner, d2.ArtifactID))
	w.rest(time.Hour)
	must(t, w.lib.Restore(ctx, owner, d2.ArtifactID))
	got, err := s.Library().GetDraft(ctx, owner, d.ID)
	must(t, err)
	if !got.Live || !got.Dirty() || got.Body != "two, not kept yet" || got.KeptRevision != d.Revision || got.BaseVersion != 1 {
		t.Fatalf("the draft comes back live, with its text still to keep: %+v", got)
	}
	w.rest(library.KeepAfter)
	if v := w.versions(d2.ArtifactID); len(v) != 2 || v[1] != "two, not kept yet" {
		t.Fatalf("versions %q, want the text kept after the note came back", v)
	}
}

func testNoteExportedAndImported(t *testing.T, s Store) {
	w := newFileWorld(s)
	haveAccount(s, owner)
	from := int64(0)
	live, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Plan", Body: "still writing", Revision: &from, Live: true, OnlyYou: new(true)})
	must(t, err)
	private, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: "Old", Body: "private", Revision: &from})
	must(t, err)
	var zip bytes.Buffer
	acc := w.accounts(s.Archive())
	must(t, acc.Export(ctx, owner, &zip))
	must(t, discarded(w.lib.DiscardDraft(ctx, owner, live.ID, live.Revision)))
	must(t, discarded(w.lib.DiscardDraft(ctx, owner, private.ID, private.Revision)))
	_, err = acc.Import(ctx, owner, "", bytes.NewReader(zip.Bytes()), int64(zip.Len()))
	must(t, err)
	list, err := s.Library().ListDrafts(ctx, owner)
	must(t, err)
	if len(list) != 2 {
		t.Fatalf("imported %d drafts, want 2", len(list))
	}
	for _, sum := range list {
		d, err := s.Library().GetDraft(ctx, owner, sum.ID)
		must(t, err)
		if wantLive := d.Title == "Plan"; d.Live != wantLive || d.Dirty() != wantLive || d.OnlyOwner != wantLive {
			t.Fatalf("imported draft %q: live %v, to keep %v, for the owner only %v", d.Title, d.Live, d.Dirty(), d.OnlyOwner)
		}
	}
}

// The server's list of drafts to keep: live ones with text that is no
// version, at rest since the given time, of every account, oldest first.
func testNoteDraftsToKeep(t *testing.T, s Store) {
	lib := s.Library()
	at := func(minute int) time.Time { return t0.Add(time.Duration(minute) * time.Minute) }
	for _, d := range []library.Draft{
		{ID: "d_late", Owner: owner, Live: true, Revision: 3, KeptRevision: 2, UpdatedAt: at(9)},
		{ID: "d_other", Owner: "o_other", Live: true, Revision: 2, UpdatedAt: at(2)},
		{ID: "d_first", Owner: owner, Live: true, Revision: 5, KeptRevision: 4, UpdatedAt: at(1)},
		{ID: "d_kept", Owner: owner, Live: true, Revision: 5, KeptRevision: 5, UpdatedAt: at(1)},
		{ID: "d_private", Owner: owner, Revision: 5, UpdatedAt: at(1)},
	} {
		d.CreatedAt = t0
		must(t, lib.CreateDraft(ctx, &d))
	}
	ids := func(since time.Time, limit int, after ...library.DraftRef) string {
		refs, err := lib.ListDraftsToKeep(ctx, since, append(after, library.DraftRef{})[0], limit)
		must(t, err)
		out := ""
		for _, r := range refs {
			out += r.ID + "(" + string(r.Owner) + ") "
		}
		return out
	}
	if got, want := ids(at(5), 10), "d_first(o_1) d_other(o_other) "; got != want {
		t.Fatalf("at rest for long enough: %q, want %q", got, want)
	}
	if got, want := ids(at(60), 2), "d_first(o_1) d_other(o_other) "; got != want {
		t.Fatalf("the two oldest: %q, want %q", got, want)
	}
	if got, want := ids(at(60), 2, library.DraftRef{Owner: owner, ID: "d_first", UpdatedAt: at(1)}), "d_other(o_other) d_late(o_1) "; got != want {
		t.Fatalf("the two after the oldest: %q, want %q", got, want)
	}
	if got, want := ids(at(60), 1, library.DraftRef{ID: "d_a", UpdatedAt: at(1)}), "d_first(o_1) "; got != want {
		t.Fatalf("after one saved in the same moment: %q, want %q", got, want)
	}
	d, err := lib.GetDraft(ctx, owner, "d_first")
	must(t, err)
	d.ArtifactID, d.BaseVersion = "t_note", 4
	must(t, lib.MarkDraftKept(ctx, d))
	got, err := lib.GetDraft(ctx, owner, "d_first")
	must(t, err)
	if got.ArtifactID != "t_note" || got.BaseVersion != 4 || got.KeptRevision != 5 || got.Revision != 5 || got.Dirty() {
		t.Fatalf("marked as kept: %+v", got)
	}
	if got, want := ids(at(60), 10), "d_other(o_other) d_late(o_1) "; got != want {
		t.Fatalf("after one was kept: %q, want %q", got, want)
	}
}

// beforeNotes is the schema before canvases saved themselves: one less than
// the number of the live_drafts schema file. The only place that names it.
const beforeNotes = 60

// UpgradeNotes checks that drafts saved before the upgrade stay private: the
// server keeps none of them as a version, however long they rest, and an
// older app still publishes them. db is empty; open opens the store on it
// after the migration.
func UpgradeNotes(t *testing.T, db *sql.DB, engine string, open func(t *testing.T) Store) {
	must(t, sqlstore.MigrateTo(ctx, db, engine, beforeNotes))
	for _, q := range []string{
		`INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at, author, kind)
		 VALUES ('t_old', 'o_1', '', '', 'Plan', 'active', 2, 1, 1, 'owner', 'canvas')`,
		`INSERT INTO posts (id, owner_id, thread_id, seq, title, summary, summary_html, session_id, retry_id, created_at)
		 VALUES ('p_old', 'o_1', 't_old', 1, 'Plan', 'published', 'published', '', 'r1', 1)`,
		`INSERT INTO drafts (id, owner_id, artifact_id, title, body, files, created_at, updated_at, revision, base_version)
		 VALUES ('d_changes', 'o_1', 't_old', 'Plan', 'changes nobody saw', '[]', 1, 1, 7, 1)`,
		`INSERT INTO drafts (id, owner_id, artifact_id, title, body, files, created_at, updated_at, revision)
		 VALUES ('d_new', 'o_1', '', 'Secret', 'never published', '[]', 1, 1, 3)`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("data from before: %v\n%s", err, q)
		}
	}
	must(t, sqlstore.Migrate(ctx, db, engine))
	w := newDraftWorld(t, open(t))
	w.rest(24 * time.Hour)
	must(t, w.lib.KeepNote(ctx, owner, "t_old"))
	if v := w.versions("t_old"); len(v) != 1 || v[0] != "published" {
		t.Fatalf("versions %q after a day, want only the published one", v)
	}
	for id, body := range map[string]string{"d_changes": "changes nobody saw", "d_new": "never published"} {
		d, err := w.s.Library().GetDraft(ctx, owner, id)
		must(t, err)
		if d.Live || d.Dirty() || d.OnlyOwner || d.Body != body || (id == "d_new" && d.ArtifactID != "") {
			t.Fatalf("draft %s after the upgrade: %+v", id, d)
		}
	}
	out, err := w.lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: "d_changes", Revision: 7, BaseVersion: 1})
	if err != nil || out.Version != 2 {
		t.Fatalf("an older app's publish after the upgrade: %+v %v", out, err)
	}
}

// An invited person deletes the first line, which reads the same as the title.
// Whether the owner wrote that title is known before and after.
func testNoteTitled(t *testing.T, s Store) {
	withAccounts(t, s)
	w := newDraftWorld(t, s)
	for title, want := range map[string]bool{"Plan": true, "": false} {
		w.clock.Advance(time.Second)
		none := int64(0)
		d, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{Title: title, Body: "Plan\nmilk", Revision: &none, Live: true})
		must(t, err)
		w.rest(library.KeepAfter)
		kept, err := w.lib.Draft(ctx, owner, d.ID)
		must(t, err)
		titled := func(what string) {
			t.Helper()
			v, err := w.lib.ThreadView(ctx, owner, kept.ArtifactID)
			must(t, err)
			if v.Titled == nil || *v.Titled != want || v.Thread.Title != "Plan" {
				t.Fatalf("title %q, %s: %q, titled %v, want %v", title, what, v.Thread.Title, v.Titled, want)
			}
		}
		titled("kept")
		p := opened(owner, kept.ArtifactID, guest)
		p.Role = librarydomain.RoleEdit
		must(t, s.Sharing().SaveSharePerson(ctx, p))
		x, err := w.lib.Resolve(ctx, library.Caller{Account: guest}, kept.ArtifactID, librarydomain.RoleEdit)
		must(t, err)
		for i, body := range []string{"Plan\nmilk\neggs", "milk\neggs"} {
			w.clock.Advance(time.Hour)
			_, err = w.lib.SaveNote(ctx, x, library.NoteSave{BaseVersion: i + 1, Body: body})
			must(t, err)
			titled("after the guest wrote " + body)
		}
	}
}
