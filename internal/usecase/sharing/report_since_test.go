package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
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
	list, err := f.Accounts.Reports(ctx)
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
			must(t, f.Sharing.ReportShared(ctx, f.chi, id, "rude"))
			if open := f.onlyReport(t); open.Since != "" {
				t.Fatalf("since %q for a copy nobody changed", open.Since)
			}
		})
	}
}

// A report from v0.3.3 has a snapshot without the version line. After the
// upgrade its copy is called changed only when its text is another one.
func TestAReportFromBeforeTheUpgradeIsComparedByItsText(t *testing.T) {
	for snapshot, want := range map[string]string{"Notes\n\ntext": "", "Notes\n\nanother text": account.ReportedChanged} {
		t.Run("since "+want, func(t *testing.T) {
			f := setup(t)
			id, sent := f.textOnly(t, "text")
			must(t, f.Sharing.ReportShared(ctx, f.chi, id, "rude"))
			now, err := f.Store.Account().GetAccountReport(ctx, f.onlyReport(t).ID)
			must(t, err)
			old, err := f.Accounts.FileReport(ctx, account.NewReport{Kind: now.Kind, AccountID: now.AccountID, TargetRef: now.TargetRef,
				Reason: "rude", Snapshot: snapshot})
			must(t, err)
			since := func() string {
				t.Helper()
				open, err := f.Accounts.OpenReport(ctx, f.ana, old)
				must(t, err)
				return open.Since
			}
			if got := since(); got != want {
				t.Fatalf("snapshot %q: since %q, want %q", snapshot, got, want)
			}
			must(t, f.Sharing.RemoveCopy(ctx, f.ana, sent))
			if got := since(); got != account.ReportedGone {
				t.Fatalf("snapshot %q: since %q after the copy was removed", snapshot, got)
			}
		})
	}
}

// The same reason twice is one reason, also when it has paragraphs.
func TestTheSameReasonInParagraphsIsAddedOnce(t *testing.T) {
	f := setup(t)
	id, _ := f.textOnly(t, "text")
	why := "Lừa đảo.\n\nHỏi mật khẩu."
	for range 3 {
		must(t, f.Sharing.ReportShared(ctx, f.chi, id, why))
	}
	if n := strings.Count(f.onlyReport(t).Reason, why); n != 1 {
		t.Fatalf("the reason is there %d times, want once", n)
	}
	must(t, f.Sharing.ReportShared(ctx, f.chi, id, "Another reason."))
	if got := f.onlyReport(t).Reason; !strings.HasSuffix(got, ": Another reason.") {
		t.Fatalf("a new reason was not added: %q", got)
	}
}
