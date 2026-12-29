package sharing_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// opening makes a link of Ana's to her artifact.
func (f *fixture) opening(t *testing.T, in sharing.ShareLinkInput) sharing.ShareLinkView {
	t.Helper()
	if in.Role == "" {
		in.Role = librarydomain.RoleView
	}
	if in.SendID == "" {
		in.SendID = kernel.NewID("press")
	}
	l, err := f.Sharing.MakeShareLink(ctx, f.ana, f.artifact, in)
	must(t, err)
	return l
}

// role is what who may do with Ana's artifact, "" for nothing.
func (f *fixture) role(t *testing.T, who kernel.OwnerID) string {
	t.Helper()
	x, err := f.Library.Resolve(ctx, library.Caller{Account: who}, f.artifact, librarydomain.RoleView)
	if kernel.Is(err, kernel.KindNotFound) {
		return ""
	}
	must(t, err)
	return x.Role()
}

func (f *fixture) wantRole(t *testing.T, when string, who kernel.OwnerID, want string) {
	t.Helper()
	if got := f.role(t, who); got != want {
		t.Errorf("%s: role %q, want %q", when, got, want)
	}
}

func (f *fixture) accept(t *testing.T, who kernel.OwnerID, address string) sharing.SharedItem {
	t.Helper()
	it, err := f.Sharing.AcceptShareLink(ctx, who, address, "")
	must(t, err)
	return it
}

// refused checks that who can neither look at the link nor accept it, both for
// the same reason, and gets nothing.
func (f *fixture) refused(t *testing.T, when string, who kernel.OwnerID, address string, kind kernel.Kind, reason string) {
	t.Helper()
	_, look := f.Sharing.LookShareLink(ctx, who, address)
	_, accept := f.Sharing.AcceptShareLink(ctx, who, address, "")
	for what, err := range map[string]error{"look": look, "accept": accept} {
		if !kernel.Is(err, kind) || reason != "" && !kernel.HasReason(err, reason) {
			t.Errorf("%s, %s: %v, want %s %s", when, what, err, kind, reason)
		}
		if err != nil && strings.Contains(err.Error(), "Plan") {
			t.Errorf("%s, %s: the title is in %v", when, what, err)
		}
	}
}

func (f *fixture) sharing(t *testing.T, who kernel.OwnerID) sharing.ArtifactSharing {
	t.Helper()
	x, err := f.Library.Resolve(ctx, library.Caller{Account: who}, f.artifact, librarydomain.RoleView)
	must(t, err)
	out, err := f.Sharing.Sharing(ctx, x)
	must(t, err)
	return out
}

func TestALinkSaysWhoAndWhatAndLetsInOnlyOnAccept(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{Name: "Team"})
	if l.State != sharingdomain.ShareLinkOpen || l.EndsAt != kernel.Millis(f.Clock.Now().Add(7*24*time.Hour)) {
		t.Fatalf("a new link: %+v", l)
	}
	for _, who := range []kernel.OwnerID{"", f.bao} {
		it, err := f.Sharing.LookShareLink(ctx, who, l.Address)
		must(t, err)
		if it.From.Handle != "ana" || it.Kind == "" || it.Role != librarydomain.RoleView || it.State != sharingdomain.ShareRequest {
			t.Errorf("the look of %q: %+v", who, it)
		}
		if it.Title != "" || it.ID != "" || it.UpdatedAt != 0 {
			t.Errorf("the look of %q tells of the artifact: %+v", who, it)
		}
	}
	f.wantRole(t, "looked", f.bao, "")
	it := f.accept(t, f.bao, l.Address)
	if it.ID != f.artifact || it.Title != "Plan" || it.State != sharingdomain.ShareAccepted {
		t.Errorf("accepted: %+v", it)
	}
	f.wantRole(t, "accepted", f.bao, librarydomain.RoleView)
	f.acceptedAgain(t, l, it)
}

// The owner sees who came by which link; an invited person sees no links.
func TestBothSidesSeeOfALinkWhatIsTheirs(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{Name: "Team"})
	f.accept(t, f.bao, l.Address)
	own := f.sharing(t, f.ana)
	if len(own.People) != 1 || own.People[0].LinkID != l.ID || own.People[0].CameBy != sharing.CameByLink ||
		len(own.Links) != 1 || own.Links[0].Name != "Team" || own.Links[0].Address != "" {
		t.Errorf("the owner sees %+v", own)
	}
	if theirs := f.sharing(t, f.bao); len(theirs.Links) != 0 || theirs.People[0].LinkID != "" {
		t.Errorf("an invited person sees %+v", theirs)
	}
	f.refused(t, "the owner", f.ana, l.Address, kernel.KindInvalid, "")
	for _, wrong := range []string{"", "nowhere", l.ID, l.Address + "x", strings.Repeat("a", 500)} {
		f.refused(t, "a wrong token", f.chi, wrong, kernel.KindNotFound, "")
	}
}

// acceptedAgain checks that Bao, who is in by l, gets the same answer again.
func (f *fixture) acceptedAgain(t *testing.T, l sharing.ShareLinkView, it sharing.SharedItem) {
	t.Helper()
	f.Clock.Advance(1000)
	token := l.Address[strings.LastIndex(l.Address, "/")+1:]
	if again := f.accept(t, f.bao, token); again != it {
		t.Errorf("accepted again: %+v, want %+v", again, it)
	}
	if look, err := f.Sharing.LookShareLink(ctx, f.bao, token); err != nil || look != it {
		t.Errorf("looked at again: %+v %v", look, err)
	}
}

// A link that gives more than somebody has doesn't raise them, and says so
// each time, but only while it would let others in.
func TestALinkThatGivesMoreSaysThatTheRoleStays(t *testing.T) {
	f := setup(t)
	view := f.opening(t, sharing.ShareLinkInput{SendID: "press-view"})
	edit := f.opening(t, sharing.ShareLinkInput{SendID: "press-edit", Role: librarydomain.RoleEdit})
	if it := f.accept(t, f.bao, view.Address); it.LinkRole != "" {
		t.Errorf("newly in: %+v", it)
	}
	both := func(when, address, want string) {
		t.Helper()
		look, err := f.Sharing.LookShareLink(ctx, f.bao, address)
		must(t, err)
		for what, it := range map[string]sharing.SharedItem{"look": look, "accept": f.accept(t, f.bao, address)} {
			if it.LinkRole != want || it.Role != librarydomain.RoleView || it.ID != f.artifact || it.State != sharingdomain.ShareAccepted {
				t.Errorf("%s, %s: %+v, want the link's role %q", when, what, it, want)
			}
		}
	}
	both("gives more", edit.Address, librarydomain.RoleEdit)
	both("again", edit.Address, librarydomain.RoleEdit)
	both("gives the same", view.Address, "")
	f.wantRole(t, "after all of it", f.bao, librarydomain.RoleView)
	_, err := f.Sharing.SetShareLink(ctx, f.ana, edit.ID, sharing.ShareLinkSet{On: new(false)})
	must(t, err)
	both("switched off", edit.Address, "")
	// Who may edit loses nothing by a link that gives less.
	_, err = f.Sharing.SetShareLink(ctx, f.ana, edit.ID, sharing.ShareLinkSet{On: new(true)})
	must(t, err)
	f.accept(t, f.chi, edit.Address)
	if it := f.accept(t, f.chi, view.Address); it.LinkRole != "" || it.Role != librarydomain.RoleEdit {
		t.Errorf("an editor at a Can view link: %+v", it)
	}
}

func TestOnePressMakesOneLink(t *testing.T) {
	f := setup(t)
	in := sharing.ShareLinkInput{Role: librarydomain.RoleView, SendID: "press-0001"}
	l := f.opening(t, in)
	if again := f.opening(t, in); again != l {
		t.Errorf("the same press again: %+v, want %+v", again, l)
	}
	in.Role = librarydomain.RoleEdit
	if other := f.opening(t, in); other.ID == l.ID {
		t.Error("another role is the same link")
	}
	must(t, f.Sharing.DeleteShareLink(ctx, f.ana, l.ID))
	in.Role = librarydomain.RoleView
	_, err := f.Sharing.MakeShareLink(ctx, f.ana, f.artifact, in)
	wantKind(t, err, kernel.KindConflict, "the press of a deleted link")
	for what, bad := range map[string]sharing.ShareLinkInput{
		"no role":         {SendID: "press-0002"},
		"the owner's":     {SendID: "press-0002", Role: librarydomain.RoleOwner},
		"no press":        {Role: librarydomain.RoleView},
		"an end long ago": {SendID: "press-0002", Role: librarydomain.RoleView, EndsAt: new(int64(1))},
		"a long name":     {SendID: "press-0002", Role: librarydomain.RoleView, Name: strings.Repeat("n", 81)},
	} {
		_, err := f.Sharing.MakeShareLink(ctx, f.ana, f.artifact, bad)
		wantKind(t, err, kernel.KindInvalid, what)
	}
	_, err = f.Sharing.MakeShareLink(ctx, f.bao, f.artifact, in)
	wantKind(t, err, kernel.KindNotFound, "a link to somebody else's artifact")
}

func TestAnArtifactHasAtMostTwentyLinks(t *testing.T) {
	f := setup(t)
	var last sharing.ShareLinkView
	for range sharingdomain.MaxShareLinks {
		last = f.opening(t, sharing.ShareLinkInput{})
	}
	in := sharing.ShareLinkInput{Role: librarydomain.RoleView, SendID: "one-more-1"}
	if _, err := f.Sharing.MakeShareLink(ctx, f.ana, f.artifact, in); !kernel.HasReason(err, kernel.ReasonTooMany) {
		t.Fatalf("one more: %v", err)
	}
	must(t, f.Sharing.DeleteShareLink(ctx, f.ana, last.ID))
	f.opening(t, in)
}

func TestALinkForOnePersonIsUsedUp(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{OnePerson: true})
	f.accept(t, f.bao, l.Address)
	f.refused(t, "the second", f.chi, l.Address, kernel.KindConflict, kernel.ReasonUsed)
	if _, err := f.Sharing.LookShareLink(ctx, "", l.Address); !kernel.HasReason(err, kernel.ReasonUsed) {
		t.Errorf("signed out: %v", err)
	}
	f.accept(t, f.bao, l.Address)
	if got := f.sharing(t, f.ana).Links[0]; got.State != sharingdomain.ShareLinkUsed || got.UsedBy == nil || got.UsedBy.Handle != "bao" {
		t.Errorf("the owner sees %+v", got)
	}
	renewed, err := f.Sharing.RenewShareLink(ctx, f.ana, l.ID, l.Address)
	must(t, err)
	if renewed.State != sharingdomain.ShareLinkOpen || renewed.Address == l.Address {
		t.Fatalf("renewed: %+v", renewed)
	}
	f.refused(t, "the old link", f.chi, l.Address, kernel.KindNotFound, "")
	if again, err := f.Sharing.RenewShareLink(ctx, f.ana, l.ID, l.Address); err != nil || again.Address != renewed.Address {
		t.Errorf("the same renewal again moved the link: %+v %v", again, err)
	}
	f.accept(t, f.chi, renewed.Address)
	f.wantRole(t, "joined via the old link", f.bao, librarydomain.RoleView)
}

// Whatever becomes of a link, only new people are kept out.
func TestAShutLinkKeepsItsPeople(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{})
	f.accept(t, f.bao, l.Address)
	_, err := f.Sharing.SetShareLink(ctx, f.ana, l.ID, sharing.ShareLinkSet{On: new(false)})
	must(t, err)
	f.refused(t, "switched off", f.chi, l.Address, kernel.KindNotFound, kernel.ReasonOff)
	f.accept(t, f.bao, l.Address)
	soon := kernel.Millis(f.Clock.Now().Add(time.Hour))
	set, err := f.Sharing.SetShareLink(ctx, f.ana, l.ID, sharing.ShareLinkSet{On: new(true), EndsAt: &soon, Name: new(" Trip ")})
	must(t, err)
	if set.State != sharingdomain.ShareLinkOpen || set.Name != "Trip" || set.EndsAt != soon || set.Address != "" {
		t.Errorf("set: %+v", set)
	}
	if _, err := f.Sharing.LookShareLink(ctx, f.chi, l.Address); err != nil {
		t.Errorf("switched on again: %v", err)
	}
	f.Clock.Advance(time.Hour)
	f.refused(t, "ended", f.chi, l.Address, kernel.KindNotFound, kernel.ReasonOff)
	must(t, f.Sharing.DeleteShareLink(ctx, f.ana, l.ID))
	f.refused(t, "deleted", f.chi, l.Address, kernel.KindNotFound, "")
	f.wantRole(t, "after all of it", f.bao, librarydomain.RoleView)
	for what, err := range map[string]error{
		"address": second(f.Sharing.ShareLinkAddress(ctx, f.ana, l.ID)),
		"set":     second(f.Sharing.SetShareLink(ctx, f.ana, l.ID, sharing.ShareLinkSet{On: new(true)})),
		"renew":   second(f.Sharing.RenewShareLink(ctx, f.ana, l.ID, l.Address)),
		"delete":  f.Sharing.DeleteShareLink(ctx, f.ana, l.ID),
	} {
		wantKind(t, err, kernel.KindNotFound, what+" of a deleted link")
	}
}

func second[T any](_ T, err error) error { return err }

func TestALinkIsItsOwnersAlone(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{Role: librarydomain.RoleEdit})
	f.accept(t, f.bao, l.Address)
	for what, err := range map[string]error{
		"address": second(f.Sharing.ShareLinkAddress(ctx, f.bao, l.ID)),
		"set":     second(f.Sharing.SetShareLink(ctx, f.bao, l.ID, sharing.ShareLinkSet{On: new(false)})),
		"renew":   second(f.Sharing.RenewShareLink(ctx, f.bao, l.ID, l.Address)),
		"delete":  f.Sharing.DeleteShareLink(ctx, f.bao, l.ID),
		"make":    second(f.Sharing.MakeShareLink(ctx, f.bao, f.artifact, sharing.ShareLinkInput{Role: librarydomain.RoleView, SendID: "press-0001"})),
	} {
		wantKind(t, err, kernel.KindNotFound, what+" by somebody who may edit")
	}
	if got, err := f.Sharing.ShareLinkAddress(ctx, f.ana, l.ID); err != nil || got.Address != l.Address {
		t.Errorf("the owner's address: %+v %v", got, err)
	}
}

// Whoever the owner put out stays out: by the old link, the reset link and any
// other link. A block closes it whichever side it is on.
func TestNoLinkBringsBackSomebodyRemovedOrBlocked(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{})
	f.accept(t, f.bao, l.Address)
	must(t, f.Store.Sharing().SetShareState(ctx, sharing.SharePerson{Owner: f.ana, ArtifactID: f.artifact, Person: f.bao}, librarydomain.ShareRemoved))
	renewed, err := f.Sharing.RenewShareLink(ctx, f.ana, l.ID, l.Address)
	must(t, err)
	other := f.opening(t, sharing.ShareLinkInput{Role: librarydomain.RoleEdit, OnePerson: true})
	for _, address := range []string{renewed.Address, other.Address} {
		f.refused(t, "removed", f.bao, address, kernel.KindNotFound, "")
	}
	f.wantRole(t, "removed", f.bao, "")
	if got := f.sharing(t, f.ana).Links; got[0].State != sharingdomain.ShareLinkOpen {
		t.Errorf("who was removed used up a link: %+v", got[0])
	}
	for _, by := range [][2]kernel.OwnerID{{f.ana, f.chi}, {f.chi, f.ana}} {
		must(t, f.Store.Sharing().AddBlock(ctx, by[0], by[1], f.Clock.Now()))
		f.refused(t, "blocked", f.chi, renewed.Address, kernel.KindNotFound, "")
		must(t, f.Store.Sharing().RemoveBlock(ctx, by[0], by[1]))
	}
	f.accept(t, f.chi, renewed.Address)
}

func TestDeleteAndUndoLetNobodyBackByALink(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{})
	f.accept(t, f.bao, l.Address)
	must(t, f.Library.Delete(ctx, f.ana, f.artifact))
	f.refused(t, "deleted", f.chi, l.Address, kernel.KindNotFound, "")
	must(t, f.Library.Restore(ctx, f.ana, f.artifact))
	for _, who := range []kernel.OwnerID{f.bao, f.chi} {
		f.refused(t, "deleted and back", who, l.Address, kernel.KindNotFound, "")
		f.wantRole(t, "deleted and back", who, "")
	}
	if got := f.sharing(t, f.ana).Links; len(got) != 0 {
		t.Errorf("Undo brought links back: %+v", got)
	}
}

// A link of a suspended owner, or to an artifact that was taken down, leads
// nowhere; and a suspended person accepts none.
func TestALinkIsClosedWithItsOwnerAndArtifact(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{})
	suspend := func(who kernel.OwnerID, on bool) {
		must(t, f.Accounts.Suspend(ctx, f.ana, who, account.SuspendInput{Suspended: on}))
	}
	suspend(f.bao, true)
	if _, err := f.Sharing.AcceptShareLink(ctx, f.bao, l.Address, ""); !kernel.Is(err, kernel.KindForbidden) {
		t.Errorf("a suspended person accepts: %v", err)
	}
	suspend(f.bao, false)
	_, err := f.Store.Sharing().TakeDownArtifact(ctx, f.ana, f.artifact, f.Clock.Now())
	must(t, err)
	f.refused(t, "taken down", f.bao, l.Address, kernel.KindNotFound, "")
}

// One person has one row on an artifact: invited by name and by a link, they
// get the better of the two roles; in already, a link changes nothing.
func TestAnInvitationAndALinkAreOneRow(t *testing.T) {
	for _, c := range []struct{ state, invited, link, want string }{
		{librarydomain.ShareInvited, librarydomain.RoleEdit, librarydomain.RoleView, librarydomain.RoleEdit},
		{librarydomain.ShareInvited, librarydomain.RoleView, librarydomain.RoleEdit, librarydomain.RoleEdit},
		{librarydomain.ShareDeclined, librarydomain.RoleEdit, librarydomain.RoleView, librarydomain.RoleView},
		{librarydomain.ShareLeft, librarydomain.RoleEdit, librarydomain.RoleView, librarydomain.RoleView},
		{librarydomain.ShareIn, librarydomain.RoleView, librarydomain.RoleEdit, librarydomain.RoleView},
		{librarydomain.ShareIn, librarydomain.RoleEdit, librarydomain.RoleView, librarydomain.RoleEdit},
	} {
		t.Run(c.state+" "+c.invited+" "+c.link, func(t *testing.T) {
			f := setup(t)
			must(t, f.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: f.ana, ArtifactID: f.artifact, Person: f.bao, Role: c.invited,
				State: c.state, CameBy: sharing.CameByHandle, CreatedAt: testkit.Start}))
			l := f.opening(t, sharing.ShareLinkInput{Role: c.link, OnePerson: true})
			look, err := f.Sharing.LookShareLink(ctx, f.bao, l.Address)
			must(t, err)
			if it := f.accept(t, f.bao, l.Address); it.Role != c.want || look.Role != c.want {
				t.Errorf("the look says %q, the answer %q, want %q", look.Role, it.Role, c.want)
			}
			f.wantRole(t, "accepted", f.bao, c.want)
			own := f.sharing(t, f.ana)
			if len(own.People) != 1 {
				t.Errorf("one person is %d rows: %+v", len(own.People), own.People)
			}
			if used := own.Links[0].State == sharingdomain.ShareLinkUsed; used != (c.state != librarydomain.ShareIn) {
				t.Errorf("the link is %q", own.Links[0].State)
			}
		})
	}
}

// The link in an emailed invitation opens at /l/ too, and only for the account
// with that address. It is no link of the owner's: it is in their list as a
// person, and no call for links finds it.
func TestAnEmailedLinkIsForItsAddress(t *testing.T) {
	f := setup(t)
	with := f.gives(t, "bao@example.com", librarydomain.RoleEdit)
	token := tokenIn(t, f.lastMail(t))
	if own := f.sharing(t, f.ana); len(own.Links) != 0 || len(own.People) != 1 {
		t.Errorf("the owner sees %+v", own)
	}
	off := false
	for what, err := range map[string]error{
		"set":     second(f.Sharing.SetShareLink(ctx, f.ana, with.LinkID, sharing.ShareLinkSet{On: &off})),
		"renew":   second(f.Sharing.RenewShareLink(ctx, f.ana, with.LinkID, token)),
		"address": second(f.Sharing.ShareLinkAddress(ctx, f.ana, with.LinkID)),
		"delete":  f.Sharing.DeleteShareLink(ctx, f.ana, with.LinkID),
	} {
		wantKind(t, err, kernel.KindNotFound, what)
	}
	f.refused(t, "forwarded", f.chi, token, kernel.KindForbidden, kernel.ReasonOtherAddress)
	f.accept(t, f.bao, token)
	f.accept(t, f.bao, token)
	f.wantRole(t, "in", f.bao, librarydomain.RoleEdit)
	if own := f.sharing(t, f.ana); len(own.People) != 1 || own.People[0].State != librarydomain.ShareIn {
		t.Errorf("the invitation and who came by it: %+v", own)
	}
	f.refused(t, "used", f.chi, token, kernel.KindConflict, kernel.ReasonUsed)
}

// Emailed invitations take none of the places for links.
func TestInvitationsTakeNoPlaceOfALink(t *testing.T) {
	f := setup(t)
	f.gives(t, "new@acme.dev", librarydomain.RoleView)
	for range sharingdomain.MaxShareLinks {
		f.opening(t, sharing.ShareLinkInput{})
	}
	if n := len(f.sharing(t, f.ana).Links); n != sharingdomain.MaxShareLinks {
		t.Errorf("%d links", n)
	}
}

// Whoever came by a link and is given the artifact again by name is there by
// name: the row says nothing of the link any more.
func TestGivenAgainByNameLeavesTheLinkBehind(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{})
	f.accept(t, f.bao, l.Address)
	x, err := f.Library.Resolve(ctx, library.Caller{Account: f.bao}, f.artifact, librarydomain.RoleView)
	must(t, err)
	must(t, f.Sharing.Leave(ctx, x))
	f.gives(t, "@bao", librarydomain.RoleView)
	row, err := f.Store.Sharing().GetSharePerson(ctx, f.artifact, f.bao)
	must(t, err)
	if row.LinkID != "" || row.CameBy != sharing.CameByHandle {
		t.Errorf("the row: %+v", row)
	}
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	if p := f.sharing(t, f.ana).People; len(p) != 1 || p[0].LinkID != "" || p[0].CameBy != sharing.CameByHandle {
		t.Errorf("the owner sees %+v", p)
	}
}

// People in it, people invited and addresses that were invited count together,
// whichever way the next one comes.
func TestLinksAndInvitationsShareTheMostPeople(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{})
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	for i := range sharingdomain.MaxPeople - 1 {
		must(t, f.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: f.ana, ArtifactID: f.artifact, Person: kernel.OwnerID(fmt.Sprintf("o_%02d", i)),
			Role: librarydomain.RoleView, State: librarydomain.ShareIn, CameBy: sharing.CameByLink, CreatedAt: testkit.Start}))
	}
	f.refused(t, "full, with one address", f.chi, l.Address, kernel.KindInvalid, kernel.ReasonTooMany)
	f.accept(t, f.bao, l.Address) // the place is theirs already
}

func TestALinkStopsAtTheMostPeople(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{})
	row := func(i int, state string) {
		must(t, f.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: f.ana, ArtifactID: f.artifact, Person: kernel.OwnerID(fmt.Sprintf("o_%02d", i)),
			Role: librarydomain.RoleView, State: state, CameBy: sharing.CameByHandle, CreatedAt: testkit.Start}))
	}
	for i := range sharingdomain.MaxPeople {
		row(i, []string{librarydomain.ShareIn, librarydomain.ShareInvited}[i%2])
	}
	f.refused(t, "full", f.bao, l.Address, kernel.KindInvalid, kernel.ReasonTooMany)
	row(0, librarydomain.ShareRemoved)
	f.accept(t, f.bao, l.Address)
	f.refused(t, "full again", f.chi, l.Address, kernel.KindInvalid, kernel.ReasonTooMany)
	f.accept(t, f.bao, l.Address)
}

// Accepting a link with Can edit stops Keep up to date in the same step; one
// with Can view leaves it.
func TestAcceptingALinkThatLetsEditStopsKeepUpToDate(t *testing.T) {
	f := setup(t)
	paused := f.keptUpToDate(t)
	view, edit := f.opening(t, sharing.ShareLinkInput{}), f.opening(t, sharing.ShareLinkInput{Role: librarydomain.RoleEdit})
	f.accept(t, f.bao, view.Address)
	if paused() {
		t.Error("somebody who may only view stopped it")
	}
	f.accept(t, f.chi, edit.Address)
	if !paused() {
		t.Error("Chi may edit, and the page is still kept up to date")
	}
}

// What counts is the role they come in with, not the link's: an invitation
// that still waits may give more.
func TestAnInvitationToEditTakenByAViewLinkStopsKeepUpToDate(t *testing.T) {
	f := setup(t)
	paused := f.keptUpToDate(t)
	must(t, f.Store.Sharing().SaveSharePerson(ctx, sharing.SharePerson{Owner: f.ana, ArtifactID: f.artifact, Person: f.bao, Role: librarydomain.RoleEdit,
		State: librarydomain.ShareInvited, CameBy: sharing.CameByHandle, CreatedAt: testkit.Start}))
	f.accept(t, f.bao, f.opening(t, sharing.ShareLinkInput{}).Address)
	f.wantRole(t, "accepted", f.bao, librarydomain.RoleEdit)
	if !paused() {
		t.Error("Bao may edit, and the page is still kept up to date")
	}
}

// keptUpToDate makes a page of Ana's artifact that is kept up to date, and
// answers whether that is paused.
func (f *fixture) keptUpToDate(t *testing.T) (paused func() bool) {
	t.Helper()
	host, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	page, err := f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID, SendID: "page-0001", Sync: true})
	must(t, err)
	return func() bool {
		t.Helper()
		copies, err := f.Sharing.Copies(ctx, f.ana, f.artifact)
		must(t, err)
		if len(copies.Copies) != 1 || copies.Copies[0].ID != page.ID {
			t.Fatalf("pages: %+v", copies.Copies)
		}
		return copies.Copies[0].SyncPaused
	}
}

// A link is reported by its id: neither its token nor who shares what is in
// the report. Taken down, it lets nobody in, even after a reset, and
// who is in stays.
func TestAReportNamesALinkByItsID(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{})
	f.accept(t, f.bao, l.Address)
	path, err := f.Sharing.ReportShareLink(ctx, l.Address)
	must(t, err)
	if path != "/l/"+l.ID {
		t.Fatalf("reported as %q", path)
	}
	shown, err := f.Sharing.CheckReportTarget(ctx, path)
	if err != nil || shown.Title != "" || shown.Summary != "" {
		t.Errorf("a report keeps %+v %v", shown, err)
	}
	for _, wrong := range []string{"/l/" + kernel.NewID("sl"), "/l/x", path + "/files/x", strings.TrimPrefix(l.Address, f.BaseURL)} {
		if _, err := f.Sharing.CheckReportTarget(ctx, wrong); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s: %v", wrong, err)
		}
	}
	for what, ask := range map[string]func() (kernel.OwnerID, error){
		"the page's owner": func() (kernel.OwnerID, error) { return f.Sharing.PageOwner(ctx, path) },
		"the one told":     func() (kernel.OwnerID, error) { return f.Sharing.TellTakenDown(ctx, path) },
	} {
		if who, err := ask(); err != nil || who != f.ana {
			t.Errorf("%s: %q %v", what, who, err)
		}
	}
	must(t, f.Sharing.TellReaders(ctx, path))
	f.Sharing.UseTakedowns(func(link string) bool { return strings.HasSuffix(link, path) })
	f.refused(t, "taken down", f.chi, l.Address, kernel.KindNotFound, "")
	_, err = f.Sharing.RenewShareLink(ctx, f.ana, l.ID, l.Address)
	wantKind(t, err, kernel.KindConflict, "reset the link")
	if got := f.sharing(t, f.ana).Links[0].State; got != sharingdomain.ShareLinkTakenDown {
		t.Errorf("the owner sees %q", got)
	}
	f.wantRole(t, "taken down", f.bao, librarydomain.RoleView)
}

// Nothing the server stores has the token of a link in the clear.
func TestTheDatabaseHasNoLinkInTheClear(t *testing.T) {
	l := setupLedger(t)
	link := l.opening(t, sharing.ShareLinkInput{Name: "Team"})
	l.accept(t, l.bao, link.Address)
	renewed, err := l.Sharing.RenewShareLink(ctx, l.ana, link.ID, link.Address)
	must(t, err)
	stored := l.everything(t)
	if !strings.Contains(stored, link.ID) {
		t.Fatal("the link is not in the dump, so this proves nothing")
	}
	for _, address := range []string{link.Address, renewed.Address} {
		if strings.Contains(stored, address[strings.LastIndex(address, "/")+1:]) {
			t.Error("the token of a link is stored as it is")
		}
	}
}

// links are the steps of TestNothingIsDoneWithoutItsLine about links.
func (l *ledger) links(t *testing.T) {
	t.Helper()
	var link sharing.ShareLinkView
	l.step(t, "person link_made", func() error {
		var err error
		link, err = l.Sharing.MakeShareLink(ctx, l.ana, l.artifact, sharing.ShareLinkInput{Role: librarydomain.RoleView, SendID: "press-0001", OnePerson: true})
		return err
	})
	soon := kernel.Millis(l.Clock.Now().Add(24 * time.Hour))
	l.step(t, "person link_changed", func() error {
		_, err := l.Sharing.SetShareLink(ctx, l.ana, link.ID, sharing.ShareLinkSet{Name: new("Team"), EndsAt: &soon})
		return err
	})
	l.step(t, "person link_changed_reset", func() error {
		out, err := l.Sharing.RenewShareLink(ctx, l.ana, link.ID, link.Address)
		if err == nil {
			link = out
		}
		return err
	})
	l.step(t, "person person_joined", func() error {
		_, err := l.Sharing.AcceptShareLink(ctx, l.bao, link.Address, "")
		return err
	})
	l.step(t, "person link_deleted", func() error { return l.Sharing.DeleteShareLink(ctx, l.ana, link.ID) })
}

func TestALinkEndsInDaysWhateverTheDevicesClockSays(t *testing.T) {
	const day = 24 * time.Hour
	f := setup(t)
	for _, off := range []time.Duration{-day - time.Hour, -15 * time.Minute, 15 * time.Minute, day} {
		said := f.Clock.Now().Add(off + day).UnixMilli()
		l := f.opening(t, sharing.ShareLinkInput{EndsAt: &said, EndsInDays: new(1)})
		if want := f.Clock.Now().Add(day).UnixMilli(); l.EndsAt != want {
			t.Errorf("made with a clock off by %v: ends %d, want %d", off, l.EndsAt, want)
		}
		l, err := f.Sharing.SetShareLink(ctx, f.ana, l.ID, sharing.ShareLinkSet{EndsAt: &said, EndsInDays: new(30)})
		must(t, err)
		if want := f.Clock.Now().Add(30 * day).UnixMilli(); l.EndsAt != want {
			t.Errorf("set with a clock off by %v: ends %d, want %d", off, l.EndsAt, want)
		}
		if l, err = f.Sharing.SetShareLink(ctx, f.ana, l.ID, sharing.ShareLinkSet{EndsInDays: new(0)}); err != nil || l.EndsAt != 0 {
			t.Errorf("never: %d, %v", l.EndsAt, err)
		}
	}
}
