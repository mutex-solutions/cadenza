package library_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A canvas that saves itself: the server keeps its versions, and what
// anybody but the owner reads or builds on is always one of them.

// notes is an owner at level Everything with an agent that reads their
// canvases, and the draft the owner types into.
type notes struct {
	*together
	draft string
	rev   int64
}

func setupNotes(t *testing.T) *notes {
	t.Helper()
	f := setup(t)
	f.setLevel(t, permissiondomain.LevelEverything)
	_, ed := f.Session(t, f.Machine(t, "macbook"), "session-e")
	return &notes{together: &together{fixture: f, ed: ed}}
}

// typed is a save from an app that has no Publish: into the note's draft,
// made from its last save.
func (n *notes) typed(t *testing.T, title, body string) library.DraftOutput {
	t.Helper()
	out, err := n.save(title, body, n.rev)
	mustOK(t, err)
	n.draft, n.rev, n.art = out.ID, out.Revision, out.ArtifactID
	return out
}

func (n *notes) save(title, body string, rev int64) (library.DraftOutput, error) {
	n.Clock.Advance(time.Second)
	return n.Library.SaveDraft(ctx, n.owner, library.DraftInput{ID: n.draft, Title: title, Body: body, Revision: &rev, Live: true})
}

// rest lets the note rest for d and runs the server's keeping pass.
func (n *notes) rest(t *testing.T, d time.Duration) {
	t.Helper()
	n.Clock.Advance(d)
	_, err := n.Library.KeepResting(ctx)
	mustOK(t, err)
	if n.art == "" && n.draft != "" {
		d, err := n.Library.Draft(ctx, n.owner, n.draft)
		mustOK(t, err)
		n.art = d.ArtifactID
	}
}

// texts are the note's versions, oldest first.
func (n *notes) texts(t *testing.T) []string {
	t.Helper()
	if n.art == "" {
		return nil
	}
	v, err := n.Library.ThreadView(ctx, n.owner, n.art)
	mustOK(t, err)
	out := make([]string, 0, len(v.Posts))
	for _, p := range v.Posts {
		out = append(out, p.Summary)
	}
	return out
}

func (n *notes) wantTexts(t *testing.T, what string, want ...string) {
	t.Helper()
	if got := n.texts(t); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%s: versions %q, want %q", what, got, want)
	}
}

// Whoever discards a draft hears whether a version of it stays behind, also
// one kept since they looked.
func TestDiscardingADraftSaysWhatStays(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Plan", "start")
	left, err := n.Library.DiscardDraft(ctx, n.owner, n.draft, n.rev)
	mustOK(t, err)
	if left != "" {
		t.Fatalf("a draft without a version leaves %q, want nothing", left)
	}

	n = setupNotes(t)
	n.typed(t, "Plan", "start")
	seen, err := n.Library.Draft(ctx, n.owner, n.draft)
	mustOK(t, err)
	n.rest(t, library.KeepAfter)
	left, err = n.Library.DiscardDraft(ctx, n.owner, n.draft, seen.Revision)
	mustOK(t, err)
	if seen.ArtifactID != "" || left == "" || left != n.art {
		t.Fatalf("a draft kept since it was read (canvas %q) leaves %q, want %q", seen.ArtifactID, left, n.art)
	}
	n.wantTexts(t, "after the discard", "start")
}

func (n *notes) dirty(t *testing.T) bool {
	t.Helper()
	d, err := n.Library.Draft(ctx, n.owner, n.draft)
	mustOK(t, err)
	return d.Dirty
}

// same fails unless got is want.
func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: got %+v, want %+v", what, got, want)
	}
}

func TestANoteIsKeptAfterFiveQuietMinutes(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Trip", "Pack the")
	n.rest(t, library.KeepAfter-2*time.Second)
	list, err := n.Library.Artifacts(ctx, n.ed)
	mustOK(t, err)
	same(t, "before the pause is over nobody sees the note", []any{len(list.Artifacts), n.art}, []any{0, ""})
	n.rest(t, 2*time.Second)
	n.wantTexts(t, "after the pause", "Pack the")
	d, err := n.Library.Draft(ctx, n.owner, n.draft)
	mustOK(t, err)
	same(t, "the draft stays, at the same revision, with nothing left to keep",
		[]any{d.Dirty, d.Live, d.Revision, d.ArtifactID, d.BaseVersion}, []any{false, true, n.rev, n.art, 1})
	drafts, err := n.Library.Drafts(ctx, n.owner)
	mustOK(t, err)
	same(t, "a note at rest is no draft in the list", len(drafts.Drafts), 0)
	n.rest(t, time.Hour)
	n.wantTexts(t, "the same text is not kept twice", "Pack the")
}

func TestANoteGoesOnInTheSameDraftAfterItWasKept(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Trip", "Pack the")
	n.rest(t, library.KeepAfter)
	out := n.typed(t, "Trip", "Pack the tent")
	same(t, "the save names the note and the version it builds on", []any{out.ArtifactID, out.BaseVersion}, []any{n.art, 1})
	drafts, err := n.Library.Drafts(ctx, n.owner)
	mustOK(t, err)
	same(t, "text that is no version yet is listed, for apps that show drafts", len(drafts.Drafts), 1)
	same(t, "it says that it is live and waits", []any{drafts.Drafts[0].Dirty, drafts.Drafts[0].Live}, []any{true, true})
	n.rest(t, library.KeepAfter)
	n.wantTexts(t, "the next pause", "Pack the", "Pack the tent")
	v, err := n.Library.ThreadView(ctx, n.owner, n.art)
	mustOK(t, err)
	same(t, "the thread names its draft, and the version is the owner's",
		[]any{v.Draft.ID, v.Draft.Dirty, v.Draft.BaseVersion, v.Posts[1].MadeBy.Kind}, []any{n.draft, false, 2, "owner"})
}

func TestAPauseShorterThanFiveMinutesKeepsNothing(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Trip", "one")
	n.rest(t, library.KeepAfter)
	for i := 0; i < 5; i++ {
		n.typed(t, "Trip", "one"+strings.Repeat("!", i+1))
		n.rest(t, 4*time.Minute+58*time.Second)
	}
	n.wantTexts(t, "typing with short pauses", "one")
}

func TestAnAgentReadsWhatIsWrittenAsAVersion(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Hello", "Hello")
	n.rest(t, library.KeepAfter)
	n.typed(t, "Hello", "Hello wor")
	got, err := n.Library.ReadArtifact(ctx, n.ed, n.art, "")
	if err != nil || got.Version != 2 || len(got.Posts) != 1 || got.Posts[0].Summary != "Hello wor" || got.Posts[0].MadeBy.Kind != "owner" {
		t.Fatalf("the agent reads the text now as version 2 by the owner: %+v %v", got, err)
	}
	if n.dirty(t) {
		t.Fatal("what the agent read is kept")
	}
	if _, err := n.Library.ReadArtifact(ctx, n.ed, n.art, ""); err != nil {
		t.Fatal(err)
	}
	n.wantTexts(t, "reading twice keeps once", "Hello", "Hello wor")
}

func TestAnAgentsVersionIsMadeFromWhatTheOwnerWrote(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Hello", "Hello wor")
	_, err := n.Library.ReadArtifact(ctx, n.ed, n.art, "")
	_ = err // the note has no version yet: nothing to read
	n.rest(t, library.KeepAfter)
	n.allowEdit(t, n.ed)

	// The owner was silent since the agent read: its version is taken, and
	// becomes the text now.
	out, err := n.post(n.ed, "by the agent", 1)
	if err != nil || out.Version != 2 {
		t.Fatalf("a version made from the latest text: %+v %v", out, err)
	}
	d, err := n.Library.Draft(ctx, n.owner, n.draft)
	if err != nil || d.Body != "by the agent" || d.Dirty || d.BaseVersion != 2 || d.Revision == n.rev {
		t.Fatalf("the text now is the agent's version, at a new revision: %+v %v", d, err)
	}
	// Letters the editor still held are refused once, not written over the
	// agent's version.
	_, err = n.save("Hello", "Hello world", n.rev)
	wantKind(t, "a save made from before the agent's version", err, kernel.KindConflict, "changed somewhere else")
	var e *kernel.Error
	if !errors.As(err, &e) || e.ArtifactID != n.art {
		t.Fatalf("the refusal names the note: %+v", e)
	}
	n.wantTexts(t, "nothing was kept: the other text is a version", "Hello wor", "by the agent")

	// The owner wrote since the agent read: the agent is refused, and what
	// the owner wrote is a version it can open.
	n.rev = d.Revision
	n.typed(t, "Hello", "by the agent, and the owner")
	_, err = n.post(n.ed, "over the owner", 2)
	wantKind(t, "a version made without the owner's text", err, kernel.KindConflict, "version 3, added by your human")
	if !strings.Contains(err.Error(), "is writing in this canvas now") {
		t.Fatalf("the agent is told the owner is writing: %v", err)
	}
	n.wantTexts(t, "the owner's text was kept, the agent's not stored", "Hello wor", "by the agent", "by the agent, and the owner")
	out, err = n.post(n.ed, "with the owner's", 3)
	if err != nil || out.Version != 4 {
		t.Fatalf("made from the owner's version it is taken: %+v %v", out, err)
	}
}

func TestAPostWithoutABaseIsRefusedOnANote(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Hello", "one")
	n.rest(t, library.KeepAfter)
	n.allowEdit(t, n.ed)
	n.Clock.Advance(10 * time.Minute)
	// An agent that names no base and never opened the note.
	_, err := n.post(n.ed, "blind", 0)
	wantKind(t, "a post without a base", err, kernel.KindConflict, "")
	n.wantTexts(t, "nothing stored", "one")
}

func TestALateSaveKeepsTheOtherTextBeforeItIsRefused(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "List", "milk")
	seen := n.rev
	n.typed(t, "List", "milk, eggs") // the laptop
	_, err := n.save("List", "milk, bread", seen)
	wantKind(t, "the phone's save from before the laptop's", err, kernel.KindConflict, "changed somewhere else")
	d, err := n.Library.Draft(ctx, n.owner, n.draft)
	mustOK(t, err)
	n.art = d.ArtifactID
	n.wantTexts(t, "the laptop's text is a version before the phone merges", "milk, eggs")
	if d.Dirty || d.Body != "milk, eggs" || d.Revision != n.rev {
		t.Fatalf("the draft is untouched by the refused save: %+v", d)
	}
	// The phone merges and saves from the draft's revision.
	n.typed(t, "List", "milk, eggs, bread")
	n.rest(t, library.KeepAfter)
	n.wantTexts(t, "the merged text", "milk, eggs", "milk, eggs, bread")
}

func TestKeepNowKeepsAndLeavesTheDraft(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "", "")
	out, err := n.Library.PublishDraft(ctx, n.owner, library.PublishDraftInput{ID: n.draft, Revision: n.rev, Keep: true})
	if err != nil || out.Version != 0 || out.ArtifactID != "" {
		t.Fatalf("an empty note is not kept: %+v %v", out, err)
	}
	n.typed(t, "", "# Shopping\n\nmilk")
	out, err = n.Library.PublishDraft(ctx, n.owner, library.PublishDraftInput{ID: n.draft, Revision: n.rev, Keep: true})
	if err != nil || out.Version != 1 || out.ArtifactID == "" || out.PostID == "" {
		t.Fatalf("leaving the note keeps it: %+v %v", out, err)
	}
	n.art = out.ArtifactID
	v, err := n.Library.ThreadView(ctx, n.owner, n.art)
	if err != nil || v.Thread.Title != "Shopping" {
		t.Fatalf("without a title the first line names the note: %+v %v", v.Thread, err)
	}
	again, err := n.Library.PublishDraft(ctx, n.owner, library.PublishDraftInput{ID: n.draft, Revision: n.rev, Keep: true})
	if err != nil || again != out {
		t.Fatalf("keeping the same text again answers with the same version: %+v, want %+v (%v)", again, out, err)
	}
	if _, err := n.Library.Draft(ctx, n.owner, n.draft); err != nil {
		t.Fatalf("the draft stays: %v", err)
	}
	_, err = n.Library.PublishDraft(ctx, n.owner, library.PublishDraftInput{ID: n.draft, Revision: n.rev - 1, Keep: true})
	wantKind(t, "keep from an older revision", err, kernel.KindConflict, "changed somewhere else")

	private, err := n.Library.SaveDraft(ctx, n.owner, library.DraftInput{Title: "Old", Body: "private"})
	mustOK(t, err)
	_, err = n.Library.PublishDraft(ctx, n.owner, library.PublishDraftInput{ID: private.ID, Revision: private.Revision, Keep: true})
	wantKind(t, "keep on a draft that is not live", err, kernel.KindInvalid, "not kept by the server")
}

// Drafts from before notes, and drafts an older app saves, are never kept:
// no pause, no agent and no copy makes them a version.
func TestDraftsThatAreNotLiveStayPrivate(t *testing.T) {
	n := setupNotes(t)
	published := n.canvas(t, "Plan", "published text")
	fresh, err := n.Library.SaveDraft(ctx, n.owner, library.DraftInput{Title: "Secret", Body: "never published"})
	mustOK(t, err)
	changes, err := n.Library.SaveDraft(ctx, n.owner, library.DraftInput{ArtifactID: published.ArtifactID, Title: "Plan", Body: "unpublished changes", BaseVersion: 1})
	mustOK(t, err)

	n.rest(t, 24*time.Hour)
	list, err := n.Library.Artifacts(ctx, n.ed)
	mustOK(t, err)
	same(t, "agents list only the published canvas", []any{len(list.Artifacts), list.Artifacts[0].Title}, []any{1, "Plan"})
	got, err := n.Library.ReadArtifact(ctx, n.ed, published.ArtifactID, "")
	mustOK(t, err)
	same(t, "agents read the published text, not the draft", []any{got.Version, got.Posts[0].Summary}, []any{1, "published text"})
	snap, err := n.Library.Snapshot(ctx, n.owner, published.ArtifactID, 0)
	mustOK(t, err)
	same(t, "a copy takes the published version", snap.Version, 1)
	n.art = published.ArtifactID
	n.allowEdit(t, n.ed)
	out, err := n.post(n.ed, "the agent's", 1)
	mustOK(t, err)
	same(t, "an agent's version beside a private draft", out.Version, 2)
	for id, body := range map[string]string{fresh.ID: "never published", changes.ID: "unpublished changes"} {
		d, err := n.Library.Draft(ctx, n.owner, id)
		mustOK(t, err)
		same(t, "the draft is as it was", []any{d.Live, d.Dirty, d.Body}, []any{false, false, body})
	}
	n.olderAppPublishes(t, changes)
}

// olderAppPublishes: an older app's Publish still works, and still stops
// once at the agent's version 2.
func (n *notes) olderAppPublishes(t *testing.T, changes library.DraftOutput) {
	t.Helper()
	_, err := n.Library.PublishDraft(ctx, n.owner, library.PublishDraftInput{ID: changes.ID, Revision: changes.Revision, BaseVersion: 1})
	wantKind(t, "publishing over the agent's version", err, kernel.KindConflict, "version 2")
	out, err := n.Library.PublishDraft(ctx, n.owner, library.PublishDraftInput{ID: changes.ID, Revision: changes.Revision, BaseVersion: 2})
	if err != nil || out.Version != 3 {
		t.Fatalf("publish again: %+v %v", out, err)
	}
	if _, err := n.Library.Draft(ctx, n.owner, changes.ID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("an older app's publish removes the draft: %v", err)
	}
}

func TestAnOldDraftOpenedInANewAppBecomesANoteForTheOwnerOnly(t *testing.T) {
	n := setupNotes(t)
	old, err := n.Library.SaveDraft(ctx, n.owner, library.DraftInput{Title: "Secret", Body: "from before"})
	mustOK(t, err)
	n.draft, n.rev = old.ID, old.Revision
	n.typed(t, "Secret", "from before, and more")
	n.rest(t, library.KeepAfter)
	n.wantTexts(t, "it is a note now", "from before, and more")
	if list, _ := n.Library.Artifacts(ctx, n.ed); len(list.Artifacts) != 0 {
		t.Fatalf("hidden: no agent lists it, at any level: %+v", list.Artifacts)
	}
	_, err = n.Library.ReadArtifact(ctx, n.ed, n.art, "")
	wantKind(t, "an agent reading it", err, kernel.KindNotFound, "")
}

func TestANewNoteCanStartForTheOwnerOnly(t *testing.T) {
	n := setupNotes(t)
	rev := int64(0)
	out, err := n.Library.SaveDraft(ctx, n.owner, library.DraftInput{Title: "Diary", Body: "today", Revision: &rev, Live: true, OnlyYou: new(true)})
	mustOK(t, err)
	n.draft, n.rev = out.ID, out.Revision
	// No keep arrived from the browser. Check the first eligible pass before reading the thread.
	n.rest(t, library.KeepAfter-library.KeepEvery)
	same(t, "still resting", n.art, "")
	n.rest(t, library.KeepEvery)
	d, err := n.Library.Draft(ctx, n.owner, n.draft)
	mustOK(t, err)
	same(t, "first version of the saved text", []any{d.BaseVersion, d.Revision, d.Body}, []any{1, n.rev, "today"})
	access, err := n.Permission.ArtifactAccess(ctx, n.owner, n.art)
	mustOK(t, err)
	same(t, "still private", []any{access.Hidden, access.Readers}, []any{true, 0})
	n.wantTexts(t, "kept", "today")
	_, err = n.Library.ReadArtifact(ctx, n.ed, n.art, "")
	wantKind(t, "an agent reading a note that started Only you", err, kernel.KindNotFound, "")

	// Without it the note follows the level: here every agent reads it.
	m := &notes{together: n.together}
	m.art = ""
	m.typed(t, "Open", "for agents")
	m.rest(t, library.KeepAfter)
	if _, err := m.Library.ReadArtifact(ctx, m.ed, m.art, ""); err != nil {
		t.Fatalf("a note that follows the level: %v", err)
	}
}

func TestKeepingDoesNotPublishAgainWhatWasTakenBack(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Plan", "one")
	n.rest(t, library.KeepAfter)
	mustOK(t, n.Library.SetPublished(ctx, n.owner, n.art, false))
	n.typed(t, "Plan", "two")
	n.rest(t, library.KeepAfter)
	n.wantTexts(t, "the version is kept", "one", "two")
	_, err := n.Library.ReadArtifact(ctx, n.ed, n.art, "")
	if err == nil {
		t.Fatal("a note the owner took back from agents is readable again after the server kept a version")
	}
}

func TestADraftGoesLiveOnlyFromTheLatestVersion(t *testing.T) {
	n := setupNotes(t)
	c := n.canvas(t, "Plan", "one")
	n.art = c.ArtifactID
	old, err := n.Library.SaveDraft(ctx, n.owner, library.DraftInput{ArtifactID: c.ArtifactID, Title: "Plan", Body: "old changes", BaseVersion: 1})
	mustOK(t, err)
	n.allowEdit(t, n.ed)
	_, err = n.post(n.ed, "the agent's", 1)
	mustOK(t, err)

	use := library.DraftInput{ID: old.ID, Title: "Plan", Body: "old changes", Revision: &old.Revision, Live: true, BaseVersion: 1}
	_, err = n.Library.SaveDraft(ctx, n.owner, use)
	wantKind(t, "Use this text without having seen version 2", err, kernel.KindConflict, "version 2")
	use.BaseVersion = 2
	out, err := n.Library.SaveDraft(ctx, n.owner, use)
	mustOK(t, err)
	n.draft, n.rev = out.ID, out.Revision
	n.rest(t, library.KeepAfter)
	n.wantTexts(t, "the old text is added after the agent's, which stays", "one", "the agent's", "old changes")
}

func TestTheFirstSaveOfANoteMustStartFromItsLatestVersion(t *testing.T) {
	n := setupNotes(t)
	c := n.canvas(t, "Plan", "one")
	n.canvasAgain(t, c.ArtifactID, "two")
	rev := int64(0)
	in := library.DraftInput{ArtifactID: c.ArtifactID, Title: "Plan", Body: "from one", Revision: &rev, Live: true, BaseVersion: 1}
	_, err := n.Library.SaveDraft(ctx, n.owner, in)
	wantKind(t, "an editor that opened version 1", err, kernel.KindConflict, "version 2")
	in.BaseVersion = 2
	if _, err := n.Library.SaveDraft(ctx, n.owner, in); err != nil {
		t.Fatal(err)
	}
}

// The first save after a version whose answer got lost comes again, maybe with
// newer words. Its text is the editor's own and stays in the draft: the note
// gets no version until somebody else saved in between.
func TestAFirstSaveThatComesAgainMakesNoVersion(t *testing.T) {
	n := setupNotes(t)
	n.art = n.canvas(t, "Plan", "one").ArtifactID
	first := func(id, body string) (library.DraftOutput, error) {
		n.Clock.Advance(time.Second)
		return n.Library.SaveDraft(ctx, n.owner, library.DraftInput{NewID: id, ArtifactID: n.art, Title: "Plan", Body: body, Revision: new(int64(0)), Live: true, BaseVersion: 1})
	}
	id := kernel.NewID("d")
	made, err := first(id, "one two")
	mustOK(t, err)
	for _, body := range []string{"one two", "one two three"} {
		_, err := first(id, body)
		wantKind(t, "the same save again", err, kernel.KindConflict, "changed somewhere else")
		n.wantTexts(t, "after it came again with "+body, "one")
	}
	d, err := n.Library.Draft(ctx, n.owner, id)
	mustOK(t, err)
	if d.Body != "one two" || d.Revision != made.Revision || !d.Dirty {
		t.Fatalf("the draft is as the first save left it: %+v", d)
	}
	n.draft, n.rev = id, d.Revision
	n.typed(t, "Plan", "one two three")
	n.wantTexts(t, "the editor goes on", "one")

	_, err = first(id, "one two four")
	wantKind(t, "the first save once more, after another one", err, kernel.KindConflict, "changed somewhere else")
	n.wantTexts(t, "a text saved since is kept first", "one", "one two three")
}

func TestAFirstSaveOfAnotherEditorKeepsTheTextThatIsThere(t *testing.T) {
	n := setupNotes(t)
	n.art = n.canvas(t, "Plan", "one").ArtifactID
	for i, body := range []string{"from the laptop", "from the phone"} {
		n.Clock.Advance(time.Second)
		_, err := n.Library.SaveDraft(ctx, n.owner, library.DraftInput{NewID: kernel.NewID("d"), ArtifactID: n.art, Title: "Plan", Body: body, Revision: new(int64(0)), Live: true, BaseVersion: 1})
		if (err != nil) != (i == 1) {
			t.Fatalf("save %d: %v", i, err)
		}
	}
	n.wantTexts(t, "the laptop's text is a version before the phone merges", "one", "from the laptop")
}

// canvasAgain publishes body as the canvas's next version, as an older app does.
func (f *fixture) canvasAgain(t *testing.T, id, body string) {
	t.Helper()
	d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: id, Title: "Plan", Body: body})
	mustOK(t, err)
	_, err = f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID})
	mustOK(t, err)
}

// An app from before notes can't see the draft of a note at rest. Its save
// goes into it and makes it private, as its person expects until Publish.
func TestAnOlderAppSavesIntoANoteAtRest(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Plan", "one")
	n.rest(t, library.KeepAfter)
	rev := int64(0)
	out, err := n.Library.SaveDraft(ctx, n.owner, library.DraftInput{ArtifactID: n.art, Title: "Plan", Body: "from the old phone", Revision: &rev, BaseVersion: 1})
	if err != nil || out.ID != n.draft || out.OtherDraft != "" {
		t.Fatalf("the save goes into the note's draft: %+v %v", out, err)
	}
	n.rest(t, 24*time.Hour)
	if _, err := n.Library.ReadArtifact(ctx, n.ed, n.art, ""); err != nil {
		t.Fatal(err)
	}
	n.wantTexts(t, "its text is private until it publishes", "one")
	if list, _ := n.Library.Drafts(ctx, n.owner); len(list.Drafts) != 1 || list.Drafts[0].Live {
		t.Fatalf("it is a draft in the list, not live: %+v", list.Drafts)
	}
	pub, err := n.Library.PublishDraft(ctx, n.owner, library.PublishDraftInput{ID: out.ID, Revision: out.Revision, BaseVersion: 1})
	if err != nil || pub.Version != 2 {
		t.Fatalf("its Publish: %+v %v", pub, err)
	}
	// The new app finds the draft gone and starts one from version 2.
	_, err = n.save("Plan", "typed meanwhile", n.rev)
	wantKind(t, "a save into the published draft", err, kernel.KindNotFound, "")
}

func TestPuttingAVersionBackKeepsWhatWasWrittenFirst(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Plan", "one")
	n.rest(t, library.KeepAfter)
	n.typed(t, "Plan", "two")
	n.rest(t, library.KeepAfter)
	n.typed(t, "Plan", "three, not kept yet")
	_, err := n.Library.PutBack(ctx, n.owner, n.art, library.PutBackInput{Version: 1, BaseVersion: 2})
	wantKind(t, "put back while text waits", err, kernel.KindConflict, "newer version")
	n.wantTexts(t, "the waiting text is a version now", "one", "two", "three, not kept yet")
	out, err := n.Library.PutBack(ctx, n.owner, n.art, library.PutBackInput{Version: 1, BaseVersion: 3})
	if err != nil || out.Version != 4 {
		t.Fatalf("put back: %+v %v", out, err)
	}
	d, err := n.Library.Draft(ctx, n.owner, n.draft)
	if err != nil || d.Body != "one" || d.Dirty || d.BaseVersion != 4 {
		t.Fatalf("the text now is the version put back: %+v %v", d, err)
	}
}

func TestACopyMadeNowTakesWhatIsWritten(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Plan", "one")
	n.rest(t, library.KeepAfter)
	n.typed(t, "Plan", "one, two")
	snap, err := n.Library.Snapshot(ctx, n.owner, n.art, 0)
	if err != nil || snap.Version != 2 || snap.Summary != "one, two" {
		t.Fatalf("the copy: %+v %v", snap, err)
	}
	n.typed(t, "Plan", "one, two, three")
	snap, err = n.Library.AgentSnapshot(ctx, n.ed, n.art)
	if err != nil || snap.Version != 3 || snap.Summary != "one, two, three" {
		t.Fatalf("an agent's link: %+v %v", snap, err)
	}
	n.typed(t, "Plan", "four")
	if snap, err = n.Library.Snapshot(ctx, n.owner, n.art, 2); err != nil || snap.Summary != "one, two" {
		t.Fatalf("a copy of an earlier version: %+v %v", snap, err)
	}
	n.wantTexts(t, "a copy of an earlier version keeps nothing", "one", "one, two", "one, two, three")
}

func TestOnlyDraftsWithoutANoteCountToTheLimit(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Plan", "one")
	n.rest(t, library.KeepAfter)
	for i := 0; i < library.MaxDrafts; i++ {
		_, err := n.Library.SaveDraft(ctx, n.owner, library.DraftInput{Title: "d", Body: "x"})
		mustOK(t, err)
	}
	_, err := n.Library.SaveDraft(ctx, n.owner, library.DraftInput{Title: "d", Body: "x"})
	wantKind(t, "one draft too many", err, kernel.KindConflict, "drafts")
	n.typed(t, "Plan", "one, two") // the note's own draft is no draft of the limit
}
