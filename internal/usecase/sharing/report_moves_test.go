package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/legal"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A report is about a page, not about the link it had that day: after Reset
// link its owner still can't decide it or read who sent it, and taking it down
// takes down the page.
func TestAReportStaysWithThePageWhenItsLinkIsReset(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		other, _ := p.Member(t, "ada@acme.dev", account.RoleAdmin)
		c, bystander := p.make(t, sharing.PublishInput{Name: "One"}), p.make(t, sharing.PublishInput{Name: "Two"})
		report := func(link string) string {
			t.Helper()
			out, err := p.Legal.Report(ctx, legal.ReportInput{URL: link, Reason: legal.ReasonPhishing, Name: "Rita",
				Email: "rita@example.com", Details: "asks for passwords"})
			must(t, err)
			return out.ID
		}
		id, file, elsewhere := report(c.Link), report(c.Link+"/files/"+p.file.SHA256), report(bystander.Link)
		renewed, err := p.svc.RenewPage(ctx, p.ana, c.ID, c.Link)
		must(t, err)

		list, err := p.Legal.ListAs(ctx, p.ana, legal.ReportsQuery{})
		must(t, err)
		for _, r := range list.Reports {
			if !r.Own || r.Name != "" || r.Email != "" || r.Details != "" {
				t.Errorf("the page's owner reads who reported it: %+v", r)
			}
		}
		_, err = p.Legal.DecideAs(ctx, p.ana, id, legal.DecideReportInput{Action: legal.ActionReject})
		wantKind(t, err, kernel.KindForbidden, "deciding about one's own page")

		slug := slugOf(renewed.Link)
		for id, want := range map[string]string{id: "/p/" + slug, file: "/p/" + slug + "/files/" + p.file.SHA256, elsewhere: "/p/" + slugOf(bystander.Link)} {
			if r, err := p.Legal.ViewAs(ctx, other, id); err != nil || r.Path != want || r.Name != "Rita" {
				t.Errorf("the other admin reads %+v, %v; want %s", r, err, want)
			}
		}
		_, err = p.Legal.DecideAs(ctx, other, id, legal.DecideReportInput{Action: legal.ActionDisable})
		must(t, err)
		if !p.Legal.Down(renewed.Link) || p.Legal.Down(bystander.Link) {
			t.Error("the takedown is not of the reported page")
		}
	})
}
