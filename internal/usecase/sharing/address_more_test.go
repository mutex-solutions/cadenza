package sharing_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// receipt is what the agent reads about @bao on a new artifact.
func (f *fixture) receipt(t *testing.T) string {
	t.Helper()
	f.artifact = f.publish(t, "")
	return fmt.Sprint(f.Sharing.PostMentions(ctx, f.agent, f.mentionPost(t, "@bao")))
}

// A copy sent to an address says nothing about who took it: agents don't know
// its account by name either.
func TestACopyAcceptedByAddressMakesNoNameKnown(t *testing.T) {
	byAddress(t, func(t *testing.T, f *fixture, to string) string {
		f.send(t, to)
		if to == "bao@example.com" {
			_, err := f.Sharing.Decide(ctx, f.bao, f.shared(t, f.bao)[0].ID, sharingdomain.ShareAcceptOnce)
			must(t, err)
		}
		return fmt.Sprintf("told %s, asks %d", f.receipt(t), len(f.mentionQuestions(t)))
	})
}

// A copy sent by @name and accepted still makes that person known.
func TestACopyAcceptedByNameMakesThemKnown(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	_, err := f.Sharing.Decide(ctx, f.bao, f.shared(t, f.bao)[0].ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	if got := f.receipt(t); got != "[{bao invited}]" {
		t.Errorf("the agent is told %s", got)
	}
}

// Allow does the same beside an invited address, whoever has it.
func TestAllowBesideAnInvitedAddress(t *testing.T) {
	byAddress(t, func(t *testing.T, f *fixture, to string) string {
		f.askBao(t)
		f.gives(t, to, librarydomain.RoleView)
		if len(f.mentionQuestions(t)) == 1 {
			f.answerBao(t, true)
		}
		return fmt.Sprintf("listed %d, questions %d", len(f.listed(t)), len(f.mentionQuestions(t)))
	})
}

// An agent's mention does too.
func TestAgentMentionBesideAnInvitedAddress(t *testing.T) {
	byAddress(t, func(t *testing.T, f *fixture, to string) string {
		f.previously(t, f.bao, false)
		f.gives(t, to, librarydomain.RoleView)
		return fmt.Sprintf("told %v, listed %d", f.Sharing.PostMentions(ctx, f.agent, f.mentionPost(t, "@bao")), len(f.listed(t)))
	})
}

// An invitation by @name that ended reads the same after the address beside it
// was taken back.
func TestOwnMentionAfterAnEndedInvitationAndAnAddress(t *testing.T) {
	byAddress(t, func(t *testing.T, f *fixture, to string) string {
		_, err := f.Sharing.Give(ctx, library.Caller{Account: f.ana}, f.artifact, sharing.GiveInput{To: "@bao", Role: librarydomain.RoleView,
			EndsAt: f.Clock.Now().Add(time.Hour).UnixMilli()})
		must(t, err)
		f.gives(t, to, librarydomain.RoleView)
		f.Clock.Advance(2 * time.Hour)
		if len(f.listed(t)) != 1 {
			t.Fatalf("want only the address: %v", f.listed(t))
		}
		f.takeBackAddress(t)
		f.ownWord(t, "Ask @bao")
		return fmt.Sprintf("listed %v, questions %d", f.listed(t), len(f.mentionQuestions(t)))
	})
}

// Who came in by an address is on the list by name. Once removed, the owner's
// own mention still asks before it invites them again.
func TestOwnMentionStillAsksAboutARemovedPersonWhoCameByEmail(t *testing.T) {
	f := setup(t)
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	_, err := f.Sharing.SetSharePerson(ctx, library.Caller{Account: f.ana}, f.artifact, string(f.bao), sharing.PersonSet{Removed: true})
	must(t, err)
	f.ownWord(t, "Ask @bao")
	if len(f.listed(t)) != 0 || len(f.mentionQuestions(t)) != 1 {
		t.Errorf("listed %v, questions %d", f.listed(t), len(f.mentionQuestions(t)))
	}
}

// The owner's own mention reads the same of who blocked them as of who will say
// no, and reaches nobody who blocked them.
func TestOwnMentionOfWhoBlockedTheOwner(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
	f.ownWord(t, "Ask @bao")
	if len(f.listed(t)) != 1 {
		t.Errorf("the list shows the block: %v", f.listed(t))
	}
	row, err := f.Store.Sharing().GetSharePerson(ctx, f.artifact, f.bao)
	must(t, err)
	if row.State != librarydomain.ShareDeclined {
		t.Errorf("it reached who blocked: %+v", row)
	}
}
