package storetest

import (
	"context"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/sharing"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// sharingOf is the sharing store of engines that have one.
func sharingOf(t *testing.T, s Store) sharing.Store {
	t.Helper()
	ss, ok := s.(interface{ Sharing() sharing.Store })
	if !ok {
		t.Fatal("the store has no sharing store")
	}
	return ss.Sharing()
}

var at = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

// Hosts and host keys round-trip, and a key is found by its hash alone.
func testShareHosts(t *testing.T, s Store) {
	ctx, st := context.Background(), sharingOf(t, s)
	h, err := sharing.NewHost("o1", spec.ShareHostInput{URL: "https://cadenza.mutex.solutions", Key: sharing.PrefixHostKey + "abc"}, at)
	if err != nil {
		t.Fatal(err)
	}
	must(t, st.CreateShareHost(ctx, h))
	h.AgentsMayPublish = false
	must(t, st.UpdateShareHost(ctx, h))
	got, err := st.GetShareHost(ctx, "o1", h.ID)
	if err != nil || got.Name != "Mutex" || got.AgentsMayPublish || !got.Publishes || got.Key != h.Key {
		t.Fatalf("host: %+v %v", got, err)
	}
	if _, err := st.GetShareHost(ctx, "o2", h.ID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("another owner's host: %v", err)
	}
	k, secret, err := sharing.NewHostKey("o1", "Home", at)
	if err != nil {
		t.Fatal(err)
	}
	must(t, st.CreateHostKey(ctx, k))
	must(t, st.TouchHostKey(ctx, k.ID, at.Add(time.Hour)))
	found, err := st.HostKeyByHash(ctx, kernel.HashSecret(secret))
	if err != nil || found.ID != k.ID || !found.LastUsedAt.Equal(at.Add(time.Hour)) {
		t.Fatalf("key by hash: %+v %v", found, err)
	}
	must(t, st.DeleteHostKey(ctx, "o1", k.ID))
	if _, err := st.HostKeyByHash(ctx, kernel.HashSecret(secret)); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a removed key: %v", err)
	}
}

// Sent copies, held copies and recipients round-trip; ListShared skips
// removed copies and filters by sender.
func testCopies(t *testing.T, s Store) {
	ctx, st := context.Background(), sharingOf(t, s)
	content := spec.CopyContent{Title: "Checkout", Kind: "post", Version: 2, Summary: "hi"}
	c, err := sharing.NewCopy("mai", spec.AudiencePerson, content, spec.CopyOrigin{ArtifactID: "t_1", Version: 2}, at)
	if err != nil {
		t.Fatal(err)
	}
	must(t, st.CreateCopy(ctx, c))
	must(t, st.CreateRecipient(ctx, sharing.NewRecipient(c.ID, "bao", sharing.AsRequest, false, at)))
	sent := sharing.NewSent("mai", "t_1", "Checkout", spec.AudiencePerson, 2, true, at)
	sent.CopyID, sent.Recipient = c.ID, "bao"
	must(t, st.CreateSent(ctx, sent))

	rows, err := st.ListShared(ctx, "bao", "")
	if err != nil || len(rows) != 1 || rows[0].Copy.Content.Title != "Checkout" || rows[0].Recipient.State != spec.ShareRequest {
		t.Fatalf("shared: %+v %v", rows, err)
	}
	if rows, _ := st.ListShared(ctx, "bao", "someone-else"); len(rows) != 0 {
		t.Fatalf("filtered by another sender: %+v", rows)
	}
	auto, err := st.ListAutoSync(ctx, 10)
	if err != nil || len(auto) != 1 || auto[0].ID != sent.ID {
		t.Fatalf("auto sync: %+v %v", auto, err)
	}
	if n, err := st.CountPersonCopiesSince(ctx, "mai", at); err != nil || n != 1 {
		t.Fatalf("count: %d %v", n, err)
	}
	if to, err := st.ListSentTo(ctx, "mai", "bao"); err != nil || len(to) != 1 {
		t.Fatalf("sent to: %+v %v", to, err)
	}

	c.Remove(at)
	must(t, st.UpdateCopy(ctx, c))
	if rows, _ := st.ListShared(ctx, "bao", ""); len(rows) != 0 {
		t.Fatalf("a removed copy is still shared: %+v", rows)
	}
	sent.Remove(at)
	must(t, st.UpdateSent(ctx, sent))
	if auto, _ := st.ListAutoSync(ctx, 10); len(auto) != 0 {
		t.Fatalf("a removed copy still syncs: %+v", auto)
	}
	bySlug, err := st.GetCopyBySlug(ctx, c.Slug)
	if err != nil || !bySlug.Removed() {
		t.Fatalf("by slug: %+v %v", bySlug, err)
	}
}

// Profiles keep handles unique; contacts, blocks and invites round-trip.
func testPeople(t *testing.T, s Store) {
	ctx, st := context.Background(), sharingOf(t, s)
	if p, err := st.GetProfile(ctx, "nobody"); err != nil || p.WhoCanSend != spec.SendersApprove {
		t.Fatalf("default profile: %+v %v", p, err)
	}
	must(t, st.SaveProfile(ctx, sharing.Profile{Owner: "mai", Handle: "mai", Email: "mai@example.com", WhoCanSend: spec.SendersApprove}))
	if err := st.SaveProfile(ctx, sharing.Profile{Owner: "bao", Handle: "mai", WhoCanSend: spec.SendersApprove}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a taken handle: %v", err)
	}
	must(t, st.SaveProfile(ctx, sharing.Profile{Owner: "bao", WhoCanSend: spec.SendersApprove})) // no handle yet: no clash
	if p, err := st.ProfileByEmail(ctx, "mai@example.com"); err != nil || p.Owner != "mai" {
		t.Fatalf("by email: %+v %v", p, err)
	}
	must(t, st.AddContact(ctx, "bao", "mai", at))
	must(t, st.AddContact(ctx, "bao", "mai", at))
	must(t, st.AddBlock(ctx, "bao", "eve", at))
	contacts, _ := st.ListContacts(ctx, "bao")
	blocked, _ := st.ListBlocked(ctx, "bao")
	if len(contacts) != 1 || contacts[0].Handle != "mai" || len(blocked) != 1 || blocked[0].Owner != "eve" {
		t.Fatalf("contacts %+v blocked %+v", contacts, blocked)
	}
	if ok, _ := st.IsBlocked(ctx, "bao", "eve"); !ok {
		t.Fatal("blocked")
	}

	inv, token := sharing.NewInvite("mai", "new@example.com", "c_1", at)
	must(t, st.CreateInvite(ctx, inv))
	if open, _ := st.OpenInviteFor(ctx, "c_1", at); !open {
		t.Fatal("the invite is open")
	}
	must(t, st.StopInvites(ctx, "new@example.com", at.Add(time.Minute)))
	if open, _ := st.OpenInviteFor(ctx, "c_1", at.Add(time.Minute)); open {
		t.Fatal("stopping closes open invites")
	}
	if stopped, _ := st.InvitesStopped(ctx, "new@example.com"); !stopped {
		t.Fatal("stopped")
	}
	if got, err := st.InviteByHash(ctx, kernel.HashSecret(token)); err != nil || got.Email != "new@example.com" {
		t.Fatalf("invite by hash: %+v %v", got, err)
	}
	if n, _ := st.CountInvitesSince(ctx, "mai", at); n != 1 {
		t.Fatalf("invites counted: %d", n)
	}
}

// A publish request is answered once.
func testPublishRequests(t *testing.T, s Store) {
	ctx, st := context.Background(), sharingOf(t, s)
	r := &sharing.PublishRequest{ID: "pr_1", Owner: "o1", SessionID: "s1", ArtifactID: "t_1", Dest: spec.DestHost, HostID: "h1",
		Status: sharing.RequestOpen, CreatedAt: at}
	must(t, st.CreatePublishRequest(ctx, r))
	if open, _ := st.ListOpenPublishRequests(ctx, "o1"); len(open) != 1 {
		t.Fatalf("open: %+v", open)
	}
	must(t, r.Decide(spec.PublishAllow, at))
	must(t, st.UpdatePublishRequest(ctx, r))
	if err := st.UpdatePublishRequest(ctx, r); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("answered twice: %v", err)
	}
	if open, _ := st.ListOpenPublishRequests(ctx, "o1"); len(open) != 0 {
		t.Fatalf("still open: %+v", open)
	}
}
