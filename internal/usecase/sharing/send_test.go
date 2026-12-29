package sharing_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A first send is a request with no title; the sender sees it pending
// until the person always accepts from them.
func TestSendIsARequestAndSenderSeesPending(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "@bao")
	if sent.State != sharingdomain.CopyPending || sent.Audience != sharingdomain.AudiencePerson {
		t.Fatalf("sent %+v", sent)
	}
	items := f.shared(t, f.bao)
	if len(items) != 1 || items[0].State != sharingdomain.ShareRequest || items[0].Title != "" || items[0].From.Handle != "ana" {
		t.Fatalf("request %+v", items)
	}
	_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@nobody"})
	wantKind(t, err, kernel.KindNotFound, "an unknown handle")
	_, err = f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@ana"})
	wantKind(t, err, kernel.KindInvalid, "sending to yourself")
	_, err = f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: " "})
	wantKind(t, err, kernel.KindInvalid, "nobody")
}

// A share profile's email is not proof of identity: an account's own email
// decides who gets a share, never another account's profile claim.
func TestProfileEmailCannotShadowAnotherAccount(t *testing.T) {
	f := setup(t)
	victim, _ := f.Member(t, "victim@acme.dev", account.RoleMember)
	stolen := "victim@acme.dev"
	_, err := f.Sharing.SetPeople(ctx, f.bao, sharing.PeopleInput{Email: &stolen})
	must(t, err)
	f.send(t, "victim@acme.dev")
	if got := f.shared(t, victim); len(got) != 1 {
		t.Fatalf("the victim's account received %+v", got)
	}
	if got := f.shared(t, f.bao); len(got) != 0 {
		t.Fatalf("the attacker's account received %+v", got)
	}
}

// A pending, unverified address on someone else's account never receives a
// share; it is treated as unclaimed (an invite), and only routes to the
// account after the owner verifies it.
func TestPendingEmailDoesNotReceiveShares(t *testing.T) {
	f := setup(t)
	squatter, _ := f.Member(t, "squat@acme.dev", account.RoleMember)
	before := len(f.SigninMail.Sent()) // Only the verification request below should send another email.
	if err := f.Signin.SetEmail(ctx, squatter, "victim@acme.dev"); err != nil {
		t.Fatal(err)
	}
	sent := f.send(t, "victim@acme.dev")
	if sent.State != sharingdomain.CopyInvited {
		t.Fatalf("a pending address must be treated as unclaimed: %+v", sent)
	}
	if got := f.shared(t, squatter); len(got) != 0 {
		t.Fatalf("the squatter's account received %+v", got)
	}
	if mail := f.Mail.Last(); mail.To != "victim@acme.dev" {
		t.Fatalf("the invite goes to the address: %+v", mail)
	}
	mails := f.SigninMail.Sent()[before:]
	if len(mails) != 1 || mails[0].To != "victim@acme.dev" {
		t.Fatalf("verification mails = %+v", mails)
	}
	_, tok, ok := strings.Cut(mails[0].Text, "#token=")
	if !ok {
		t.Fatalf("no verification link in %q", mails[0].Text)
	}
	if err := f.Signin.VerifyEmail(ctx, squatter, strings.Fields(tok)[0]); err != nil {
		t.Fatal(err)
	}
	// Now the address is theirs, and what was sent to it before waits for them.
	if got := f.shared(t, squatter); len(got) != 1 || got[0].State != sharingdomain.ShareRequest {
		t.Fatalf("what was sent before the address was verified = %+v", got)
	}
	if after := f.sendOf(t, f.publish(t, ""), "victim@acme.dev"); after.State != sent.State {
		t.Fatalf("after verification the answer is another: %+v", after)
	}
	if got := f.shared(t, squatter); len(got) != 2 || got[0].State != sharingdomain.ShareRequest {
		t.Fatalf("verified account's shares = %+v", got)
	}
}

// An address holds one copy of an artifact: a second send to it is refused,
// and once it is taken back it can go again.
func TestOneAddressOneCopy(t *testing.T) {
	f := setup(t)
	first := f.send(t, "@bao")
	for _, to := range []string{"@bao", "@BAO", " bao "} {
		_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: to})
		wantKind(t, err, kernel.KindConflict, "a second copy for "+to)
	}
	f.send(t, "new@acme.dev")
	_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "New@Acme.dev"})
	wantKind(t, err, kernel.KindConflict, "a second invite to the same address")
	f.sendOf(t, f.publish(t, ""), "@bao")
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, first.ID))
	f.send(t, "@bao")
}

// A suspended member gets nothing, and the sender is told plainly.
func TestSendToSuspendedMemberIsRefused(t *testing.T) {
	f := setup(t)
	must(t, f.Accounts.Suspend(ctx, f.ana, f.bao, account.SuspendInput{Suspended: true, Reason: "spam"}))
	_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao"})
	wantKind(t, err, kernel.KindForbidden, "a send to a suspended member")
	if !strings.Contains(err.Error(), "@bao can't receive copies") {
		t.Fatalf("error %v", err)
	}
	must(t, f.Accounts.Suspend(ctx, f.ana, f.bao, account.SuspendInput{}))
	f.send(t, "@bao")
}

func TestSendsPerHour(t *testing.T) {
	f := setup(t)
	// A person holds one copy of an artifact; taking it back lets it go again, and still counts.
	for range sharingdomain.SendsPerHour {
		must(t, f.Sharing.RemoveCopy(ctx, f.ana, f.send(t, "@bao").ID))
	}
	_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao"})
	wantKind(t, err, kernel.KindForbidden, "one over the hourly limit")
	f.Clock.Advance(time.Hour + time.Minute)
	f.send(t, "@bao")
}

// Public pages count in the same hour as what goes to people. Asking again for
// a page that was made answers with it and never counts.
func TestPagesPerHour(t *testing.T) {
	f := setup(t)
	h, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	publish := func(id string) (sharing.SentCopy, error) {
		return f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: h.ID, SendID: id})
	}
	f.send(t, "@bao")
	first, err := publish("page-of-the-hour-0")
	must(t, err)
	for i := range sharingdomain.SendsPerHour - 2 {
		c, err := publish(fmt.Sprintf("page-of-the-hour-%d", i+1))
		must(t, err)
		must(t, f.Sharing.RemoveCopy(ctx, f.ana, c.ID)) // taking it back gives nothing back
	}
	_, err = publish("one-more")
	wantKind(t, err, kernel.KindForbidden, "a page over the hourly limit")
	_, err = f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@chi"})
	wantKind(t, err, kernel.KindForbidden, "a send over the hourly limit")
	if again, err := publish("page-of-the-hour-0"); err != nil || again.ID != first.ID {
		t.Fatalf("the first page asked for again: %+v %v", again, err)
	}
	f.Clock.Advance(time.Hour + time.Minute)
	_, err = publish("one-more")
	must(t, err)
}

// Taking back from a person takes back what their page lists: what went to
// their handle. A copy sent to their email is not listed or taken back there,
// as that would show whose email it is.
func TestTakeBackFrom(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	f.sendOf(t, f.publish(t, ""), "@bao")
	byEmail := f.sendOf(t, f.publish(t, ""), "bao@example.com")
	must(t, f.Sharing.TakeBackFrom(ctx, f.ana, string(f.bao)))
	if left := f.shared(t, f.bao); len(left) != 1 {
		t.Fatalf("left %+v, want the copy sent by email", left)
	}
	page, err := f.Sharing.Person(ctx, f.ana, string(f.bao))
	must(t, err)
	if len(page.Sent) != 2 || page.Sent[0].State != sharingdomain.CopyRemoved || page.Sent[1].State != sharingdomain.CopyRemoved {
		t.Fatalf("person page %+v", page)
	}
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, byEmail.ID))
}

// A handle and an email of one person answer a direct send as those of two
// people do, whatever the person decides. The person has one row.
func TestADirectSendDoesNotTellWhoseAnEmailIs(t *testing.T) {
	for _, answer := range []string{"", sharingdomain.ShareAcceptOnce, sharingdomain.ShareAcceptAlways, sharingdomain.ShareDecline, sharingdomain.ShareBlock} {
		t.Run("answer "+answer, func(t *testing.T) {
			f := setup(t)
			first := f.send(t, "@bao")
			if answer != "" {
				_, err := f.Sharing.Decide(ctx, f.bao, f.shared(t, f.bao)[0].ID, answer)
				must(t, err)
				// Someone else at another address, who answered the same before this send.
				_, err = f.Sharing.Decide(ctx, f.chi, f.sharedFor(t, f.chi), answer)
				must(t, err)
			}
			f.Clock.Advance(time.Minute)
			same, other := f.send(t, "bao@example.com"), f.send(t, "chi@example.com")
			if same.ID == first.ID || same.Link == first.Link || same.State != other.State {
				t.Fatalf("the sender can tell: %+v, someone else %+v", same, other)
			}
			list, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
			must(t, err)
			states := map[string]string{}
			for _, c := range list.Copies {
				states[c.To] = c.State
			}
			if len(list.Copies) != 3 || states["bao@example.com"] != states["chi@example.com"] {
				t.Fatalf("the list of copies tells: %v", states)
			}
			want := 1
			if answer == sharingdomain.ShareDecline || answer == sharingdomain.ShareBlock {
				want = 0
			}
			if got := f.shared(t, f.bao); len(got) != want {
				t.Fatalf("%d rows, want %d: %+v", len(got), want, got)
			}
			page, err := f.Sharing.Person(ctx, f.ana, string(f.bao))
			must(t, err)
			if len(page.Sent) != 1 || page.Sent[0].To != "@bao" {
				t.Fatalf("their page shows the email: %+v", page.Sent)
			}
		})
	}
}

func TestCopyArrivalNamesOnlyTheCopy(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Always(ctx, f.bao, string(f.ana), true))
	f.send(t, "@bao")
	item := f.shared(t, f.bao)[0]
	events, err := f.Store.Events().ListEvents(ctx, f.bao, 0, 100)
	must(t, err)
	for _, e := range events {
		if e.Kind == eventlogdomain.EventCopyShared {
			if e.RefID != item.ID || e.ThreadID != "" {
				t.Fatalf("arrival must name only %q: ref=%q thread=%q", item.ID, e.RefID, e.ThreadID)
			}
			return
		}
	}
	t.Fatal("missing copy arrival")
}

// A copy sent to a second address of someone who already has that version
// answers as any email does and tells them nothing again; a newer one does.
func TestASecondAddressNotifiesOnlyOfANewerVersion(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Always(ctx, f.bao, string(f.ana), true))
	told := func() (n int) {
		t.Helper()
		evs, err := f.Store.Events().ListEvents(ctx, f.bao, 0, 100)
		must(t, err)
		for _, e := range evs {
			if e.Kind == eventlogdomain.EventCopyShared {
				n++
			}
		}
		return n
	}
	first := f.send(t, "@bao")
	second := f.send(t, "bao@example.com")
	if second.State != sharingdomain.CopyInvited || second.ID == first.ID {
		t.Fatalf("sent %+v, then %+v", first, second)
	}
	if n := told(); n != 1 {
		t.Fatalf("told %d times of one version", n)
	}
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, second.ID))
	f.publish(t, f.artifact)
	f.send(t, "bao@example.com")
	if n := told(); n != 2 {
		t.Fatalf("told %d times of two versions", n)
	}
}

// Somebody who never chose a handle can send: the one kept for them goes live
// with it, so the request says who it is from.
func TestASendMakesTheKeptHandleLive(t *testing.T) {
	f := setup(t)
	must(t, f.Store.Sharing().SaveProfile(ctx, sharingdomain.DefaultProfile(f.ana)))
	p, err := f.Sharing.People(ctx, f.ana)
	must(t, err)
	if p.Handle != "" || p.Suggested == "" {
		t.Fatalf("before the send %+v", p.Names)
	}
	f.send(t, "@bao")
	if items := f.shared(t, f.bao); len(items) != 1 || items[0].From.Handle != p.Suggested {
		t.Fatalf("bao sees %+v, want from @%s", items, p.Suggested)
	}
}

// A copy sent while the person always accepted from the sender stays
// delivered when they go back to Ask first; the next one is pending again.
func TestAskFirstAgainKeepsDeliveredCopies(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Always(ctx, f.bao, string(f.ana), true))
	if sent := f.send(t, "@bao"); sent.State != sharingdomain.CopySent {
		t.Fatalf("to a contact: %+v", sent)
	}
	must(t, f.Sharing.Always(ctx, f.bao, string(f.ana), false))
	list, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	if len(list.Copies) != 1 || list.Copies[0].State != sharingdomain.CopySent {
		t.Fatalf("after Ask first: %+v", list.Copies)
	}
	if again := f.sendOf(t, f.publish(t, ""), "@bao"); again.State != sharingdomain.CopyPending {
		t.Fatalf("a new send after Ask first: %+v", again)
	}
}

// What the sender sees of a copy never goes back, whatever the person does
// after it arrived: ask first again, block, undo or unblock.
func TestASendersViewOutlastsLaterAnswers(t *testing.T) {
	arrivals := map[string]struct {
		always, opened bool
		want           string
	}{
		"a request":         {false, false, sharingdomain.CopyPending},
		"a request opened":  {false, true, sharingdomain.CopyPending},
		"delivered":         {true, false, sharingdomain.CopySent},
		"delivered, opened": {true, true, sharingdomain.CopyOpened},
	}
	for name, a := range arrivals {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			if a.always {
				must(t, f.Sharing.Always(ctx, f.bao, string(f.ana), true))
			}
			f.send(t, "@bao")
			id := f.shared(t, f.bao)[0].ID
			if !a.always {
				_, err := f.Sharing.Decide(ctx, f.bao, id, sharingdomain.ShareAcceptOnce)
				must(t, err)
			}
			if a.opened {
				_, err := f.Sharing.SharedCopy(ctx, f.bao, id)
				must(t, err)
			}
			sees := func(when string) {
				t.Helper()
				list, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
				must(t, err)
				if got := list.Copies[0].State; got != a.want {
					t.Fatalf("%s: the sender sees %q, want %q", when, got, a.want)
				}
			}
			sees("arrived")
			must(t, f.Sharing.Always(ctx, f.bao, string(f.ana), false))
			sees("asking first again")
			_, err := f.Sharing.SharedCopy(ctx, f.bao, id)
			must(t, err)
			sees("opened while asking first")
			must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
			sees("blocked")
			_, err = f.Sharing.Undo(ctx, f.bao, id)
			must(t, err)
			sees("the block undone")
			must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
			must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), false))
			sees("unblocked")
		})
	}
}

// Always accept shows the sender's earlier copies as sent, and a block after
// it does not take that back.
func TestAlwaysAcceptShowsEarlierCopiesAsSentForGood(t *testing.T) {
	for name, always := range map[string]func(*fixture, *testing.T){
		"in Settings": func(f *fixture, t *testing.T) { must(t, f.Sharing.Always(ctx, f.bao, string(f.ana), true)) },
		"on a request": func(f *fixture, t *testing.T) {
			_, err := f.Sharing.Decide(ctx, f.bao, f.shared(t, f.bao)[0].ID, sharingdomain.ShareAcceptAlways)
			must(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			f.send(t, "@bao")
			f.sendOf(t, f.publish(t, ""), "@bao")
			always(f, t)
			for _, blocked := range []bool{false, true} {
				if blocked {
					must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
				}
				page, err := f.Sharing.Person(ctx, f.ana, string(f.bao))
				must(t, err)
				for _, c := range page.Sent {
					if c.State != sharingdomain.CopySent {
						t.Fatalf("blocked %v: the sender sees %+v", blocked, page.Sent)
					}
				}
			}
		})
	}
}
