package sharing_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// left is what the owner may still send, which their app shows them.
func (p published) left(t *testing.T) int {
	t.Helper()
	list, err := p.Sharing.Copies(ctx, p.ana, p.artifact)
	must(t, err)
	return list.Left.Copies
}

func hereOnly(t *testing.T) published {
	t.Helper()
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	return published{fixture: f, svc: f.Sharing, host: h.ID}
}

// hidden runs fn for each way chi can put a page out of sight that bao still
// has. Its owner must never learn it.
func hidden(t *testing.T, fn func(t *testing.T, p published, page string)) {
	for name, hide := range map[string]func(t *testing.T, p published, id string) error{
		"blocked": func(_ *testing.T, p published, _ string) error {
			return p.Sharing.Block(ctx, p.chi, string(p.ana), true)
		},
		"removed": func(t *testing.T, p published, id string) error {
			_, err := p.Sharing.Decide(ctx, p.chi, id, sharingdomain.ShareAcceptOnce)
			must(t, err)
			return p.Sharing.RemoveShared(ctx, p.chi, id)
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := hereOnly(t)
			c := p.make(t, sharing.PublishInput{})
			p.tell(t, c.ID, "@bao")
			p.tell(t, c.ID, "@chi")
			must(t, hide(t, p, p.pages(t, p.chi)[0].ID))
			fn(t, p, c.ID)
		})
	}
}

// Telling two people again a day later costs the same, whether they have the
// page or put it out of sight.
func TestTellingAgainNeverShowsWhoHidThePage(t *testing.T) {
	hidden(t, func(t *testing.T, p published, page string) {
		p.Clock.Advance(24 * time.Hour)
		full := p.left(t)
		p.tell(t, page, "@bao")
		bao := full - p.left(t)
		before := p.left(t)
		p.tell(t, page, "@chi")
		if chi := before - p.left(t); bao != chi {
			t.Errorf("telling again took %d of the hour's sends for who has the page, %d for who hid it", bao, chi)
		}
	})
}

// With the hour used up the answer is the same for both too.
func TestTheHoursLimitNeverShowsWhoHidThePage(t *testing.T) {
	hidden(t, func(t *testing.T, p published, page string) {
		p.useHour(t, sharingdomain.SendsPerHour)
		_, bao := p.svc.TellPage(ctx, p.ana, page, sharing.PageTellInput{To: "@bao"})
		_, chi := p.svc.TellPage(ctx, p.ana, page, sharing.PageTellInput{To: "@chi"})
		if bao != nil || chi != nil {
			t.Errorf("who has the page: %v; who hid it: %v", bao, chi)
		}
	})
}

// useHour has the owner tell n more people now.
func (p published) useHour(t *testing.T, n int) {
	t.Helper()
	for range n {
		id := kernel.NewID("c")
		must(t, p.Store.Sharing().SavePageReader(ctx, p.ana, &sharingdomain.Recipient{CopyID: id, Person: p.bao,
			State: sharingdomain.ShareDeclined, CreatedAt: p.Clock.Now(), UpdatedAt: p.Clock.Now()}))
		must(t, p.Store.Sharing().TellByHandle(ctx, id, p.bao, p.Clock.Now()))
	}
}

// Undo of a block brings a page back, also when its owner told the person
// about it once more in between.
func TestUndoOfABlockSurvivesTellingAgain(t *testing.T) {
	p := hereOnly(t)
	c := p.make(t, sharing.PublishInput{})
	p.tell(t, c.ID, "@bao")
	id := p.pages(t, p.bao)[0].ID
	_, err := p.Sharing.Decide(ctx, p.bao, id, sharingdomain.ShareBlock)
	must(t, err)
	p.tell(t, c.ID, "@bao")
	if _, err = p.Sharing.Undo(ctx, p.bao, id); err != nil {
		t.Errorf("Undo of the block: %v", err)
	}
	if got := p.pages(t, p.bao); len(got) != 1 {
		t.Errorf("after Undo: %+v", got)
	}
	people, err := p.Sharing.People(ctx, p.bao)
	must(t, err)
	if len(people.Blocked) != 0 {
		t.Error("the owner is still blocked")
	}
}

// Undo of Remove brings a page back too, when its owner told the person again
// while they were blocked.
func TestUndoOfARemovalSurvivesTellingAgainDuringABlock(t *testing.T) {
	p := hereOnly(t)
	c := p.make(t, sharing.PublishInput{})
	p.tell(t, c.ID, "@bao")
	id := p.pages(t, p.bao)[0].ID
	_, err := p.Sharing.Decide(ctx, p.bao, id, sharingdomain.ShareAcceptOnce)
	must(t, err)
	must(t, p.Sharing.RemoveShared(ctx, p.bao, id))
	must(t, p.Sharing.Block(ctx, p.bao, string(p.ana), true))
	p.tell(t, c.ID, "@bao")
	must(t, p.Sharing.Block(ctx, p.bao, string(p.ana), false))
	back, err := p.Sharing.Undo(ctx, p.bao, id)
	if err != nil || back.State != sharingdomain.ShareAccepted {
		t.Errorf("Undo of the removal: %+v %v", back, err)
	}
}

// An invite to a page is one of the hour's sends from the moment it goes out,
// next to the page itself:
// a repeat and its claim cost nothing more, in the same hour or a later one.
func TestAnInviteToAPageCountsOnce(t *testing.T) {
	p := hereOnly(t)
	c := p.make(t, sharing.PublishInput{})
	want := func(n int, when string) {
		t.Helper()
		if got := p.left(t); got != sharingdomain.SendsPerHour-n {
			t.Errorf("%s: %d sends left, want %d", when, got, sharingdomain.SendsPerHour-n)
		}
	}
	p.tell(t, c.ID, "new@acme.dev")
	first := tokenIn(t, p.Mail.Last().Text)
	want(2, "after the invite")
	p.tell(t, c.ID, "new@acme.dev")
	want(2, "told again")
	p.Clock.Advance(time.Minute)
	dan, _ := p.Member(t, "new@acme.dev", account.RoleMember)
	_, err := p.Sharing.ClaimInvite(ctx, dan, first)
	must(t, err)
	want(2, "claimed")

	p.tell(t, c.ID, "late@acme.dev")
	second := tokenIn(t, p.Mail.Last().Text)
	p.Clock.Advance(2 * time.Hour)
	eve, _ := p.Member(t, "late@acme.dev", account.RoleMember)
	_, err = p.Sharing.ClaimInvite(ctx, eve, second)
	must(t, err)
	want(0, "claimed hours later")
}

func TestNoInviteToAPageOverTheHoursLimit(t *testing.T) {
	p := hereOnly(t)
	c := p.make(t, sharing.PublishInput{})
	p.tell(t, c.ID, "new@acme.dev")
	p.useHour(t, sharingdomain.SendsPerHour-2)
	mails := len(p.Mail.Sent)
	_, err := p.svc.TellPage(ctx, p.ana, c.ID, sharing.PageTellInput{To: "more@acme.dev"})
	wantKind(t, err, kernel.KindForbidden, "an invite over the hour's limit")
	if again := p.tell(t, c.ID, "new@acme.dev"); again.State != sharingdomain.CopyInvited || len(p.Mail.Sent) != mails {
		t.Errorf("who was invited before: %+v, %d emails", again, len(p.Mail.Sent)-mails)
	}
}

// Somebody invited who signed up since has the page as a request when they are
// told again, and the first email only. Its link still works.
func TestSigningUpBetweenTwoTellsMakesNoSecondEmail(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{})
		p.tell(t, c.ID, "new@acme.dev")
		token := tokenIn(t, p.Mail.Last().Text)
		dan, _ := p.Member(t, "new@acme.dev", account.RoleMember)
		out := p.tell(t, c.ID, "new@acme.dev")
		if got := p.pages(t, dan); out.State != sharingdomain.CopyInvited || len(p.Mail.Sent) != 1 || len(got) != 1 {
			t.Errorf("told again: %+v, %d emails, requests %+v", out, len(p.Mail.Sent), got)
		}
		_, err := p.Sharing.ClaimInvite(ctx, dan, token)
		must(t, err)
		if got := p.pages(t, dan); len(got) != 1 {
			t.Errorf("after the email's link: %+v", got)
		}
	})
}
