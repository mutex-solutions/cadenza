package storetest

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// testPutBack: an earlier version comes back as a new one that names it, the
// versions between and an open draft stay, and of two at once only one is
// added.
func testPutBack(t *testing.T, s Store) {
	w := newDraftWorld(t, s)
	canvas := w.canvas()
	_, err := w.publish("a", w.save("a", "", canvas, "second").ID)
	must(t, err)
	draft := w.save("a", "", canvas, "still writing").ID

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = w.lib.PutBack(ctx, owner, canvas, library.PutBackInput{Version: 1, BaseVersion: 2})
		})
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) || !kernel.Is(errs[0], kernel.KindConflict) && !kernel.Is(errs[1], kernel.KindConflict) {
		t.Fatalf("the same version put back twice at once: %v, want one conflict", errs)
	}
	w.holds(draft, "still writing")

	must(t, w.lib.Delete(ctx, owner, canvas))
	must(t, w.lib.Restore(ctx, owner, canvas))
	v, err := w.lib.ThreadView(ctx, owner, canvas)
	must(t, err)
	want := []struct {
		body string
		from int
	}{{"base", 0}, {"second", 0}, {"base", 1}}
	if len(v.Posts) != len(want) {
		t.Fatalf("%d versions, want %d", len(v.Posts), len(want))
	}
	for i, p := range v.Posts {
		if p.Summary != want[i].body || p.SummaryHTML != want[i].body || p.RestoredFrom != want[i].from || p.Seq != i+1 {
			t.Fatalf("version %d is %+v, want %+v", i+1, p, want[i])
		}
	}
}

// testOldAppPublish: an app from before 0.3.5 names no version when it saves
// or publishes. Its draft is not published over a version added since the
// draft was begun, also after a restart, and stays; the app's user hears to
// update. With nothing newer it is published as before.
func testOldAppPublish(t *testing.T, s Store) {
	w := newDraftWorld(t, s)
	canvas := w.canvas()
	old := func(body string) library.DraftOutput {
		t.Helper()
		w.clock.Advance(time.Minute)
		none := int64(0)
		d, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{ArtifactID: canvas, Title: "Plan", Body: body, ClientID: "phone", Revision: &none})
		must(t, err)
		w.clock.Advance(time.Minute)
		return d
	}
	publish := func(d library.DraftOutput) error {
		_, err := w.lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID, ClientID: "phone", Revision: d.Revision})
		return err
	}
	must(t, publish(old("second")))

	d := old("from the phone")
	_, err := w.lib.PutBack(ctx, owner, canvas, library.PutBackInput{Version: 1, BaseVersion: 2})
	must(t, err)
	for range 2 {
		if err := publish(d); !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "update the app") {
			t.Fatalf("published over version 3: %v, want a conflict that says to update the app", err)
		}
		w.restart()
	}
	if body, n := w.latest(canvas); n != 3 || body != "base" {
		t.Fatalf("version %d is %q, want version 1 back as version 3", n, body)
	}
	w.holds(d.ID, "from the phone")
}

// testOldAppPublishKnownBase: when a newer app began the draft, its version
// counts also for an older app that goes on with it and names none.
func testOldAppPublishKnownBase(t *testing.T, s Store) {
	w := newDraftWorld(t, s)
	canvas := w.canvas()
	_, err := w.publish("a", w.save("a", "", canvas, "elsewhere").ID)
	must(t, err)
	none := int64(0)
	d, err := w.lib.SaveDraft(ctx, owner, library.DraftInput{ArtifactID: canvas, Title: "Plan", Body: "from version 1", Revision: &none, BaseVersion: 1})
	must(t, err)
	w.saveNew(d.ID, "finished on the phone")
	got, err := w.lib.Draft(ctx, owner, d.ID)
	must(t, err)
	if _, err := w.lib.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID, Revision: got.Revision}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("published over version 2: %v, want conflict", err)
	}
	if body, n := w.latest(canvas); n != 2 || body != "elsewhere" {
		t.Fatalf("version %d is %q, want version 2 untouched", n, body)
	}
	w.holds(d.ID, "finished on the phone")
}

// Seed storage directly: new uploads no longer accept these names.
func testPutBackOldFileNames(t *testing.T, s Store) {
	machine, session := seed(t, s)
	actor := library.Actor{Owner: owner, MachineID: machine, SessionID: session}
	store := s.Library()
	w := newFileWorld(s)
	ref := w.stored(t, "plan")
	ref.Name = "plan\n\t\u202e.png"
	th := library.NewThread(actor, "Plan", t0)
	th.NextSeq = 3
	must(t, store.CreateThread(ctx, th))
	file, _ := json.Marshal(ref)
	data := json.RawMessage(`{"after":{"file":` + string(file) + `}}`)
	view := json.RawMessage(`{"template":"ui-change","slots":[{"name":"after","block":"image","label":"After","value":{"file":` + string(file) + `}}]}`)
	for i, retry := range []string{"first", "second"} {
		p := &library.Post{ID: kernel.NewID("p"), Owner: owner, ThreadID: th.ID, Seq: i + 1, SessionID: session, RetryID: retry, Summary: retry, CreatedAt: t0}
		if i == 0 {
			p.Attachments = []library.Attachment{{File: &ref}, {Index: 1, Template: "ui-change", Data: data, View: view}}
			p.Files = []string{ref.SHA256}
		}
		must(t, store.CreatePost(ctx, p))
	}
	out, err := w.lib.PutBack(ctx, owner, th.ID, library.PutBackInput{Version: 1, BaseVersion: 2})
	must(t, err)
	for _, version := range []int{1, out.Version} {
		snap, err := w.lib.Snapshot(ctx, owner, th.ID, version)
		must(t, err)
		if len(snap.Files) != 2 {
			t.Fatalf("version %d: %d files", version, len(snap.Files))
		}
		for _, r := range snap.Files {
			if r.Name != "plan___.png" || r.SHA256 != ref.SHA256 {
				t.Errorf("version %d: %q", version, r.Name)
			}
		}
		ex, err := w.lib.Export(ctx, owner, th.ID, version)
		must(t, err)
		if ex.Files[0].Name != "plan___.png" || ex.Blocks[0].Problem != "" {
			t.Errorf("export %d: %q %s", version, ex.Files[0].Name, ex.Blocks[0].Problem)
		}
	}
}
