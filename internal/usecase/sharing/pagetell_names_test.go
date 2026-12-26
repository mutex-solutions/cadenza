package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Somebody who never chose a handle can tell people about a page: the one
// their app showed goes live with it, and the request and the email name it.
func TestTellingAboutAPageMakesTheKeptHandleLive(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{})
		must(t, p.Store.Sharing().SaveProfile(ctx, sharingdomain.DefaultProfile(p.ana)))
		kept := p.people(t, p.ana)
		if kept.Handle != "" || kept.Suggested == "" {
			t.Fatalf("before %+v", kept.Names)
		}
		_, err := p.svc.TellPage(ctx, p.ana, c.ID, sharing.PageTellInput{To: "@bao", As: kept.Suggested})
		must(t, err)
		p.Sharing.FinishMail()
		if got := p.pages(t, p.bao); len(got) != 1 || got[0].From.Handle != kept.Suggested {
			t.Fatalf("bao sees %+v, want a page from @%s", got, kept.Suggested)
		}
		if mail := p.Mail.Last(); !strings.HasPrefix(mail.Subject, "@"+kept.Suggested+" ") {
			t.Errorf("mailed %q", mail.Subject)
		}
	})
}

// A handle the app showed that isn't the owner's any more tells nobody: an
// account and an address alike.
func TestTellingUnderAnotherHandleTellsNobody(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{})
		for _, to := range []string{"@bao", "new@acme.dev"} {
			_, err := p.svc.TellPage(ctx, p.ana, c.ID, sharing.PageTellInput{To: to, As: "anna"})
			if reason, free := reasonOf(err); reason != kernel.ReasonHandleChanged || len(free) != 1 || free[0] != "ana" {
				t.Errorf("%s: %v, offered %v", to, err, free)
			}
		}
		p.Sharing.FinishMail()
		if got := p.pages(t, p.bao); len(got) != 0 || p.mails() != 0 {
			t.Errorf("told %+v, %d emails", got, p.mails())
		}
	})
}

// Whoever accepted a page knows who told them, as with a copy: the people
// field offers them where it offers only people one knows.
func TestWhoAcceptedAPageKnowsItsOwner(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{})
		p.tell(t, c.ID, "@bao")
		known := func() int {
			t.Helper()
			ps, err := p.Store.Sharing().KnownPeople(ctx, p.bao)
			must(t, err)
			return len(ps)
		}
		if known() != 0 {
			t.Fatal("a request alone makes nobody known")
		}
		_, err := p.Sharing.Decide(ctx, p.bao, p.pages(t, p.bao)[0].ID, sharingdomain.ShareAcceptOnce)
		must(t, err)
		if known() != 1 {
			t.Errorf("after accepting %d are known, want ana", known())
		}
	})
}
