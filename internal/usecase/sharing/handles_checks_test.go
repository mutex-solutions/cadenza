package sharing_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// taken is an admin taking who's live handle away.
func (f *fixture) taken(t *testing.T, who kernel.OwnerID, handle string) {
	t.Helper()
	must(t, f.Store.Account().InTx(ctx, func(r account.Repo) error {
		_, err := r.TakeHandle(ctx, who, handle, f.Clock.Now())
		return err
	}))
}

// Somebody who tried ten handles that weren't free still has the one kept for
// them: Continue and Send with it go through.
func TestTheKeptHandleGoesLiveAfterTenWrongTries(t *testing.T) {
	f := setup(t)
	for _, how := range []string{"continue", "send"} {
		mai := f.joins(t, how+"@x.vn", "")
		kept := f.people(t, mai).Suggested
		for range sharingdomain.NotFreePerHour {
			wantKind(t, f.choose(mai, "bao"), kernel.KindConflict, "a taken handle")
		}
		var err error
		if how == "continue" {
			err = f.choose(mai, kept)
		} else {
			_, err = f.Sharing.Send(ctx, mai, f.work(t, mai), sharing.SendInput{To: "new@acme.dev", As: kept})
		}
		if err != nil {
			t.Errorf("%s: %v", how, err)
		}
	}
}

// A handle an admin took away is not offered again with digits after it: not
// when it is typed, before and after the person has another live one, nor
// from an export.
func TestAHandleTakenAwayIsNotOfferedAgain(t *testing.T) {
	f := setup(t)
	mai := f.joins(t, "mai@x.vn", "")
	must(t, f.choose(mai, "bad.word"))
	f.taken(t, mai, "bad.word")
	typed := func(when string) {
		t.Helper()
		if _, free := reasonOf(f.choose(mai, "bad.word")); len(free) != 2 || strings.Contains(strings.Join(free, " "), "bad.word") {
			t.Errorf("%s: offers %v", when, free)
		}
	}
	typed("with none live")
	must(t, f.Sharing.KeepImported(ctx, mai, "bad.word"))
	if p := f.people(t, mai); p.Suggested == "" || strings.Contains(p.Suggested, "bad.word") {
		t.Errorf("an import keeps %q", p.Suggested)
	}
	must(t, f.choose(mai, "mai.good"))
	typed("with another live")
}

// Handles from exports that aren't free count like typed ones: after ten in an
// hour an import offers nothing new, free or not. The kept one still goes live.
func TestAnImportTriesNoMoreHandlesThanTypingDoes(t *testing.T) {
	f := setup(t)
	mai := f.joins(t, "mai@x.vn", "")
	must(t, f.Sharing.KeepImported(ctx, mai, "mai.free"))
	for range 2 * sharingdomain.NotFreePerHour { // theirs already, so it counts for nothing
		must(t, f.Sharing.KeepImported(ctx, mai, "mai.free"))
	}
	for i, taken := range []string{"bao", "chi", "admin", "bao", "chi", "bao", "chi", "bao", "chi", "bao"} {
		if err := f.Sharing.KeepImported(ctx, mai, taken); err != nil {
			t.Fatalf("import %d: %v", i+1, err)
		}
	}
	kept := f.people(t, mai).Suggested
	if !strings.HasPrefix(kept, "bao.") {
		t.Fatalf("the tenth import keeps %q", kept)
	}
	for _, handle := range []string{"chi", "nobody.here", "admin"} {
		wantKind(t, f.Sharing.KeepImported(ctx, mai, handle), kernel.KindRateLimited, "an 11th import, of "+handle)
		if now := f.people(t, mai).Suggested; now != kept {
			t.Errorf("an import of %s past the limit offers %q", handle, now)
		}
	}
	wantKind(t, f.choose(mai, "bao"), kernel.KindRateLimited, "typing after ten imports")
	must(t, f.choose(mai, kept))
}

// Somebody with a live handle is offered two free ones for a reserved word
// too.
func TestALiveHandleIsOfferedOthersForAReservedOne(t *testing.T) {
	f := setup(t)
	if reason, free := reasonOf(f.choose(f.bao, "admin")); reason != kernel.ReasonHandleNotFree || len(free) != 2 {
		t.Fatalf("%s, offers %v", reason, free)
	}
}

// New digits take the place of the ones a kept handle has.
func TestOfferedHandlesDontPileUpDigits(t *testing.T) {
	f := setup(t)
	must(t, f.choose(f.chi, "mai.tran"))
	mai := f.joins(t, "mai.tran@x.vn", "")
	f.people(t, mai) // keeps mai.tran and two digits
	_, free := reasonOf(f.choose(mai, "admin"))
	if len(free) != 2 {
		t.Fatalf("offers %v", free)
	}
	for _, h := range free {
		if !strings.HasPrefix(h, "mai.tran.") || strings.Count(h, ".") != 2 {
			t.Errorf("offers %s", h)
		}
	}
}

// Somebody who was blocked by a person who then took another handle doesn't
// learn it anywhere, and nothing says there was a block: they go on reading
// the handle they knew. A block alone changes nothing they see.
func TestABlockedPersonDoesNotLearnTheNewHandle(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	must(t, f.Sharing.Always(ctx, f.ana, string(f.bao), true))
	_, err := f.Sharing.Send(ctx, f.bao, f.work(t, f.bao), sharing.SendInput{To: "@ana"})
	must(t, err)
	sees := func() []string {
		t.Helper()
		page, err := f.Sharing.Person(ctx, f.ana, string(f.bao))
		must(t, err)
		list, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
		must(t, err)
		contact := f.people(t, f.ana).Contacts[0]
		if contact.Was != "" || page.Person.Was != "" {
			t.Errorf("is told of a change: %+v", contact)
		}
		return []string{contact.Handle, page.Person.Handle, strings.TrimPrefix(list.Copies[0].To, "@"), f.shared(t, f.ana)[0].From.Handle}
	}
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
	if got := f.find(t, f.Sharing, f.ana, "bao"); len(got) != 1 {
		t.Errorf("the field shows the block: %+v", got)
	}
	must(t, f.choose(f.bao, "quiet.place"))
	for i, h := range sees() {
		if h != "bao" {
			t.Errorf("place %d shows @%s", i, h)
		}
	}
	for name, svc := range map[string]*sharing.Service{"known": f.Sharing, "everybody": f.everybody()} {
		if got := f.find(t, svc, f.ana, "quiet"); len(got) != 0 {
			t.Errorf("%s: typing the new handle finds %v", name, handles(got))
		}
	}
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), false))
	page, err := f.Sharing.Person(ctx, f.ana, string(f.bao))
	must(t, err)
	if page.Person.Handle != "quiet.place" || page.Person.Was != "bao" {
		t.Errorf("once unblocked: %+v", page.Person)
	}
}

// The note that somebody looks like a contact names that contact by the handle
// the viewer knows, as every list does: not the one they took after blocking.
func TestALookAlikeNamesTheHandleTheViewerKnows(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Always(ctx, f.ana, string(f.bao), true))
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
	must(t, f.choose(f.bao, "quiet.place"))
	for name, want := range map[string]string{f.people(t, f.bao).Name: "bao", "quiet place": ""} {
		_, err := f.Sharing.SetPeople(ctx, f.chi, sharing.PeopleInput{Name: &name})
		must(t, err)
		page, err := f.Sharing.Person(ctx, f.ana, string(f.chi))
		must(t, err)
		if page.Person.LooksLike != want {
			t.Errorf("somebody named %q looks like @%s, want %q", name, page.Person.LooksLike, want)
		}
	}
}

// Nobody is asked to accept something from a person without a handle: a
// request waits while its sender has none, and comes back with the next.
func TestARequestAlwaysSaysWhoSentIt(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	f.taken(t, f.ana, "ana")
	if got := f.shared(t, f.bao); len(got) != 0 {
		t.Fatalf("a request from nobody: %+v", got[0].From)
	}
	must(t, f.choose(f.ana, "ana.new"))
	if got := f.shared(t, f.bao); len(got) != 1 || got[0].From.Handle != "ana.new" {
		t.Fatalf("with the next handle: %+v", got)
	}
}

func TestADeletedAccountIsNotNamedToThoseWhoSentToIt(t *testing.T) {
	f := setup(t)
	byHandle, byEmail := f.send(t, "@bao"), f.sendOf(t, f.publish(t, ""), "bao@example.com")
	must(t, f.Accounts.DeleteSelf(ctx, f.bao, "bao@example.com"))
	for artifact, want := range map[string]string{byHandle.ArtifactID: "Deleted account", byEmail.ArtifactID: "bao@example.com"} {
		list, err := f.Sharing.Copies(ctx, f.ana, artifact)
		must(t, err)
		if list.Copies[0].To != want {
			t.Errorf("sent to %q, want %q", list.Copies[0].To, want)
		}
	}
}

// afterRead is accounts that run then once somebody read one.
type afterRead struct {
	sharing.Accounts
	then func()
}

func (a afterRead) Get(c context.Context, id kernel.OwnerID) (*account.Account, error) {
	acct, err := a.Accounts.Get(c, id)
	a.then()
	return acct, err
}

// An account deleted while its first handle is being made keeps none, so the
// handle is free.
func TestADeletedAccountKeepsNoHandle(t *testing.T) {
	f := setup(t)
	merle := f.joins(t, "merle@x.vn", "")
	svc := f.with(func(d *sharing.Deps) {
		d.Accounts = afterRead{d.Accounts, func() { must(t, f.Accounts.DeleteSelf(ctx, merle, "merle@x.vn")) }}
	})
	_, err := svc.People(ctx, merle)
	wantKind(t, err, kernel.KindNotFound, "a deleted account's settings")
	must(t, f.choose(f.bao, "merle"))
}

// The answer to a send through a source was lost and the sender changed their
// handle since: sending again under the old one changes nothing there.
func TestSendingAgainThroughASourceChecksTheHandleShown(t *testing.T) {
	f, home, w, host := twoServers(t)
	w.lose = 1
	in := sharing.SendInput{To: "@bao", HostID: host.ID, As: "ana"}
	_, err := home.Send(ctx, f.ana, f.artifact, in)
	wantKind(t, err, kernel.KindUnavailable, "a lost answer")
	version := func() int {
		c, err := f.Store.Sharing().GetCopy(ctx, f.shared(t, f.bao)[0].ID)
		must(t, err)
		return c.Content.Version
	}
	must(t, f.choose(f.ana, "ana.new"))
	f.publish(t, f.artifact)
	_, err = home.Send(ctx, f.ana, f.artifact, in)
	changed(t, err, "ana.new")
	if v := version(); v != 1 {
		t.Fatalf("bao's copy has version %d", v)
	}
	in.As = "ana.new"
	_, err = home.Send(ctx, f.ana, f.artifact, in)
	must(t, err)
	if v := version(); v != 2 {
		t.Fatalf("after the next press bao's copy has version %d", v)
	}
}

// Its receiver changed their handle since: sending again finishes the copy
// there is, whether nobody has the old one or somebody else by now.
func TestSendingAgainReachesWhoGotItFirst(t *testing.T) {
	for _, reused := range []bool{false, true} {
		t.Run(fmt.Sprintf("reused %v", reused), func(t *testing.T) {
			f, home, w, host := twoServers(t)
			w.lose = 1
			in := sharing.SendInput{To: "@bao", HostID: host.ID, As: "ana"}
			_, err := home.Send(ctx, f.ana, f.artifact, in)
			wantKind(t, err, kernel.KindUnavailable, "a lost answer")
			must(t, f.choose(f.bao, "bao.new"))
			if reused {
				f.Clock.Advance(sharingdomain.HandleHeldFor)
				must(t, f.choose(f.chi, "bao"))
			}
			sent, err := home.Send(ctx, f.ana, f.artifact, in)
			must(t, err)
			if sent.To != "@bao.new" || len(f.shared(t, f.bao)) != 1 || len(f.shared(t, f.chi)) != 0 {
				t.Fatalf("sent to %s; bao has %d, chi %d", sent.To, len(f.shared(t, f.bao)), len(f.shared(t, f.chi)))
			}
		})
	}
}

// A person on another source changes their handle: they get no second copy
// under the new one, and the list has it from the next update on.
func TestACopyOnASourceFollowsTheNewHandle(t *testing.T) {
	f, home, _, host := twoServers(t)
	in := sharing.SendInput{To: "@bao", HostID: host.ID, As: "ana"}
	sent, err := home.Send(ctx, f.ana, f.artifact, in)
	must(t, err)
	byEmail := f.publish(t, "")
	_, err = home.Send(ctx, f.ana, byEmail, sharing.SendInput{To: "bao@example.com", HostID: host.ID, As: "ana"})
	must(t, err)
	must(t, f.choose(f.bao, "bao.new"))
	in.To = "@bao.new"
	_, err = home.Send(ctx, f.ana, f.artifact, in)
	wantKind(t, err, kernel.KindConflict, "a second copy under the new handle")
	// Refusing here would tell whose the address is.
	_, err = home.Send(ctx, f.ana, byEmail, in)
	must(t, err)

	f.publish(t, f.artifact)
	for i, want := range []string{"@bao.new", "@bao.new"} { // the note that it went by handle stays
		up, err := home.UpdateCopy(ctx, f.ana, sent.ID)
		must(t, err)
		if list := copiesOf(t, home, f); up.To != want || len(list) != 1 || list[0].To != want {
			t.Fatalf("update %d: to %s, listed %+v", i, up.To, list)
		}
	}
}

// Somebody who blocked the sender and then changed their handle is nobody on a
// source either, for who types the new one. The copy they have goes on.
func TestASourceDoesNotGiveAwayWhoMovedAway(t *testing.T) {
	f, home, _, host := twoServers(t)
	in := sharing.SendInput{To: "@bao", HostID: host.ID, As: "ana"}
	sent, err := home.Send(ctx, f.ana, f.artifact, in)
	must(t, err)
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
	must(t, f.choose(f.bao, "quiet.place"))
	up, err := home.UpdateCopy(ctx, f.ana, sent.ID)
	must(t, err)
	if up.To != "@bao" {
		t.Fatalf("the update names %s", up.To)
	}
	in.To = "@quiet.place"
	for _, artifact := range []string{f.artifact, f.publish(t, "")} {
		_, err = home.Send(ctx, f.ana, artifact, in)
		wantKind(t, err, kernel.KindNotFound, "a send to the new handle")
		if !strings.Contains(err.Error(), "nobody is @quiet.place") {
			t.Errorf("the source says %v", err)
		}
	}
	if list := copiesOf(t, home, f); len(list) != 1 || list[0].To != "@bao" {
		t.Errorf("listed %+v", list)
	}
}
