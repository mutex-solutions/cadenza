package storetest

// Whose draft it is: a repeated save, an app before 0.3.2 and an imported
// copy never replace, publish or discard text they have not seen.

import (
	"bytes"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// draftWorld is one server and the owner's apps; restart makes it forget
// what it only remembers.
type draftWorld struct {
	t     *testing.T
	s     Store
	clock *kernel.FakeClock
	lib   *library.Service
	// render is plainText unless a test sets it before restart.
	render library.Renderer
}

func newDraftWorld(t *testing.T, s Store) *draftWorld {
	w := &draftWorld{t: t, s: s, clock: kernel.NewFakeClock(t0), render: plainText{}}
	w.restart()
	return w
}

func (w *draftWorld) restart() {
	w.lib = library.NewService(library.Deps{Store: w.s.Library(), Files: storedFiles{}, Renderer: w.render, Clock: w.clock,
		Publisher: eventlog.NewBus(0)})
}

// save is a save by an app before 0.3.2.
func (w *draftWorld) save(client, id, canvas, body string) library.DraftOutput {
	w.t.Helper()
	out, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{ID: id, ArtifactID: canvas, Title: "Plan", Body: body, ClientID: client})
	must(w.t, err)
	return out
}

// saveNew is a save by an app that names the revision it has seen.
func (w *draftWorld) saveNew(id, body string) {
	w.t.Helper()
	d, err := w.lib.Draft(ctx, owner, id)
	must(w.t, err)
	_, err = w.lib.SaveDraft(ctx, owner, library.DraftInput{ID: id, Title: "Plan", Body: body, Revision: &d.Revision, ClientID: "new app"})
	must(w.t, err)
}

func (w *draftWorld) publish(client, id string) (library.PublishOutput, error) {
	return w.lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: id, ClientID: client})
}

// refused publishes for client, wants a refusal that says what to do, and
// that the draft still holds body.
func (w *draftWorld) refused(client, id, words, body string) {
	w.t.Helper()
	_, err := w.publish(client, id)
	var e *kernel.Error
	if !errors.As(err, &e) || e.Kind != kernel.KindConflict || !strings.Contains(e.Msg, words) || !strings.Contains(e.Fix, "Publish again") {
		w.t.Fatalf("publish: %+v, want a conflict with %q", err, words)
	}
	w.holds(id, body)
}

func (w *draftWorld) holds(id, body string) {
	w.t.Helper()
	d, err := w.lib.Draft(ctx, owner, id)
	must(w.t, err)
	if d.Body != body {
		w.t.Fatalf("draft %s holds %q, want %q", id, d.Body, body)
	}
}

// latest is the canvas's newest version and its number.
func (w *draftWorld) latest(canvas string) (string, int) {
	w.t.Helper()
	posts, err := w.s.Library().ListPosts(ctx, owner, canvas)
	must(w.t, err)
	return posts[len(posts)-1].Summary, posts[len(posts)-1].Seq
}

// canvas is a published canvas.
func (w *draftWorld) canvas() string {
	w.t.Helper()
	out, err := w.publish("a", w.save("a", "", "", "base").ID)
	must(w.t, err)
	return out.ArtifactID
}

// testDraftFirstSaveAgain: a first save sent again meets only the draft it
// made itself, never another one with the same text.
func testDraftFirstSaveAgain(t *testing.T, s Store) {
	w := newDraftWorld(t, s)
	none := int64(0)
	other := w.save("a", "", "", "same start")
	in := library.DraftInput{NewID: kernel.NewID("d"), Title: "Plan", Body: "same start", Revision: &none}
	first, err := w.lib.SaveDraft(ctx, owner, in)
	must(t, err)
	if first.ID != in.NewID || first.ID == other.ID {
		t.Fatalf("saved as %s, want %s", first.ID, in.NewID)
	}
	in.Body = "different work"
	if _, err := w.lib.SaveDraft(ctx, owner, in); !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "changed somewhere else") {
		t.Fatalf("a repeated first save: %v, want a conflict that says the draft changed", err)
	}
	w.holds(first.ID, "same start")
	w.holds(other.ID, "same start")

	// A try that comes after the draft was discarded starts another one, and
	// an editor of the first doesn't match it, whatever the server's clock
	// did between the two and however often the second was saved.
	must(t, discarded(w.lib.DiscardDraft(ctx, owner, first.ID, first.Revision)))
	w.clock.Advance(-2 * time.Millisecond)
	again, err := w.lib.SaveDraft(ctx, owner, in)
	must(t, err)
	for range 2 {
		again, err = w.lib.SaveDraft(ctx, owner, library.DraftInput{ID: again.ID, Title: "Plan", Body: "different work", Revision: &again.Revision})
		must(t, err)
	}
	stale := library.DraftInput{ID: first.ID, Title: "Plan", Body: "stale tab", Revision: &first.Revision}
	if _, err := w.lib.SaveDraft(ctx, owner, stale); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a save into the draft before it: %v, want conflict", err)
	}
	w.holds(first.ID, "different work")

	in.NewID = "d_mine"
	if _, err := w.lib.SaveDraft(ctx, owner, in); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("an id of another shape: %v, want invalid", err)
	}
}

// testDraftOldAppPublish: an app before 0.3.2 publishes only what the server
// knows it saved. Refused, it saves and publishes again: pressing Publish in
// those apps does both.
func testDraftOldAppPublish(t *testing.T, s Store) {
	for name, between := range map[string]func(w *draftWorld, canvas, id string){
		"another old app": func(w *draftWorld, canvas, id string) { w.save("b", id, canvas, "private") },
		"a new app":       func(w *draftWorld, _, id string) { w.saveNew(id, "private") },
		"a restart":       func(w *draftWorld, _, _ string) { w.restart() },
		"a restart, then a new app": func(w *draftWorld, _, id string) {
			w.restart()
			w.saveNew(id, "private")
		},
		"a new app, then a restart": func(w *draftWorld, _, id string) {
			w.saveNew(id, "private")
			w.restart()
		},
		"delete and undo": func(w *draftWorld, canvas, _ string) {
			must(w.t, w.lib.Delete(ctx, owner, canvas))
			must(w.t, w.lib.Restore(ctx, owner, canvas))
		},
		"delete, undo and a new app": func(w *draftWorld, canvas, id string) {
			must(w.t, w.lib.Delete(ctx, owner, canvas))
			must(w.t, w.lib.Restore(ctx, owner, canvas))
			w.saveNew(id, "private")
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newDraftWorld(t, s)
			canvas := w.canvas()
			id := w.save("a", "", canvas, "mine").ID
			between(w, canvas, id)
			d, err := w.lib.Draft(ctx, owner, id)
			must(t, err)
			w.refused("a", id, "changed somewhere else, or the server restarted", d.Body)
			if body, n := w.latest(canvas); body != "base" || n != 1 {
				t.Fatalf("version %d %q was published", n, body)
			}

			again := w.save("a", id, canvas, "mine")
			if again.ID != id || (d.Body == "private") != (again.OtherDraft != "") {
				t.Fatalf("saved again: %+v over %q", again, d.Body)
			}
			if again.OtherDraft != "" {
				w.holds(again.OtherDraft, "private")
			}
			_, err = w.publish("a", id)
			must(t, err)
			if body, n := w.latest(canvas); body != "mine" || n != 2 {
				t.Fatalf("version %d %q, want the text saved again", n, body)
			}
		})
	}
}

// testDraftOldAppMoved: text of an app before 0.3.2 that had to go to another
// draft or canvas than the app shows is published only after its user heard.
func testDraftOldAppMoved(t *testing.T, s Store) {
	w := newDraftWorld(t, s)
	canvas := w.canvas()
	w.save("a", "", canvas, "from a")
	apart := w.save("b", "", canvas, "from b")
	w.refused("b", apart.ID, "saved as a new canvas", "from b")
	w.save("b", apart.ID, canvas, "from b")
	out, err := w.publish("b", apart.ID)
	must(t, err)
	if body, _ := w.latest(canvas); out.ArtifactID == canvas || body != "base" {
		t.Fatalf("published to %s; the first canvas holds %q", out.ArtifactID, body)
	}

	// After a restart the app is told all the same.
	apart = w.save("b", "", canvas, "from b again")
	w.restart()
	w.refused("b", apart.ID, "the server restarted", "from b again")
	w.save("b", apart.ID, canvas, "from b again")
	w.refused("b", apart.ID, "saved as a new canvas", "from b again")

	// The canvas goes between the app's save and its forced save.
	gone := w.canvas()
	id := w.save("a", "", gone, "for the canvas").ID
	must(t, w.lib.Delete(ctx, owner, gone))
	moved := w.save("a", id, gone, "for the canvas")
	must(t, w.lib.Restore(ctx, owner, gone))
	w.refused("a", moved.ID, "saved as a new canvas", "for the canvas")

	// Another app published the draft; the canvas is still there.
	here := w.canvas()
	id = w.save("a", "", here, "round two").ID
	_, err = w.publish("a", id)
	must(t, err)
	again := w.save("a", id, here, "round two, again")
	w.refused("a", again.ID, "saved as a new draft", "round two, again")
	w.save("a", again.ID, here, "round two, again")
	_, err = w.publish("a", again.ID)
	must(t, err)
	if body, n := w.latest(here); body != "round two, again" || n != 3 {
		t.Fatalf("version %d %q", n, body)
	}
}

// testDraftDiscardUnseen: a discard that names a revision leaves a newer save.
func testDraftDiscardUnseen(t *testing.T, s Store) {
	w := newDraftWorld(t, s)
	seen := w.save("a", "", "", "seen")
	w.saveNew(seen.ID, "saved since")
	if _, err := w.lib.DiscardDraft(ctx, owner, seen.ID, seen.Revision); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("discarding an older revision: %v, want conflict", err)
	}
	w.holds(seen.ID, "saved since")
	must(t, discarded(w.lib.DiscardDraft(ctx, owner, seen.ID, seen.Revision+1)))
	wantNotFound(t, discarded(w.lib.DiscardDraft(ctx, owner, seen.ID, 0)))
}

// testDraftImportedAgain: an editor still open on a draft doesn't take the
// one an import brings back for it, though both were saved as often.
func testDraftImportedAgain(t *testing.T, s Store) {
	w := newFileWorld(s)
	must(t, s.Account().CreateAccount(ctx, &account.Account{ID: owner, Email: "a@example.test", Role: account.RoleMember, CreatedAt: t0}))
	save := func(id, body string, from int64) (library.DraftOutput, error) {
		return w.lib.SaveDraft(ctx, owner, library.DraftInput{ID: id, Title: "Plan", Body: body, Revision: &from})
	}
	d, err := save("", "one", 0)
	must(t, err)
	var zip bytes.Buffer
	acc := w.accounts(s.Archive())
	must(t, acc.Export(ctx, owner, &zip))
	open, err := save(d.ID, "two", d.Revision)
	must(t, err)
	must(t, discarded(w.lib.DiscardDraft(ctx, owner, d.ID, open.Revision)))
	_, err = acc.Import(ctx, owner, "", bytes.NewReader(zip.Bytes()), int64(zip.Len()))
	must(t, err)
	list, err := w.lib.Drafts(ctx, owner)
	must(t, err)
	if len(list.Drafts) != 1 || list.Drafts[0].ID == d.ID {
		t.Fatalf("imported %+v, want one draft with an id of its own", list.Drafts)
	}
	in := list.Drafts[0].ID
	_, err = save(in, "new work", d.Revision)
	must(t, err)
	if _, err := save(d.ID, "from the old tab", open.Revision); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a save from the old tab: %v, want not found", err)
	}
	if got, err := w.lib.Draft(ctx, owner, in); err != nil || got.Body != "new work" {
		t.Fatalf("imported draft %+v %v", got, err)
	}
}

// testDraftBaseVersion: a draft keeps the version its text was made from, also
// when an app that names none saves it and when its canvas is deleted and
// brought back, and is not published over a newer one unseen.
func testDraftBaseVersion(t *testing.T, s Store) {
	w := newDraftWorld(t, s)
	canvas := w.canvas()
	_, err := w.publish("a", w.save("a", "", canvas, "elsewhere").ID)
	must(t, err)
	none := int64(0)
	late, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{ArtifactID: canvas, Title: "Plan", Body: "late", Revision: &none, BaseVersion: 1})
	must(t, err)
	publish := func() error {
		d, err := w.lib.Draft(ctx, owner, late.ID)
		must(t, err)
		_, err = w.lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID, Revision: d.Revision, BaseVersion: d.BaseVersion})
		return err
	}
	base := func(want int) {
		t.Helper()
		if d, err := w.lib.Draft(ctx, owner, late.ID); err != nil || d.BaseVersion != want {
			t.Fatalf("the draft is %+v %v, want base version %d", d, err, want)
		}
	}
	base(1)
	w.saveNew(late.ID, "late, saved by an app that names no version")
	base(1)
	must(t, w.lib.Delete(ctx, owner, canvas))
	must(t, w.lib.Restore(ctx, owner, canvas))
	base(1)
	if err := publish(); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("publish over a newer version: %v, want conflict", err)
	}
	if body, n := w.latest(canvas); body != "elsewhere" || n != 2 {
		t.Fatalf("version %d %q was published", n, body)
	}

	seen, err := w.lib.Draft(ctx, owner, late.ID)
	must(t, err)
	_, err = w.lib.SaveDraft(ctx, owner, library.DraftInput{ID: late.ID, Title: "Plan", Body: "late", Revision: &seen.Revision, BaseVersion: 2})
	must(t, err)
	base(2)
	must(t, publish())
	if body, n := w.latest(canvas); body != "late" || n != 3 {
		t.Fatalf("version %d %q, want the late text", n, body)
	}
}

// v032Schema is the last schema version v0.3.2 shipped, before drafts kept
// the version their text was made from.
const v032Schema = 36

// UpgradeDrafts checks that a canvas draft saved before the upgrade keeps its
// text and revision, names no version it began on, and still publishes. db is
// empty; open opens the store on it after the migration.
func UpgradeDrafts(t *testing.T, db *sql.DB, engine string, open func(t *testing.T) Store) {
	must(t, sqlstore.MigrateTo(ctx, db, engine, v032Schema))
	for _, q := range []string{
		`INSERT INTO threads (id, owner_id, session_id, machine_id, title, status, next_seq, created_at, updated_at, author, kind)
		 VALUES ('t_old', 'o_1', '', '', 'Plan', 'active', 3, 1, 1, 'owner', 'canvas')`,
		`INSERT INTO drafts (id, owner_id, artifact_id, title, body, files, created_at, updated_at, revision)
		 VALUES ('d_old', 'o_1', 't_old', 'Plan', 'written before', '[]', 1, 1, 7)`,
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatalf("v0.3.2 data: %v\n%s", err, q)
		}
	}
	must(t, sqlstore.Migrate(ctx, db, engine))
	w := newDraftWorld(t, open(t))
	d, err := w.lib.Draft(ctx, owner, "d_old")
	must(t, err)
	if d.Body != "written before" || d.Revision != 7 || d.BaseVersion != 0 {
		t.Fatalf("the draft is %+v, want its text at revision 7 and no base version", d)
	}
	out, err := w.lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID, Revision: d.Revision, BaseVersion: d.BaseVersion})
	must(t, err)
	if body, n := w.latest("t_old"); body != d.Body || n != 3 || out.Version != 3 {
		t.Fatalf("version %d %q, want the draft as version 3", n, body)
	}
}
