package sharing_test

import (
	"context"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Two people who were told about one page have it as the same copy. What each
// says about it is a report of their own, with their name, and the admins hear
// of both.
func TestTwoPeoplesReportsAboutOnePageStayTwo(t *testing.T) {
	p := hereOnly(t)
	c := p.make(t, sharing.PublishInput{})
	var told []kernel.OwnerID
	p.Accounts.OnReport(func(_ context.Context, _ string, by kernel.OwnerID) { told = append(told, by) })
	for _, who := range []struct {
		id     kernel.OwnerID
		handle string
	}{{p.bao, "@bao"}, {p.chi, "@chi"}} {
		p.tell(t, c.ID, who.handle)
		must(t, p.Sharing.ReportShared(ctx, who.id, p.pages(t, who.id)[0].ID, "says "+who.handle, 0))
		must(t, p.Sharing.ReportShared(ctx, who.id, p.pages(t, who.id)[0].ID, "says "+who.handle+" again", 0))
	}
	if len(told) != 2 || told[0] != p.bao || told[1] != p.chi {
		t.Errorf("the admins were told of reports by %v, want one by each", told)
	}
	list, err := p.Accounts.Reports(ctx, p.ana)
	must(t, err)
	if len(list.Reports) != 2 {
		t.Fatalf("%d reports, want one of each person", len(list.Reports))
	}
	for _, r := range list.Reports {
		other := map[string]string{"bao": "@chi", "chi": "@bao"}[r.Reporter]
		if other == "" || strings.Contains(r.Reason, other) || !strings.Contains(r.Reason, "says @"+r.Reporter+" again") {
			t.Errorf("the report of %q says %q", r.Reporter, r.Reason)
		}
	}
}

// Somebody else's long report about the same page takes no room from mine.
func TestAnotherPersonsReportLeavesMineItsRoom(t *testing.T) {
	p := hereOnly(t)
	c := p.make(t, sharing.PublishInput{})
	p.tell(t, c.ID, "@bao")
	p.tell(t, c.ID, "@chi")
	block := func(who kernel.OwnerID, why string) error {
		_, err := p.Sharing.Answer(ctx, who, p.pages(t, who)[0].ID, sharing.Answer{Decision: sharingdomain.ShareBlock, Reason: why})
		return err
	}
	for _, letter := range []string{"a", "b", "c"} {
		id := p.pages(t, p.bao)[0].ID
		must(t, block(p.bao, strings.Repeat(letter, account.MaxPersonReason)))
		_, err := p.Sharing.Undo(ctx, p.bao, id)
		must(t, err)
	}
	must(t, block(p.chi, strings.Repeat("d", account.MaxPersonReason)))
}
