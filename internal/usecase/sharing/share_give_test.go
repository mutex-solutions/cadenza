package sharing_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func (f *fixture) give(artifact, to, role string) (sharing.Given, error) {
	return f.Sharing.Give(ctx, library.Caller{Account: f.ana}, artifact, sharing.GiveInput{To: to, Role: role})
}

func (f *fixture) gives(t *testing.T, to, role string) sharing.SharedWith {
	t.Helper()
	out, err := f.give(f.artifact, to, role)
	must(t, err)
	return out.With
}

func (f *fixture) lastMail(t *testing.T) string {
	t.Helper()
	if f.mails() == 0 {
		t.Fatal("no email went out")
	}
	return f.Mail.Last().Text
}

// reads is the role who has on the artifact, "" for none.
func (f *fixture) reads(t *testing.T, who kernel.OwnerID) string {
	t.Helper()
	x, err := f.Library.Resolve(ctx, library.Caller{Account: who}, f.artifact, librarydomain.RoleView)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal(err)
	}
	return x.Role()
}

// originals is what who has of other people's artifacts: "request view".
func (f *fixture) originals(t *testing.T, who kernel.OwnerID) []string {
	t.Helper()
	list, err := f.Sharing.SharedWhat(ctx, who, "", sharingdomain.ItemOriginal)
	must(t, err)
	out := []string{}
	for _, it := range list.Items {
		if (it.Title != "") != (it.State == sharingdomain.ShareAccepted) {
			t.Errorf("the title shows only once they are in: %+v", it)
		}
		out = append(out, it.State+" "+it.Role)
	}
	return out
}

// listed is the owner's list, sorted: name or address, role, state.
func (f *fixture) listed(t *testing.T) []string {
	t.Helper()
	x, err := f.Library.Resolve(ctx, library.Caller{Account: f.ana}, f.artifact, librarydomain.RoleOwner)
	must(t, err)
	list, err := f.Sharing.Sharing(ctx, x)
	must(t, err)
	out := []string{}
	for _, p := range list.People {
		who := p.To
		if p.Person != nil {
			who = strings.TrimPrefix(who+" @"+p.Person.Handle, " ")
		}
		if p.Closed {
			who += " (closed)"
		}
		out = append(out, who+" "+p.Role+" "+p.State)
	}
	slices.Sort(out)
	return out
}

func wants(t *testing.T, what string, got, want any) {
	t.Helper()
	if fmt.Sprintf("%q", got) != fmt.Sprintf("%q", want) {
		t.Errorf("%s: %q, want %q", what, got, want)
	}
}

// decides answers for who about the artifact.
func (f *fixture) decides(t *testing.T, who kernel.OwnerID, decision string) sharing.SharedItem {
	t.Helper()
	it, err := f.Sharing.Decide(ctx, who, f.artifact, decision)
	must(t, err)
	return it
}

// Somebody given an artifact by handle waits with it as a request that names
// no title; once they accept they read it, with the role they were given.
func TestGivingAnArtifactAsksThePerson(t *testing.T) {
	f := setup(t)
	with := f.gives(t, "@bao", librarydomain.RoleEdit)
	if with.Person == nil || with.Person.Handle != "bao" || with.State != librarydomain.ShareInvited || with.Role != librarydomain.RoleEdit {
		t.Errorf("the owner reads %+v", with)
	}
	mail := f.lastMail(t)
	if strings.Contains(mail, "Plan") || !strings.Contains(mail, "@ana") || !strings.Contains(mail, "Open Shared with you: ") || !strings.Contains(mail, "/shared") {
		t.Errorf("the email: %s", mail)
	}
	wants(t, "before the answer", f.reads(t, f.bao), "")
	wants(t, "Shared with Bao", f.originals(t, f.bao), []string{"request edit"})
	it := f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	if it.State != sharingdomain.ShareAccepted || it.Title != "Plan" || it.What != sharingdomain.ItemOriginal {
		t.Errorf("accepted: %+v", it)
	}
	wants(t, "in", f.reads(t, f.bao), librarydomain.RoleEdit)
	if again := f.decides(t, f.bao, sharingdomain.ShareAcceptOnce); again != it {
		t.Errorf("accepted again after a lost answer: %+v", again)
	}
	wants(t, "the owner's list", f.listed(t), []string{"@bao edit in"})
	did := f.words(t, f.Sharing, f.artifact)
	wants(t, "the trace", did[len(did)-2:], []string{"person person_invited", "person person_joined"})
	f.gives(t, "@chi", librarydomain.RoleView)
	f.decides(t, f.chi, sharingdomain.ShareAcceptOnce)
	wants(t, "who may view", f.reads(t, f.chi), librarydomain.RoleView)
}

// The owner's other apps read the list again after each gift, whoever it
// reaches: an address with an account tells no more than one without.
func TestGivingTellsTheOwnersApps(t *testing.T) {
	f := setup(t)
	for _, to := range []string{"@bao", "chi@example.com", "nobody@example.com"} {
		before := f.told(t, f.ana, sharingdomain.EventSharingChanged)
		f.gives(t, to, librarydomain.RoleView)
		if n := f.told(t, f.ana, sharingdomain.EventSharingChanged) - before; n != 1 {
			t.Errorf("giving to %s: %d events for the owner, want 1", to, n)
		}
	}
	before := f.told(t, f.ana, sharingdomain.EventSharingChanged)
	f.gives(t, "@bao", librarydomain.RoleView)
	if n := f.told(t, f.ana, sharingdomain.EventSharingChanged) - before; n != 0 {
		t.Errorf("giving again: %d events, want none", n)
	}
}

// Who always accepts from the owner is in at once by their handle. By an
// address they are asked, or the owner would read whose it is. Always accept
// takes in everything that waits, copies and artifacts.
func TestSomebodyWhoAlwaysAcceptsIsInAtOnce(t *testing.T) {
	f := setup(t)
	f.gives(t, "@bao", librarydomain.RoleView)
	second := f.publish(t, "")
	_, err := f.give(second, "@bao", librarydomain.RoleView)
	must(t, err)
	f.sendOf(t, f.publish(t, ""), "@bao")
	f.decides(t, f.bao, sharingdomain.ShareAcceptAlways)
	wants(t, "all that waited", f.originals(t, f.bao), []string{"accepted view", "accepted view"})
	if got := f.shared(t, f.bao); len(got) != 1 || got[0].State != sharingdomain.ShareAccepted {
		t.Errorf("the copy that waited: %+v", got)
	}
	third := f.publish(t, "")
	out, err := f.give(third, "bao@example.com", librarydomain.RoleEdit)
	must(t, err)
	if out.With.State != librarydomain.ShareInvited || out.With.Person != nil {
		t.Errorf("an address of somebody who always accepts: %+v", out.With)
	}
	out, err = f.give(f.publish(t, ""), "@bao", librarydomain.RoleEdit)
	must(t, err)
	if out.With.State != librarydomain.ShareIn {
		t.Errorf("to somebody who always accepts: %+v", out.With)
	}

	// The same for Always accept on a copy, and in Settings → People.
	f.gives(t, "@chi", librarydomain.RoleView)
	_, err = f.Sharing.Decide(ctx, f.chi, f.sharedFor(t, f.chi), sharingdomain.ShareAcceptAlways)
	must(t, err)
	wants(t, "by a copy", f.originals(t, f.chi), []string{"accepted view"})
	dan, _ := f.Person(t, "dan")
	f.gives(t, "@dan", librarydomain.RoleView)
	must(t, f.Sharing.Always(ctx, dan, string(f.ana), true))
	wants(t, "by Settings", f.originals(t, dan), []string{"accepted view"})
}

// The owner reads the same for somebody who has not answered, said no, takes
// nothing from them, or blocked them, by handle and by address, and for an
// address nobody has. Only who has not answered, and the unknown address, get
// anything.
func TestTheOwnerCannotTellWhoRefuses(t *testing.T) {
	nobody := sharingdomain.SendersNobody
	contacts := sharingdomain.SendersContacts
	for name, refuse := range map[string]func(t *testing.T, f *fixture){
		"blocked the owner": func(t *testing.T, f *fixture) { must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true)) },
		"takes from nobody": func(t *testing.T, f *fixture) {
			_, err := f.Sharing.SetPeople(ctx, f.bao, sharing.PeopleInput{WhoCanSend: &nobody})
			must(t, err)
		},
		"takes from people they accepted": func(t *testing.T, f *fixture) {
			_, err := f.Sharing.SetPeople(ctx, f.bao, sharing.PeopleInput{WhoCanSend: &contacts})
			must(t, err)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			refuse(t, f)
			byHandle, asked := f.gives(t, "@bao", librarydomain.RoleView), f.gives(t, "@chi", librarydomain.RoleView)
			if byHandle.State != asked.State || byHandle.Closed || byHandle.Role != asked.Role {
				t.Errorf("refusing %+v, asked %+v", byHandle, asked)
			}
			if n := f.mails(); n != 1 || f.Mail.Last().To != "chi@example.com" {
				t.Errorf("%d emails, the last to %s: only Chi gets one", n, f.Mail.Last().To)
			}
			byMail, missing := f.gives(t, "bao@example.com", librarydomain.RoleView), f.gives(t, "new@acme.dev", librarydomain.RoleView)
			byMail.To, byMail.LinkID, missing.To, missing.LinkID = "", "", "", ""
			if byMail != missing {
				t.Errorf("an address that refuses %+v, one nobody has %+v", byMail, missing)
			}
			if n := f.mails(); n != 2 || f.Mail.Last().To != "new@acme.dev" {
				t.Errorf("%d emails, the last to %s", n, f.Mail.Last().To)
			}
			wants(t, "the owner's list", f.listed(t), []string{"@bao view invited", "@chi view invited", "bao@example.com view invited", "new@acme.dev view invited"})
			wants(t, "Shared with Bao", f.originals(t, f.bao), []string{})
			_, err := f.Sharing.Decide(ctx, f.bao, f.artifact, sharingdomain.ShareAcceptOnce)
			wantKind(t, err, kernel.KindNotFound, "accepting what never came")
		})
	}
}

// A decline stays unknown to the owner, asks nobody again, and can be undone.
func TestADeclineIsNotTold(t *testing.T) {
	f := setup(t)
	before := f.gives(t, "@bao", librarydomain.RoleView)
	lines := len(f.words(t, f.Sharing, f.artifact))
	if it := f.decides(t, f.bao, sharingdomain.ShareDecline); it.State != sharingdomain.ShareDeclined || it.Title != "" {
		t.Errorf("declined: %+v", it)
	}
	wants(t, "the owner's list", f.listed(t), []string{"@bao view invited"})
	if n := len(f.words(t, f.Sharing, f.artifact)); n != lines {
		t.Error("the trace has a line about a decline")
	}
	after := f.gives(t, "@bao", librarydomain.RoleView)
	if *after.Person != *before.Person || after.State != before.State || after.At != before.At {
		t.Errorf("given again: %+v, before the decline %+v", after, before)
	}
	wants(t, "asked again", f.originals(t, f.bao), []string{})
	_, err := f.Sharing.Undo(ctx, f.bao, f.artifact)
	must(t, err)
	wants(t, "undone", f.originals(t, f.bao), []string{"request view"})
	f.decides(t, f.bao, sharingdomain.ShareDecline)
	f.Clock.Advance(sharingdomain.InviteTTL)
	wants(t, "once it ended", f.listed(t), []string{})
	mails := f.mails()
	f.gives(t, "@bao", librarydomain.RoleView)
	wants(t, "a new invitation to who said no", f.originals(t, f.bao), []string{})
	wants(t, "emails", f.mails(), mails)
}

// Given again with the same role nothing is sent and the answer is the same;
// another role is changed in the list, not by giving again.
func TestGivingAgainSendsNothing(t *testing.T) {
	for _, to := range []string{"@bao", "bao@example.com", "new@acme.dev"} {
		t.Run(to, func(t *testing.T) {
			f := setup(t)
			first := f.gives(t, to, librarydomain.RoleView)
			mails, lines := f.mails(), len(f.words(t, f.Sharing, f.artifact))
			f.Clock.Advance(2 * time.Hour)
			again := f.gives(t, to, librarydomain.RoleView)
			if again.To != first.To || again.LinkID != first.LinkID || again.At != first.At || again.State != first.State {
				t.Errorf("again %+v, first %+v", again, first)
			}
			_, err := f.give(f.artifact, to, librarydomain.RoleEdit)
			wantKind(t, err, kernel.KindConflict, "another role")
			if f.mails() != mails || len(f.words(t, f.Sharing, f.artifact)) != lines || len(f.listed(t)) != 1 {
				t.Errorf("%d emails, %d lines, people %q", f.mails(), len(f.words(t, f.Sharing, f.artifact)), f.listed(t))
			}
		})
	}
}

// An email opens for the account that has the address, confirmed, and for
// nobody it was forwarded to. Following its link is no consent.
func TestAnEmailInvitationIsForItsAddress(t *testing.T) {
	f := setup(t)
	with := f.gives(t, "new@acme.dev", librarydomain.RoleEdit)
	if with.Person != nil || with.To != "new@acme.dev" || with.LinkID == "" || with.State != librarydomain.ShareInvited {
		t.Errorf("the owner reads %+v", with)
	}
	mail := f.lastMail(t)
	if !strings.Contains(mail, " UTC.") {
		t.Error("missing UTC on the invitation expiry")
	}
	if !strings.Contains(mail, "You can view and edit it after you accept.") || !strings.Contains(mail, "Stop all invites to this address:") {
		t.Error("missing edit permission or stop instructions")
	}
	token := tokenIn(t, mail)
	if strings.Contains(mail, "Plan") || !strings.Contains(mail, "/invites/stop?token=") {
		t.Errorf("the email: %s", mail)
	}
	if _, err := f.Sharing.ClaimInvite(ctx, f.bao, token); !kernel.HasReason(err, kernel.ReasonOtherAddress) {
		t.Fatalf("forwarded to Bao: %v", err)
	}
	wants(t, "Bao", f.originals(t, f.bao), []string{})
	must(t, f.Signin.SetEmail(ctx, f.chi, "new@acme.dev"))
	if _, err := f.Sharing.ClaimInvite(ctx, f.chi, token); !kernel.HasReason(err, kernel.ReasonOtherAddress) {
		t.Fatalf("unconfirmed address: %v", err)
	}
	f.refused(t, "unconfirmed", f.chi, token, kernel.KindForbidden, kernel.ReasonOtherAddress)
	dan, _ := f.Member(t, "new@acme.dev", account.RoleMember)
	got, err := f.Sharing.ClaimInvite(ctx, dan, token)
	must(t, err)
	if len(got.Items) != 1 || got.Items[0].State != sharingdomain.ShareRequest || got.Items[0].Title != "" {
		t.Errorf("claimed: %+v", got)
	}
	wants(t, "following the link", f.reads(t, dan), "")
	wants(t, "the owner sees the address", f.listed(t), []string{"new@acme.dev edit invited"})
	_, err = f.Sharing.ClaimInvite(ctx, dan, token)
	must(t, err)
	f.decides(t, dan, sharingdomain.ShareAcceptOnce)
	wants(t, "in", f.reads(t, dan), librarydomain.RoleEdit)
	wants(t, "one line, by name", f.listed(t), []string{"new@acme.dev @new edit in"})
	_, err = f.Sharing.ClaimInvite(ctx, dan, token)
	must(t, err)

	x, err := f.Library.Resolve(ctx, library.Caller{Account: dan}, f.artifact, librarydomain.RoleView)
	must(t, err)
	must(t, f.Sharing.Leave(ctx, x))
	// Who came by it may come back, and is asked again.
	_, err = f.Sharing.ClaimInvite(ctx, dan, token)
	must(t, err)
	wants(t, "a link that was used, after leaving", f.originals(t, dan), []string{"request edit"})
	wants(t, "before the answer", f.reads(t, dan), "")
}

// The link in an email lets nobody in whom the owner removed since, whose
// artifact is gone, or once either blocked the other; nor after its end.
func TestAMailedLinkStopsWithWhatClosesIt(t *testing.T) {
	for name, close := range map[string]func(t *testing.T, f *fixture, bao sharing.SharePerson){
		"removed": func(t *testing.T, f *fixture, bao sharing.SharePerson) {
			must(t, f.Store.Sharing().SetShareState(ctx, bao, librarydomain.ShareRemoved))
		},
		"deleted": func(t *testing.T, f *fixture, _ sharing.SharePerson) {
			must(t, f.Library.Delete(ctx, f.ana, f.artifact))
		},
		"deleted and brought back": func(t *testing.T, f *fixture, _ sharing.SharePerson) {
			must(t, f.Library.Delete(ctx, f.ana, f.artifact))
			must(t, f.Library.Restore(ctx, f.ana, f.artifact))
		},
		"blocked by the owner": func(t *testing.T, f *fixture, _ sharing.SharePerson) {
			must(t, f.Sharing.Block(ctx, f.ana, string(f.bao), true))
		},
		"blocked the owner": func(t *testing.T, f *fixture, _ sharing.SharePerson) {
			must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
		},
		"over": func(_ *testing.T, f *fixture, _ sharing.SharePerson) { f.Clock.Advance(sharingdomain.InviteTTL) },
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			f.gives(t, "bao@example.com", librarydomain.RoleView)
			token := tokenIn(t, f.lastMail(t))
			bao, err := f.Store.Sharing().GetSharePerson(ctx, f.artifact, f.bao)
			must(t, err)
			close(t, f, bao)
			_, err = f.Sharing.ClaimInvite(ctx, f.bao, token)
			wantKind(t, err, kernel.KindNotFound, "the link")
			_, err = f.Sharing.Decide(ctx, f.bao, f.artifact, sharingdomain.ShareAcceptOnce)
			wantKind(t, err, kernel.KindNotFound, "the answer")
			wants(t, "Bao reads", f.reads(t, f.bao), "")
		})
	}
}

// Somebody who made their account after the invitation has no line yet that a
// block could end: the block itself keeps the link shut.
func TestABlockShutsALinkMailedBeforeTheAccount(t *testing.T) {
	for _, byOwner := range []bool{true, false} {
		t.Run(fmt.Sprintf("by the owner %v", byOwner), func(t *testing.T) {
			f := setup(t)
			f.gives(t, "new@acme.dev", librarydomain.RoleView)
			token := tokenIn(t, f.lastMail(t))
			dan, _ := f.Member(t, "new@acme.dev", account.RoleMember)
			who, whom := dan, f.ana
			if byOwner {
				who, whom = f.ana, dan
			}
			must(t, f.Sharing.Block(ctx, who, string(whom), true))
			_, err := f.Sharing.ClaimInvite(ctx, dan, token)
			wantKind(t, err, kernel.KindNotFound, "the link")
			must(t, f.Sharing.Block(ctx, who, string(whom), false))
			wants(t, "once unblocked, without opening the link again", f.originals(t, dan), []string{})
		})
	}
}

// One person invited by handle and by address: two lines for the owner, who
// must not learn that they are one, one request for the person, one answer.
func TestTwoAddressesOfOnePersonAreOneRequest(t *testing.T) {
	for _, order := range [][]string{{"@bao", "bao@example.com"}, {"bao@example.com", "@bao"}} {
		t.Run(order[0]+" first", func(t *testing.T) {
			f := setup(t)
			f.gives(t, order[0], librarydomain.RoleView)
			second := f.gives(t, order[1], librarydomain.RoleEdit)
			if second.State != librarydomain.ShareInvited || second.Role != librarydomain.RoleEdit {
				t.Errorf("the second: %+v", second)
			}
			if got := f.listed(t); len(got) != 2 {
				t.Errorf("the owner sees %q, want both", got)
			}
			wants(t, "Shared with Bao", f.originals(t, f.bao), []string{"request edit"})
			f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
			if got := f.listed(t); len(got) != 1 || !strings.Contains(got[0], "@bao edit in") {
				t.Errorf("once Bao is in: %q", got)
			}
		})
	}
	t.Run("in already", func(t *testing.T) {
		f := setup(t)
		f.gives(t, "@bao", librarydomain.RoleView)
		f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
		with := f.gives(t, "bao@example.com", librarydomain.RoleEdit)
		if with.State != librarydomain.ShareInvited || with.Person != nil {
			t.Errorf("it tells whose address it is: %+v", with)
		}
		wants(t, "until they open it", f.reads(t, f.bao), librarydomain.RoleView)
		_, err := f.Sharing.ClaimInvite(ctx, f.bao, tokenIn(t, f.lastMail(t)))
		must(t, err)
		wants(t, "opened", f.reads(t, f.bao), librarydomain.RoleEdit)
		if got := f.listed(t); len(got) != 1 {
			t.Errorf("one line then: %q", got)
		}
	})
}

// Giving Can edit stops Keep up to date in the same step, also while the
// person is only invited, refuses, or has no account yet; and what is made
// meanwhile starts paused. Can view stops nothing.
func TestGivingCanEditStopsKeepUpToDate(t *testing.T) {
	for _, c := range []struct {
		to, role string
		block    bool
		paused   bool
	}{{"@bao", librarydomain.RoleEdit, false, true}, {"@bao", librarydomain.RoleEdit, true, true}, {"bao@example.com", librarydomain.RoleEdit, false, true},
		{"new@acme.dev", librarydomain.RoleEdit, false, true}, {"@bao", librarydomain.RoleView, false, false}, {"new@acme.dev", librarydomain.RoleView, false, false}} {
		t.Run(fmt.Sprintf("%s %s %v", c.to, c.role, c.block), func(t *testing.T) {
			f := setup(t)
			host, err := f.Sharing.PublishHere(ctx, f.ana)
			must(t, err)
			page := func(name string) sharing.SentCopy {
				out, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID, Name: name, SendID: "send-" + name, Sync: true})
				must(t, err)
				return out
			}
			page("before")
			if c.block {
				must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
			}
			f.gives(t, c.to, c.role)
			if made := page("after1"); made.SyncPaused != c.paused {
				t.Errorf("a page made since: paused %v, want %v", made.SyncPaused, c.paused)
			}
			for _, x := range copiesOf(t, f.Sharing, f) {
				if x.SyncPaused != c.paused {
					t.Errorf("%s: paused %v, want %v", x.Name, x.SyncPaused, c.paused)
				}
			}
		})
	}
}

// Leaving is for the person only: the owner sees it in the trace and may
// invite them again.
func TestLeaving(t *testing.T) {
	f := setup(t)
	reach := func(who kernel.OwnerID) library.Reach {
		x, err := f.Library.Resolve(ctx, library.Caller{Account: who}, f.artifact, librarydomain.RoleView)
		must(t, err)
		return x
	}
	f.gives(t, "@bao", librarydomain.RoleEdit)
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	x := reach(f.bao)
	must(t, f.Sharing.Leave(ctx, x))
	wants(t, "Bao reads", f.reads(t, f.bao), "")
	wants(t, "Shared with Bao", f.originals(t, f.bao), []string{})
	wants(t, "the owner's list", f.listed(t), []string{})
	if did := f.words(t, f.Sharing, f.artifact); did[len(did)-1] != "person person_left" {
		t.Errorf("the trace: %q", did)
	}
	wantKind(t, f.Sharing.Leave(ctx, x), kernel.KindNotFound, "leaving twice")
	wantKind(t, f.Sharing.Leave(ctx, reach(f.ana)), kernel.KindInvalid, "the owner leaving")
	f.Clock.Advance(2 * time.Hour)
	f.gives(t, "@bao", librarydomain.RoleView)
	wants(t, "invited again", f.originals(t, f.bao), []string{"request view"})
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	wants(t, "in again", f.reads(t, f.bao), librarydomain.RoleView)
}

// Block and report ends the invitation, blocks the owner and tells the admins,
// with nothing of the artifact.
func TestBlockingAnInvitation(t *testing.T) {
	f := setup(t)
	f.gives(t, "@bao", librarydomain.RoleView)
	it, err := f.Sharing.Answer(ctx, f.bao, f.artifact, sharing.Answer{Decision: sharingdomain.ShareBlock, Reason: "I don't know them"})
	must(t, err)
	wants(t, "the answer", it.State, sharingdomain.ShareBlocked)
	wants(t, "the owner's list", f.listed(t), []string{"@bao view invited"})
	p, err := f.Sharing.Person(ctx, f.bao, string(f.ana))
	must(t, err)
	if !p.Blocked {
		t.Error("the owner is not blocked")
	}
	reports, err := f.Accounts.Reports(ctx, f.ana)
	must(t, err)
	if raw := fmt.Sprintf("%+v", reports); !strings.Contains(raw, "I don't know them") || strings.Contains(raw, "Plan") {
		t.Errorf("the report: %s", raw)
	}
	_, err = f.Sharing.Undo(ctx, f.bao, f.artifact)
	wantKind(t, err, kernel.KindNotFound, "undoing a block")
}

// The limits are those of sending copies, counted together, and hold for an
// address that has an account as for one that has none.
func TestTheLimitsOfGiving(t *testing.T) {
	refused := func(t *testing.T, err error, says string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%v, want %q", err, says)
		}
	}
	t.Run("addresses in a day", func(t *testing.T) {
		f := setup(t)
		for i := range sharingdomain.InvitesPerDay {
			f.gives(t, fmt.Sprintf("p%d@acme.dev", i), librarydomain.RoleView)
		}
		people := len(f.listed(t))
		for _, to := range []string{"bao@example.com", "new@acme.dev"} {
			_, err := f.give(f.artifact, to, librarydomain.RoleView)
			refused(t, err, "invites today")
		}
		if len(f.listed(t)) != people || f.mails() != people {
			t.Error("a refused invitation left something")
		}
		f.gives(t, "@bao", librarydomain.RoleView)
	})
	t.Run("people on an artifact", func(t *testing.T) {
		f := setup(t)
		for i := range sharingdomain.MaxPeople {
			f.Person(t, fmt.Sprintf("p%d", i))
			f.gives(t, fmt.Sprintf("@p%d", i), librarydomain.RoleView)
		}
		_, err := f.give(f.artifact, "@bao", librarydomain.RoleView)
		if !kernel.HasReason(err, kernel.ReasonTooMany) {
			t.Errorf("one more: %v", err)
		}
		other := f.publish(t, "")
		for i := range sharingdomain.SendsPerHour - sharingdomain.MaxPeople - 1 {
			_, err := f.give(other, fmt.Sprintf("@p%d", i), librarydomain.RoleView)
			must(t, err)
		}
		f.sendOf(t, other, "@bao")
		_, err = f.give(other, "@chi", librarydomain.RoleView)
		refused(t, err, "in the last hour")
		_, err = f.Sharing.Send(ctx, f.ana, other, sharing.SendInput{To: "@chi"})
		refused(t, err, "in the last hour")
	})
}

// What can't be given, and to whom.
func TestWhatIsRefusedToGive(t *testing.T) {
	f := setup(t)
	kinds := map[string]kernel.Kind{}
	for name, c := range map[string]struct {
		who  kernel.OwnerID
		id   string
		in   sharing.GiveInput
		want kernel.Kind
	}{
		"to nobody":                {f.ana, f.artifact, sharing.GiveInput{To: " ", Role: "view"}, kernel.KindInvalid},
		"no role":                  {f.ana, f.artifact, sharing.GiveInput{To: "@bao"}, kernel.KindInvalid},
		"the owner's role":         {f.ana, f.artifact, sharing.GiveInput{To: "@bao", Role: "owner"}, kernel.KindInvalid},
		"an end that passed":       {f.ana, f.artifact, sharing.GiveInput{To: "@bao", Role: "view", EndsAt: 1}, kernel.KindInvalid},
		"an end years ahead":       {f.ana, f.artifact, sharing.GiveInput{To: "@bao", Role: "view", EndsAt: kernel.Millis(f.Clock.Now().Add(9000 * time.Hour))}, kernel.KindInvalid},
		"a handle nobody has":      {f.ana, f.artifact, sharing.GiveInput{To: "@nobody", Role: "view"}, kernel.KindNotFound},
		"to themselves":            {f.ana, f.artifact, sharing.GiveInput{To: "@ana", Role: "view"}, kernel.KindInvalid},
		"somebody else's artifact": {f.bao, f.artifact, sharing.GiveInput{To: "@chi", Role: "view"}, kernel.KindNotFound},
		"none":                     {f.ana, "t_none", sharing.GiveInput{To: "@chi", Role: "view"}, kernel.KindNotFound},
	} {
		_, err := f.Sharing.Give(ctx, library.Caller{Account: c.who}, c.id, c.in)
		if kinds[name] = kernel.KindOf(err); err == nil || kinds[name] != c.want {
			t.Errorf("%s: %v, want %s", name, err, c.want)
		}
	}
	f.gives(t, "@bao", librarydomain.RoleEdit)
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	_, err := f.Sharing.Give(ctx, library.Caller{Account: f.bao}, f.artifact, sharing.GiveInput{To: "@chi", Role: "view"})
	wantKind(t, err, kernel.KindNotFound, "by somebody who may edit")
	_, err = f.Sharing.Give(ctx, library.Caller{Account: f.ana, SessionID: f.agent.SessionID}, f.artifact, sharing.GiveInput{To: "@chi", Role: "view"})
	wantKind(t, err, kernel.KindNotFound, "by an agent of the owner")
	must(t, f.Sharing.Block(ctx, f.ana, string(f.chi), true))
	_, err = f.give(f.artifact, "@chi", librarydomain.RoleView)
	wantKind(t, err, kernel.KindConflict, "to somebody the owner blocked")
	if got := f.listed(t); !slices.Equal(got, []string{"@bao edit in"}) {
		t.Errorf("the list after refusals: %q", got)
	}
}

// Somebody suspended: a handle says that they can't receive, as for a copy; an
// address doesn't say that they have it.
func TestGivingToSomebodySuspended(t *testing.T) {
	f := setup(t)
	must(t, f.Accounts.Suspend(ctx, f.ana, f.bao, account.SuspendInput{Suspended: true}))
	_, err := f.give(f.artifact, "@bao", librarydomain.RoleView)
	wantKind(t, err, kernel.KindForbidden, "by handle")
	suspended, missing := f.gives(t, "bao@example.com", librarydomain.RoleView), f.gives(t, "new@acme.dev", librarydomain.RoleView)
	if suspended.State != missing.State || suspended.Closed || suspended.Person != nil {
		t.Errorf("by address %+v, for nobody %+v", suspended, missing)
	}
}

// Without email giving works, and the owner is told that none went out. An
// address that stopped all emails gets none, and the owner reads the same.
func TestGivingWithoutEmail(t *testing.T) {
	f := setup(t)
	f.gives(t, "new@acme.dev", librarydomain.RoleView)
	must(t, f.Sharing.StopInvites(ctx, tokenIn(t, f.lastMail(t))))
	second := f.publish(t, "")
	out, err := f.give(second, "new@acme.dev", librarydomain.RoleView)
	must(t, err)
	if f.mails() != 1 || out.With.State != librarydomain.ShareInvited || out.NoMail {
		t.Errorf("%d emails, %+v", f.mails(), out)
	}
	f.Mail.Off = true
	out, err = f.give(second, "@bao", librarydomain.RoleView)
	must(t, err)
	if !out.NoMail || len(f.originals(t, f.bao)) != 1 {
		t.Errorf("without email: %+v, Bao has %q", out, f.originals(t, f.bao))
	}
}

func TestAnInvitationWaitsForDaysOfTheServersClock(t *testing.T) {
	const day = 24 * time.Hour
	f := setup(t)
	for i, days := range []int{1, 30} {
		// The moment a device a day ahead or behind makes of the days.
		wrong := f.Clock.Now().Add(time.Duration(days)*day + []time.Duration{-day, day}[i]).UnixMilli()
		out, err := f.Sharing.Give(ctx, library.Caller{Account: f.ana}, f.artifact, sharing.GiveInput{
			To: fmt.Sprintf("day%d@acme.dev", days), Role: librarydomain.RoleView, EndsAt: wrong, EndsInDays: &days})
		must(t, err)
		links, err := f.Store.Sharing().ListMailedLinks(ctx, f.ana, f.artifact)
		must(t, err)
		want := f.Clock.Now().Add(time.Duration(days) * day)
		if !slices.ContainsFunc(links, func(l sharing.MailedLink) bool { return l.ID == out.With.LinkID && l.EndsAt.Equal(want) }) {
			t.Errorf("%d days: none of %+v is %s and ends %v", days, links, out.With.LinkID, want)
		}
	}
	for _, days := range []int{-1, 0, 31} {
		_, err := f.Sharing.Give(ctx, library.Caller{Account: f.ana}, f.artifact, sharing.GiveInput{
			To: "late@acme.dev", Role: librarydomain.RoleView, EndsInDays: &days})
		wantKind(t, err, kernel.KindInvalid, fmt.Sprintf("%d days", days))
	}
}
