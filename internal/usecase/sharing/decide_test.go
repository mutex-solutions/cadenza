package sharing_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Always accept makes the sender a contact: their waiting requests and
// later sends arrive accepted, and an opened copy shows "Opened" to them.
// Undo stops it.
func TestAlwaysAcceptAndUndo(t *testing.T) {
	f := setup(t)
	second := f.publish(t, "")
	f.send(t, "@bao")
	f.Clock.Advance(1)
	sent := f.sendOf(t, second, "@bao")
	items := f.shared(t, f.bao)
	_, err := f.Sharing.Decide(ctx, f.bao, items[0].ID, sharingdomain.ShareAcceptAlways)
	must(t, err)
	for _, it := range f.shared(t, f.bao) {
		if it.State != sharingdomain.ShareAccepted || it.Title != "Plan" {
			t.Fatalf("after always: %+v", it)
		}
	}
	_, err = f.Sharing.SharedCopy(ctx, f.bao, items[0].ID)
	must(t, err)
	opened := 0
	for _, a := range []string{f.artifact, second} {
		copies, err := f.Sharing.Copies(ctx, f.ana, a)
		must(t, err)
		for _, c := range copies.Copies {
			if c.State == sharingdomain.CopyOpened {
				opened++
			}
		}
	}
	if opened != 1 || sent.ID == "" {
		t.Fatalf("a contact's opening shows %d opened", opened)
	}
	_, err = f.Sharing.Decide(ctx, f.bao, items[0].ID, sharingdomain.ShareDecline)
	wantKind(t, err, kernel.KindConflict, "answering twice")
	_, err = f.Sharing.Undo(ctx, f.bao, items[0].ID)
	must(t, err)
	page, err := f.Sharing.Person(ctx, f.bao, string(f.ana))
	must(t, err)
	if page.Always {
		t.Fatal("undoing always accept keeps the contact")
	}
}

// Accepting once and declining look the same to the sender: the copy stays
// pending.
func TestSenderCannotTellAcceptOnceFromDecline(t *testing.T) {
	f := setup(t)
	second := f.publish(t, "")
	f.send(t, "@bao")
	f.Clock.Advance(1)
	f.sendOf(t, second, "@bao")
	items := f.shared(t, f.bao)
	_, err := f.Sharing.Decide(ctx, f.bao, items[0].ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	_, err = f.Sharing.Decide(ctx, f.bao, items[1].ID, sharingdomain.ShareDecline)
	must(t, err)
	_, err = f.Sharing.SharedCopy(ctx, f.bao, items[0].ID)
	must(t, err)
	var all []sharing.SentCopy
	for _, a := range []string{f.artifact, second} {
		copies, err := f.Sharing.Copies(ctx, f.ana, a)
		must(t, err)
		all = append(all, copies.Copies...)
	}
	if len(all) != 2 {
		t.Fatalf("copies %+v", all)
	}
	for _, c := range all {
		if c.State != sharingdomain.CopyPending {
			t.Fatalf("the sender learns an answer: %+v", c)
		}
	}
}

// Blocking via a share decision drops the sender as a contact too (like
// Settings → People → Block); Undo lifts the block without making them a
// contact again.
func TestBlockViaShareDecisionDropsTheContact(t *testing.T) {
	f := setup(t)
	f.send(t, "@chi")
	items := f.shared(t, f.chi)
	must(t, f.Sharing.Always(ctx, f.chi, string(f.ana), true))
	_, err := f.Sharing.Decide(ctx, f.chi, items[0].ID, sharingdomain.ShareBlock)
	must(t, err)
	people, err := f.Sharing.People(ctx, f.chi)
	must(t, err)
	if len(people.Contacts) != 0 || len(people.Blocked) != 1 {
		t.Fatalf("blocking via the share kept the contact: %+v", people)
	}
	_, err = f.Sharing.Undo(ctx, f.chi, items[0].ID)
	must(t, err)
	people, err = f.Sharing.People(ctx, f.chi)
	must(t, err)
	if len(people.Contacts) != 0 || len(people.Blocked) != 0 {
		t.Fatalf("undo brought back the contact or block: %+v", people)
	}
}

// A declined or blocked share does not pass for visible: its title, content
// and files stay hidden, while Undo still brings it back.
func TestHiddenShareDoesNotLeakTitleOrContent(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	items := f.shared(t, f.bao)
	_, err := f.Sharing.Decide(ctx, f.bao, items[0].ID, sharingdomain.ShareDecline)
	must(t, err)
	assertShareHidden(t, f, f.bao, items[0].ID)
	_, err = f.Sharing.Undo(ctx, f.bao, items[0].ID)
	must(t, err)
	if back := f.shared(t, f.bao); len(back) != 1 {
		t.Fatalf("undo brings the declined share back: %+v", back)
	}
	_, err = f.Sharing.Decide(ctx, f.bao, items[0].ID, sharingdomain.ShareBlock)
	must(t, err)
	assertShareHidden(t, f, f.bao, items[0].ID)
	_, err = f.Sharing.Undo(ctx, f.bao, items[0].ID)
	must(t, err)
}

func assertShareHidden(t *testing.T, f *fixture, owner kernel.OwnerID, id string) {
	t.Helper()
	if _, err := f.Sharing.SharedTitle(ctx, owner, id); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("title of a hidden share: %v", err)
	}
	if _, err := f.Sharing.SharedCopy(ctx, owner, id); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("content of a hidden share: %v", err)
	}
	if _, err := f.Sharing.SharedFile(ctx, owner, id, f.file.SHA256); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("file of a hidden share: %v", err)
	}
}

// Block and report hides everything the sender sent, tells the admins
// with a snapshot, and a later send fails quietly.
func TestBlockAndReport(t *testing.T) {
	f := setup(t)
	f.send(t, "@chi")
	items := f.shared(t, f.chi)
	_, err := f.Sharing.Decide(ctx, f.chi, items[0].ID, sharingdomain.ShareBlock)
	must(t, err)
	if left := f.shared(t, f.chi); len(left) != 0 {
		t.Fatalf("blocked %+v", left)
	}
	reports, err := f.Accounts.Reports(ctx, f.ana)
	must(t, err)
	if len(reports.Reports) != 1 || reports.Reports[0].Kind != account.ReportAccount || reports.Reports[0].Reporter != "chi" {
		t.Fatalf("reports %+v", reports)
	}
	if s := f.sendOf(t, f.publish(t, ""), "@chi"); s.State != sharingdomain.CopyPending || len(f.shared(t, f.chi)) != 0 {
		t.Fatalf("a blocked send %+v", s)
	}
	_, err = f.Sharing.Decide(ctx, f.chi, "c_missing", sharingdomain.ShareAcceptOnce)
	wantKind(t, err, kernel.KindNotFound, "a share that isn't theirs")
}

func TestBlockAndReportKeepsTheReason(t *testing.T) {
	f := setup(t)
	f.send(t, "@chi")
	items := f.shared(t, f.chi)
	var told []string
	f.Accounts.OnReport(func(_ context.Context, id string, by kernel.OwnerID) {
		if by != f.chi {
			t.Errorf("reported by %s", by)
		}
		told = append(told, id)
	})
	_, err := f.Sharing.Answer(ctx, f.chi, items[0].ID, sharing.Answer{Decision: sharingdomain.ShareBlock, Reason: "  spam, again  "})
	must(t, err)
	reports, err := f.Accounts.Reports(ctx, f.ana)
	must(t, err)
	if len(reports.Reports) != 1 || reports.Reports[0].Reason != "Blocked and reported by the person it was sent to: spam, again" {
		t.Fatalf("reports %+v", reports)
	}
	if len(told) != 1 || told[0] != reports.Reports[0].ID {
		t.Fatalf("the admins were told about %v", told)
	}
}

func TestReportShared(t *testing.T) {
	f := setup(t)
	f.send(t, "@chi")
	id := f.shared(t, f.chi)[0].ID
	_, err := f.Sharing.Decide(ctx, f.chi, id, sharingdomain.ShareAcceptOnce)
	must(t, err)
	told := 0
	f.Accounts.OnReport(func(context.Context, string, kernel.OwnerID) { told++ })
	must(t, f.Sharing.ReportShared(ctx, f.chi, id, " rude ", 1))
	must(t, f.Sharing.ReportShared(ctx, f.chi, id, "again", 1)) // no second report while the first is open
	must(t, f.Sharing.ReportShared(ctx, f.chi, id, "again", 1))
	if told != 1 {
		t.Fatalf("the admins were told %d times about one copy", told)
	}
	reports, err := f.Accounts.Reports(ctx, f.ana)
	must(t, err)
	if len(reports.Reports) != 1 || reports.Reports[0].Kind != account.ReportCopy ||
		reports.Reports[0].Reason != "Reported by the person it was sent to: rude\n\nReported by the person it was sent to: again" {
		t.Fatalf("reports %+v", reports)
	}
	if got := f.shared(t, f.chi); len(got) != 1 || got[0].State != sharingdomain.ShareAccepted {
		t.Fatalf("a report must leave the copy as it was: %+v", got)
	}
	wantKind(t, f.Sharing.ReportShared(ctx, f.bao, id, "", 0), kernel.KindNotFound, "someone else's copy")
	wantKind(t, f.Sharing.ReportShared(ctx, f.chi, id, strings.Repeat("ế", 1001), 0), kernel.KindInvalid, "a reason that would be cut")
	if reports.Reports[0].Title != "A copy sent to a person" {
		t.Fatalf("every admin sees the title, so it must not be the copy's: %q", reports.Reports[0].Title)
	}
	open, err := f.Accounts.OpenReport(ctx, f.ana, reports.Reports[0].ID)
	must(t, err)
	if !strings.HasPrefix(open.Snapshot, "Plan\nVersion 1\n\n") || open.CopyState != account.CopySame || open.Artifact {
		t.Fatalf("snapshot %q, copy %q", open.Snapshot, open.CopyState)
	}
	if open.ShownAt != kernel.Millis(f.Clock.Now()) || open.SeenVersion != 0 {
		t.Fatalf("version 1 reported by someone who saw it: since %d, seen %d", open.ShownAt, open.SeenVersion)
	}
}

// A copy that holds something else by now is news to the admins, who also
// learn that the first report isn't about what is there any more.
func TestReportingACopyThatChangedIsANewReport(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "@chi")
	id := f.shared(t, f.chi)[0].ID
	told := 0
	f.Accounts.OnReport(func(context.Context, string, kernel.OwnerID) { told++ })
	must(t, f.Sharing.ReportShared(ctx, f.chi, id, "rude", 1))
	first := f.onlyReport(t).ID
	_, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Other plan", Summary: "new", ThreadID: f.artifact, RetryID: "r-other",
		Attachments: []library.AttachmentInput{{File: &f.file}}})
	must(t, err)
	f.Clock.Advance(time.Hour)
	_, err = f.Sharing.UpdateCopy(ctx, f.ana, sent.ID)
	must(t, err)
	updated := kernel.Millis(f.Clock.Now())
	f.Clock.Advance(time.Hour)
	must(t, f.Sharing.ReportShared(ctx, f.chi, id, "", 1))
	if told != 2 {
		t.Fatalf("the admins were told %d times about a copy that changed once", told)
	}
	open, err := f.Accounts.OpenReport(ctx, f.ana, first)
	must(t, err)
	if !strings.HasPrefix(open.Snapshot, "Plan\nVersion 1\n\n") || open.CopyState != account.CopyChanged {
		t.Fatalf("after the sender changed the copy: snapshot %q, copy %q", open.Snapshot, open.CopyState)
	}
	reports, err := f.Accounts.Reports(ctx, f.ana)
	must(t, err)
	open, err = f.Accounts.OpenReport(ctx, f.ana, reports.Reports[0].ID)
	must(t, err)
	if !strings.HasPrefix(open.Snapshot, "Plan\nVersion 2\n\nnew") || open.ShownAt != updated || open.SeenVersion != 1 {
		t.Fatalf("the report of the changed copy: %q since %d (want %d), seen %d", open.Snapshot, open.ShownAt, updated, open.SeenVersion)
	}
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, sent.ID))
	open, err = f.Accounts.OpenReport(ctx, f.ana, first)
	must(t, err)
	if open.CopyState != account.CopyGone {
		t.Fatalf("after the sender took the copy back: copy %q", open.CopyState)
	}
}
