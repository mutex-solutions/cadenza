package sharing_test

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A first send is a request with no title; the sender sees only "Sent"
// until a contact opens it (R60, R72).
func TestSendIsARequestAndSenderSeesSent(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "@bao")
	if sent.State != sharingdomain.CopySent || sent.Audience != sharingdomain.AudiencePerson {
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

// Sends to people are limited per hour (R73).
func TestSendsPerHour(t *testing.T) {
	f := setup(t)
	for range sharingdomain.SendsPerHour {
		f.send(t, "@bao")
	}
	_, err := f.Sharing.Send(ctx, f.ana, f.artifact, sharing.SendInput{To: "@bao"})
	wantKind(t, err, kernel.KindForbidden, "one over the hourly limit")
	f.Clock.Advance(time.Hour + time.Minute)
	f.send(t, "@bao")
}

// Taking back everything sent to one person removes it for them (R79).
func TestTakeBackFrom(t *testing.T) {
	f := setup(t)
	f.send(t, "@bao")
	f.send(t, "bao@example.com")
	must(t, f.Sharing.TakeBackFrom(ctx, f.ana, string(f.bao)))
	if left := f.shared(t, f.bao); len(left) != 0 {
		t.Fatalf("left %+v", left)
	}
	page, err := f.Sharing.Person(ctx, f.ana, string(f.bao))
	must(t, err)
	if len(page.Sent) != 2 || page.Sent[0].State != sharingdomain.CopyRemoved {
		t.Fatalf("person page %+v", page)
	}
}
