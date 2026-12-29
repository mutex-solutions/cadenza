package storetest

// Giving an artifact by name: the row of the person and the link in the email.

import (
	"reflect"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func giveTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"GivenRow":            testGivenRow,
		"GivenMayAnswer":      testGivenMayAnswer,
		"GivenMailedLinks":    testGivenMailedLinks,
		"GivenCounts":         testGivenCounts,
		"GivenAccountDeleted": testGivenAccountDeleted,
		"GivenLinkChanges":    testMailedLinkChanges,
		"GivenRemoved":        testRemovedKeepsANo,
		"GivenArtifactDown":   testArtifactDown,
		"GivenPagesClosed":    testHeldPagesClosed,
		"GivenMailStopped":    testEndMailedShares,
	}
}

func mailed(id, artifact, role string) sharing.MailedLink {
	return sharing.MailedLink{ID: id, Owner: owner, ArtifactID: artifact, Role: role, TokenHash: "hash-" + id, AddressSealed: "token-" + id,
		SentToSealed: "to-" + id, EndsAt: t0.Add(time.Hour), CreatedAt: t0}
}

func wantMissing(t *testing.T, what string, err error) {
	t.Helper()
	if !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("%s: %v, want not found", what, err)
	}
}

// The row is stored whole, over a removed one too, and only by its owner.
func testGivenRow(t *testing.T, s Store) {
	withAccounts(t, s)
	id, st := newAgentWork(t, s, "Plan", false).thread, s.Sharing()
	_, err := st.GetSharePerson(ctx, id, guest)
	wantMissing(t, "nobody", err)
	stored := func(want sharing.SharePerson) {
		t.Helper()
		got, err := st.GetSharePerson(ctx, id, guest)
		must(t, err)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("stored %+v, want %+v", got, want)
		}
	}
	p := opened(owner, id, guest)
	must(t, st.PutSharePerson(ctx, p))
	stored(p)
	must(t, st.SetShareState(ctx, p, librarydomain.ShareRemoved))
	p.State, p.Role, p.CameBy, p.LinkID, p.SentToSealed = librarydomain.ShareInvited, librarydomain.RoleEdit, sharing.CameByEmail, "sl_1", "to"
	p.EndsAt, p.CreatedAt, p.AcceptedAt, p.OwnerSet = t0.Add(time.Hour), t0.Add(time.Minute), time.Time{}, true
	must(t, st.PutSharePerson(ctx, p))
	stored(p)
	other := p
	other.Owner, other.Role = "o_third", librarydomain.RoleView
	must(t, st.PutSharePerson(ctx, other))
	stored(p)
}

// Whatever closes an artifact closes the answer to its invitation.
func testGivenMayAnswer(t *testing.T, s Store) {
	withAccounts(t, s)
	id, st := newAgentWork(t, s, "Plan", false).thread, s.Sharing()
	wants := func(when string, want bool) {
		t.Helper()
		if got, err := st.MayAnswer(ctx, guest, id); err != nil || got != want {
			t.Errorf("%s: %v %v, want %v", when, got, err, want)
		}
	}
	wants("not invited", false)
	p := opened(owner, id, guest)
	for _, state := range []string{librarydomain.ShareIn, librarydomain.ShareDeclined, librarydomain.ShareRemoved, librarydomain.ShareLeft} {
		p.State = state
		must(t, st.PutSharePerson(ctx, p))
		wants(state, false)
	}
	p.State = librarydomain.ShareInvited
	must(t, st.PutSharePerson(ctx, p))
	wants("invited", true)
	if _, in := reach(t, s, guest, id); in {
		t.Error("an invitation alone lets them read")
	}
	for _, b := range [][2]kernel.OwnerID{{owner, guest}, {guest, owner}} {
		must(t, st.AddBlock(ctx, b[0], b[1], t0))
		wants(string(b[0])+" blocked the other", false)
		must(t, st.RemoveBlock(ctx, b[0], b[1]))
		wants("unblocked", true)
	}
}

// A mailed link is found by its id and among its artifact's; the first who
// uses it has it; and it counts as somebody who may edit while it runs.
func testGivenMailedLinks(t *testing.T, s Store) {
	withAccounts(t, s)
	id, st := newAgentWork(t, s, "Plan", false).thread, s.Sharing()
	edits := func(when string, at time.Time, want bool) {
		t.Helper()
		if got, err := st.OthersCanEdit(ctx, owner, id, at); err != nil || got != want {
			t.Errorf("%s: others can edit %v %v, want %v", when, got, err, want)
		}
	}
	view, edit := mailed("sl_a", id, librarydomain.RoleView), mailed("sl_b", id, librarydomain.RoleEdit)
	edit.CreatedAt = t0.Add(time.Minute)
	must(t, st.CreateMailedLink(ctx, view))
	edits("a link to view", t0, false)
	must(t, st.CreateMailedLink(ctx, edit))
	edits("a link to edit", t0, true)
	edits("a link to edit that ended", edit.EndsAt, false)
	list, err := st.ListMailedLinks(ctx, owner, id)
	must(t, err)
	if !reflect.DeepEqual(list, []sharing.MailedLink{view, edit}) {
		t.Errorf("listed %+v", list)
	}
	if list, err = st.ListMailedLinks(ctx, "o_third", id); err != nil || len(list) != 0 {
		t.Errorf("for another owner: %+v %v", list, err)
	}
	must(t, st.UseMailedLink(ctx, edit.ID, guest, t0))
	must(t, st.UseMailedLink(ctx, edit.ID, "o_third", t0.Add(time.Second)))
	edit.UsedBy, edit.UsedAt = guest, t0
	got, err := st.GetMailedLink(ctx, edit.ID)
	must(t, err)
	if got != edit {
		t.Errorf("used: %+v, want %+v", got, edit)
	}
	edits("a link that was used", t0, false)
	_, err = st.GetMailedLink(ctx, "sl_none")
	wantMissing(t, "no such link", err)
}

// Everybody given something counts once, by handle or by address.
func testGivenCounts(t *testing.T, s Store) {
	withAccounts(t, s)
	id, st := newAgentWork(t, s, "Plan", false).thread, s.Sharing()
	must(t, st.PutSharePerson(ctx, opened(owner, id, guest)))
	byMail := opened(owner, id, "o_third")
	byMail.CameBy, byMail.LinkID = sharing.CameByEmail, "sl_a"
	must(t, st.PutSharePerson(ctx, byMail))
	must(t, st.CreateMailedLink(ctx, mailed("sl_a", id, librarydomain.RoleView)))
	for _, c := range []struct {
		who   kernel.OwnerID
		since time.Time
		want  int
	}{{owner, t0, 2}, {owner, t0.Add(time.Millisecond), 0}, {guest, t0, 0}} {
		if n, err := st.CountSendsSince(ctx, c.who, c.since); err != nil || n.Given != c.want {
			t.Errorf("%s since %v: %d %v, want %d", c.who, c.since, n.Given, err, c.want)
		}
	}
}

// A link stays used after the account that used it is gone, without naming it;
// the links of an account that is gone go with it.
func testGivenAccountDeleted(t *testing.T, s Store) {
	withAccounts(t, s)
	id, st := newAgentWork(t, s, "Plan", false).thread, s.Sharing()
	link := mailed("sl_a", id, librarydomain.RoleEdit)
	must(t, st.CreateMailedLink(ctx, link))
	must(t, st.UseMailedLink(ctx, link.ID, guest, t0))
	_, err := s.Archive().DeleteAccount(ctx, account.Deletion{Owner: guest, Email: "eve@example.com", Role: account.RoleMember, Actor: guest, ActorRoles: []string{account.RoleMember}, Log: account.Action{ID: kernel.NewID("al"), At: t0}})
	must(t, err)
	link.UsedAt = t0
	got, err := st.GetMailedLink(ctx, link.ID)
	must(t, err)
	if got != link {
		t.Errorf("after the account is gone: %+v, want %+v", got, link)
	}
	_, err = s.Archive().DeleteAccount(ctx, account.Deletion{Owner: owner, Email: "ana@example.com", Role: account.RoleMember, Actor: owner, ActorRoles: []string{account.RoleMember}, Log: account.Action{ID: kernel.NewID("al"), At: t0}})
	must(t, err)
	_, err = st.GetMailedLink(ctx, link.ID)
	wantMissing(t, "after its owner is gone", err)
}
