package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
)

// testPauseSync: a pause reaches every copy of the one artifact that is not
// removed, no agent ends it, and the owner's choice does.
func testPauseSync(t *testing.T, s Store) {
	st := sharingOf(t, s)
	for id, artifact := range map[string]string{"sc_page": "t_1", "sc_gone": "t_1", "sc_else": "t_2"} {
		x := sharingdomain.NewSent(sharingdomain.Original{Owner: owner, ArtifactID: artifact, Title: "T", Version: 1}, sharingdomain.AudiencePublic, true, t0)
		x.ID, x.SentBy = id, "Codex"
		must(t, st.CreateSent(ctx, x))
	}
	must(t, st.RemoveSent(ctx, owner, "sc_gone", t0))
	wants := func(when, id string, paused bool) {
		t.Helper()
		got, err := st.GetSent(ctx, owner, id)
		must(t, err)
		if got.SyncPaused != paused || (got.Sync == sharingdomain.SyncAuto) == paused {
			t.Errorf("%s: %s has sync %q, paused %v", when, id, got.Sync, got.SyncPaused)
		}
	}
	must(t, st.PauseSync(ctx, "o_else", "t_1"))
	wants("another owner's", "sc_page", false)
	must(t, st.PauseSync(ctx, owner, "t_1"))
	wants("paused", "sc_page", true)
	wants("removed before", "sc_gone", false)
	wants("another artifact's", "sc_else", false)
	if ok, err := st.SyncAgentLink(ctx, owner, "sc_page", t0); err != nil || ok {
		t.Errorf("an agent ends the pause: %v %v", ok, err)
	}
	must(t, st.SetSentSync(ctx, owner, "sc_page", sharingdomain.SyncAuto, t0))
	wants("the owner's choice", "sc_page", false)

	born := waitingSent(t, s)
	born.RemoteID = "c_there"
	born.PauseSync()
	must(t, st.FinishSent(ctx, born))
	wants("finished as paused", born.ID, true)
	made := *born
	made.ID = "sc_born"
	must(t, st.CreateSent(ctx, &made))
	wants("made as paused", made.ID, true)
}

// testOthersCanEdit: who counts as able to edit an artifact.
func testOthersCanEdit(t *testing.T, s Store) {
	withAccounts(t, s)
	id := newAgentWork(t, s, "Plan", false).thread
	st := s.Sharing()
	wants := func(when string, want bool) {
		t.Helper()
		if got, err := st.OthersCanEdit(ctx, owner, id, t0); err != nil || got != want {
			t.Errorf("%s: %v %v, want %v", when, got, err, want)
		}
	}
	wants("nobody", false)
	p := opened(owner, id, guest)
	put := func(role, state string, ends time.Time) {
		t.Helper()
		p.Role, p.State, p.EndsAt = role, state, ends
		must(t, st.SaveSharePerson(ctx, p))
	}
	put(librarydomain.RoleView, librarydomain.ShareIn, time.Time{})
	wants("who can view", false)
	put(librarydomain.RoleEdit, librarydomain.ShareIn, t0.Add(-time.Hour))
	wants("in, whose invitation ended after they accepted", true)
	for _, state := range []string{librarydomain.ShareInvited, librarydomain.ShareDeclined} {
		put(librarydomain.RoleEdit, state, time.Time{})
		wants(state+" for good", true)
		put(librarydomain.RoleEdit, state, t0.Add(time.Millisecond))
		wants(state, true)
		put(librarydomain.RoleEdit, state, t0)
		wants(state+", over", false)
	}
	for _, state := range []string{librarydomain.ShareRemoved, librarydomain.ShareLeft} {
		put(librarydomain.RoleEdit, state, time.Time{})
		wants(state, false)
	}
	put(librarydomain.RoleEdit, librarydomain.ShareIn, time.Time{})
	if got, err := st.OthersCanEdit(ctx, "o_third", id, t0); err != nil || got {
		t.Errorf("asked for another owner: %v %v", got, err)
	}
}
