package sharing_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Whoever has an email address, giving them something is answered the same.

// addresses are emails of people who stand differently to Ana.
var addresses = []string{"nobody@example.com", "asks@example.com", "always@example.com", "blocked@example.com",
	"suspended@example.com", "stopped@example.com", "stoppedtoo@example.com"}

func (p published) everybody(t *testing.T) {
	t.Helper()
	p.Person(t, "asks")
	always, _ := p.Person(t, "always")
	must(t, p.Sharing.Always(ctx, always, string(p.ana), true))
	blocked, _ := p.Person(t, "blocked")
	must(t, p.Sharing.Block(ctx, blocked, string(p.ana), true))
	suspended, _ := p.Person(t, "suspended")
	must(t, p.Accounts.Suspend(ctx, p.ana, suspended, account.SuspendInput{Suspended: true}))
	p.Person(t, "stopped")
	for _, to := range []string{"stopped@example.com", "stoppedtoo@example.com"} {
		must(t, p.Accounts.StopInvitesTo(ctx, to))
	}
}

// at is what the owner may still send on the server that has the people.
func (p published) at(t *testing.T) sharing.SendsLeft {
	t.Helper()
	list, err := p.Sharing.Copies(ctx, p.ana, p.artifact)
	must(t, err)
	return *list.Left
}

func (p published) sendTo(to, artifact string) (sharing.SentCopy, error) {
	in := sharing.SendInput{To: to}
	if p.w != nil {
		in.HostID = p.host
	}
	c, err := p.svc.Send(ctx, p.ana, artifact, in)
	p.Sharing.FinishMail()
	return c, err
}

func TestAnEmailIsAnsweredTheSameWhoeverHasIt(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		p.everybody(t)
		page := p.make(t, sharing.PublishInput{})
		cost := func(what, to string, do func()) {
			t.Helper()
			before := p.at(t)
			do()
			after := p.at(t)
			if after.Copies != before.Copies-1 || after.Invites != before.Invites-1 {
				t.Errorf("%s %s: %+v left of %+v", what, to, after, before)
			}
		}
		for _, to := range addresses {
			cost("told", to, func() {
				if out := p.tell(t, page.ID, to); out != (sharing.PageTold{To: to, State: sharingdomain.CopyInvited}) {
					t.Errorf("told %s: %+v", to, out)
				}
			})
			cost("sent", to, func() {
				if c, err := p.sendTo(to, p.artifact); err != nil || c.State != sharingdomain.CopyInvited || c.To != to || c.NoMail {
					t.Errorf("sent %s: %+v %v", to, c, err)
				}
			})
			before := p.at(t)
			if out := p.tell(t, page.ID, to); out.State != sharingdomain.CopyInvited || p.at(t) != before {
				t.Errorf("told %s again: %+v, %+v left of %+v", to, out, p.at(t), before)
			}
		}
		p.Clock.Advance(sharingdomain.InviteTTL + time.Hour)
		for _, c := range copiesOf(t, p.svc, p.fixture) {
			if c.Audience == sharingdomain.AudiencePerson && c.State != sharingdomain.CopyInvited {
				t.Errorf("%s is listed as %q later", c.To, c.State)
			}
		}
	})
}

// With the day's emails used up, and where only some domains may be invited,
// every address is refused alike.
func TestAnEmailIsRefusedTheSameWhoeverHasIt(t *testing.T) {
	refused := func(t *testing.T, p published, page string) {
		t.Helper()
		var said []string
		for _, to := range addresses {
			_, told := p.svc.TellPage(ctx, p.ana, page, sharing.PageTellInput{To: to})
			_, sent := p.sendTo(to, p.artifact)
			said = append(said, fmt.Sprint(told), fmt.Sprint(sent))
			wantKind(t, told, kernel.KindForbidden, "telling "+to)
			wantKind(t, sent, kernel.KindForbidden, "sending to "+to)
		}
		if said = slices.Compact(said); len(said) != 1 {
			t.Errorf("refused in several ways: %q", said)
		}
		if p.mails() != 0 {
			t.Errorf("%d emails", p.mails())
		}
	}
	t.Run("day", func(t *testing.T) {
		eachPlace(t, func(t *testing.T, p published) {
			p.everybody(t)
			page := p.make(t, sharing.PublishInput{})
			for i := range sharingdomain.InvitesPerDay {
				must(t, p.Store.Sharing().CreateShareInvite(ctx, sharingdomain.NewAsked(p.ana, fmt.Sprintf("p%d@else.example", i), "c", p.Clock.Now())))
			}
			refused(t, p, page.ID)
			if out := p.tell(t, page.ID, "@asks"); out.State != sharingdomain.CopySent {
				t.Errorf("by handle: %+v", out)
			}
		})
	})
	t.Run("domain", func(t *testing.T) {
		p := hereOnly(t)
		p.everybody(t)
		page := p.make(t, sharing.PublishInput{})
		p.svc = p.with(func(d *sharing.Deps) { d.Invites.Domains = []string{"acme.dev"} })
		refused(t, p, page.ID)
	})
}

// Sent to once, an address has its copy, also when somebody signed up with it since.
func TestAnEmailHasOneCopyAlsoAfterSigningUp(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		_, err := p.sendTo("new@acme.dev", p.artifact)
		must(t, err)
		p.Member(t, "new@acme.dev", account.RoleMember)
		_, err = p.sendTo("new@acme.dev", p.artifact)
		wantKind(t, err, kernel.KindConflict, "a second copy")
	})
}

// Whoever collects an invite and always accepts from the sender is seen to
// open the copy, as somebody who had an account then.
func TestOpeningShowsAlsoForWhoSignedUpForIt(t *testing.T) {
	f := setup(t)
	f.send(t, "new@acme.dev")
	dan, _ := f.Member(t, "new@acme.dev", account.RoleMember)
	got, err := f.Sharing.ClaimInvite(ctx, dan, tokenIn(t, f.Mail.Last().Text))
	must(t, err)
	state := func() string { return copiesOf(t, f.Sharing, f)[0].State }
	if s := state(); s != sharingdomain.CopyInvited {
		t.Errorf("collected: %q", s)
	}
	_, err = f.Sharing.Decide(ctx, dan, got.Items[0].ID, sharingdomain.ShareAcceptAlways)
	must(t, err)
	_, err = f.Sharing.SharedCopy(ctx, dan, got.Items[0].ID)
	must(t, err)
	if s := state(); s != sharingdomain.CopyOpened {
		t.Errorf("opened: %q", s)
	}
}

// slowMail is a mail server that answers when it is let.
type slowMail struct{ let chan struct{} }

func (slowMail) Enabled() bool { return true }

func (m slowMail) Send(context.Context, account.Mail) error {
	<-m.let
	return nil
}

// No answer waits for the mail server, whoever the email is for.
func TestNoAnswerWaitsForAnEmail(t *testing.T) {
	f := setup(t)
	m := slowMail{let: make(chan struct{})}
	svc := f.with(func(d *sharing.Deps) { d.Mailer = m })
	done := make(chan error, 1)
	go func() {
		for _, to := range []string{"@chi", "bao@example.com", "nobody@example.com"} {
			if _, err := svc.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: to}); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	select {
	case err := <-done:
		must(t, err)
	case <-time.After(20 * time.Second):
		t.Error("an answer waits for the mail server")
	}
	close(m.let)
	svc.FinishMail()
}

// A handle and an email of one person cost what those of two people do, in
// either order, and only the first tells them.
func TestEachAddressOfAPersonCountsOnce(t *testing.T) {
	for name, order := range map[string][]string{"handle first": {"@bao", "bao@example.com"}, "email first": {"bao@example.com", "@bao"}} {
		t.Run(name, func(t *testing.T) {
			eachPlace(t, func(t *testing.T, p published) {
				c := p.make(t, sharing.PublishInput{})
				for i, to := range append(order, "chi@example.com", "@chi") {
					p.Clock.Advance(time.Hour + time.Second)
					before := p.at(t).Copies
					p.tell(t, c.ID, to)
					if cost := before - p.at(t).Copies; cost != 1 {
						t.Errorf("%s cost %d", to, cost)
					}
					if want := i/2 + 1; p.mails() != want {
						t.Errorf("after %s: %d emails, want %d", to, p.mails(), want)
					}
				}
				p.useHour(t, p.at(t).Copies)
				for _, to := range []string{"dan@example.com", "@asks"} {
					p.Person(t, strings.Trim(strings.TrimSuffix(to, "@example.com"), "@"))
					_, err := p.svc.TellPage(ctx, p.ana, c.ID, sharing.PageTellInput{To: to})
					wantKind(t, err, kernel.KindForbidden, "one over the hour's limit")
				}
			})
		})
	}
}

// Telling again has a limit of its own, the same for who has the page and who
// took it out.
func TestTellingAgainHasALimit(t *testing.T) {
	hidden(t, func(t *testing.T, p published, page string) {
		for range sharingdomain.TellAgainPerHour / 2 {
			p.tell(t, page, "@bao")
			p.tell(t, page, "@chi")
		}
		_, bao := p.svc.TellPage(ctx, p.ana, page, sharing.PageTellInput{To: "@bao"})
		_, chi := p.svc.TellPage(ctx, p.ana, page, sharing.PageTellInput{To: "@chi"})
		wantKind(t, bao, kernel.KindForbidden, "over the limit")
		if fmt.Sprint(bao) != fmt.Sprint(chi) {
			t.Errorf("who has the page: %v; who hid it: %v", bao, chi)
		}
		p.Clock.Advance(time.Hour)
		p.tell(t, page, "@bao")
	})
}

// The email to somebody with an account has a stop link that works.
func TestAnEmailToAnAccountHasAStopLink(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		page := p.make(t, sharing.PublishInput{})
		stop := func(to string, give func()) string {
			t.Helper()
			give()
			mail := p.Mail.Last()
			_, token, ok := strings.Cut(mail.Text, "/invites/stop?token=")
			if mail.To != to || !ok {
				t.Fatalf("mailed %+v", mail)
			}
			return strings.Fields(token)[0]
		}
		told := stop("bao@example.com", func() { p.tell(t, page.ID, "@bao") })
		_, err := p.Sharing.ClaimInvite(ctx, p.bao, told)
		wantKind(t, err, kernel.KindNotFound, "collecting a stop link")
		must(t, p.Sharing.StopInvites(ctx, told))
		before := p.mails()
		_, err = p.sendTo("@bao", p.artifact)
		must(t, err)
		if p.mails() != before || len(p.shared(t, p.bao)) != 1 {
			t.Errorf("stopped: %d emails more, %d copies", p.mails()-before, len(p.shared(t, p.bao)))
		}
		must(t, p.Sharing.StopInvites(ctx, stop("chi@example.com", func() { _, err = p.sendTo("chi@example.com", p.artifact) })))
	})
}

// Deleting an account takes the stop links in emails to it along.
func TestADeletedAccountLeavesNoStopLink(t *testing.T) {
	p := hereOnly(t)
	page := p.make(t, sharing.PublishInput{})
	p.tell(t, page.ID, "@bao")
	_, token, _ := strings.Cut(p.Mail.Last().Text, "/invites/stop?token=")
	token = strings.Fields(token)[0]
	if _, err := p.Store.Sharing().ShareInviteByHash(ctx, kernel.HashSecret(token)); err != nil {
		t.Fatalf("before: %v", err)
	}
	must(t, p.Accounts.DeleteSelf(ctx, p.bao, "bao@example.com"))
	wantKind(t, p.Sharing.StopInvites(ctx, token), kernel.KindNotFound, "the link afterwards")
}

// Sharing an artifact itself with an address is answered, listed and counted
// the same whoever has it.
func TestSharingWithAnEmailTellsNothing(t *testing.T) {
	p := published{fixture: setup(t)}
	p.everybody(t)
	for _, to := range addresses {
		before := p.at(t)
		out, err := p.give(p.artifact, to, librarydomain.RoleEdit)
		must(t, err)
		w := out.With
		wants(t, to, []any{w.To, w.Person == nil, w.State, w.Role, w.CameBy}, []any{to, true, librarydomain.ShareInvited, librarydomain.RoleEdit, sharing.CameByEmail})
		if w.LinkID == "" || out.NoMail {
			t.Errorf("%s is answered %+v", to, out)
		}
		after := p.at(t)
		if after.Invites != before.Invites-1 || after.Copies != before.Copies-1 {
			t.Errorf("%s: %+v left of %+v", to, after, before)
		}
	}
	want := make([]string, 0, len(addresses))
	for _, to := range addresses {
		want = append(want, to+" edit invited")
	}
	got := p.listed(t)
	slices.Sort(got)
	slices.Sort(want)
	wants(t, "the list", got, want)
}

// Nor does being refused say whose address it is.
func TestSharingWithAnEmailIsRefusedTheSame(t *testing.T) {
	p := published{fixture: setup(t)}
	p.everybody(t)
	for i := range sharingdomain.InvitesPerDay {
		must(t, p.Store.Sharing().CreateShareInvite(ctx, sharingdomain.NewAsked(p.ana, fmt.Sprintf("p%d@else.example", i), "c", p.Clock.Now())))
	}
	var said []string
	for _, to := range addresses {
		_, err := p.give(p.artifact, to, librarydomain.RoleView)
		wantKind(t, err, kernel.KindForbidden, "sharing with "+to)
		said = append(said, fmt.Sprint(err))
	}
	if said = slices.Compact(said); len(said) != 1 {
		t.Errorf("refused in several ways: %q", said)
	}
}

// Every email about an artifact shared with somebody can be stopped.
func TestEveryShareEmailCanBeStopped(t *testing.T) {
	for _, to := range []string{"@bao", "bao@example.com", "nobody@example.com"} {
		t.Run(to, func(t *testing.T) {
			f := setup(t)
			f.gives(t, to, librarydomain.RoleView)
			mail := f.lastMail(t)
			_, rest, ok := strings.Cut(mail, "/invites/stop?token=")
			if !ok {
				t.Fatalf("the email has no stop link: %q", mail)
			}
			must(t, f.Sharing.StopInvites(ctx, strings.TrimSpace(rest)))
		})
	}
}

// The address and its invitation token differ, not the words or the links.
func TestShareInvitationReadsTheSameWithOrWithoutAnAccount(t *testing.T) {
	f := setup(t)
	invite := func(to string) string {
		t.Helper()
		before := f.mails()
		f.gives(t, to, librarydomain.RoleView)
		if f.mails() != before+1 || f.Mail.Last().To != to {
			t.Fatalf("expected one invitation to %s", to)
		}
		m := f.Mail.Last()
		if !strings.Contains(m.Text, "/invites/"+sharingdomain.PrefixInvite) {
			t.Fatalf("no invitation link for %s", to)
		}
		return m.Subject + "\n" + strings.ReplaceAll(m.Text, tokenIn(t, m.Text), "TOKEN")
	}
	if invite("nobody@example.com") != invite("bao@example.com") {
		t.Error("invitation wording depends on whether the address has an account")
	}
}
