package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// The owner's row counts who can open the artifact now: not who is only
// invited, left, or is kept out by a block or a suspended account.
func testOriginalSharedWith(t *testing.T, s Store) {
	withAccounts(t, s)
	id, other := newAgentWork(t, s, "Plan", false).thread, newAgentWork(t, s, "Notes", false).thread
	st := s.Sharing()
	wants := func(when string, n int) {
		t.Helper()
		facts, err := s.Library().LibraryRowFacts(ctx, owner, []string{id, other}, t0)
		must(t, err)
		if facts[id].SharedWith != n || facts[other].SharedWith != 0 {
			t.Errorf("%s: opened to %d and the other to %d, want %d and 0", when, facts[id].SharedWith, facts[other].SharedWith, n)
		}
	}
	wants("not shared", 0)
	first, second := opened(owner, id, guest), opened(owner, id, "o_third")
	must(t, st.SaveSharePerson(ctx, first))
	wants("one is in", 1)
	second.State = librarydomain.ShareInvited
	must(t, st.SaveSharePerson(ctx, second))
	wants("the other is invited", 1)
	second.State = librarydomain.ShareIn
	must(t, st.SaveSharePerson(ctx, second))
	wants("both are in", 2)
	for _, b := range [][2]kernel.OwnerID{{owner, guest}, {guest, owner}} {
		must(t, st.AddBlock(ctx, b[0], b[1], t0))
		wants(string(b[0])+" blocks "+string(b[1]), 1)
		must(t, st.RemoveBlock(ctx, b[0], b[1]))
	}
	at := t0
	_, err := s.Account().SetSuspended(ctx, guest, &at)
	must(t, err)
	wants("one is suspended", 1)
	_, err = s.Account().SetSuspended(ctx, guest, nil)
	must(t, err)
	first.State = librarydomain.ShareLeft
	must(t, st.SaveSharePerson(ctx, first))
	wants("one left", 1)
}

// The owner's row counts who is invited as their list does: whoever declined
// still waits there, and an address counts once, whether or not it has an account.
func testOriginalInvited(t *testing.T, s Store) {
	withAccounts(t, s)
	id, other := newAgentWork(t, s, "Plan", false).thread, newAgentWork(t, s, "Notes", false).thread
	st := s.Sharing()
	wants := func(when string, now time.Time, n int) {
		t.Helper()
		facts, err := s.Library().LibraryRowFacts(ctx, owner, []string{id, other}, now)
		must(t, err)
		if facts[id].Invited != n || facts[other].Invited != 0 {
			t.Errorf("%s: %d invited and %d to the other, want %d and 0", when, facts[id].Invited, facts[other].Invited, n)
		}
	}
	wants("not shared", t0, 0)
	p := opened(owner, id, guest)
	for _, c := range []struct {
		state string
		want  int
	}{
		{librarydomain.ShareInvited, 1}, {librarydomain.ShareDeclined, 1}, {librarydomain.ShareIn, 0}, {librarydomain.ShareLeft, 0}, {librarydomain.ShareRemoved, 0},
	} {
		p.State = c.state
		must(t, st.PutSharePerson(ctx, p))
		wants(c.state, t0, c.want)
	}
	p.State, p.EndsAt = librarydomain.ShareInvited, t0.Add(time.Minute)
	must(t, st.PutSharePerson(ctx, p))
	wants("until its end", t0, 1)
	wants("at its end", p.EndsAt, 0)

	must(t, st.CreateMailedLink(ctx, mailed("sl_a", id, librarydomain.RoleView)))
	wants("a name and an address", t0, 2)
	third := opened(owner, id, "o_third")
	third.State, third.CameBy, third.LinkID = librarydomain.ShareInvited, sharing.CameByEmail, "sl_a"
	must(t, st.PutSharePerson(ctx, third))
	wants("the address has an account", t0, 2)
	must(t, st.UseMailedLink(ctx, "sl_a", "o_third", t0))
	wants("its link was used", t0, 1)
	must(t, st.CreateMailedLink(ctx, mailed("sl_b", id, librarydomain.RoleView)))
	must(t, st.CloseMailedLink(ctx, "sl_b", t0))
	wants("a link was taken back", t0, 1)
}

// The owner's row counts the copies sent to people that still stand: not a
// public page, one that was taken back, or one an admin took down.
func testCopiesSentToPeople(t *testing.T, s Store) {
	st := s.Sharing()
	wants := func(when string, n int) {
		t.Helper()
		facts, err := s.Library().LibraryRowFacts(ctx, owner, []string{"t_1", "t_2"}, t0)
		must(t, err)
		if facts["t_1"].Sent != n || facts["t_2"].Sent != 0 {
			t.Errorf("%s: %d sent and %d of the other, want %d and 0", when, facts["t_1"].Sent, facts["t_2"].Sent, n)
		}
	}
	send := func(audience string) *sharingdomain.Sent {
		sent := sharingdomain.NewSent(sharingdomain.Original{Owner: owner, ArtifactID: "t_1", Title: "Plan", Version: 1}, audience, false, t0)
		must(t, st.CreateSent(ctx, sent))
		return sent
	}
	wants("nothing sent", 0)
	send(sharingdomain.AudiencePublic)
	wants("a public page", 0)
	first := send(sharingdomain.AudiencePerson)
	wants("one person", 1)
	second := send(sharingdomain.AudienceLink)
	wants("a person and a link", 2)
	must(t, st.RemoveSent(ctx, owner, first.ID, at))
	wants("one was taken back", 1)
	must(t, st.SetSentTakenDown(ctx, owner, second.ID, true))
	wants("the other was taken down", 0)
}

func testOriginalRowKeys(t *testing.T, s Store) {
	const stranger = kernel.OwnerID("o_2")
	mine := newContent(t, s, owner, "Mine")
	theirs := newContent(t, s, stranger, "Theirs")
	mine.version("lighthouse", `{}`)
	theirs.version("lighthouse", `{}`)

	// The two ids and the two owners are present, but their pairing matters.
	for _, swap := range []bool{false, true} {
		own, invited := mine.th.ID, theirs.th.ID
		if swap {
			own, invited = invited, own
		}
		key := library.OriginalKey{Owner: stranger, ID: invited}
		found, err := s.Library().LibraryFound(ctx, owner, []string{own}, []string{"lighthouse"}, key)
		must(t, err)
		facts, err := s.Library().LibraryRowFacts(ctx, owner, []string{own}, t0, key)
		must(t, err)
		if swap {
			if len(found) != 0 || facts[own].Template != "" || facts[invited].Template != "" {
				t.Error("read rows with mismatched owners")
			}
		} else if len(found) != 2 || facts[own].Template != "notes" || facts[invited].Template != "notes" || facts[invited].Level != 0 {
			t.Errorf("mixed page: matches %v, facts %+v", found, facts)
		}
	}
}
