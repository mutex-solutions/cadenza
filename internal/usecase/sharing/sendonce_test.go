package sharing_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The app that lost the answer asks again with the same id: it gets the copy
// the first call made, and nobody gets a second one or a second email.
func TestSendAgainUnderTheSameIDReturnsTheFirstCopy(t *testing.T) {
	f := setup(t)
	for _, to := range []string{"@bao", "new@else.example"} {
		in := sharing.SendInput{To: to, SendID: "s_0123456789"}
		first, err := f.Sharing.Send(ctx, f.ana, f.artifact, in)
		must(t, err)
		mails := f.mails()
		in.To = " " + strings.ToUpper(to) + " "
		again, err := f.Sharing.Send(ctx, f.ana, f.artifact, in)
		must(t, err)
		if again != first {
			t.Fatalf("%s sent again: %+v, want the first %+v", to, again, first)
		}
		if n := f.mails(); n != mails {
			t.Fatalf("%s: %d emails after sending again, want %d", to, n, mails)
		}
	}
	if n := len(f.shared(t, f.bao)); n != 1 {
		t.Fatalf("bao has %d requests, want one", n)
	}
	list, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
	must(t, err)
	if len(list.Copies) != 2 {
		t.Fatalf("copies %+v", list.Copies)
	}
}

// The answer to a send was lost, and the sender's handle changed before they
// asked again: they get the copy that went out, under the handle shown then.
func TestSendAgainAfterAChangedHandleReturnsTheFirstCopy(t *testing.T) {
	f := setup(t)
	in := sharing.SendInput{To: "@bao", SendID: "s_0123456789", As: "ana"}
	first, err := f.Sharing.Send(ctx, f.ana, f.artifact, in)
	must(t, err)
	must(t, f.choose(f.ana, "ana.new"))
	again, err := f.Sharing.Send(ctx, f.ana, f.artifact, in)
	must(t, err)
	if again.ID != first.ID || len(f.shared(t, f.bao)) != 1 {
		t.Fatalf("sent again: %+v, want the first %+v", again, first)
	}
	in.To = "@chi"
	_, err = f.Sharing.Send(ctx, f.ana, f.artifact, in)
	changed(t, err, "ana.new")
}

// One id is one send: for somebody else, another artifact or another version
// it is no receipt, and one address still gets one copy of each artifact.
func TestASendIDStandsForOneSend(t *testing.T) {
	f := setup(t)
	id := "s_0123456789"
	send := func(artifact string, in sharing.SendInput) (sharing.SentCopy, error) {
		in.SendID = id
		return f.Sharing.Send(ctx, f.ana, artifact, in)
	}
	first, err := send(f.artifact, sharing.SendInput{To: "@bao"})
	must(t, err)
	chi, err := send(f.artifact, sharing.SendInput{To: "@chi"})
	must(t, err)
	other, err := send(f.publish(t, ""), sharing.SendInput{To: "@bao"})
	must(t, err)
	if first.ID == chi.ID || first.ID == other.ID {
		t.Fatalf("one copy for two sends: %s %s %s", first.ID, chi.ID, other.ID)
	}
	_, err = send(f.artifact, sharing.SendInput{To: "@bao", Version: 1})
	wantKind(t, err, kernel.KindConflict, "the same id for another version")
	_, err = f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao", SendID: "s_9876543210"})
	wantKind(t, err, kernel.KindConflict, "another id for somebody who has a copy")
	for _, bad := range []string{"short", "s_0123 456789", strings.Repeat("x", 65)} {
		_, err = f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao", SendID: bad})
		wantKind(t, err, kernel.KindInvalid, "the send id "+bad)
	}
}

// A copy taken back is not sent again by a late retry, which says so.
func TestARetryDoesNotSendACopyThatWasRemoved(t *testing.T) {
	f := setup(t)
	in := sharing.SendInput{To: "@bao", SendID: "s_0123456789"}
	first, err := f.Sharing.Send(ctx, f.ana, f.artifact, in)
	must(t, err)
	must(t, f.Sharing.RemoveCopy(ctx, f.ana, first.ID))
	_, err = f.Sharing.Send(ctx, f.ana, f.artifact, in)
	wantKind(t, err, kernel.KindNotFound, "a retry after the copy was removed")
	if n := len(f.shared(t, f.bao)); n != 0 {
		t.Fatalf("bao has %d copies again", n)
	}
	in.SendID = "s_9876543210"
	_, err = f.Sharing.Send(ctx, f.ana, f.artifact, in)
	must(t, err)
}

// The list says what may still be sent, by the counts that refuse a send: a
// copy to an email takes an invite too.
func TestCopiesSayWhatMayStillBeSent(t *testing.T) {
	f := setup(t)
	left := func() sharing.SendsLeft {
		t.Helper()
		list, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
		must(t, err)
		if list.Left == nil {
			t.Fatal("the list doesn't say what is left")
		}
		return *list.Left
	}
	want := sharing.SendsLeft{Copies: sharingdomain.SendsPerHour, Invites: sharingdomain.InvitesPerDay}
	if got := left(); got != want {
		t.Fatalf("before any send %+v, want %+v", got, want)
	}
	f.send(t, "@bao")
	want.Copies--
	if got := left(); got != want {
		t.Fatalf("after a send to an account %+v, want %+v", got, want)
	}
	for i := range sharingdomain.InvitesPerDay {
		f.send(t, fmt.Sprintf("p%d@else.example", i))
		want.Copies, want.Invites = want.Copies-1, want.Invites-1
		if got := left(); got != want {
			t.Fatalf("after invite %d %+v, want %+v", i+1, got, want)
		}
	}
	_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "last@else.example"})
	wantKind(t, err, kernel.KindForbidden, "an invite with none left")
	f.Clock.Advance(time.Hour + time.Second)
	if got := left(); got.Copies != sharingdomain.SendsPerHour || got.Invites != 0 {
		t.Fatalf("an hour later %+v", got)
	}
}

// A send whose first answer got lost says again that no email went out, also
// when another server holds the copy.
func TestASendAskedAgainStillSaysThatNoEmailWentOut(t *testing.T) {
	f, home, w, h := twoServers(t)
	send := func() sharing.SentCopy {
		t.Helper()
		c, err := home.Send(ctx, f.ana, f.artifact, sharing.SendInput{HostID: h.ID, To: "@bao", SendID: "send-0001"})
		must(t, err)
		f.Sharing.FinishMail()
		return c
	}
	for range 2 {
		if c := send(); c.NoMail {
			t.Errorf("the host sends email: %+v", c)
		}
	}
	f.Mail.Off = true
	if c := send(); !c.NoMail {
		t.Errorf("the host sends none: %+v", c)
	}
	w.away = true
	if c := send(); c.NoMail || c.State == "" {
		t.Errorf("a host that is away: %+v", c)
	}
}
