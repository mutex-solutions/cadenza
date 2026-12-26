package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// textOnly sends Chi a canvas that is only text. It returns its id in Chi's
// list and Ana's id of what they sent.
func (f *fixture) textOnly(t *testing.T, body string) (id, sentID string) {
	t.Helper()
	d, err := f.Library.SaveDraft(ctx, f.ana, library.DraftInput{Title: "Notes", Body: body})
	must(t, err)
	out, err := f.Library.PublishDraft(ctx, f.ana, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	sent := f.sendOf(t, out.ArtifactID, "@chi")
	id = f.shared(t, f.chi)[0].ID
	_, err = f.Sharing.Decide(ctx, f.chi, id, sharingdomain.ShareAcceptOnce)
	must(t, err)
	return id, sent.ID
}

// onlyReport opens the one report there is.
func (f *fixture) onlyReport(t *testing.T) account.ReportView {
	t.Helper()
	list, err := f.Accounts.Reports(ctx, f.ana)
	must(t, err)
	if len(list.Reports) != 1 {
		t.Fatalf("%d reports, want 1", len(list.Reports))
	}
	open, err := f.Accounts.OpenReport(ctx, f.ana, list.Reports[0].ID)
	must(t, err)
	return open
}

// A copy nobody touched is as it was reported, whatever its text ends with.
func TestAnUntouchedCopyIsNotCalledChanged(t *testing.T) {
	for name, body := range map[string]string{
		"plain": "text", "ends with a line break": "text\n", "ends with a space": "text ",
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			id, _ := f.textOnly(t, body)
			must(t, f.Sharing.ReportShared(ctx, f.chi, id, "rude", 0))
			if open := f.onlyReport(t); open.CopyState != account.CopySame {
				t.Fatalf("a copy nobody changed is %q", open.CopyState)
			}
		})
	}
}

// A report that names no copy says nothing about one.
func TestAReportWithoutACopySaysNothingAboutOne(t *testing.T) {
	f := setup(t)
	id, err := f.Accounts.FileReport(ctx, account.NewReport{Kind: account.ReportAccount, AccountID: f.chi, Reason: "spam"})
	must(t, err)
	open, err := f.Accounts.OpenReport(ctx, f.ana, id)
	must(t, err)
	if open.CopyState != "" {
		t.Fatalf("the copy of a report without one is %q", open.CopyState)
	}
}

// The same reason twice is one reason, also when it has paragraphs.
func TestTheSameReasonInParagraphsIsAddedOnce(t *testing.T) {
	f := setup(t)
	id, _ := f.textOnly(t, "text")
	why := "Lừa đảo.\n\nHỏi mật khẩu."
	for range 3 {
		must(t, f.Sharing.ReportShared(ctx, f.chi, id, why, 0))
	}
	if n := strings.Count(f.onlyReport(t).Reason, why); n != 1 {
		t.Fatalf("the reason is there %d times, want once", n)
	}
	must(t, f.Sharing.ReportShared(ctx, f.chi, id, "Another reason.", 0))
	if got := f.onlyReport(t).Reason; !strings.HasSuffix(got, ": Another reason.") {
		t.Fatalf("a new reason was not added: %q", got)
	}
}

// A reason is counted in characters, so a long Vietnamese one reaches the
// admins whole. One that is too long is refused before anybody is blocked.
func TestALongReasonIsKeptWholeOrRefused(t *testing.T) {
	long := strings.Repeat("ế", 1000)
	for name, tell := range map[string]func(f *fixture, id, why string) error{
		"report": func(f *fixture, id, why string) error { return f.Sharing.ReportShared(ctx, f.chi, id, why, 0) },
		"block and report": func(f *fixture, id, why string) error {
			_, err := f.Sharing.Answer(ctx, f.chi, id, sharing.Answer{Decision: sharingdomain.ShareBlock, Reason: why})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			f.send(t, "@chi")
			id := f.shared(t, f.chi)[0].ID
			wantKind(t, tell(f, id, long+"ế"), kernel.KindInvalid, "a reason that would be cut")
			if len(f.shared(t, f.chi)) != 1 {
				t.Fatal("the refused answer blocked the sender")
			}
			must(t, tell(f, id, long))
			list, err := f.Accounts.Reports(ctx, f.ana)
			must(t, err)
			if len(list.Reports) != 1 || !strings.HasSuffix(list.Reports[0].Reason, ": "+long) {
				t.Fatalf("the admins read %d reports, the first with %d bytes of reason", len(list.Reports), len(list.Reports[0].Reason))
			}
		})
	}
}
