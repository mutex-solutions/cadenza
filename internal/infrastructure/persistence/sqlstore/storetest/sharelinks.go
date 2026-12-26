package storetest

// Links that let people into an artifact: who comes in when several things
// happen at the same moment.

import (
	"bytes"
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/sealed"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func shareLinkTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"ShareLinkOneOfMany":      testShareLinkOneOfMany,
		"ShareLinkManyAtOnce":     testShareLinkManyAtOnce,
		"ShareLinkSamePerson":     testShareLinkSamePerson,
		"ShareLinkRows":           testShareLinkRows,
		"ShareLinkDeleteRace":     testShareLinkDeleteRace,
		"ShareLinkEndRace":        testShareLinkEndRace,
		"ShareLinkEndedMeanwhile": testShareLinkEndedMeanwhile,
		"ShareLinkPurge":          testShareLinkPurge,
		"ShareLinkAccountDeleted": testShareLinkAccountDeleted,
	}
}

// SharingOver is a service that makes and opens links, as on a public server.
func SharingOver(t testing.TB, s Store, store sharing.Store) *sharing.Service {
	t.Helper()
	sealer, err := sealed.New(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	clock := kernel.NewFakeClock(t0)
	accounts := account.NewService(account.Deps{Store: s.Account(), Settings: s.Settings(), Archive: s.Archive(), Clock: clock,
		Config: account.Config{DefaultMode: account.ModePublic, PublicURL: "https://cadenza.test"}})
	return sharing.NewService(sharing.Deps{Store: store, Artifacts: snapshots{}, Accounts: accounts, Clock: clock,
		Publisher: eventlog.NewBus(0), Sealer: sealer})
}

func linkTo(t *testing.T, svc *sharing.Service, id string, in sharing.ShareLinkInput) sharing.ShareLinkView {
	t.Helper()
	if in.Role == "" {
		in.Role = librarydomain.RoleView
	}
	in.SendID = kernel.NewID("press")
	l, err := svc.MakeShareLink(ctx, owner, id, in)
	must(t, err)
	return l
}

func crowd(t *testing.T, s Store) []kernel.OwnerID {
	t.Helper()
	out := make([]kernel.OwnerID, raceCalls)
	for i := range out {
		out[i] = kernel.OwnerID(fmt.Sprintf("o_crowd%d", i))
		must(t, s.Account().CreateAccount(ctx, &account.Account{ID: out[i], Email: fmt.Sprintf("c%d@example.com", i), Role: account.RoleMember, CreatedAt: t0}))
	}
	return out
}

func joinedLines(t *testing.T, s Store, id string) int {
	t.Helper()
	n := 0
	for _, l := range traceOf(t, s, id) {
		if l.Action == librarydomain.TracePersonJoined {
			n++
		}
	}
	return n
}

// Many people accept a link for one person at the same moment: one is in, and
// everybody else hears that it was used.
func testShareLinkOneOfMany(t *testing.T, s Store) {
	withAccounts(t, s)
	who := crowd(t, s)
	id, svc := newAgentWork(t, s, "Plan", false).thread, SharingOver(t, s, s.Sharing())
	l := linkTo(t, svc, id, sharing.ShareLinkInput{OnePerson: true})
	errs := make([]error, raceCalls)
	parallel(func(i int) { _, errs[i] = svc.AcceptShareLink(ctx, who[i], l.Address, "") })
	var in []kernel.OwnerID
	for i, err := range errs {
		if err == nil {
			in = append(in, who[i])
		} else if !kernel.HasReason(err, kernel.ReasonUsed) {
			t.Errorf("person %d: %v", i, err)
		}
	}
	people, err := s.Sharing().ListSharePeople(ctx, owner, id)
	must(t, err)
	stored, err := s.Sharing().GetShareLink(ctx, l.ID)
	must(t, err)
	if len(in) != 1 || len(people) != 1 || people[0].Person != in[0] || stored.UsedBy != in[0] || joinedLines(t, s, id) != 1 {
		t.Errorf("%v accepted, %+v are in, used by %q, %d lines", in, people, stored.UsedBy, joinedLines(t, s, id))
	}
}

// Many accept a link for several people at the same moment: everybody is in,
// once each. All but the free places are refused when it is nearly full.
func testShareLinkManyAtOnce(t *testing.T, s Store) {
	withAccounts(t, s)
	who := crowd(t, s)
	svc := SharingOver(t, s, s.Sharing())
	const free = 5
	for name, taken := range map[string]int{"empty": 0, "nearly full": sharingdomain.MaxPeople - free} {
		id := newAgentWork(t, s, "Plan "+name, false).thread
		for i := range taken {
			must(t, s.Sharing().SaveSharePerson(ctx, opened(owner, id, kernel.OwnerID(fmt.Sprintf("o_early%d", i)))))
		}
		l := linkTo(t, svc, id, sharing.ShareLinkInput{Role: librarydomain.RoleEdit})
		errs := make([]error, raceCalls)
		parallel(func(i int) { _, errs[i] = svc.AcceptShareLink(ctx, who[i], l.Address, "") })
		in := 0
		for i, err := range errs {
			if err == nil {
				in++
			} else if taken == 0 || !kernel.HasReason(err, kernel.ReasonTooMany) {
				t.Errorf("%s, person %d: %v", name, i, err)
			}
		}
		want := raceCalls
		if taken > 0 {
			want = free
		}
		people, err := s.Sharing().ListSharePeople(ctx, owner, id)
		must(t, err)
		if in != want || len(people) != taken+want || joinedLines(t, s, id) != want {
			t.Errorf("%s: %d accepted, %d rows, %d lines, want %d", name, in, len(people), joinedLines(t, s, id), want)
		}
	}
}

// One person presses Accept many times at the same moment: one row, one line,
// the same answer.
func testShareLinkSamePerson(t *testing.T, s Store) {
	withAccounts(t, s)
	id, svc := newAgentWork(t, s, "Plan", false).thread, SharingOver(t, s, s.Sharing())
	l := linkTo(t, svc, id, sharing.ShareLinkInput{OnePerson: true})
	errs, items := make([]error, raceCalls), make([]sharing.SharedItem, raceCalls)
	parallel(func(i int) { items[i], errs[i] = svc.AcceptShareLink(ctx, guest, l.Address, "") })
	mustAll(t, errs)
	for i, it := range items {
		if it != items[0] || it.ID != id {
			t.Errorf("press %d answers %+v, want %+v", i, it, items[0])
		}
	}
	people, err := s.Sharing().ListSharePeople(ctx, owner, id)
	must(t, err)
	if len(people) != 1 || joinedLines(t, s, id) != 1 {
		t.Errorf("%d rows and %d lines, want one of each", len(people), joinedLines(t, s, id))
	}
}

// The statement that lets somebody in keeps who was removed out by itself, and
// leaves who is in as they are.
func testShareLinkRows(t *testing.T, s Store) {
	withAccounts(t, s)
	id, svc, st := newAgentWork(t, s, "Plan", false).thread, SharingOver(t, s, s.Sharing()), s.Sharing()
	l, err := st.GetShareLink(ctx, linkTo(t, svc, id, sharing.ShareLinkInput{Role: librarydomain.RoleEdit, OnePerson: true}).ID)
	must(t, err)
	for state, want := range map[string]bool{librarydomain.ShareRemoved: false, librarydomain.ShareIn: false, librarydomain.ShareInvited: true,
		librarydomain.ShareDeclined: true, librarydomain.ShareLeft: true} {
		id := newAgentWork(t, s, state, false).thread
		l, err := st.GetShareLink(ctx, linkTo(t, svc, id, sharing.ShareLinkInput{Role: librarydomain.RoleEdit}).ID)
		must(t, err)
		p := opened(owner, id, guest)
		p.State = state
		must(t, st.SaveSharePerson(ctx, p))
		in, err := st.AcceptShareLink(ctx, l, guest, l.Role, t0.Add(time.Minute))
		must(t, err)
		got := rowOf(t, s, id, guest)
		if in != want || want != (got.State == librarydomain.ShareIn && got.Role == l.Role && got.LinkID == l.ID && got.CameBy == sharing.CameByLink) ||
			!want && (got.State != state || got.Role != p.Role || got.LinkID != "") {
			t.Errorf("%s: let in %v, want %v: %+v", state, in, want, got)
		}
	}
	use := func(when string, l sharingdomain.ShareLink, at time.Time, want bool) {
		t.Helper()
		if ok, err := st.UseShareLink(ctx, &l, guest, at); err != nil || ok != want {
			t.Errorf("%s: used %v %v, want %v", when, ok, err, want)
		}
	}
	renewed := *l
	renewed.TokenHash = "another"
	use("read before it was renewed", renewed, t0, false)
	use("past its end", *l, l.Page.EndsAt, false)
	off := *l
	off.Page.OffAt = t0
	must(t, st.UpdateShareLink(ctx, &off))
	use("off", *l, t0, false)
	must(t, st.UpdateShareLink(ctx, l))
	use("open", *l, t0, true)
	use("used", *l, t0, false)
	gone := *l
	gone.DeletedAt = t0
	must(t, st.UpdateShareLink(ctx, &gone))
	wantNotFound(t, st.UpdateShareLink(ctx, l))
	if _, err := st.FindShareLink(ctx, l.TokenHash); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("a deleted link is found: %v", err)
	}
}

// Somebody accepts while the artifact is deleted: nobody is in afterwards, not
// even once the artifact is brought back, and its links are gone for good.
func testShareLinkDeleteRace(t *testing.T, s Store) {
	withAccounts(t, s)
	svc, lib := SharingOver(t, s, s.Sharing()), libraryOver(s.Library())
	ids, links := make([]string, racePairs), make([]sharing.ShareLinkView, racePairs)
	for p := range ids {
		ids[p] = newAgentWork(t, s, fmt.Sprintf("Plan %d", p), false).thread
		links[p] = linkTo(t, svc, ids[p], sharing.ShareLinkInput{})
	}
	accepted, deleted := make([]error, racePairs), make([]error, racePairs)
	raceSides(func(p int) { _, accepted[p] = svc.AcceptShareLink(ctx, guest, links[p].Address, "") },
		func(p int) { deleted[p] = lib.Delete(ctx, owner, ids[p]) })
	mustAll(t, deleted)
	for p, err := range accepted {
		if err != nil {
			wantNotFound(t, err)
		}
		must(t, lib.Restore(ctx, owner, ids[p]))
		if _, in := reach(t, s, guest, ids[p]); in {
			t.Errorf("pair %d: deleted and back, and they are in (accept: %v)", p, err)
		}
		if _, err := svc.AcceptShareLink(ctx, guest, links[p].Address, ""); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("pair %d: the link works again: %v", p, err)
		}
	}
}

// Somebody accepts while the owner removes or blocks them, or ends the link.
// After a removal or a block they are out in every order; after the end of the
// link they are in only if they were first.
func testShareLinkEndRace(t *testing.T, s Store) {
	withAccounts(t, s)
	svc, st := SharingOver(t, s, s.Sharing()), s.Sharing()
	remove := func(l sharing.ShareLinkView, _ kernel.OwnerID) error {
		return st.InTx(ctx, func(r sharing.Repo) error {
			if err := r.LockOwner(ctx, owner); err != nil {
				return err
			}
			if err := r.HoldArtifact(ctx, owner, l.ArtifactID); err != nil {
				return err
			}
			p := opened(owner, l.ArtifactID, guest)
			p.State = librarydomain.ShareRemoved
			return r.SaveSharePerson(ctx, p)
		})
	}
	off := false
	for name, c := range map[string]struct {
		out bool
		end func(l sharing.ShareLinkView, who kernel.OwnerID) error
	}{
		"removed": {true, remove},
		"deleted": {false, func(l sharing.ShareLinkView, _ kernel.OwnerID) error { return svc.DeleteShareLink(ctx, owner, l.ID) }},
		"renewed": {false, func(l sharing.ShareLinkView, _ kernel.OwnerID) error {
			_, err := svc.RenewShareLink(ctx, owner, l.ID, l.Address)
			return err
		}},
		"off": {false, func(l sharing.ShareLinkView, _ kernel.OwnerID) error {
			_, err := svc.SetShareLink(ctx, owner, l.ID, sharing.ShareLinkSet{On: &off})
			return err
		}},
	} {
		links := make([]sharing.ShareLinkView, racePairs)
		for p := range links {
			links[p] = linkTo(t, svc, newAgentWork(t, s, fmt.Sprintf("%s %d", name, p), false).thread, sharing.ShareLinkInput{})
		}
		accepted, ended := make([]error, racePairs), make([]error, racePairs)
		raceSides(func(p int) { _, accepted[p] = svc.AcceptShareLink(ctx, guest, links[p].Address, "") },
			func(p int) { ended[p] = c.end(links[p], guest) })
		mustAll(t, ended)
		for p, err := range accepted {
			if err != nil && !kernel.Is(err, kernel.KindNotFound) && !kernel.HasReason(err, kernel.ReasonOff) {
				t.Errorf("%s, pair %d: %v", name, p, err)
			}
			if _, in := reach(t, s, guest, links[p].ArtifactID); in != (err == nil && !c.out) {
				t.Errorf("%s, pair %d: in %v after accept answered %v", name, p, in, err)
			}
			if _, err := svc.AcceptShareLink(ctx, "o_third", links[p].Address, ""); !c.out && err == nil {
				t.Errorf("%s, pair %d: it still lets people in", name, p)
			}
		}
	}
}

// lateStore runs before ahead of its transaction: what happens between the
// first look at a link and the locks.
type lateStore struct {
	sharing.Store
	before func()
}

func (l lateStore) InTx(c context.Context, fn func(sharing.Repo) error) error {
	l.before()
	return l.Store.InTx(c, fn)
}

// An accept that found the link open, and then came after its end, lets
// nobody in: what was read before the locks doesn't count.
func testShareLinkEndedMeanwhile(t *testing.T, s Store) {
	withAccounts(t, s)
	svc, off := SharingOver(t, s, s.Sharing()), false
	// The guest has their @name already: a first accept would keep one in a transaction of its own.
	_, err := svc.AcceptShareLink(ctx, guest, linkTo(t, svc, newAgentWork(t, s, "first", false).thread, sharing.ShareLinkInput{}).Address, "")
	must(t, err)
	for name, end := range map[string]func(l sharing.ShareLinkView) error{
		"deleted": func(l sharing.ShareLinkView) error { return svc.DeleteShareLink(ctx, owner, l.ID) },
		"renewed": func(l sharing.ShareLinkView) error {
			_, err := svc.RenewShareLink(ctx, owner, l.ID, l.Address)
			return err
		},
		"off": func(l sharing.ShareLinkView) error {
			_, err := svc.SetShareLink(ctx, owner, l.ID, sharing.ShareLinkSet{On: &off})
			return err
		},
	} {
		id := newAgentWork(t, s, name, false).thread
		l := linkTo(t, svc, id, sharing.ShareLinkInput{})
		ends := 0
		late := SharingOver(t, s, lateStore{s.Sharing(), func() { ends++; must(t, end(l)) }})
		_, err := late.AcceptShareLink(ctx, guest, l.Address, "")
		if ends != 1 {
			t.Errorf("%s meanwhile: it ended %d times, want once, after the first look", name, ends)
		}
		if _, in := reach(t, s, guest, id); in || !kernel.Is(err, kernel.KindNotFound) && !kernel.HasReason(err, kernel.ReasonOff) {
			t.Errorf("%s meanwhile: in %v, accept answered %v", name, in, err)
		}
	}
}

func testShareLinkPurge(t *testing.T, s Store) {
	withAccounts(t, s)
	w, svc := newFileWorld(s), SharingOver(t, s, s.Sharing())
	id, _ := w.artifact(t, w.stored(t, "a"))
	other, _ := w.artifact(t, w.stored(t, "b"))
	doomed, kept := linkTo(t, svc, id, sharing.ShareLinkInput{}), linkTo(t, svc, other, sharing.ShareLinkInput{})
	must(t, w.lib.Delete(ctx, owner, id))
	w.clock.Advance(library.DeleteGrace)
	w.sweep(t, 1)
	if _, err := s.Sharing().GetShareLink(ctx, doomed.ID); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("the link of a purged artifact is still there: %v", err)
	}
	if _, err := s.Sharing().FindShareLink(ctx, mustLink(t, s, kept.ID).TokenHash); err != nil {
		t.Errorf("the link of another artifact: %v", err)
	}
}

func mustLink(t *testing.T, s Store, id string) *sharingdomain.ShareLink {
	t.Helper()
	l, err := s.Sharing().GetShareLink(ctx, id)
	must(t, err)
	return l
}

// Deleting the account of who used a link takes their id out of it, and the
// link stays used; deleting the owner's account takes the link.
func testShareLinkAccountDeleted(t *testing.T, s Store) {
	withAccounts(t, s)
	id, svc := newAgentWork(t, s, "Plan", false).thread, SharingOver(t, s, s.Sharing())
	l := linkTo(t, svc, id, sharing.ShareLinkInput{OnePerson: true})
	_, err := svc.AcceptShareLink(ctx, guest, l.Address, "")
	must(t, err)
	_, err = s.Archive().DeleteAccount(ctx, account.Deletion{Owner: guest, Email: "eve@example.com", Role: account.RoleMember, Actor: guest, Log: account.Action{ID: "al_1", At: t0}})
	must(t, err)
	if got := mustLink(t, s, l.ID); got.UsedBy != "" || got.State(t0) != sharingdomain.ShareLinkUsed {
		t.Errorf("after the account that used it is gone: %+v", got)
	}
	if _, err := svc.AcceptShareLink(ctx, "o_third", l.Address, ""); !kernel.HasReason(err, kernel.ReasonUsed) {
		t.Errorf("somebody else after that: %v", err)
	}
	_, err = s.Archive().DeleteAccount(ctx, account.Deletion{Owner: owner, Email: "ana@example.com", Role: account.RoleMember, Actor: owner, Log: account.Action{ID: "al_2", At: t0}})
	must(t, err)
	if _, err := s.Sharing().GetShareLink(ctx, l.ID); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("after the owner's account is gone: %v", err)
	}
}
