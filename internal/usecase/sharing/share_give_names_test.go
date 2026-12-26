package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// An artifact is given under the handle its owner's app showed. When that
// can't be had, nothing is given and no email goes out.
func TestAnArtifactIsGivenUnderTheHandleShown(t *testing.T) {
	for _, to := range []string{"@bao", "bao@example.com", "new@acme.dev"} {
		t.Run(to, func(t *testing.T) {
			f := setup(t)
			mai := f.joins(t, "mai@x.vn", "")
			f.artifact = f.work(t, mai)
			give := func(as string) (sharing.Given, error) {
				return f.Sharing.Give(ctx, library.Caller{Account: mai}, f.artifact, sharing.GiveInput{To: to, Role: librarydomain.RoleView, As: as})
			}
			_, err := give("chi")
			if reason, _ := reasonOf(err); reason != kernel.ReasonHandleNotFree {
				t.Fatalf("given as a taken handle: %v", err)
			}
			if f.people(t, mai).Handle != "" || f.mails() != 0 || len(f.originals(t, f.bao)) != 0 {
				t.Error("a refused gift left something behind")
			}
			_, err = give("mai.tran")
			must(t, err)
			wants(t, "Mai's handle", f.people(t, mai).Handle, "mai.tran")
			wants(t, "the email says", f.lastMail(t)[:len("@mai.tran on ")], "@mai.tran on ")
		})
	}
}

// Everybody in an artifact is seen by the others: accepting shows the handle
// the person's app showed them, and when that can't be had they are not in.
func TestAnArtifactIsAcceptedUnderTheHandleShown(t *testing.T) {
	f := setup(t)
	f.gives(t, "tom@x.vn", librarydomain.RoleView)
	token := tokenIn(t, f.lastMail(t))
	tom := f.joins(t, "tom@x.vn", "")
	_, err := f.Sharing.ClaimInvite(ctx, tom, token)
	must(t, err)
	wants(t, "after following the link", f.people(t, tom).Handle, "")
	accept := func(as string) error {
		_, err := f.Sharing.Answer(ctx, tom, f.artifact, sharing.Answer{Decision: sharingdomain.ShareAcceptOnce, As: as})
		return err
	}
	if reason, _ := reasonOf(accept("chi")); reason != kernel.ReasonHandleNotFree || f.reads(t, tom) != "" || f.people(t, tom).Handle != "" {
		t.Fatalf("accepted as a taken handle: %q, reads %q", reason, f.reads(t, tom))
	}
	must(t, accept("tom.le"))
	wants(t, "the owner's list", f.listed(t), []string{"tom@x.vn @tom.le view in"})
}

// Somebody who always accepts from the owner but has no handle is asked: they
// don't come in without a name.
func TestNobodyComesInWithoutAHandle(t *testing.T) {
	f := setup(t)
	must(t, f.Sharing.Always(ctx, f.bao, string(f.ana), true))
	f.taken(t, f.bao, "bao")
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	wants(t, "Bao, with no handle", f.reads(t, f.bao), "")
	wants(t, "asked", f.originals(t, f.bao), []string{"request view"})
	// Always, said again, takes in what waits, and gives them their handle.
	must(t, f.Sharing.Always(ctx, f.bao, string(f.ana), true))
	wants(t, "in", f.reads(t, f.bao), librarydomain.RoleView)
	if f.people(t, f.bao).Handle == "" {
		t.Error("Bao is in without a handle")
	}
}

// An invitation can't be answered while its owner has no handle, nor does the
// link in its email show it.
func TestAnInvitationFromNobodyWaits(t *testing.T) {
	f := setup(t)
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	token := tokenIn(t, f.lastMail(t))
	f.taken(t, f.ana, "ana")
	got, err := f.Sharing.ClaimInvite(ctx, f.bao, token)
	must(t, err)
	if len(got.Items) != 0 {
		t.Errorf("the link shows %+v", got.Items[0])
	}
	_, err = f.Sharing.Decide(ctx, f.bao, f.artifact, sharingdomain.ShareAcceptOnce)
	wantKind(t, err, kernel.KindNotFound, "accepting from nobody")
	must(t, f.choose(f.ana, "ana.new"))
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	wants(t, "in", f.reads(t, f.bao), librarydomain.RoleView)
}
