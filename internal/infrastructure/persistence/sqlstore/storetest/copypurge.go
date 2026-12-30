package storetest

// What a removed copy held goes after the grace period, and nothing else does.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func copyPurgeTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"CopyPurge":           testCopyPurge,
		"CopyPurgeReported":   testCopyPurgeReported,
		"CopyPurgeTakenDown":  testCopyPurgeTakenDown,
		"CopyPurgeBacklog":    testCopyPurgeBacklog,
		"CopyPurgeSentAgain":  testCopyPurgeSentAgain,
		"CopyPurgeStops":      testCopyPurgeStops,
		"CopyPurgeTimeLimit":  testCopyPurgeTimeLimit,
		"CopyPurgeTwoCopies":  testCopyPurgeTwoCopies,
		"CopyPurgeUnrecorded": testCopyPurgeUnrecorded,
		"CopyPurgeMentioned":  testCopyPurgeMentioned,
		"CopyPurgeFailures":   testCopyPurgeFailures,
		"CopyPurgeLiveCopy":   testCopyPurgeLiveCopy,
	}
}

func (w *fileWorld) sharingOver(st sharing.Store, f sharing.Files) *sharing.Service {
	return sharing.NewService(sharing.Deps{Store: st, Files: f, Renderer: plainText{}, Clock: w.clock,
		Publisher: eventlog.NewBus(0), Accounts: publicMode{}})
}

// received is a public copy with the files, as another server sends it.
func (w *fileWorld) received(t *testing.T, refs ...media.FileRef) *sharing.Copy {
	t.Helper()
	in := sharing.IncomingCopy{Audience: sharingdomain.AudiencePublic, Origin: sharing.CopyOrigin{ArtifactID: "t_far", Version: 1},
		Content: sharing.CopyContent{Title: "zebra", Version: 1, Summary: "zebra"}}
	for i := range refs {
		in.Content.Post.Attachments = append(in.Content.Post.Attachments, library.AttachmentView{File: &refs[i]})
	}
	return w.receive(t, in)
}

func (w *fileWorld) receive(t *testing.T, in sharing.IncomingCopy) *sharing.Copy {
	t.Helper()
	out, err := w.sharingOver(w.s.Sharing(), w.files).Receive(ctx, &sharingdomain.HostKey{ID: "hk_1", Owner: owner}, in)
	must(t, err)
	c, err := w.s.Sharing().GetCopy(ctx, out.ID)
	must(t, err)
	return c
}

func (w *fileWorld) remove(t *testing.T, c *sharing.Copy) {
	t.Helper()
	must(t, w.s.Sharing().RemoveCopy(ctx, c.ID, w.clock.Now()))
}

// sweepCopies runs the sweep of removed copies and wants it to empty n.
func (w *fileWorld) sweepCopies(t *testing.T, n int) {
	t.Helper()
	got, err := w.sharingOver(w.s.Sharing(), w.files).Sweep(ctx)
	must(t, err)
	if got != n {
		t.Fatalf("the sweep emptied %d copies, want %d", got, n)
	}
}

func (w *fileWorld) hasText(t *testing.T, c *sharing.Copy) bool {
	t.Helper()
	got, err := w.s.Sharing().GetCopy(ctx, c.ID)
	must(t, err)
	return got.Content.Title != "" || got.Content.Summary != "" || len(got.Content.Post.Attachments) > 0
}

// The text and the files only the copy used go 7 days after the removal, not
// before. The row stays, so its link and its source still find it removed.
func testCopyPurge(t *testing.T, s Store) {
	w := newFileWorld(s)
	own, preview, posted, copied, foreign := w.stored(t, "own"), w.stored(t, "preview"), w.stored(t, "posted"), w.stored(t, "copied"), w.stored(t, "foreign")
	own.PreviewSHA256 = preview.SHA256
	w.artifact(t, posted)
	live := w.received(t, copied)
	must(t, s.Files().SaveFile(ctx, &files.Record{Owner: "o_other", SHA256: foreign.SHA256, Size: foreign.Size, Type: foreign.Type,
		Name: foreign.Name, CreatedAt: t0}))
	c := w.received(t, own, posted, copied, foreign)
	w.remove(t, c)
	removedAt := w.clock.Now()

	w.clock.Advance(library.DeleteGrace - time.Millisecond)
	w.sweepCopies(t, 0)
	w.wantKept(t, own, preview, posted, copied, foreign)
	if !w.hasText(t, c) {
		t.Fatal("the text went before the grace period ended")
	}

	w.clock.Advance(time.Millisecond)
	w.sweepCopies(t, 1)
	w.wantGone(t, own, preview)
	w.wantKept(t, posted, copied)
	if _, bytes, _ := w.blobs.Stat(ctx, foreign.SHA256); w.recorded(t, foreign) || !bytes {
		t.Fatalf("a file another account has: this account's record left %v, bytes left %v", w.recorded(t, foreign), bytes)
	}
	if w.hasText(t, c) || !w.hasText(t, live) {
		t.Fatal("the removed copy must be empty and the live one untouched")
	}
	got, err := s.Sharing().GetCopyBySlug(ctx, c.Slug)
	must(t, err)
	if !got.Removed() || !got.RemovedAt.Equal(removedAt) || got.Origin != c.Origin || got.KeyID != c.KeyID || got.Owner != owner {
		t.Fatalf("what is left of the copy: %+v", got)
	}
	w.sweepCopies(t, 0)
}

// A copy holds its files until it is emptied: one removed later keeps the file
// they share for its own 7 days, from the purges of copies and of artifacts.
func testCopyPurgeTwoCopies(t *testing.T, s Store) {
	w := newFileWorld(s)
	ref := w.stored(t, "shared")
	id, _ := w.artifact(t, ref)
	first, second := w.received(t, ref), w.received(t, ref)
	must(t, w.lib.Delete(ctx, owner, id))
	w.remove(t, first)
	w.clock.Advance(6 * 24 * time.Hour)
	w.remove(t, second)

	w.clock.Advance(24 * time.Hour)
	w.sweepCopies(t, 1)
	w.sweep(t, 1)
	w.wantKept(t, ref)
	if w.hasText(t, first) || !w.hasText(t, second) {
		t.Fatal("only the copy removed 7 days ago is due")
	}
	w.clock.Advance(6 * 24 * time.Hour)
	w.sweepCopies(t, 1)
	w.wantGone(t, ref)
}

// A file a copy only names in its text goes with it too, also when an artifact's
// purge left it for the copy, and stays while anything else uses it.
func testCopyPurgeMentioned(t *testing.T, s Store) {
	w := newFileWorld(s)
	left, used := w.stored(t, "left"), w.stored(t, "used")
	id, _ := w.artifact(t, left)
	w.artifact(t, used)
	c := w.receive(t, sharing.IncomingCopy{Audience: sharingdomain.AudiencePublic, Content: sharing.CopyContent{Title: "copy", Version: 1,
		Summary: "![a](" + library.FileScheme + left.SHA256 + ") ![b](" + library.FileScheme + used.SHA256 + ")"}})
	must(t, w.lib.Delete(ctx, owner, id))
	w.remove(t, c)
	w.clock.Advance(library.DeleteGrace)
	w.sweep(t, 1)
	w.wantKept(t, left, used)
	w.sweepCopies(t, 1)
	w.wantGone(t, left)
	w.wantKept(t, used)
}

// A file of a live artifact that is on record nowhere, only in its content.
func testCopyPurgeUnrecorded(t *testing.T, s Store) {
	w := newFileWorld(s)
	ref := w.stored(t, "only in data")
	w.dataOnly(t, "Unrecorded", ref)
	w.remove(t, w.received(t, ref))
	w.clock.Advance(library.DeleteGrace)
	w.sweepCopies(t, 1)
	w.wantKept(t, ref)
}

// The store empties only a removed copy, whatever it is asked.
func testCopyPurgeLiveCopy(t *testing.T, s Store) {
	w := newFileWorld(s)
	ref := w.stored(t, "live")
	c := w.received(t, ref)
	must(t, s.Sharing().InTx(ctx, func(r sharing.Repo) error {
		_, err := r.PurgeCopy(ctx, sharing.RemovedCopy{ID: c.ID, Owner: owner}, []string{ref.SHA256}, library.ContentFiles{})
		return err
	}))
	w.wantKept(t, ref)
	if !w.hasText(t, c) {
		t.Fatal("a live copy was emptied")
	}
}

// A report keeps a removed copy whole, also from the purge of an artifact
// with the same file, until it is settled; then the next sweep empties it.
func testCopyPurgeReported(t *testing.T, s Store) {
	w := newFileWorld(s)
	fileReport := func(fill func(r *legal.Report, c *sharing.Copy), status, settled string) func(c *sharing.Copy) func() {
		return func(c *sharing.Copy) func() {
			r := &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonOther, Path: "/p/" + c.Slug, Status: status, CreatedAt: t0}
			fill(r, c)
			must(t, s.Legal().CreateReport(ctx, r))
			return func() {
				r.Status = settled
				must(t, s.Legal().UpdateReport(ctx, r, status))
			}
		}
	}
	reported := func(path func(c *sharing.Copy) string, status, settled string) func(c *sharing.Copy) func() {
		return fileReport(func(r *legal.Report, c *sharing.Copy) { r.Path = path(c) }, status, settled)
	}
	page := func(c *sharing.Copy) string { return "/p/" + c.Slug }
	person := func(c *sharing.Copy) string { return "/s/" + c.Slug }
	file := func(c *sharing.Copy) string {
		return "/p/" + c.Slug + "/files/" + c.Content.Post.Attachments[0].File.SHA256
	}
	// People paste the address of a picture into what they write.
	inDetails := func(r *legal.Report, c *sharing.Copy) { r.Details = "This picture: https://cadenza.example" + file(c) }
	inCounter := func(r *legal.Report, c *sharing.Copy) {
		r.Counter = &legal.Counter{Name: "Ana", Details: "I took it myself: " + file(c), At: t0, RestoreAfter: t0}
	}
	for name, report := range map[string]func(c *sharing.Copy) func(){
		"waiting":           reported(page, legal.ReportReceived, legal.ReportRejected),
		"sent to a person":  reported(person, legal.ReportDisabled, legal.ReportRestored),
		"about a file":      reported(file, legal.ReportReceived, legal.ReportRejected),
		"in its words":      fileReport(inDetails, legal.ReportReceived, legal.ReportRejected),
		"in the answer":     fileReport(inCounter, legal.ReportCountered, legal.ReportUpheld),
		"taken down":        reported(page, legal.ReportDisabled, legal.ReportRestored),
		"counter-notice":    reported(page, legal.ReportCountered, legal.ReportUpheld),
		"from a person":     w.personReport(t, account.ReportDismissed),
		"removed by admins": w.personReport(t, account.ReportRemoved),
	} {
		t.Run(name, func(t *testing.T) {
			ref := w.stored(t, name)
			id, _ := w.artifact(t, ref)
			c := w.received(t, ref)
			settle := report(c)
			must(t, w.lib.Delete(ctx, owner, id))
			w.remove(t, c)
			w.clock.Advance(library.DeleteGrace)
			w.sweep(t, 1)
			w.sweepCopies(t, 0)
			w.wantKept(t, ref)
			if !w.hasText(t, c) {
				t.Fatal("the text went while a report was open")
			}
			settle()
			w.sweepCopies(t, 1)
			w.wantGone(t, ref)
		})
	}
	testReportKeepsEscaped(t, w)
}

// personReport files a report from someone signed in and returns how it closes.
func (w *fileWorld) personReport(t *testing.T, action string) func(c *sharing.Copy) func() {
	return func(c *sharing.Copy) func() {
		var snapshot string
		if f := c.Content.Post.Attachments[0].File; f != nil {
			snapshot = "![](file:" + f.SHA256 + ")" // a picture in the text the report keeps
		}
		r := &account.Report{ID: kernel.NewID("rp"), Kind: account.ReportCopy, AccountID: owner, TargetRef: c.ID,
			Snapshot: "zebra\nVersion 1\n\n" + snapshot,
			Status:   account.ReportOpen, CreatedAt: t0}
		must(t, w.s.Account().CreateAccountReport(ctx, r))
		return func() {
			_, err := w.s.Account().CloseAccountReport(ctx, r.ID, "", action, "", t0)
			must(t, err)
		}
	}
}

// A copy a report keeps also keeps a file its data spells with escapes.
func testReportKeepsEscaped(t *testing.T, w *fileWorld) {
	ref := w.stored(t, "escaped")
	id, _ := w.artifact(t, ref)
	view := `{"template":"sheet","version":1,"slots":[{"name":"shot","block":"image","value":{"file":` + spellings(ref)["all digits escaped"] + `}}]}`
	c := w.receive(t, sharing.IncomingCopy{Audience: sharingdomain.AudiencePublic, Content: sharing.CopyContent{Title: "copy", Version: 1,
		Post: library.PostView{Attachments: []library.AttachmentView{{Template: "sheet", Data: json.RawMessage(view)}}}}})
	settle := w.personReport(t, account.ReportDismissed)(c)
	must(t, w.lib.Delete(ctx, owner, id))
	w.remove(t, c)
	w.clock.Advance(library.DeleteGrace)
	w.sweep(t, 1)
	w.wantKept(t, ref)
	settle()
	w.sweepCopies(t, 1)
	w.wantGone(t, ref)
}

// A takedown is not a removal: an admin can restore the copy, however late.
func testCopyPurgeTakenDown(t *testing.T, s Store) {
	w := newFileWorld(s)
	ref := w.stored(t, "down")
	c := w.received(t, ref)
	must(t, s.Legal().CreateReport(ctx, &legal.Report{ID: kernel.NewID("rp"), Reason: legal.ReasonOther, Path: "/p/" + c.Slug,
		Status: legal.ReportUpheld, CreatedAt: t0}))
	w.clock.Advance(100 * library.DeleteGrace)
	w.sweepCopies(t, 0)
	w.wantKept(t, ref)
	if !w.hasText(t, c) {
		t.Fatal("a copy that was only taken down lost its text")
	}
}

// Everything removed before an upgrade is due at once: one sweep gets through
// more than it reads in one step.
func testCopyPurgeBacklog(t *testing.T, s Store) {
	w := newFileWorld(s)
	const backlog = 201
	for range backlog {
		w.remove(t, w.received(t))
	}
	w.clock.Advance(library.DeleteGrace)
	w.sweepCopies(t, backlog)
	w.sweepCopies(t, 0)
}

// slowTx is a store where every transaction and every search takes a while.
type slowTx struct {
	sharing.Store
	w      *fileWorld
	took   time.Duration
	search time.Duration
}

func (s slowTx) SearchContent(c context.Context, o kernel.OwnerID, sha256s []string) (library.ContentFiles, error) {
	s.w.clock.Advance(s.search)
	return s.Store.SearchContent(c, o, sha256s)
}

func (s slowTx) InTx(c context.Context, fn func(sharing.Repo) error) error {
	s.w.clock.Advance(s.took)
	return s.Store.InTx(c, fn)
}

// A sweep stops after about a minute, always after at least one copy, and the
// next one goes on. Each account has a search of its own.
func testCopyPurgeTimeLimit(t *testing.T, s Store) {
	w := newFileWorld(s)
	for range 6 {
		w.remove(t, w.received(t))
	}
	for _, other := range []kernel.OwnerID{"o_2", "o_3"} {
		c, err := sharing.NewCopy(other, sharingdomain.AudiencePublic, sharing.CopyContent{Title: "x", Version: 1}, sharing.CopyOrigin{}, w.clock.Now())
		must(t, err)
		must(t, s.Sharing().CreateCopy(ctx, c))
		w.clock.Advance(time.Millisecond)
		w.remove(t, c)
	}
	w.clock.Advance(library.DeleteGrace)
	for _, step := range []struct {
		took, search time.Duration
		want         int
	}{{time.Hour, 0, 1}, {0, time.Hour, 1}, {25 * time.Second, 0, 3}, {time.Second, 0, 3}} {
		n, err := w.sharingOver(slowTx{s.Sharing(), w, step.took, step.search}, w.files).Sweep(ctx)
		must(t, err)
		if n != step.want {
			t.Fatalf("with %s for each copy and %s for each search a sweep emptied %d, want %d", step.took, step.search, n, step.want)
		}
	}
}

// The same file sent again before the purge, up to the last moment, keeps it.
func testCopyPurgeSentAgain(t *testing.T, s Store) {
	w := newFileWorld(s)
	early, late := w.stored(t, "early"), w.stored(t, "late")
	first := w.received(t, early, late)
	w.remove(t, first)
	w.clock.Advance(library.DeleteGrace / 2)
	again := w.received(t, early)
	w.clock.Advance(library.DeleteGrace / 2)
	racing := &beforeTx{s.Sharing(), func() { w.received(t, late) }}
	n, err := w.sharingOver(racing, w.files).Sweep(ctx)
	must(t, err)
	if n != 1 || w.hasText(t, first) || !w.hasText(t, again) {
		t.Fatalf("emptied %d copies, want only the removed one", n)
	}
	w.wantKept(t, early, late)
}

// brokenCopies is a store that can't purge some copies. It counts the tries.
type brokenCopies struct {
	sharing.Store
	broken map[string]int
}

func (b brokenCopies) InTx(c context.Context, fn func(sharing.Repo) error) error {
	return b.Store.InTx(c, func(r sharing.Repo) error { return fn(brokenRepo{r, b.broken}) })
}

type brokenRepo struct {
	sharing.Repo
	broken map[string]int
}

func (b brokenRepo) PurgeCopy(c context.Context, x sharing.RemovedCopy, sha256s []string, content library.ContentFiles) ([]string, error) {
	if _, ok := b.broken[x.ID]; ok {
		b.broken[x.ID]++
		return nil, errLost
	}
	return b.Repo.PurgeCopy(c, x, sha256s, content)
}

// A whole batch of copies that can't be purged, the oldest there are: each is
// tried once in a sweep, and those behind them get their turn. Copies removed
// at the same moment are told apart by their id.
func testCopyPurgeFailures(t *testing.T, s Store) {
	w := newFileWorld(s)
	broken := map[string]int{}
	for range 100 {
		c := w.received(t)
		w.remove(t, c)
		broken[c.ID] = 0
	}
	w.clock.Advance(time.Second)
	const healthy = 150
	for range healthy {
		w.remove(t, w.received(t))
	}
	w.clock.Advance(library.DeleteGrace)
	n, err := w.sharingOver(brokenCopies{s.Sharing(), broken}, w.files).Sweep(ctx)
	if n != healthy || !errors.Is(err, errLost) {
		t.Fatalf("emptied %d copies (%v), want the %d behind the broken ones and their errors", n, err, healthy)
	}
	for id, tries := range broken {
		if tries != 1 {
			t.Fatalf("copy %s was tried %d times in one sweep", id, tries)
		}
	}
	w.sweepCopies(t, len(broken))
}

// failedPurge is a store whose transactions are lost when they end.
type failedPurge struct{ sharing.Store }

var errLost = errors.New("the server stopped")

func (f failedPurge) InTx(c context.Context, fn func(sharing.Repo) error) error {
	return f.Store.InTx(c, func(r sharing.Repo) error { return errors.Join(fn(r), errLost) })
}

// A sweep that stops before its transaction ends changes nothing; one that
// stops before storage deleted the bytes leaves them to the next sweep.
func testCopyPurgeStops(t *testing.T, s Store) {
	w := newFileWorld(s)
	ref := w.stored(t, "stopped")
	c := w.received(t, ref)
	w.remove(t, c)
	w.clock.Advance(library.DeleteGrace)
	if n, err := w.sharingOver(failedPurge{s.Sharing()}, w.files).Sweep(ctx); n != 0 || !errors.Is(err, errLost) {
		t.Fatalf("a lost transaction: %d copies, %v", n, err)
	}
	w.wantKept(t, ref)
	if !w.hasText(t, c) {
		t.Fatal("the text went without its transaction")
	}

	stuck := files.NewService(s.Files(), lateBlobs{w.blobs}, w.clock)
	if n, err := w.sharingOver(s.Sharing(), stuck).Sweep(ctx); n != 1 || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("storage out of reach: %d copies, %v", n, err)
	}
	if w.hasText(t, c) || w.recorded(t, ref) {
		t.Fatal("the copy was not purged")
	}
	w.sweep(t, 0)
	w.wantGone(t, ref)
}
