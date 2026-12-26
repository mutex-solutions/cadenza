package sharing_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A link to an artifact goes out under the handle its owner's app showed, and
// is accepted under the one the other's app showed. When that can't be had,
// nothing is made and nobody comes in.
func TestALinkToAnArtifactGoesByTheHandlesShown(t *testing.T) {
	f := setup(t)
	mai, tom := f.joins(t, "mai@x.vn", ""), f.joins(t, "tom@x.vn", "")
	f.artifact = f.work(t, mai)
	in := sharing.ShareLinkInput{Role: librarydomain.RoleView, SendID: "press-0001", As: "bao"}
	_, err := f.Sharing.MakeShareLink(ctx, mai, f.artifact, in)
	if reason, _ := reasonOf(err); reason != kernel.ReasonHandleNotFree || f.people(t, mai).Handle != "" || len(f.sharing(t, mai).Links) != 0 {
		t.Fatalf("made as a taken handle: %v", err)
	}
	in.As = "mai.tran"
	l, err := f.Sharing.MakeShareLink(ctx, mai, f.artifact, in)
	must(t, err)
	look, err := f.Sharing.LookShareLink(ctx, tom, l.Address)
	must(t, err)
	as, err := f.Sharing.SeenAs(ctx, tom)
	must(t, err)
	if look.From.Handle != "mai.tran" || as != "tom" || f.people(t, tom).Handle != "" {
		t.Fatalf("Tom reads that @%s shares, and will be @%s", look.From.Handle, as)
	}
	_, err = f.Sharing.AcceptShareLink(ctx, tom, l.Address, "bao")
	if reason, _ := reasonOf(err); reason != kernel.ReasonHandleNotFree || f.role(t, tom) != "" || f.people(t, tom).Handle != "" {
		t.Fatalf("accepted as a taken handle: %v", err)
	}
	_, err = f.Sharing.AcceptShareLink(ctx, tom, l.Address, "tom.le")
	must(t, err)
	if p := f.sharing(t, mai).People; len(p) != 1 || p[0].Person.Handle != "tom.le" {
		t.Errorf("accepted by %+v", p)
	}
}

// A link lets nobody new in while its owner has no handle, and shows nothing.
func TestALinkToAnArtifactWaitsWhileItsOwnerHasNoHandle(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{})
	f.accept(t, f.bao, l.Address)
	f.taken(t, f.ana, "ana")
	f.refused(t, "from nobody", f.chi, l.Address, kernel.KindNotFound, "")
	_, err := f.Sharing.LookShareLink(ctx, "", l.Address)
	wantKind(t, err, kernel.KindNotFound, "looked at by somebody not signed in")
	f.accept(t, f.bao, l.Address)
	must(t, f.choose(f.ana, "ana.new"))
	f.accept(t, f.chi, l.Address)
}

// Who used a link for one person is shown by the rules of every other list:
// not the new handle of somebody who blocked the owner.
func TestWhoUsedALinkKeepsANewHandleFromWhomTheyBlocked(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{OnePerson: true})
	f.accept(t, f.bao, l.Address)
	must(t, f.Sharing.Block(ctx, f.bao, string(f.ana), true))
	must(t, f.choose(f.bao, "quiet.place"))
	links := f.sharing(t, f.ana).Links
	if len(links) != 1 || links[0].State != sharingdomain.ShareLinkUsed || links[0].UsedBy == nil || links[0].UsedBy.Handle != "bao" {
		t.Errorf("the owner sees %+v", links)
	}
}
