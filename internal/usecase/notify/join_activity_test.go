package notify_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func TestJoiningDoesNotSilenceTheFirstEdit(t *testing.T) {
	w := setupTeam(t, librarydomain.RoleEdit)
	w.phone(t, w.ana, "ana")
	d, err := w.Library.SaveDraft(ctx, w.ana, library.DraftInput{Title: "Plan", Body: "one"})
	noErr(t, err)
	v, err := w.Library.PublishDraft(ctx, w.ana, library.PublishDraftInput{ID: d.ID})
	noErr(t, err)
	w.plan = v.ArtifactID
	sub := w.Bus.SubscribeTo(w.ana, 100)
	defer sub.Close()
	_, err = w.Sharing.Give(ctx, library.Caller{Account: w.ana}, w.plan, sharing.GiveInput{To: "@mai", Role: librarydomain.RoleEdit})
	noErr(t, err)
	_, err = w.Sharing.Decide(ctx, w.mai, w.plan, sharingdomain.ShareAcceptOnce)
	noErr(t, err)
	drain(t, w.Env, sub)
	if got := w.Push.Messages(); len(got) != 1 {
		t.Fatalf("join notices: %d", len(got))
	}
	w.Clock.Advance(10 * time.Minute)
	got := w.anasPhone(t, false, func(x library.Reach) {
		_, err := w.Library.SaveNote(ctx, x, library.NoteSave{BaseVersion: 1, Body: "two"})
		noErr(t, err)
	})
	if len(got) != 1 {
		t.Fatalf("first edit ten minutes after joining: %d notices, want one", len(got))
	}
}

func TestChangingRoleInTheJoinMillisecondDoesNotAnnounceAnotherJoin(t *testing.T) {
	w := setupTeam(t, librarydomain.RoleView)
	w.phone(t, w.ana, "ana")
	w.plan = w.post(t, "", "Next")
	drain(t, w.Env, w.sub)
	sub := w.Bus.SubscribeTo(w.ana, 100)
	defer sub.Close()
	before := len(w.Push.Messages())
	owner := library.Caller{Account: w.ana}
	_, err := w.Sharing.Give(ctx, owner, w.plan, sharing.GiveInput{To: "@mai", Role: librarydomain.RoleView})
	noErr(t, err)
	_, err = w.Sharing.Decide(ctx, w.mai, w.plan, sharingdomain.ShareAcceptOnce)
	noErr(t, err)
	drain(t, w.Env, w.sub)
	drain(t, w.Env, sub)
	if got := len(w.Push.Messages()) - before; got != 2 {
		t.Fatalf("join notices: %d", got)
	}
	_, err = w.Sharing.SetSharePerson(ctx, owner, w.plan, string(w.mai), sharing.PersonSet{Role: librarydomain.RoleEdit})
	noErr(t, err)
	drain(t, w.Env, w.sub)
	drain(t, w.Env, sub)
	if got := len(w.Push.Messages()) - before; got != 2 {
		t.Fatalf("one join for each side: got %d notices, want 2", got)
	}
}

func TestMailedRoleUpgradeInTheJoinMillisecondDoesNotNotify(t *testing.T) {
	w := setupTeam(t, librarydomain.RoleView)
	w.phone(t, w.ana, "ana")
	w.place(t, librarydomain.RoleView, librarydomain.ShareIn, w.Clock.Now())
	sub := w.Bus.SubscribeTo(w.ana, 100)
	defer sub.Close()
	_, err := w.Sharing.Give(ctx, library.Caller{Account: w.ana}, w.plan, sharing.GiveInput{To: "mai@example.com", Role: librarydomain.RoleEdit})
	noErr(t, err)
	w.Sharing.FinishMail()
	_, token, ok := strings.Cut(w.Mail.Last().Text, "/invites/")
	if !ok {
		t.Fatal("missing invitation")
	}
	_, err = w.Sharing.ClaimInvite(ctx, w.mai, strings.Fields(token)[0])
	noErr(t, err)
	drain(t, w.Env, w.sub)
	drain(t, w.Env, sub)
	if got := len(w.Push.Messages()); got != 0 {
		t.Fatalf("mailed role change: got %d notices, want none", got)
	}
}
