package sharing_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// An admin closing a report with "removed" takes the copy down; one already
// gone counts as removed.
func TestTakedownRemovesTheReportedCopy(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	items := f.shared(t, f.bao)
	td := sharing.NewTakedowns(f.Store.Sharing(), f.Clock)
	must(t, td.RemoveReported(ctx, f.Store.Account(), account.Report{TargetRef: items[0].ID}, nil))
	if left := f.shared(t, f.bao); len(left) != 0 {
		t.Fatalf("still shared %+v", left)
	}
	must(t, td.RemoveReported(ctx, f.Store.Account(), account.Report{TargetRef: "c_missing"}, nil))
	_, err := f.Sharing.SharedTitle(ctx, f.bao, items[0].ID)
	wantKind(t, err, kernel.KindNotFound, "a removed copy")
}

// The admin handling a report sees whether its copy is still as reported, has
// changed (and to what) or is gone, until the report is closed.
func TestOpenReportSaysWhatBecameOfTheCopy(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "@chi")
	must(t, f.Sharing.ReportShared(ctx, f.chi, f.shared(t, f.chi)[0].ID, "rude", 0))
	reports, err := f.Accounts.Reports(ctx, f.ana)
	must(t, err)
	id := reports.Reports[0].ID
	open := func(state string) account.ReportView {
		t.Helper()
		v, err := f.Accounts.OpenReport(ctx, f.ana, id)
		must(t, err)
		if v.CopyState != state || !strings.HasPrefix(v.Snapshot, "Plan\nVersion 1\n\n") {
			t.Fatalf("want a copy that is %q: %+v", state, v)
		}
		return v
	}
	if v := open(account.CopySame); v.CopyNow != "" {
		t.Fatalf("an unchanged copy's text is the snapshot: %+v", v)
	}

	f.publish(t, f.artifact)
	_, err = f.Sharing.UpdateCopy(ctx, f.ana, sent.ID)
	must(t, err)
	if v := open(account.CopyChanged); v.CopyNow != strings.Replace(v.Snapshot, "Version 1", "Version 2", 1) {
		t.Fatalf("the present text is made as the snapshot was: %q", v.CopyNow)
	}

	must(t, f.Sharing.RemoveCopy(ctx, f.ana, sent.ID))
	if v := open(account.CopyGone); v.CopyNow != "" {
		t.Fatalf("a copy that is gone has no text: %+v", v)
	}
	must(t, f.Accounts.ResolveReport(ctx, f.ana, id, account.ReportResolveInput{Action: account.ReportDismissed}))
	open("")
}

// An update may change only the files, which the text can't tell.
func TestOpenReportSeesAnUpdateWithTheSameText(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "@chi")
	must(t, f.Sharing.ReportShared(ctx, f.chi, f.shared(t, f.chi)[0].ID, "", 0))
	reports, err := f.Accounts.Reports(ctx, f.ana)
	must(t, err)
	f.Clock.Advance(time.Minute)
	_, err = f.Sharing.UpdateCopy(ctx, f.ana, sent.ID)
	must(t, err)
	v, err := f.Accounts.OpenReport(ctx, f.ana, reports.Reports[0].ID)
	must(t, err)
	if v.CopyState != account.CopySame {
		t.Fatalf("after an update with nothing new: %+v", v)
	}
	c, err := f.Store.Sharing().GetCopy(ctx, f.shared(t, f.chi)[0].ID)
	must(t, err)
	content := c.Content
	other := *content.Post.Attachments[0].File
	other.SHA256 = strings.Repeat("0", 64) // another picture under the same name
	content.Post.Attachments = slices.Clone(content.Post.Attachments)
	content.Post.Attachments[0].File = &other
	must(t, c.Replace(content, c.Origin, f.Clock.Now()))
	must(t, f.Store.Sharing().UpdateCopy(ctx, c))
	v, err = f.Accounts.OpenReport(ctx, f.ana, reports.Reports[0].ID)
	must(t, err)
	if v.CopyState != account.CopyChanged || v.CopyNow != v.Snapshot {
		t.Fatalf("view %+v", v)
	}
}

// The present text has the snapshot's size limit.
func TestOpenReportComparesLongSnapshots(t *testing.T) {
	f := setup(t)
	f.send(t, "@chi")
	c, err := f.Store.Sharing().GetCopy(ctx, f.shared(t, f.chi)[0].ID)
	must(t, err)
	open := func(id string) account.ReportView {
		t.Helper()
		v, err := f.Accounts.OpenReport(ctx, f.ana, id)
		must(t, err)
		return v
	}
	c.Content.Summary = strings.Repeat("é", account.MaxSnapshot)
	must(t, f.Store.Sharing().UpdateCopy(ctx, c))
	id, err := f.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportCopy, AccountID: f.ana, TargetRef: c.ID,
		Snapshot: "Plan\nVersion 1\n\n" + c.Content.Summary})
	must(t, err)
	if v := open(id); v.CopyState != account.CopySame {
		t.Fatalf("a long copy that didn't change is %s", v.CopyState)
	}
	c.Content.Version = 2
	must(t, f.Store.Sharing().UpdateCopy(ctx, c))
	if v := open(id); v.CopyState != account.CopyChanged || len(v.CopyNow) > account.MaxSnapshot {
		t.Fatalf("a long copy that changed is %s with %d bytes", v.CopyState, len(v.CopyNow))
	}
}

// Reports from before an upgrade have snapshots without the version, and up to
// v0.3.2 without the files: a copy nobody touched is still no change.
func TestOpenReportWithAnOldSnapshot(t *testing.T) {
	const summary = "News\nVersion 2 is out"
	for name, snapshot := range map[string]string{
		"v0.3.2": "Plan\n\n" + summary,
		"v0.3.3": "Plan\n\n" + summary + "\n[file: a.png, image/png]",
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			f.send(t, "@chi")
			c, err := f.Store.Sharing().GetCopy(ctx, f.shared(t, f.chi)[0].ID)
			must(t, err)
			c.Content.Summary = summary
			must(t, f.Store.Sharing().UpdateCopy(ctx, c))
			id, err := f.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportAccount, AccountID: f.ana, TargetRef: c.ID, Snapshot: snapshot})
			must(t, err)
			v, err := f.Accounts.OpenReport(ctx, f.ana, id)
			must(t, err)
			if v.CopyState != account.CopySame || v.CopyNow != "" {
				t.Fatalf("an untouched copy: %+v", v)
			}

			c.UpdatedAt = f.Clock.Now().Add(time.Minute)
			must(t, f.Store.Sharing().UpdateCopy(ctx, c))
			v, err = f.Accounts.OpenReport(ctx, f.ana, id)
			must(t, err)
			if v.CopyState != account.CopyChanged || v.CopyNow != "Plan\nVersion 1\n\n"+summary+"\n[file: a.png, image/png]" {
				t.Fatalf("an updated copy: %+v", v)
			}
		})
	}
}

// New copies have one-line titles. Reports must still match an older copy as stored.
func TestOpenReportWithATitleOfTwoLines(t *testing.T) {
	f := setup(t)
	out, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Plan\nfor Q1", Summary: "**bold**",
		RetryID: kernel.NewID("r"), Attachments: []library.AttachmentInput{{File: &f.file}}})
	must(t, err)
	f.sendOf(t, out.ThreadID, "@chi")
	c, err := f.Store.Sharing().GetCopy(ctx, f.shared(t, f.chi)[0].ID)
	must(t, err)
	if c.Content.Title != "Plan for Q1" {
		t.Errorf("new copy title %q, want one line", c.Content.Title)
	}
	c.Content.Title = "Plan\nfor Q1"
	must(t, f.Store.Sharing().UpdateCopy(ctx, c))
	must(t, f.Sharing.ReportShared(ctx, f.chi, c.ID, "", 0))
	reports, err := f.Accounts.Reports(ctx, f.ana)
	must(t, err)
	v, err := f.Accounts.OpenReport(ctx, f.ana, reports.Reports[0].ID)
	must(t, err)
	if v.CopyState != account.CopySame || !strings.HasPrefix(v.Snapshot, "Plan\nfor Q1\nVersion 1\n") {
		t.Fatalf("view %+v", v)
	}
}

// A copy a report removes closes where it is open: its reader's apps hear of
// it, and the copy is gone when they read again.
func TestReadersHearThatAReportRemovedTheirCopy(t *testing.T) {
	f := setup(t)
	id, _ := f.textOnly(t, "text")
	must(t, f.Sharing.ReportShared(ctx, f.chi, id, "rude", 0))
	open := f.onlyReport(t)
	must(t, f.Accounts.ResolveReport(ctx, f.ana, open.ID, account.ReportResolveInput{Action: account.ReportRemoved}))
	evs, err := f.Store.Events().ListEvents(ctx, f.chi, 0, 1000)
	must(t, err)
	told := 0
	for _, e := range evs {
		if e.Kind == sharingdomain.EventSharedChanged && e.RefID == id {
			told++
		}
	}
	if told != 1 {
		t.Errorf("the reader's apps were told %d times", told)
	}
	_, err = f.Sharing.SharedCopy(ctx, f.chi, id)
	wantKind(t, err, kernel.KindNotFound, "reading the removed copy")
}
