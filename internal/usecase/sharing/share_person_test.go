package sharing_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func (f *fixture) trySet(who string, in sharing.PersonSet) (sharing.PersonChanged, error) {
	return f.Sharing.SetSharePerson(ctx, library.Caller{Account: f.ana}, f.artifact, who, in)
}

func (f *fixture) sets(t *testing.T, who string, in sharing.PersonSet) sharing.PersonChanged {
	t.Helper()
	out, err := f.trySet(who, in)
	must(t, err)
	return out
}

func (f *fixture) removes(t *testing.T, who string) {
	t.Helper()
	if out := f.sets(t, who, sharing.PersonSet{Removed: true}); out != (sharing.PersonChanged{}) {
		t.Errorf("removed: %+v", out)
	}
}

// told is how many events of a kind who got.
func (f *fixture) told(t *testing.T, who kernel.OwnerID, kind string) int {
	t.Helper()
	events, err := f.Store.Events().ListEventsAfter(ctx, 0, 10000)
	must(t, err)
	n := 0
	for _, e := range events {
		if e.Owner == who && e.Kind == kind {
			n++
		}
	}
	return n
}

// lastWords are the last n lines of the trace.
func (f *fixture) lastWords(t *testing.T, n int) []string {
	t.Helper()
	did := f.words(t, f.Sharing, f.artifact)
	return did[max(0, len(did)-n):]
}

// come lets who in by name.
func (f *fixture) come(t *testing.T, who kernel.OwnerID, handle, role string) {
	t.Helper()
	f.gives(t, handle, role)
	f.decides(t, who, sharingdomain.ShareAcceptOnce)
}

// Another role counts at once, tells both sides' apps and is in the trace. The
// same role again changes nothing.
func TestAnotherRoleCountsAtOnce(t *testing.T) {
	f := setup(t)
	f.come(t, f.bao, "@bao", librarydomain.RoleView)
	theirs, own := f.told(t, f.bao, eventlogdomain.EventSharedChanged), f.told(t, f.ana, sharingdomain.EventSharingChanged)
	out := f.sets(t, string(f.bao), sharing.PersonSet{Role: librarydomain.RoleEdit})
	if out.With == nil || out.With.Role != librarydomain.RoleEdit || out.With.State != librarydomain.ShareIn || out.Link != nil {
		t.Errorf("the answer: %+v", out)
	}
	wants(t, "Bao", f.reads(t, f.bao), librarydomain.RoleEdit)
	wants(t, "the trace", f.lastWords(t, 1), []string{"person role_changed"})
	x, err := f.Sharing.Trace(ctx, library.Caller{Account: f.ana}, f.artifact, 0, 1)
	must(t, err)
	if l := x.Lines[0]; l.About == nil || l.About.ID != string(f.bao) || l.RoleFrom != librarydomain.RoleView || l.RoleTo != librarydomain.RoleEdit {
		t.Errorf("the line: %+v", l)
	}
	f.sets(t, string(f.bao), sharing.PersonSet{Role: librarydomain.RoleEdit})
	if a, b := f.told(t, f.bao, eventlogdomain.EventSharedChanged)-theirs, f.told(t, f.ana, sharingdomain.EventSharingChanged)-own; a != 1 || b != 1 {
		t.Errorf("events for Bao %d and Ana %d, want one each", a, b)
	}
	f.sets(t, string(f.bao), sharing.PersonSet{Role: librarydomain.RoleView})
	wants(t, "Bao again", f.reads(t, f.bao), librarydomain.RoleView)
}

// A change to Can edit stops Keep up to date in the same step, also for who is
// only invited, said no, or is only an address. Can view stops nothing.
func TestAChangeToCanEditStopsKeepUpToDate(t *testing.T) {
	for name, c := range map[string]struct {
		to      string
		answer  string
		role    string
		stopped bool
	}{
		"in":             {"@bao", sharingdomain.ShareAcceptOnce, librarydomain.RoleEdit, true},
		"invited":        {"@bao", "", librarydomain.RoleEdit, true},
		"declined":       {"@bao", sharingdomain.ShareDecline, librarydomain.RoleEdit, true},
		"an address":     {"new@acme.dev", "", librarydomain.RoleEdit, true},
		"to the same":    {"@bao", sharingdomain.ShareAcceptOnce, librarydomain.RoleView, false},
		"an address, no": {"new@acme.dev", "", librarydomain.RoleView, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			host, err := f.Sharing.PublishHere(ctx, f.ana)
			must(t, err)
			_, err = f.Sharing.Publish(ctx, f.ana, f.artifact, sharing.PublishInput{HostID: host.ID, SendID: "send-page", Sync: true})
			must(t, err)
			with := f.gives(t, c.to, librarydomain.RoleView)
			if c.answer != "" {
				f.decides(t, f.bao, c.answer)
			}
			who := with.LinkID
			if with.Person != nil {
				who = with.Person.ID
			}
			if copiesOf(t, f.Sharing, f)[0].SyncPaused {
				t.Fatal("paused by Can view")
			}
			f.sets(t, who, sharing.PersonSet{Role: c.role})
			if got := copiesOf(t, f.Sharing, f)[0].SyncPaused; got != c.stopped {
				t.Errorf("paused %v, want %v", got, c.stopped)
			}
		})
	}
}

// Who is removed is out at once and for good: by no link, old or new. Their
// apps hear it without a push, and only giving by name brings them back.
func TestRemoveIsForGood(t *testing.T) {
	f := setup(t)
	old := f.opening(t, sharing.ShareLinkInput{})
	f.accept(t, f.bao, old.Address)
	f.accept(t, f.chi, old.Address)
	theirs := f.told(t, f.bao, eventlogdomain.EventSharedChanged)
	f.removes(t, string(f.bao))
	f.removes(t, string(f.bao)) // the first answer was lost
	wants(t, "Bao", f.reads(t, f.bao), "")
	wants(t, "Chi", f.reads(t, f.chi), librarydomain.RoleView)
	wants(t, "the list", f.listed(t), []string{"@chi view in"})
	wants(t, "the trace", f.lastWords(t, 2), []string{"person person_joined", "person person_removed"})
	if n := f.told(t, f.bao, eventlogdomain.EventSharedChanged) - theirs; n != 1 {
		t.Errorf("Bao's apps heard it %d times", n)
	}
	for _, l := range []sharing.ShareLinkView{old, f.opening(t, sharing.ShareLinkInput{Role: librarydomain.RoleEdit})} {
		f.refused(t, "removed", f.bao, l.Address, kernel.KindNotFound, "")
	}
	f.come(t, f.bao, "@bao", librarydomain.RoleView)
	wants(t, "given again", f.reads(t, f.bao), librarydomain.RoleView)
}

// Remove with a new address: the link the person came by stops at its old
// address, and others can come by the new one.
func TestRemoveWithANewAddress(t *testing.T) {
	f := setup(t)
	l := f.opening(t, sharing.ShareLinkInput{OnePerson: true})
	f.accept(t, f.bao, l.Address)
	out := f.sets(t, string(f.bao), sharing.PersonSet{Removed: true, RenewLink: true})
	if out.With != nil || out.Link == nil || out.Link.ID != l.ID || out.Link.Address == "" || out.Link.Address == l.Address {
		t.Fatalf("the answer: %+v", out)
	}
	wants(t, "the trace", f.lastWords(t, 2), []string{"person link_changed", "person person_removed"})
	f.refused(t, "the old address", f.chi, l.Address, kernel.KindNotFound, "")
	f.refused(t, "Bao with the new address", f.bao, out.Link.Address, kernel.KindNotFound, "")
	f.accept(t, f.chi, out.Link.Address)
	wants(t, "Chi", f.reads(t, f.chi), librarydomain.RoleView)

	// Nothing to renew never keeps anybody in.
	must(t, f.Sharing.DeleteShareLink(ctx, f.ana, l.ID))
	if out := f.sets(t, string(f.chi), sharing.PersonSet{Removed: true, RenewLink: true}); out.Link != nil {
		t.Errorf("a deleted link got an address: %+v", out.Link)
	}
	wants(t, "Chi, removed", f.reads(t, f.chi), "")
	f.come(t, f.bao, "@bao", librarydomain.RoleView)
	if out := f.sets(t, string(f.bao), sharing.PersonSet{Removed: true, RenewLink: true}); out.Link != nil {
		t.Errorf("Bao came by name: %+v", out.Link)
	}
}

// An emailed invitation that was taken back opens nothing, whether the address
// has an account or not, and the owner reads the same either way.
func TestAnEmailedInvitationIsTakenBack(t *testing.T) {
	for _, to := range []string{"bao@example.com", "new@acme.dev"} {
		t.Run(to, func(t *testing.T) {
			f := setup(t)
			with := f.gives(t, to, librarydomain.RoleView)
			token := tokenIn(t, f.lastMail(t))
			f.removes(t, with.LinkID)
			f.removes(t, with.LinkID)
			wants(t, "the list", f.listed(t), []string{})
			wants(t, "the trace", f.lastWords(t, 2), []string{"person person_invited", "person person_removed"})
			who := f.bao
			if to != "bao@example.com" {
				who, _ = f.Member(t, to, account.RoleMember)
			}
			wants(t, "what waits for them", f.originals(t, who), []string{})
			_, err := f.Sharing.ClaimInvite(ctx, who, token)
			wantKind(t, err, kernel.KindNotFound, "the link in the email")
			wants(t, "they", f.reads(t, who), "")
			f.gives(t, to, librarydomain.RoleEdit)
			_, err = f.Sharing.ClaimInvite(ctx, who, tokenIn(t, f.lastMail(t)))
			must(t, err)
			f.decides(t, who, sharingdomain.ShareAcceptOnce)
			wants(t, "given again", f.reads(t, who), librarydomain.RoleEdit)
		})
	}
}

// Who took an emailed link just before the owner takes it back is out too.
func TestAnInvitationJustAcceptedIsTakenBackToo(t *testing.T) {
	f := setup(t)
	with := f.gives(t, "bao@example.com", librarydomain.RoleView)
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	f.removes(t, with.LinkID)
	wants(t, "Bao", f.reads(t, f.bao), "")
}

// Nothing the owner does with a person or an address tells that the address is
// theirs: not the account's id, not a role in the other line.
func TestNoChangeTellsWhoseAddressItIs(t *testing.T) {
	f := setup(t)
	f.gives(t, "bao@example.com", librarydomain.RoleView)
	_, one := f.trySet(string(f.bao), sharing.PersonSet{Role: librarydomain.RoleEdit})
	_, none := f.trySet(string(f.chi), sharing.PersonSet{Role: librarydomain.RoleEdit})
	if one == nil || none == nil || one.Error() != none.Error() {
		t.Errorf("by the account's id: %v, somebody else: %v", one, none)
	}
	f.removes(t, string(f.bao)) // answers as for anybody, and does nothing
	wants(t, "still invited", f.originals(t, f.bao), []string{"request view"})
	f.gives(t, "@bao", librarydomain.RoleView)
	mailed := f.sharing(t, f.ana).People
	i := slices.IndexFunc(mailed, func(p sharing.SharedWith) bool { return p.To != "" })
	f.sets(t, mailed[i].LinkID, sharing.PersonSet{Role: librarydomain.RoleEdit})
	wants(t, "the two lines", f.listed(t), []string{"@bao view invited", "bao@example.com edit invited"})
	f.removes(t, mailed[i].LinkID)
	wants(t, "the handle stays", f.listed(t), []string{"@bao view invited"})
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	wants(t, "Bao", f.reads(t, f.bao), librarydomain.RoleView)
}

// The line of somebody invited by handle keeps its role when their address is
// invited to do more, or it would tell whose address that is. They get both.
func TestTheLineOfAHandleKeepsItsRole(t *testing.T) {
	for _, order := range [][2]string{{"@bao", "bao@example.com"}, {"bao@example.com", "@bao"}} {
		f := setupOn(t, testkit.New(t))
		roles := map[string]string{"@bao": librarydomain.RoleView, "bao@example.com": librarydomain.RoleEdit}
		f.gives(t, order[0], roles[order[0]])
		f.gives(t, order[1], roles[order[1]])
		wants(t, order[0]+" first", f.listed(t), []string{"@bao view invited", "bao@example.com edit invited"})
		wants(t, "Bao is asked", f.originals(t, f.bao), []string{"request edit"})
		f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
		wants(t, "Bao", f.reads(t, f.bao), librarydomain.RoleEdit)
	}
}

// The role of an invitation is changed before it is answered. A decline stays
// hidden: the owner's list, answer and trace are those of who still waits.
func TestAnInvitationGetsAnotherRole(t *testing.T) {
	f := setup(t)
	with := f.gives(t, "bao@example.com", librarydomain.RoleView)
	out := f.sets(t, with.LinkID, sharing.PersonSet{Role: librarydomain.RoleEdit})
	if out.With == nil || out.With.Person != nil || out.With.To != "bao@example.com" || out.With.Role != librarydomain.RoleEdit {
		t.Errorf("the answer: %+v", out.With)
	}
	wants(t, "Bao is asked", f.originals(t, f.bao), []string{"request edit"})
	f.decides(t, f.bao, sharingdomain.ShareAcceptOnce)
	wants(t, "Bao", f.reads(t, f.bao), librarydomain.RoleEdit)

	var seen [2]string
	for i, decline := range []bool{false, true} {
		f := setupOn(t, testkit.New(t))
		f.gives(t, "@chi", librarydomain.RoleView)
		if decline {
			f.decides(t, f.chi, sharingdomain.ShareDecline)
		}
		theirs := f.told(t, f.chi, eventlogdomain.EventSharedChanged)
		got := f.sets(t, string(f.chi), sharing.PersonSet{Role: librarydomain.RoleEdit})
		seen[i] = strings.Join(append(f.listed(t), got.With.State+got.With.Role), " ")
		f.removes(t, string(f.chi))
		seen[i] += strings.Join(append(f.listed(t), f.lastWords(t, 3)...), " ")
		if n := f.told(t, f.chi, eventlogdomain.EventSharedChanged) - theirs; decline && n != 0 {
			t.Errorf("who said no hears %d times about it", n)
		}
		mails := f.mails()
		f.Clock.Advance(sharingdomain.InviteTTL)
		f.gives(t, "@chi", librarydomain.RoleView)
		if asked := len(f.originals(t, f.chi)); decline && (asked != 0 || f.mails() != mails) {
			t.Error("removing somebody who said no, and inviting them again, asks them again")
		} else if !decline && asked != 1 {
			t.Error("somebody who never answered is not asked again")
		}
	}
	if seen[0] != seen[1] {
		t.Errorf("waiting: %q\ndeclined: %q", seen[0], seen[1])
	}
}

func TestWhatIsRefusedOfAPerson(t *testing.T) {
	f := setup(t)
	f.come(t, f.bao, "@bao", librarydomain.RoleEdit)
	for name, in := range map[string]sharing.PersonSet{"nothing": {}, "both": {Role: librarydomain.RoleView, Removed: true}, "a role nobody has": {Role: librarydomain.RoleOwner},
		"a new address alone": {Role: librarydomain.RoleView, RenewLink: true}} {
		_, err := f.trySet(string(f.bao), in)
		wantKind(t, err, kernel.KindInvalid, name)
	}
	_, err := f.Sharing.SetSharePerson(ctx, library.Caller{Account: f.bao}, f.artifact, string(f.bao), sharing.PersonSet{Removed: true})
	wantKind(t, err, kernel.KindNotFound, "somebody who may edit")
	_, err = f.Sharing.SetSharePerson(ctx, library.Caller{Account: f.ana, SessionID: f.agent.SessionID}, f.artifact, string(f.bao), sharing.PersonSet{Removed: true})
	wantKind(t, err, kernel.KindNotFound, "the owner's agent")
	for _, who := range []string{string(f.chi), string(f.ana), kernel.NewID(sharingdomain.PrefixShareLink), "", strings.Repeat("a", 500)} {
		_, err := f.trySet(who, sharing.PersonSet{Role: librarydomain.RoleView})
		wantKind(t, err, kernel.KindNotFound, "a role for "+who)
		f.removes(t, who)
	}
	other := f.publish(t, "")
	with, err := f.give(other, "new@acme.dev", librarydomain.RoleView)
	must(t, err)
	f.removes(t, with.With.LinkID) // of another artifact: nothing is taken back
	link, err := f.Store.Sharing().GetMailedLink(ctx, with.With.LinkID)
	must(t, err)
	if link.Closed {
		t.Error("an invitation to another artifact was taken back")
	}
	wants(t, "Bao", f.reads(t, f.bao), librarydomain.RoleEdit)
}

// While an account is suspended its artifacts are closed to everybody, and the
// apps of the people in them read that at once; so when it ends.
func TestASuspensionIsToldToThePeopleInAnArtifact(t *testing.T) {
	f := setup(t)
	f.Handle(t, f.chi, "chi")
	d, err := f.Library.SaveDraft(ctx, f.chi, library.DraftInput{Title: "Trip", Body: "one"})
	must(t, err)
	note, err := f.Library.PublishDraft(ctx, f.chi, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	_, err = f.Sharing.Give(ctx, library.Caller{Account: f.chi}, note.ArtifactID, sharing.GiveInput{To: "@bao", Role: librarydomain.RoleView})
	must(t, err)
	_, err = f.Sharing.Decide(ctx, f.bao, note.ArtifactID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	opens := func() bool {
		_, err := f.Library.Resolve(ctx, library.Caller{Account: f.bao}, note.ArtifactID, librarydomain.RoleView)
		return err == nil
	}
	for _, off := range []bool{true, false} {
		before := f.told(t, f.bao, eventlogdomain.EventSharedChanged)
		must(t, f.Accounts.Suspend(ctx, f.ana, f.chi, account.SuspendInput{Suspended: off}))
		must(t, f.Sharing.TellReadersOf(ctx, f.chi)) // usecase.OnDisable calls it
		if opens() == off {
			t.Errorf("suspended %v: Bao opens it: %v", off, opens())
		}
		if n := f.told(t, f.bao, eventlogdomain.EventSharedChanged) - before; n != 1 {
			t.Errorf("suspended %v: Bao's apps heard it %d times", off, n)
		}
	}
}

// Undo after Delete lets nobody back in: not by the emailed invitation, not by
// a link, and an artifact an admin took down stays closed.
func TestUndoLetsNobodyBackIn(t *testing.T) {
	f := setup(t)
	f.come(t, f.bao, "@bao", librarydomain.RoleEdit)
	f.Sharing.FinishMail() // The next email, not Bao's, must be the last one.
	l := f.opening(t, sharing.ShareLinkInput{})
	f.gives(t, "chi@example.com", librarydomain.RoleView)
	token := tokenIn(t, f.lastMail(t))
	must(t, f.Library.Delete(ctx, f.ana, f.artifact))
	f.adminCloses(t)
	must(t, f.Library.Restore(ctx, f.ana, f.artifact))
	wants(t, "the list", f.listed(t), []string{})
	wants(t, "Bao", f.reads(t, f.bao), "")
	f.refused(t, "a link", f.chi, l.Address, kernel.KindNotFound, "")
	_, err := f.Sharing.ClaimInvite(ctx, f.chi, token)
	wantKind(t, err, kernel.KindNotFound, "the emailed invitation")
	if !f.sharing(t, f.ana).TakenDown {
		t.Error("deleting it and bringing it back opened what an admin had closed")
	}
}
