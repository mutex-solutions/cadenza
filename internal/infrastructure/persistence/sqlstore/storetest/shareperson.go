package storetest

// What the owner and an admin change later on an artifact opened to people.

import (
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// takeDown takes an owner's artifact down, down already or not.
func takeDown(t *testing.T, s Store, of kernel.OwnerID, id string) {
	t.Helper()
	_, err := s.Sharing().TakeDownArtifact(ctx, of, id, t0)
	must(t, err)
}

// A mailed link takes another role and closes; neither touches another link.
func testMailedLinkChanges(t *testing.T, s Store) {
	withAccounts(t, s)
	id, st := newAgentWork(t, s, "Plan", false).thread, s.Sharing()
	for _, l := range []string{"sl_a", "sl_b"} {
		must(t, st.CreateMailedLink(ctx, mailed(l, id, librarydomain.RoleView)))
	}
	must(t, st.SetMailedLinkRole(ctx, "sl_a", librarydomain.RoleEdit))
	if edit, err := st.OthersCanEdit(ctx, owner, id, t0); err != nil || !edit {
		t.Errorf("an address may edit: %v %v", edit, err)
	}
	must(t, st.CloseMailedLink(ctx, "sl_a", t0))
	links, err := st.ListMailedLinks(ctx, owner, id)
	must(t, err)
	if len(links) != 1 || links[0].ID != "sl_b" || links[0].Role != librarydomain.RoleView {
		t.Errorf("left: %+v", links)
	}
	if l, err := st.GetMailedLink(ctx, "sl_a"); err != nil || !l.Closed || l.Role != librarydomain.RoleEdit {
		t.Errorf("closed: %+v %v", l, err)
	}
	if edit, err := st.OthersCanEdit(ctx, owner, id, t0); err != nil || edit {
		t.Errorf("nobody may edit any more: %v %v", edit, err)
	}
}

// When somebody said no is kept over a removal; when they came in is not.
func testRemovedKeepsANo(t *testing.T, s Store) {
	withAccounts(t, s)
	id, st := newAgentWork(t, s, "Plan", false).thread, s.Sharing()
	for state, want := range map[string]time.Time{librarydomain.ShareIn: {}, librarydomain.ShareDeclined: t0} {
		p := opened(owner, id, guest)
		p.State, p.AcceptedAt = state, t0
		must(t, st.PutSharePerson(ctx, p))
		must(t, st.SetShareState(ctx, p, librarydomain.ShareRemoved))
		if got, err := st.GetSharePerson(ctx, id, guest); err != nil || !got.AcceptedAt.Equal(want) || got.State != librarydomain.ShareRemoved {
			t.Errorf("removed from %s: %+v %v", state, got, err)
		}
		must(t, st.PutSharePerson(ctx, p))
		must(t, s.Library().EndSharing(ctx, owner, id, t0))
		if got, err := st.GetSharePerson(ctx, id, guest); err != nil || !got.AcceptedAt.Equal(want) || got.State != librarydomain.ShareRemoved {
			t.Errorf("deleted with %s: %+v %v", state, got, err)
		}
	}
}

// Somebody else's artifact, and one that never was, can't be taken down; a
// deleted one can, and stays down when it is back.
func testArtifactDown(t *testing.T, s Store) {
	withAccounts(t, s)
	id, st, lib := newAgentWork(t, s, "Plan", false).thread, s.Sharing(), libraryOver(s.Library())
	for of, artifact := range map[kernel.OwnerID]string{guest: id, owner: "t_none"} {
		if down, err := st.TakeDownArtifact(ctx, of, artifact, t0); err != nil || down {
			t.Errorf("taking %s of %s down: %v %v", artifact, of, down, err)
		}
		_, err := st.ArtifactDown(ctx, of, artifact)
		wantMissing(t, "whether it is down", err)
	}
	must(t, st.SaveSharePerson(ctx, opened(owner, id, guest)))
	if people, err := st.ListSharedByOwner(ctx, owner); err != nil || len(people) != 1 || people[0].Person != guest {
		t.Errorf("who is in: %+v %v", people, err)
	}
	must(t, lib.Delete(ctx, owner, id))
	if people, err := st.ListSharedByOwner(ctx, owner); err != nil || len(people) != 0 {
		t.Errorf("after the delete: %+v %v", people, err)
	}
	for i, first := range []bool{true, false} {
		if down, err := st.TakeDownArtifact(ctx, owner, id, t0); err != nil || down != first {
			t.Errorf("a deleted one, time %d: %v %v", i+1, down, err)
		}
	}
	must(t, lib.Restore(ctx, owner, id))
	if down, err := st.ArtifactDown(ctx, owner, id); err != nil || !down {
		t.Errorf("back, and open again: %v %v", down, err)
	}
}

// Of an artifact's copies only its public page and its copy by link close, and
// only those this server has for its owner.
func testHeldPagesClosed(t *testing.T, s Store) {
	withAccounts(t, s)
	st := s.Sharing()
	const public, link, person = sharingdomain.AudiencePublic, sharingdomain.AudienceLink, sharingdomain.AudiencePerson
	for _, c := range []struct {
		id, artifact, audience string
		holder                 kernel.OwnerID
	}{
		{"c_page", "t_1", public, owner}, {"c_link", "t_1", link, owner}, {"c_person", "t_1", person, owner},
		{"c_other", "t_2", public, owner}, {"c_held", "t_1", public, guest},
	} {
		must(t, st.CreateSent(ctx, &sharingdomain.Sent{ID: "sc_" + c.id, Owner: owner, ArtifactID: c.artifact, Audience: c.audience,
			RemoteID: c.id, CreatedAt: t0, UpdatedAt: t0}))
		must(t, st.CreateCopy(ctx, &sharing.Copy{ID: c.id, Slug: "slug-" + c.id, Owner: c.holder, Audience: c.audience, CreatedAt: t0, UpdatedAt: t0}))
	}
	for i, want := range [][]string{{"c_link", "c_page"}, {}} {
		closed, err := st.CloseHeldPages(ctx, owner, "t_1", t0)
		must(t, err)
		slices.Sort(closed)
		if !slices.Equal(closed, want) {
			t.Errorf("time %d closed %v, want %v", i+1, closed, want)
		}
	}
	for id, open := range map[string]bool{"c_page": false, "c_link": false, "c_person": true, "c_other": true, "c_held": true} {
		c, err := st.GetCopy(ctx, id)
		if is := err == nil && c.RemovedAt == nil; is != open {
			t.Errorf("%s is open: %v (%v), want %v", id, is, err, open)
		}
	}
}
