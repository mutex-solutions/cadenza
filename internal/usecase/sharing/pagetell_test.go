package sharing_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// tell tells to about Ana's page id, and waits for the email.
func (p published) tell(t *testing.T, id, to string) sharing.PageTold {
	t.Helper()
	out, err := p.svc.TellPage(ctx, p.ana, id, sharing.PageTellInput{To: to})
	must(t, err)
	p.Sharing.FinishMail()
	return out
}

// pages is what who sees in Shared with you, with public pages.
func (f *fixture) pages(t *testing.T, who kernel.OwnerID) []sharing.SharedItem {
	t.Helper()
	out, err := f.Sharing.SharedWithPages(ctx, who, "")
	must(t, err)
	return out.Items
}

// oneMail checks that one email went out, to this address and with this link,
// which says neither the title nor the page's name.
func (f *fixture) oneMail(t *testing.T, to, link string) {
	t.Helper()
	mail := f.Mail.Last()
	if !strings.Contains(mail.Text, "Stop them and all invitations to this email:") {
		t.Error("the notice must explain how to stop email invitations")
	}
	if f.mails() != 1 || mail.To != to || !strings.Contains(mail.Text, link) ||
		strings.Contains(mail.Subject+mail.Text, "Plan") || strings.Contains(mail.Text, "Customer") {
		t.Fatalf("%d emails, the last %+v", f.mails(), mail)
	}
}

func TestSomebodyToldAboutAPageHasItUnderSharedWithYou(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{Name: "Customer"})
		if out := p.tell(t, c.ID, " @bao "); out.State != sharingdomain.CopySent || out.To != "@bao" || out.NoMail {
			t.Fatalf("told: %+v", out)
		}
		p.oneMail(t, "bao@example.com", c.Link)
		if old := p.shared(t, p.bao); len(old) != 0 {
			t.Errorf("an app that asked for copies only got %+v", old)
		}
		got := p.pages(t, p.bao)
		if len(got) != 1 || got[0].What != sharingdomain.ItemPage || got[0].State != sharingdomain.ShareRequest ||
			got[0].Title+got[0].Link != "" || got[0].From.Handle != "ana" {
			t.Fatalf("the request: %+v", got)
		}
		item, err := p.Sharing.Decide(ctx, p.bao, got[0].ID, sharingdomain.ShareAcceptOnce)
		must(t, err)
		if item.What != sharingdomain.ItemPage || item.Title != "Plan" || item.Link != c.Link {
			t.Fatalf("accepted: %+v", item)
		}
	})
}

// Accepted, it opens with its files; told once more changes nothing, and
// Unpublish takes it away.
func TestAnAcceptedPageOpensUntilItIsUnpublished(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		must(t, p.Sharing.Always(ctx, p.bao, string(p.ana), true))
		c := p.make(t, sharing.PublishInput{})
		p.tell(t, c.ID, "@bao")
		item := p.pages(t, p.bao)[0]
		open, err := p.Sharing.SharedCopy(ctx, p.bao, item.ID)
		must(t, err)
		if open.Content.Title != "Plan" || open.Item.What != sharingdomain.ItemPage {
			t.Errorf("opened: %+v", open)
		}
		if _, err = p.Sharing.SharedFile(ctx, p.bao, item.ID, p.file.SHA256); err != nil {
			t.Errorf("its file: %v", err)
		}
		if again := p.tell(t, c.ID, "bao@example.com"); again.State != sharingdomain.CopyInvited || len(p.Mail.Sent) != 1 || len(p.pages(t, p.bao)) != 1 {
			t.Errorf("told twice: %+v, %d emails", again, len(p.Mail.Sent))
		}
		must(t, p.svc.RemoveCopy(ctx, p.ana, c.ID))
		if left := p.pages(t, p.bao); len(left) != 0 {
			t.Errorf("after Unpublish: %+v", left)
		}
	})
}

// The answer is the same whatever the person did, and only who sees the page
// gets an email.
func TestTellingNeverSaysHowSomebodyAnswered(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{})
		want := p.tell(t, c.ID, "@bao")
		id := p.pages(t, p.bao)[0].ID
		_, err := p.Sharing.Decide(ctx, p.bao, id, sharingdomain.ShareDecline)
		must(t, err)
		if got := p.tell(t, c.ID, "@bao"); got != want || len(p.Mail.Sent) != 1 || len(p.pages(t, p.bao)) != 0 {
			t.Errorf("after a decline: %+v, %d emails", got, len(p.Mail.Sent))
		}
		must(t, p.Sharing.Block(ctx, p.chi, string(p.ana), true))
		if got := p.tell(t, c.ID, "@chi"); got.State != want.State || len(p.Mail.Sent) != 1 || len(p.pages(t, p.chi)) != 0 {
			t.Errorf("blocked: %+v, %d emails", got, len(p.Mail.Sent))
		}
		must(t, p.Sharing.Block(ctx, p.chi, string(p.ana), false))
		if p.tell(t, c.ID, "@chi"); len(p.Mail.Sent) != 2 || len(p.pages(t, p.chi)) != 1 {
			t.Errorf("told again after the block ended: %d emails", len(p.Mail.Sent))
		}
	})
}

// What somebody took out comes back when they are told again; who always
// accepts from the owner has the page at once.
func TestARemovedPageComesBackWhenTheyAreToldAgain(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	p := published{fixture: f, svc: f.Sharing, host: h.ID}
	must(t, f.Sharing.Always(ctx, f.bao, string(f.ana), true))
	c := p.make(t, sharing.PublishInput{})
	p.tell(t, c.ID, "@bao")
	got := p.pages(t, f.bao)
	if len(got) != 1 || got[0].State != sharingdomain.ShareAccepted {
		t.Fatalf("a contact's page: %+v", got)
	}
	must(t, f.Sharing.RemoveShared(ctx, f.bao, got[0].ID))
	if left := p.pages(t, f.bao); len(left) != 0 {
		t.Fatalf("after Remove: %+v", left)
	}
	back, err := f.Sharing.Undo(ctx, f.bao, got[0].ID)
	must(t, err)
	if back.State != sharingdomain.ShareAccepted {
		t.Errorf("after Undo: %+v", back)
	}
	must(t, f.Sharing.RemoveShared(ctx, f.bao, got[0].ID))
	if p.tell(t, c.ID, "@bao"); len(p.pages(t, f.bao)) != 1 {
		t.Error("told again, and it is not there")
	}
}

// A page and a sent copy of one artifact stay two things: an answer to one is
// no answer to the other, and a block covers both.
func TestAPageAndACopyOfOneArtifactAreAnsweredApart(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{})
		_, err := p.svc.Send(ctx, p.ana, p.artifact, sharing.SendInput{To: "@bao", HostID: map[bool]string{true: p.host}[p.w != nil]})
		must(t, err)
		p.tell(t, c.ID, "@bao")
		rows := p.pages(t, p.bao)
		if len(rows) != 2 {
			t.Fatalf("both are requests: %+v", rows)
		}
		page, copied := rows[0], rows[1]
		if page.What != sharingdomain.ItemPage {
			page, copied = copied, page
		}
		_, err = p.Sharing.Decide(ctx, p.bao, copied.ID, sharingdomain.ShareAcceptOnce)
		must(t, err)
		_, err = p.Sharing.Decide(ctx, p.bao, page.ID, sharingdomain.ShareDecline)
		must(t, err)
		if left := p.pages(t, p.bao); len(left) != 1 || left[0].ID != copied.ID || left[0].State != sharingdomain.ShareAccepted {
			t.Fatalf("the page declined, the copy kept: %+v", left)
		}
		_, err = p.Sharing.Undo(ctx, p.bao, page.ID)
		must(t, err)
		must(t, p.Sharing.Block(ctx, p.bao, string(p.ana), true))
		if left := p.pages(t, p.bao); len(left) != 0 {
			t.Errorf("after a block: %+v", left)
		}
	})
}

// A page that is off opens for nobody in the app either; a reset link shows
// at once, and people are told only about a page that opens.
func TestToldPeopleFollowThePage(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		must(t, p.Sharing.Always(ctx, p.bao, string(p.ana), true))
		c := p.make(t, sharing.PublishInput{})
		p.tell(t, c.ID, "@bao")
		id := p.pages(t, p.bao)[0].ID
		n, err := p.svc.RenewPage(ctx, p.ana, c.ID, c.Link)
		must(t, err)
		if got := p.pages(t, p.bao); got[0].Link != n.Link || n.Link == c.Link {
			t.Errorf("after a link reset: %+v, want %s", got, n.Link)
		}
		p.set(t, c.ID, sharing.CopySetInput{On: new(false)})
		if _, err := p.Sharing.SharedCopy(ctx, p.bao, id); !kernel.HasReason(err, kernel.ReasonOff) {
			t.Errorf("opened while it is off: %v", err)
		}
		if _, err := p.Sharing.SharedFile(ctx, p.bao, id, p.file.SHA256); !kernel.HasReason(err, kernel.ReasonOff) {
			t.Errorf("a file while it is off: %v", err)
		}
		_, err = p.svc.TellPage(ctx, p.ana, c.ID, sharing.PageTellInput{To: "@chi"})
		wantKind(t, err, kernel.KindConflict, "telling about a page that is off")
		p.set(t, c.ID, sharing.CopySetInput{On: new(true)})
		if _, err := p.Sharing.SharedCopy(ctx, p.bao, id); err != nil {
			t.Errorf("on again: %v", err)
		}
	})
}

// Their apps hear of it, so an open list doesn't keep an address that stopped.
func TestReadersHearOfALinkResetAndOfTheSwitch(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		must(t, p.Sharing.Always(ctx, p.bao, string(p.ana), true))
		c := p.make(t, sharing.PublishInput{})
		p.tell(t, c.ID, "@bao")
		id := p.pages(t, p.bao)[0].ID
		heard := func() int {
			evs, err := p.Store.Events().ListEvents(ctx, p.bao, 0, 1000)
			must(t, err)
			n := 0
			for _, e := range evs {
				if e.Kind == sharingdomain.EventSharedChanged && e.RefID == id {
					n++
				}
			}
			return n
		}
		before := heard()
		_, err := p.svc.RenewPage(ctx, p.ana, c.ID, c.Link)
		must(t, err)
		if got := heard(); got != before+1 {
			t.Errorf("after a link reset they were told %d times, want once", got-before)
		}
		for i, step := range []struct {
			on   bool
			want int
		}{{false, 1}, {false, 0}, {true, 1}} {
			before = heard()
			p.set(t, c.ID, sharing.CopySetInput{On: new(step.on)})
			if got := heard() - before; got != step.want {
				t.Errorf("step %d, on %v: told %d times, want %d", i, step.on, got, step.want)
			}
		}
	})
}

// A page opens for everybody; only keeping it takes an account.
func TestAPagesEmailPromisesNoSignUpWhereItIsClosed(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		p.SignupClosed = true
		c := p.make(t, sharing.PublishInput{})
		p.tell(t, c.ID, "new@acme.dev")
		text := p.Mail.Last().Text
		if !strings.Contains(text, "Open it: "+c.Link+"\n\nSign in with this email to keep it in your Cadenza:") || !strings.Contains(text, "You need an account on this server first.") {
			t.Errorf("the page's email: %s", text)
		}
	})
}

func TestAnEmailWithoutAnAccountGetsThePageAndAnInvite(t *testing.T) {
	eachPlace(t, func(t *testing.T, p published) {
		c := p.make(t, sharing.PublishInput{})
		for range 2 {
			if out := p.tell(t, c.ID, "New@acme.dev"); out.State != sharingdomain.CopyInvited || len(p.Mail.Sent) != 1 {
				t.Fatalf("told: %+v, %d emails", out, len(p.Mail.Sent))
			}
		}
		mail := p.Mail.Last()
		if !strings.Contains(mail.Text, "Sign up with this email to keep it in your Cadenza:") {
			t.Error("the page opens without signing up; signing up keeps it")
		}
		if mail.To != "new@acme.dev" || !strings.Contains(mail.Text, "Open it: "+c.Link) || strings.Contains(mail.Text, "Plan") {
			t.Fatalf("invite mail %+v", mail)
		}
		token := tokenIn(t, mail.Text)
		_, err := p.Sharing.ClaimInvite(ctx, p.chi, token)
		if !kernel.HasReason(err, kernel.ReasonOtherAddress) || len(p.pages(t, p.chi)) != 0 {
			t.Fatalf("claimed by another account: %v", err)
		}
		dan, _ := p.Member(t, "new@acme.dev", account.RoleMember)
		old, err := p.Sharing.ClaimInvite(ctx, dan, token)
		must(t, err)
		if got := p.pages(t, dan); len(got) != 1 || got[0].What != sharingdomain.ItemPage || len(old.Items) != 0 {
			t.Errorf("claimed: %+v, answered %+v", got, old)
		}
	})
}

func TestAnOlderHostTellsNobody(t *testing.T) {
	f, home, w, h := twoServers(t)
	p := published{fixture: f, svc: home, host: h.ID, w: w}
	c := p.make(t, sharing.PublishInput{})
	w.noPages = true
	_, err := home.TellPage(ctx, f.ana, c.ID, sharing.PageTellInput{To: "@bao"})
	if !kernel.HasReason(err, kernel.ReasonOldHost) || len(p.pages(t, f.bao)) != 0 {
		t.Errorf("an older host: %v", err)
	}
}

// Telling counts with the copies of an hour, and never reaches its owner.
func TestTellingCountsAsSending(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	p := published{fixture: f, svc: f.Sharing, host: h.ID}
	c := p.make(t, sharing.PublishInput{})
	_, err = f.Sharing.TellPage(ctx, f.ana, c.ID, sharing.PageTellInput{To: "@ana"})
	wantKind(t, err, kernel.KindInvalid, "telling yourself")
	_, err = f.Sharing.TellPage(ctx, f.ana, c.ID, sharing.PageTellInput{To: "@nobody"})
	wantKind(t, err, kernel.KindNotFound, "a handle nobody has")
	p.tell(t, c.ID, "@bao")
	list, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	if list.Left.Copies != sharingdomain.SendsPerHour-2 { // the page, and telling about it
		t.Errorf("left %+v", list.Left)
	}
	p.useHour(t, sharingdomain.SendsPerHour-2)
	_, err = f.Sharing.TellPage(ctx, f.ana, c.ID, sharing.PageTellInput{To: "@chi"})
	wantKind(t, err, kernel.KindForbidden, "one over the hour's limit")
	f.Clock.Advance(time.Hour + time.Second)
	p.tell(t, c.ID, "@chi")
}

// Copies to people with an account are emailed too, only when the person sees
// them, and the answer says when no email goes out.
func TestACopyToAnAccountIsEmailed(t *testing.T) {
	f := setup(t)
	c := f.send(t, "@bao")
	f.Sharing.FinishMail()
	f.oneMail(t, "bao@example.com", c.Link)
	if c.NoMail {
		t.Errorf("sent: %+v", c)
	}
	must(t, f.Sharing.Block(ctx, f.chi, string(f.ana), true))
	must(t, f.Accounts.StopInvitesTo(ctx, "dan@example.com"))
	f.Person(t, "dan")
	for _, to := range []string{"@chi", "@dan"} {
		f.send(t, to)
		if f.Sharing.FinishMail(); len(f.Mail.Sent) != 1 {
			t.Errorf("%s got %+v", to, f.Mail.Last())
		}
	}
	f.Mail.Off = true
	other := f.publish(t, "")
	for range 2 {
		c, err := f.Sharing.Send(ctx, f.ana, other, sharing.SendInput{To: "@bao", SendID: "send-0001"})
		must(t, err)
		if !c.NoMail {
			t.Errorf("a server without email: %+v", c)
		}
	}
	f.Sharing.FinishMail()
}
