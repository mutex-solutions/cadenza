package sharing_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// published publishes artifact on this server and returns the copy and its
// path.
func (f *fixture) published(t *testing.T, artifact string) (sharing.SentCopy, string) {
	t.Helper()
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	sent, err := f.Sharing.Publish(ctx, f.ana, artifact, sharing.PublishInput{HostID: h.ID})
	must(t, err)
	return sent, strings.TrimPrefix(sent.Link, f.BaseURL)
}

// A report says since when the page showed its version: pressing Update with
// nothing new must not make an old page look new, and a new version does.
func TestAReportSaysSinceWhenThePageShowsItsVersion(t *testing.T) {
	f := setup(t)
	sent, path := f.published(t, f.artifact)
	first := f.Clock.Now()
	update := func(version int, since time.Time) {
		t.Helper()
		_, err := f.Sharing.UpdateCopy(ctx, f.ana, sent.ID)
		must(t, err)
		shown, err := f.Sharing.CheckReportTarget(ctx, path)
		must(t, err)
		if shown.Version != version || !shown.At.Equal(since) {
			t.Fatalf("version %d since %v, want version %d since %v", shown.Version, shown.At, version, since)
		}
	}
	f.Clock.Advance(48 * time.Hour)
	update(1, first)
	_, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Plan", Summary: "new", ThreadID: f.artifact, RetryID: "r-new",
		Attachments: []library.AttachmentInput{{File: &f.file}}})
	must(t, err)
	f.Clock.Advance(48 * time.Hour)
	update(2, f.Clock.Now())
}

// The version is what the source says: other text or files under the same
// number are a change, and the time says so.
func TestOtherContentUnderTheSameVersionIsAChange(t *testing.T) {
	f := setup(t)
	f.send(t, "@chi")
	c, err := f.Store.Sharing().GetCopy(ctx, f.shared(t, f.chi)[0].ID)
	must(t, err)
	at := c.UpdatedAt
	for name, change := range map[string]func(*sharing.CopyContent){
		"nothing": func(*sharing.CopyContent) {},
		"text":    func(c *sharing.CopyContent) { c.Summary = "Type your password" },
		"files":   func(c *sharing.CopyContent) { c.Post.Attachments = nil },
	} {
		held, content := *c, c.Content
		change(&content)
		must(t, held.Replace(content, c.Origin, at.Add(time.Hour)))
		if moved := !held.UpdatedAt.Equal(at); moved != (name != "nothing") {
			t.Errorf("%s changed: the time moved %v", name, moved)
		}
	}
}

// The line a report is about can be the last one of the longest canvas.
func TestAReportKeepsTheLongestCanvasWhole(t *testing.T) {
	f := setup(t)
	const last = " the last line"
	body := strings.Repeat("ế", library.MaxCanvasBody-len(last)) + last
	draft, err := f.Library.SaveDraft(ctx, f.ana, library.DraftInput{Title: "Long canvas", Body: body})
	must(t, err)
	art, err := f.Library.PublishDraft(ctx, f.ana, library.PublishDraftInput{ID: draft.ID})
	must(t, err)
	sent, _ := f.published(t, art.ArtifactID)
	out, err := f.Legal.Report(ctx, legal.ReportInput{URL: sent.Link, Reason: legal.ReasonPhishing, Name: "Ana", Email: "ana@example.com",
		Details: "see the last line"})
	must(t, err)
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, sent.ID))
	got, err := f.Legal.ViewAs(ctx, f.ana, out.ID)
	must(t, err)
	if got.Shown.Summary != body {
		t.Fatalf("kept %d of %d bytes", len(got.Shown.Summary), len(body))
	}

	_, err = f.Sharing.Send(ctx, f.ana, art.ArtifactID, sharing.SendInput{To: "@chi"})
	must(t, err)
	must(t, f.Sharing.ReportShared(ctx, f.chi, f.shared(t, f.chi)[0].ID, "see the last line", 0))
	view, err := f.Accounts.OpenReport(ctx, f.ana, f.onlyReport(t).ID)
	must(t, err)
	if !strings.HasSuffix(view.Snapshot, last) || view.CopyState != account.CopySame {
		t.Fatalf("the snapshot has %d bytes, the copy is %q", len(view.Snapshot), view.CopyState)
	}
}

// Reporting again from a page still open at an older version adds that
// version to the open report.
func TestASecondReportAddsTheVersionSeen(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "@chi")
	id := f.shared(t, f.chi)[0].ID
	_, err := f.Library.Show(ctx, f.agent, library.ShowInput{Title: "Plan", Summary: "new", ThreadID: f.artifact, RetryID: "r-new",
		Attachments: []library.AttachmentInput{{File: &f.file}}})
	must(t, err)
	_, err = f.Sharing.UpdateCopy(ctx, f.ana, sent.ID)
	must(t, err)
	for _, step := range []struct{ seen, want int }{{2, 0}, {1, 1}, {0, 1}} {
		must(t, f.Sharing.ReportShared(ctx, f.chi, id, "rude", step.seen))
		view, err := f.Accounts.OpenReport(ctx, f.ana, f.onlyReport(t).ID)
		must(t, err)
		if view.SeenVersion != step.want {
			t.Fatalf("after a report with version %d open: seen %d, want %d", step.seen, view.SeenVersion, step.want)
		}
	}
}
