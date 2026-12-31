package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A host with another key takes the place of the one before: its copies,
// removed ones too, and the answered requests name it from then on. What still
// waits, a no that Undo could reopen, and what another account or host has,
// stays as it is.
func testReplacedShareHost(t *testing.T, s Store) {
	st := sharingOf(t, s)
	h, err := sharingdomain.NewHost(owner, "Team", "https://team.example.com", sharingdomain.PrefixHostKey+"one", at, false)
	must(t, err)
	must(t, st.CreateShareHost(ctx, h))
	old := h.ID
	sent := func(who kernel.OwnerID, host string) string {
		c := sharingdomain.NewSent(sharingdomain.Original{Owner: who, ArtifactID: "t_1", Title: "Plan", Version: 1}, sharingdomain.AudiencePublic, false, at)
		c.HostID, c.RemoteID = host, kernel.NewID("c")
		must(t, st.CreateSent(ctx, c))
		return c.ID
	}
	there, removed, elsewhere, theirs := sent(owner, old), sent(owner, old), sent(owner, "h_other"), sent(neighbour, old)
	must(t, st.RemoveSent(ctx, owner, removed, at))
	for _, status := range []string{sharingdomain.RequestOpen, sharingdomain.RequestPublishing, sharingdomain.RequestDenied, sharingdomain.RequestAllowed} {
		must(t, st.CreatePublishRequest(ctx, &sharingdomain.PublishRequest{ID: "pr_" + status, Owner: owner, SessionID: "s1", ArtifactID: "t_1",
			Dest: sharingdomain.DestHost, HostID: old, Status: status, CreatedAt: at}))
	}
	testRefusedOnHost(t, st, old)

	key := sharingdomain.PrefixHostKey + "two"
	must(t, h.Apply(sharingdomain.HostChange{Name: new("Club"), Key: &key}))
	must(t, st.ReplaceShareHost(ctx, old, h))

	_, err = st.GetShareHost(ctx, owner, old)
	wantNotFound(t, err)
	if got, err := st.GetShareHost(ctx, owner, h.ID); err != nil || got.Key != key || got.Name != "Club" || got.URL != h.URL || !got.CreatedAt.Equal(at.Truncate(time.Millisecond)) {
		t.Errorf("the host is %+v, %v", got, err)
	}
	for _, want := range []struct {
		who      kernel.OwnerID
		id, host string
	}{{owner, there, h.ID}, {owner, removed, h.ID}, {owner, elsewhere, "h_other"}, {neighbour, theirs, old}} {
		if c, err := st.GetSent(ctx, want.who, want.id); err != nil || c.HostID != want.host {
			t.Errorf("a copy is on %+v, %v; want %s", c, err, want.host)
		}
	}
	for status, want := range map[string]string{sharingdomain.RequestOpen: old, sharingdomain.RequestPublishing: old,
		sharingdomain.RequestDenied: old, "carried": h.ID, sharingdomain.RequestAllowed: h.ID} {
		if r, err := st.GetPublishRequest(ctx, owner, "pr_"+status); err != nil || r.HostID != want {
			t.Errorf("the %s request names %+v, %v; want %s", status, r, err, want)
		}
	}
}

// testRefusedOnHost adds a no that no session asked for to the one on host,
// and finds both, the newest first.
func testRefusedOnHost(t *testing.T, st sharing.Store, host string) {
	t.Helper()
	later := at.Add(time.Minute)
	must(t, st.CreatePublishRequest(ctx, &sharingdomain.PublishRequest{ID: "pr_carried", Owner: owner, ArtifactID: "t_1",
		Dest: sharingdomain.DestHost, HostID: host, Status: sharingdomain.RequestDenied, CreatedAt: at, DecidedAt: later}))
	refused, err := st.ListRefusedOnHost(ctx, owner, host)
	must(t, err)
	if len(refused) != 2 || refused[0].ID != "pr_carried" || !refused[0].DecidedAt.Equal(later.Truncate(time.Millisecond)) || refused[1].ID != "pr_denied" || !refused[1].DecidedAt.IsZero() {
		t.Errorf("refused on the host: %+v", refused)
	}
	if none, err := st.ListRefusedOnHost(ctx, neighbour, host); err != nil || len(none) != 0 {
		t.Errorf("another account's: %+v, %v", none, err)
	}
}
