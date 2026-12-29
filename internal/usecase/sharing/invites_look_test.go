package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// An invitation's page names the sender only while the invitation can be
// collected.
func TestAnInvitationNamesItsSenderWhileItBringsSomething(t *testing.T) {
	give := func(f *fixture, t *testing.T) string {
		out, err := f.Sharing.Give(ctx, library.Caller{Account: f.ana}, f.artifact, sharing.GiveInput{To: "new@acme.dev", Role: librarydomain.RoleView})
		must(t, err)
		return out.With.LinkID
	}
	for name, c := range map[string]struct {
		send func(f *fixture, t *testing.T) string
		end  func(f *fixture, id string) error
	}{
		"the copy was removed": {func(f *fixture, t *testing.T) string { return f.send(t, "new@acme.dev").ID },
			func(f *fixture, id string) error { return f.Sharing.RemoveCopy(ctx, f.ana, id) }},
		"an admin closed the artifact": {give, func(f *fixture, _ string) error {
			_, err := f.Store.Sharing().TakeDownArtifact(ctx, f.ana, f.artifact, f.Clock.Now())
			return err
		}},
		"it was taken back": {give, func(f *fixture, id string) error {
			_, err := f.Sharing.SetSharePerson(ctx, library.Caller{Account: f.ana}, f.artifact, id, sharing.PersonSet{Removed: true})
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			id := c.send(f, t)
			f.Sharing.FinishMail()
			token := tokenIn(t, f.Mail.Last().Text)
			if look, err := f.Sharing.LookInvite(ctx, "", token); err != nil || look.From.Handle != "ana" {
				t.Fatalf("before: %+v %v", look, err)
			}
			must(t, c.end(f, id))
			look, err := f.Sharing.LookInvite(ctx, "", token)
			wantKind(t, err, kernel.KindNotFound, "after")
			if look != (sharing.InviteLook{}) {
				t.Errorf("it still names %+v", look.From)
			}
		})
	}
}

// A used invitation leads who came by it back to the artifact, also after they
// left, as its link does; not once the owner removed them.
func TestAUsedInvitationNamesItsSenderUntilThePersonIsRemoved(t *testing.T) {
	f := setup(t)
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	token := tokenIn(t, f.lastMail(t))
	f.accept(t, f.bao, token)
	if look, err := f.Sharing.LookInvite(ctx, "", token); err != nil || look.From.Handle != "ana" {
		t.Errorf("while in: %+v %v", look, err)
	}
	x, err := f.Library.Resolve(ctx, library.Caller{Account: f.bao}, f.artifact, librarydomain.RoleView)
	must(t, err)
	must(t, f.Sharing.Leave(ctx, x))
	if look, err := f.Sharing.LookInvite(ctx, "", token); err != nil || look.From.Handle != "ana" {
		t.Errorf("after leaving: %+v %v", look, err)
	}
	f.accept(t, f.bao, token)
	f.removes(t, string(f.bao))
	_, err = f.Sharing.LookInvite(ctx, "", token)
	wantKind(t, err, kernel.KindNotFound, "after they were removed")
}
