package library_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Canvases that save themselves, at the edges: cleared, archived, renamed,
// taken over by an older app, beside many drafts, and read while they change.

// first is the first save of the canvas or, with artifact "", of a new one.
func (n *notes) first(artifact, body string, base int) library.DraftInput {
	rev := int64(0)
	return library.DraftInput{NewID: kernel.NewID("d"), ArtifactID: artifact, Title: "Plan", Body: body, Revision: &rev, BaseVersion: base, Live: true}
}

func (n *notes) title(t *testing.T) string {
	t.Helper()
	v, err := n.Library.ThreadView(ctx, n.owner, n.art)
	mustOK(t, err)
	return v.Thread.Title
}

// What the owner deleted or replaced with bare signs is an edit like any
// other: agents read it, and none adds a version over it unseen.
func TestAClearedNoteIsAVersion(t *testing.T) {
	for _, body := range []string{"", "###"} {
		t.Run("body "+body, func(t *testing.T) {
			n := setupNotes(t)
			n.typed(t, "", "wifi password: hunter2")
			n.rest(t, library.KeepAfter)
			n.allowEdit(t, n.ed)
			n.typed(t, "", body)
			got, err := n.Library.ReadArtifact(ctx, n.ed, n.art, "")
			mustOK(t, err)
			same(t, "the agent reads the text now", []any{got.Version, got.Posts[0].Summary, got.Artifact.Title}, []any{2, body, "Untitled canvas"})
			_, err = n.post(n.ed, "over it", 1)
			wantKind(t, "a version made from the text before", err, kernel.KindConflict, "version 2")
			n.wantTexts(t, "both texts are versions", "wifi password: hunter2", body)
		})
	}
}

func TestANewNoteOfBareSignsIsKept(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "", "###")
	n.rest(t, library.KeepAfter)
	n.wantTexts(t, "after the pause", "###")
	m := &notes{together: &together{fixture: n.fixture, ed: n.ed}}
	m.typed(t, "", " \n")
	m.rest(t, library.KeepAfter)
	same(t, "a new canvas without a letter", m.art, "")
}

func TestAnArchivedNoteWithNewTextStaysReadable(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Plan", "one")
	n.rest(t, library.KeepAfter)
	n.typed(t, "Plan", "two")
	mustOK(t, n.Library.SetThreadStatus(ctx, n.owner, n.art, library.ThreadStatusInput{Status: librarydomain.ThreadArchived}))
	got, err := n.Library.ReadArtifact(ctx, n.ed, n.art, "")
	mustOK(t, err)
	same(t, "an agent reads the text now", got.Posts[0].Summary, "two")
	_, err = n.Library.Snapshot(ctx, n.owner, n.art, 0)
	mustOK(t, err)
	v, err := n.Library.ThreadView(ctx, n.owner, n.art)
	mustOK(t, err)
	same(t, "it stays archived", v.Thread.Status, librarydomain.ThreadArchived)
	n.rest(t, time.Hour)
}

func TestOnlyYouHoldsWhenAnOlderAppPublishes(t *testing.T) {
	n := setupNotes(t)
	in := n.first("", "today", 0)
	in.OnlyYou = new(true)
	out, err := n.Library.SaveDraft(ctx, n.owner, in)
	mustOK(t, err)
	pub, err := n.Library.PublishDraft(ctx, n.owner, library.PublishDraftInput{ID: out.ID, Revision: out.Revision})
	mustOK(t, err)
	_, err = n.Library.ReadArtifact(ctx, n.ed, pub.ArtifactID, "")
	wantKind(t, "an agent reading a canvas that started Only you", err, kernel.KindNotFound, "")
}

// A canvas named by its first line keeps the name the owner gives it, also
// when the first line changed since its latest version.
func TestARenameStaysOnANoteNamedByItsFirstLine(t *testing.T) {
	for _, before := range []string{"# Shopping", "# Shopping list"} {
		n := setupNotes(t)
		n.typed(t, "", "# Shopping")
		n.rest(t, library.KeepAfter)
		n.typed(t, "", before)
		mustOK(t, n.Library.Rename(ctx, n.owner, n.art, "Weekend"))
		d, err := n.Library.Draft(ctx, n.owner, n.draft)
		mustOK(t, err)
		n.rev = d.Revision
		n.typed(t, d.Title, d.Body+"\nmilk")
		n.rest(t, library.KeepAfter)
		same(t, "the title after the next letters", n.title(t), "Weekend")
	}
}

func TestARenameLeavesANoteAtRest(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Plan", "one")
	n.rest(t, library.KeepAfter)
	mustOK(t, n.Library.Rename(ctx, n.owner, n.art, "Weekend"))
	same(t, "text waits", n.dirty(t), false)
	got, err := n.Library.ReadArtifact(ctx, n.ed, n.art, "")
	mustOK(t, err)
	same(t, "the agent reads the new name, no new version", []any{got.Artifact.Title, got.Version}, []any{"Weekend", 1})
}

func TestARenameLeavesATitleBeingWritten(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Plan", "one")
	n.rest(t, library.KeepAfter)
	n.typed(t, "My plan", "one")
	mustOK(t, n.Library.Rename(ctx, n.owner, n.art, "Weekend"))
	n.rest(t, library.KeepAfter)
	same(t, "the title typed in the editor", n.title(t), "My plan")
}

// The first save as the apps 0.3.2 to 0.3.4 send it: it names the id its new
// draft would get, and the version the editor showed.
func TestTheAppsFrom032SaveIntoANoteAtRest(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Plan", "one")
	n.rest(t, library.KeepAfter)
	mustOK(t, n.Library.Rename(ctx, n.owner, n.art, "Weekend"))
	title := "Plan"
	in := n.first(n.art, "from the old phone", 1)
	in.Live, in.BaseTitle = false, &title
	out, err := n.Library.SaveDraft(ctx, n.owner, in)
	mustOK(t, err)
	same(t, "it goes into the canvas's draft, under its new name", []any{out.ID, out.Title}, []any{n.draft, "Weekend"})
	// Its answer got lost: the app sends the same again, and finds its text
	// in the list.
	_, err = n.Library.SaveDraft(ctx, n.owner, in)
	wantKind(t, "the same save again", err, kernel.KindConflict, "changed somewhere else")
	list, err := n.Library.Drafts(ctx, n.owner)
	mustOK(t, err)
	same(t, "the list names the draft, private", []any{len(list.Drafts), list.Drafts[0].ID, list.Drafts[0].Live}, []any{1, n.draft, false})
	n.rest(t, time.Hour)
	n.wantTexts(t, "private until its Publish", "one")
	pub, err := n.Library.PublishDraft(ctx, n.owner, library.PublishDraftInput{ID: out.ID, Revision: out.Revision, BaseVersion: 1})
	mustOK(t, err)
	same(t, "its Publish", pub.Version, 2)
}

// An older app's editor opened before the latest version was kept: its text
// is saved, as before 0.3.7, and its Publish says that a newer one exists.
func TestAnOlderAppSavesFromAnEarlierVersionOfANoteAtRest(t *testing.T) {
	n := setupNotes(t)
	for _, body := range []string{"one", "two"} {
		n.typed(t, "Plan", body)
		n.rest(t, library.KeepAfter)
	}
	in := n.first(n.art, "from version one", 1)
	in.Live = false
	out, err := n.Library.SaveDraft(ctx, n.owner, in)
	mustOK(t, err)
	d, err := n.Library.Draft(ctx, n.owner, out.ID)
	mustOK(t, err)
	same(t, "the draft says what it was made from", []any{d.BaseVersion, d.Live}, []any{1, false})
	_, err = n.Library.PublishDraft(ctx, n.owner, library.PublishDraftInput{ID: out.ID, Revision: out.Revision})
	wantKind(t, "its Publish", err, kernel.KindConflict, "version 2")
	n.wantTexts(t, "nothing lost", "one", "two")
}

func (n *notes) wantConflictNamingTheCanvas(t *testing.T, what string, err error) {
	t.Helper()
	wantKind(t, what, err, kernel.KindConflict, "")
	var e *kernel.Error
	if !errors.As(err, &e) || e.ArtifactID != n.art {
		t.Fatalf("%s: the refusal names canvas %q, want %q", what, e.ArtifactID, n.art)
	}
}

// Two devices open a published canvas that has no draft and both type.
func TestTheSecondOfTwoFirstSavesKeepsTheFirstOnesText(t *testing.T) {
	n := setupNotes(t)
	n.art = n.canvas(t, "Plan", "one").ArtifactID
	_, err := n.Library.SaveDraft(ctx, n.owner, n.first(n.art, "two", 1))
	mustOK(t, err)
	_, err = n.Library.SaveDraft(ctx, n.owner, n.first(n.art, "other", 1))
	n.wantConflictNamingTheCanvas(t, "the second first save", err)
	n.wantTexts(t, "the text it would have covered is a version", "one", "two")
	_, err = n.Library.SaveDraft(ctx, n.owner, n.first(n.art, "other", 2))
	n.wantConflictNamingTheCanvas(t, "a first save beside a draft at rest", err)
}

func TestKeepNowChecksWhatTheAppHasSeen(t *testing.T) {
	n := setupNotes(t)
	for _, body := range []string{"one", "two"} {
		n.typed(t, "Plan", body)
		n.rest(t, library.KeepAfter)
	}
	n.typed(t, "Plan", "three")
	keep := library.PublishDraftInput{ID: n.draft, Revision: n.rev, Keep: true, BaseVersion: 1}
	_, err := n.Library.PublishDraft(ctx, n.owner, keep)
	n.wantConflictNamingTheCanvas(t, "keep from version 1", err)
	stale := keep
	stale.Revision, stale.BaseVersion = n.rev-1, 2
	_, err = n.Library.PublishDraft(ctx, n.owner, stale)
	n.wantConflictNamingTheCanvas(t, "keep from an older revision", err)
	n.wantTexts(t, "nothing was added", "one", "two")
	keep.BaseVersion = 2
	out, err := n.Library.PublishDraft(ctx, n.owner, keep)
	mustOK(t, err)
	same(t, "keep from the latest version", out.Version, 3)
}

// The most drafts without a canvas: work on canvases goes on beside them.
func (n *notes) fillDrafts(t *testing.T) {
	t.Helper()
	for range library.MaxDrafts {
		_, err := n.Library.SaveDraft(ctx, n.owner, library.DraftInput{Title: "d", Body: "x"})
		mustOK(t, err)
	}
}

func TestTheMostDraftsDontStopACanvas(t *testing.T) {
	n := setupNotes(t)
	n.art = n.canvas(t, "Plan", "one").ArtifactID
	n.fillDrafts(t)
	_, err := n.Library.SaveDraft(ctx, n.owner, n.first(n.art, "two", 1))
	mustOK(t, err)
	_, err = n.Library.SaveDraft(ctx, n.owner, n.first("", "a new canvas", 0))
	wantKind(t, "one more canvas without a version", err, kernel.KindConflict, "drafts")
}

func TestADeletedNoteComesBackBesideTheMostDrafts(t *testing.T) {
	n := setupNotes(t)
	n.typed(t, "Plan", "one")
	n.rest(t, library.KeepAfter)
	mustOK(t, n.Library.Delete(ctx, n.owner, n.art))
	n.fillDrafts(t)
	mustOK(t, n.Library.Restore(ctx, n.owner, n.art))
	n.wantTexts(t, "undone", "one")
}

func TestANoteOfOneFileWithALongNameIsKept(t *testing.T) {
	n := setupNotes(t)
	in := n.first("", "", 0)
	in.Title, in.Files = "", []media.FileRef{n.Upload(strings.Repeat("a", 206)+".pdf", media.TypePDF, []byte("data"))}
	out, err := n.Library.SaveDraft(ctx, n.owner, in)
	mustOK(t, err)
	n.draft = out.ID
	n.rest(t, library.KeepAfter)
	same(t, "its title", n.title(t), strings.Repeat("a", library.MaxTitle))
}

// A file the owner removed since the latest version is no longer an agent's
// to download; one that stays is.
func TestAFileRemovedFromANoteIsNotDownloaded(t *testing.T) {
	n := setupNotes(t)
	gone := n.Upload("gone.webp", media.TypeWebP, []byte("gone"))
	stays := n.Upload("stays.webp", media.TypeWebP, []byte("stays"))
	in := n.first("", "one", 0)
	in.Files = []media.FileRef{gone, stays}
	out, err := n.Library.SaveDraft(ctx, n.owner, in)
	mustOK(t, err)
	n.draft = out.ID
	n.rest(t, library.KeepAfter)
	_, err = n.Library.AgentFileURL(ctx, n.ed, gone.SHA256, gone.Name)
	mustOK(t, err)
	in = library.DraftInput{ID: out.ID, Title: "Plan", Body: "two", Files: []media.FileRef{stays}, Revision: &out.Revision, Live: true}
	_, err = n.Library.SaveDraft(ctx, n.owner, in)
	mustOK(t, err)
	_, err = n.Library.AgentFileURL(ctx, n.ed, gone.SHA256, gone.Name)
	wantKind(t, "the removed file", err, kernel.KindNotFound, "")
	_, err = n.Library.AgentFileURL(ctx, n.ed, stays.SHA256, stays.Name)
	mustOK(t, err)
	n.wantTexts(t, "decided on the text now, a version", "one", "two")
}

// busyStore runs something once, before or after the thread view reads the versions.
type busyStore struct {
	library.Store
	before, after func()
}

func (s *busyStore) ListPosts(c context.Context, o kernel.OwnerID, id string) ([]library.Post, error) {
	before, after := s.before, s.after
	s.before, s.after = nil, nil
	if before != nil {
		before()
	}
	ps, err := s.Store.ListPosts(c, o, id)
	if after != nil {
		after()
	}
	return ps, err
}

// An agent adds a version while the owner's app reads the canvas: what the
// app got never lets it save over that version unseen.
func TestAThreadViewReadWhileAnAgentPostsCantCoverIt(t *testing.T) {
	for _, when := range []string{"before", "after"} {
		t.Run(when+" the versions are read", func(t *testing.T) {
			n := setupNotes(t)
			n.typed(t, "Plan", "one")
			n.rest(t, library.KeepAfter)
			n.allowEdit(t, n.ed)
			post := func() {
				_, err := n.post(n.ed, "agent", 1)
				mustOK(t, err)
			}
			store := &busyStore{Store: n.Store.Library()}
			if when == "before" {
				store.before = post
			} else {
				store.after = post
			}
			lib := library.NewService(library.Deps{Store: store, Files: n.Files, Templates: n.Catalog, Renderer: testkit.Markdown{}, Clock: n.Clock,
				Publisher: n.Bus, Permissions: n.Permission, Sessions: n.Access, Quota: n.Accounts, BaseURL: n.BaseURL})
			v, err := lib.ThreadView(ctx, n.owner, n.art)
			mustOK(t, err)
			_, err = n.save("Plan", "one, mine", v.Draft.Revision)
			wantKind(t, "a save made from that view", err, kernel.KindConflict, "changed somewhere else")
		})
	}
}

// Drafts the server can't keep don't hold up those behind them.
func TestDraftsThatCantBeKeptDontHoldUpOthers(t *testing.T) {
	n := setupNotes(t)
	testkit.AddAccounts(t, n.Store, "o_first", "o_other", "o_second")
	for i := range 201 { // more than one batch, of accounts that each may have them
		_, err := n.Library.SaveDraft(ctx, []kernel.OwnerID{"o_first", "o_other"}[i%2], n.first("", "x", 0))
		mustOK(t, err)
	}
	n.Clock.Advance(time.Second)
	good, err := n.Library.SaveDraft(ctx, "o_second", n.first("", "done", 0))
	mustOK(t, err)
	n.Clock.Advance(library.KeepAfter)
	lib := library.NewService(library.Deps{Store: &refusingStore{n.Store.Library()}, Files: n.Files, Templates: n.Catalog,
		Renderer: testkit.Markdown{}, Clock: n.Clock, Publisher: n.Bus, Permissions: n.Permission, Sessions: n.Access, Quota: n.Accounts, BaseURL: n.BaseURL})
	if _, err := lib.KeepResting(ctx); err == nil {
		t.Fatal("the pass reports that some failed")
	}
	d, err := n.Library.Draft(ctx, "o_second", good.ID)
	mustOK(t, err)
	same(t, "the other account's canvas waits", d.Dirty, false)
}

// refusingStore stores new canvases of o_second only.
type refusingStore struct{ library.Store }

type refusingRepo struct{ library.Repo }

func (s *refusingStore) InTx(c context.Context, fn func(library.Repo) error) error {
	return s.Store.InTx(c, func(r library.Repo) error { return fn(refusingRepo{r}) })
}

func (r refusingRepo) AddThread(c context.Context, t *library.Thread) error {
	if t.Owner != "o_second" {
		return kernel.Unavailable("the disk is full")
	}
	return r.Repo.AddThread(c, t)
}
