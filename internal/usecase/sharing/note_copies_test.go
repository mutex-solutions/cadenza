package sharing_test

import (
	"context"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

var tags = regexp.MustCompile(`<[^>]*>`)

// writer is Ana writing a canvas that saves itself.
type writer struct {
	*fixture
	draft, note string
	rev         int64
}

func (w *writer) typed(t *testing.T, body string) {
	t.Helper()
	out, err := w.Library.SaveDraft(ctx, w.ana, library.DraftInput{ID: w.draft, Title: "Trip", Body: body, Revision: &w.rev, Live: true})
	must(t, err)
	w.draft, w.rev = out.ID, out.Revision
}

// leaves is what the app does when Ana leaves the canvas: the text is kept.
func (w *writer) leaves(t *testing.T) {
	t.Helper()
	out, err := w.Library.PublishDraft(ctx, w.ana, library.PublishDraftInput{ID: w.draft, Revision: w.rev, Keep: true})
	must(t, err)
	w.note = out.ArtifactID
}

func (w *writer) copyOf(t *testing.T) sharing.SentCopy {
	t.Helper()
	list, err := w.Sharing.Copies(ctx, w.ana, w.note)
	must(t, err)
	return list.Copies[0]
}

func (w *writer) synced(t *testing.T) int {
	t.Helper()
	n, err := w.Sharing.SyncDue(ctx)
	must(t, err)
	return n
}

// sentTo sends the canvas to Bao with Keep up to date on; reads is what Bao
// then reads.
func (w *writer) sentTo(t *testing.T) (sent sharing.SentCopy, reads func() string) {
	t.Helper()
	sent, err := w.Sharing.Send(ctx, w.ana, w.note, sharing.SendInput{To: "@bao", Sync: true})
	must(t, err)
	item := w.shared(t, w.bao)[0].ID
	_, err = w.Sharing.Decide(ctx, w.bao, item, sharingdomain.ShareAcceptOnce)
	must(t, err)
	return sent, func() string {
		t.Helper()
		got, err := w.Sharing.SharedCopy(ctx, w.bao, item)
		must(t, err)
		// The reader's app gets the text as shown, never its Markdown.
		return strings.TrimSpace(tags.ReplaceAllString(got.Content.Post.SummaryHTML, ""))
	}
}

// same fails unless got is want.
func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: got %+v, want %+v", what, got, want)
	}
}

// A copy that keeps up to date takes a canvas's new text only after the
// canvas had no save and no new version for ten minutes. An agent's artifact
// still goes out at the next pass (TestCopyUpdateSyncRemove).
func TestCopiesOfACanvasWaitUntilItIsQuiet(t *testing.T) {
	w := &writer{fixture: setup(t)}
	w.typed(t, "one")
	w.leaves(t)
	_, reads := w.sentTo(t)

	w.Clock.Advance(time.Hour)
	start := w.Clock.Now()
	w.typed(t, "one, two")
	w.leaves(t)
	same(t, "a version just written stays", []any{w.synced(t), reads()}, []any{0, "one"})
	c := w.copyOf(t)
	same(t, "the copy says when it will update", []any{c.Behind, c.WaitsUntil}, []any{1, kernel.Millis(start.Add(sharing.CanvasQuiet))})

	w.Clock.Advance(5 * time.Minute)
	w.typed(t, "one, two, three")
	w.leaves(t)
	w.Clock.Advance(4 * time.Minute)
	same(t, "nine minutes after the first change, four after the last", w.synced(t), 0)
	w.Clock.Advance(6 * time.Minute)
	same(t, "ten quiet minutes", []any{w.synced(t), reads()}, []any{1, "one, two, three"})
	c = w.copyOf(t)
	same(t, "up to date, the copy waits for nothing", []any{c.Behind, c.WaitsUntil}, []any{0, int64(0)})
	same(t, "the same version goes out once", w.synced(t), 0)
}

// Text that is no version yet: the copy says it waits, and Update takes it
// at once.
func TestUpdateNowTakesWhatIsWrittenInACanvas(t *testing.T) {
	w := &writer{fixture: setup(t)}
	w.typed(t, "one")
	w.leaves(t)
	sent, reads := w.sentTo(t)
	w.Clock.Advance(time.Hour)
	w.typed(t, "two")
	c := w.copyOf(t)
	same(t, "typing makes the copy wait", []any{c.Behind, c.WaitsUntil != 0}, []any{0, true})
	same(t, "typing stays", []any{w.synced(t), reads()}, []any{0, "one"})
	up, err := w.Sharing.UpdateCopy(ctx, w.ana, sent.ID)
	must(t, err)
	same(t, "Update now", []any{up.Version, up.WaitsUntil, reads()}, []any{2, int64(0), "two"})
}

// meanwhile runs then once, right after the sync pass looked at a canvas.
type meanwhile struct {
	sharing.Artifacts
	then func()
}

func (a *meanwhile) NoteState(c context.Context, o kernel.OwnerID, id string) (library.NoteState, error) {
	st, err := a.Artifacts.NoteState(c, o, id)
	if then := a.then; then != nil {
		a.then = nil
		then()
	}
	return st, err
}

// The canvas was quiet when the pass looked, and changes before its copy is
// updated: the copy takes the version that was quiet, never a later one, and
// never goes back behind an Update that came first.
func TestAPassSendsOnlyWhatWasQuiet(t *testing.T) {
	w := &writer{fixture: setup(t)}
	w.typed(t, "one")
	w.leaves(t)
	w.typed(t, "two")
	w.leaves(t)
	w.Clock.Advance(time.Hour)
	copyAt := func(then func(*mutatingStore)) int {
		store := &mutatingStore{rows: []sharingdomain.Sent{{ID: "sc_a", Owner: w.ana, ArtifactID: w.note, Version: 1, Sync: sharingdomain.SyncAuto}}}
		svc := sharing.NewService(sharing.Deps{Store: store, Artifacts: &meanwhile{w.Library, func() { then(store) }}, Clock: w.Clock,
			Publisher: eventlog.NewBus(0)})
		_, err := svc.SyncDue(ctx)
		must(t, err)
		return store.rows[0].Version
	}
	same(t, "Update sent version 3 meanwhile", copyAt(func(s *mutatingStore) { s.rows[0].Version = 3 }), 3)
	same(t, "typing meanwhile", copyAt(func(*mutatingStore) { w.typed(t, "half a sent") }), 2)
}
