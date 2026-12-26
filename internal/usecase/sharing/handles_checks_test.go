package sharing_test

import (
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
