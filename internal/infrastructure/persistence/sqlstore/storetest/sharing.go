package storetest

import (
	"context"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// sharingOf is the sharing context's store.
func sharingOf(t *testing.T, s Store) sharing.Store {
	t.Helper()
	return s.Sharing()
}

var at = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

// Hosts and host keys round-trip, and a key is found by its hash alone.
func testShareHosts(t *testing.T, s Store) {
	ctx, st := context.Background(), sharingOf(t, s)
	h, err := sharingdomain.NewHost("o1", "", "https://cadenza.mutex.solutions", sharingdomain.PrefixHostKey+"abc", at, false)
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
	keptNamesAreShownClean(t, st)
	k, secret, err := sharingdomain.NewHostKey("o1", "Home", at)
	if err != nil {
		t.Fatal(err)
	}
	must(t, st.CreateHostKey(ctx, k))
	must(t, st.TouchHostKey(ctx, k.ID, at.Add(time.Hour)))
	found, err := st.HostKeyByHash(ctx, kernel.HashSecret(secret))
	if err != nil || found.ID != k.ID || !found.LastUsedAt.Equal(at.Add(time.Hour)) {
		t.Fatalf("key by hash: %+v %v", found, err)
	}
	renameHostKey(t, st, k.ID)
	must(t, st.DeleteHostKey(ctx, "o1", k.ID))
	if _, err := st.HostKeyByHash(ctx, kernel.HashSecret(secret)); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a removed key: %v", err)
	}
}

// A key's owner names it; another owner can't.
func renameHostKey(t *testing.T, st sharing.Store, id string) {
	t.Helper()
	must(t, st.RenameHostKey(ctx, "o1", id, "Office"))
	if keys, err := st.ListHostKeys(ctx, "o1"); err != nil || len(keys) != 1 || keys[0].Label != "Office" {
		t.Fatalf("renamed key: %+v %v", keys, err)
	}
	if err := st.RenameHostKey(ctx, "o2", id, "Theirs"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("renaming another owner's key: %v", err)
	}
}

// Sent copies, held copies and recipients round-trip; ListShared skips
// removed copies and filters by sender.
func testCopies(t *testing.T, s Store) {
	ctx, st := context.Background(), sharingOf(t, s)
	content := sharing.CopyContent{Title: "Checkout", Kind: "post", Version: 2, Summary: "hi"}
	c, err := sharing.NewCopy(owner, sharingdomain.AudiencePerson, content, sharing.CopyOrigin{ArtifactID: "t_1", Version: 2}, at)
	if err != nil {
		t.Fatal(err)
	}
	must(t, st.CreateCopy(ctx, c))
	must(t, st.CreateRecipient(ctx, sharingdomain.NewRecipient(c.ID, "bao", sharingdomain.AsRequest, false, at)))
	checkRecipients(t, st, c.ID)
	sent := createDueSent(t, s, c)
	checkSent(t, st, sent, 1)
	rows, err := st.ListShared(ctx, "bao", "", nil, 10)
	if err != nil || len(rows) != 1 || rows[0].Title != "Checkout" || rows[0].State != sharingdomain.ShareRequest {
		t.Fatalf("shared: %+v %v", rows, err)
	}
	if bytes := reflect.TypeOf(rows).Elem().Size(); bytes > 256 {
		t.Errorf("shared list copies %d bytes per item, want at most 256 for a header", bytes)
	}
	if row := rows[0]; row.Version != 2 || row.Kind != "post" {
		t.Error("shared list should load the copy head, not the body and origin")
	}
	if rows, _ := st.ListShared(ctx, "bao", "someone-else", nil, 10); len(rows) != 0 {
		t.Fatalf("filtered by another sender: %+v", rows)
	}
	checkSharedListRefresh(t, st, c, rows)
	checkRemovedByPerson(t, st, c.ID)
	checkDueCursor(t, st, sent)
	if n, err := st.CountSendsSince(ctx, owner, at); err != nil || n.Copies != 1 {
		t.Fatalf("count: %d %v", n.Copies, err)
	}
	if to, err := st.ListSentTo(ctx, owner, "bao"); err != nil || len(to) != 1 {
		t.Fatalf("sent to: %+v %v", to, err)
	}
	removeCopy(t, st, c, sent)
}

// checkSent checks the copies owner sent: the history of the artifact, which
// keeps removed ones, and those still out there.
func checkSent(t *testing.T, st sharing.Store, sent *sharingdomain.Sent, active int) {
	t.Helper()
	ctx := context.Background()
	if all, err := st.ListSent(ctx, owner, sent.ArtifactID); err != nil || len(all) != 1 {
		t.Fatalf("history: %+v %v", all, err)
	}
	for artifact, want := range map[string]int{"": active, sent.ArtifactID: active, "t_other": 0} {
		if got, err := st.ListActiveSent(ctx, owner, artifact); err != nil || len(got) != want {
			t.Fatalf("active copies of %q: %+v %v, want %d", artifact, got, err, want)
		}
	}
}

// checkRecipients checks a copy that reached only Bao, as a request.
func checkRecipients(t *testing.T, st sharing.Store, copyID string) {
	t.Helper()
	ctx := context.Background()
	if to, err := st.ListRecipients(ctx, copyID); err != nil || len(to) != 1 || to[0].Person != "bao" || to[0].State != sharingdomain.ShareRequest {
		t.Fatalf("recipients: %+v %v", to, err)
	}
	if to, err := st.ListRecipients(ctx, "c_missing"); err != nil || len(to) != 0 {
		t.Fatalf("recipients of a missing copy: %+v %v", to, err)
	}
	if to, err := st.ListReached(ctx, owner); err != nil || len(to) != 1 || to[0].CopyID != copyID || to[0].Person != "bao" {
		t.Fatalf("who the account's copies reached: %+v %v", to, err)
	}
	if to, err := st.ListReached(ctx, "bao"); err != nil || len(to) != 0 {
		t.Fatalf("reached by an account that sent nothing: %+v %v", to, err)
	}
}

// checkRemovedByPerson checks that a copy its person removed isn't listed, is
// kept with the state before, and lists again once it is back.
func checkRemovedByPerson(t *testing.T, st sharing.Store, copyID string) {
	t.Helper()
	ctx := context.Background()
	rc, err := st.GetRecipient(ctx, copyID, "bao")
	must(t, err)
	before := *rc
	rc.State, rc.Prev = sharingdomain.ShareRemoved, sharingdomain.ShareAccepted
	must(t, st.UpdateRecipient(ctx, rc))
	if rows, err := st.ListShared(ctx, "bao", "", nil, 10); err != nil || len(rows) != 0 {
		t.Fatalf("a copy its person removed shows: %+v %v", rows, err)
	}
	if got, err := st.GetRecipient(ctx, copyID, "bao"); err != nil || got.State != rc.State || got.Prev != rc.Prev {
		t.Fatalf("removed: %+v %v", got, err)
	}
	must(t, st.UpdateRecipient(ctx, &before))
	if rows, err := st.ListShared(ctx, "bao", "", nil, 10); err != nil || len(rows) != 1 {
		t.Fatalf("back again: %+v %v", rows, err)
	}
}

// createDueSent stores a sent copy whose original is two posts ahead of it.
func createDueSent(t *testing.T, s Store, c *sharing.Copy) *sharingdomain.Sent {
	t.Helper()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "Checkout", t0)
	must(t, s.Library().CreateThread(ctx, th))
	for i := 1; i <= 2; i++ {
		must(t, s.Library().CreatePost(ctx, &library.Post{ID: "p_auto_" + string(rune('0'+i)), Owner: owner, ThreadID: th.ID,
			Seq: i, Title: "v", SessionID: sID, RetryID: "auto" + string(rune('0'+i)), CreatedAt: t0}))
	}
	sent := sharingdomain.NewSent(sharingdomain.Original{Owner: owner, ArtifactID: th.ID, Title: "Checkout", Version: 1},
		sharingdomain.AudiencePerson, true, at)
	sent.CopyID, sent.Recipient = c.ID, "bao"
	must(t, s.Sharing().CreateSent(ctx, sent))
	return sent
}

// removeCopy removes a held copy and what was sent: neither is shared nor
// synced again, and the copy is still found by its slug as removed.
func removeCopy(t *testing.T, st sharing.Store, c *sharing.Copy, sent *sharingdomain.Sent) {
	ctx := context.Background()
	must(t, st.RemoveCopy(ctx, c.ID, at))
	if rows, _ := st.ListShared(ctx, "bao", "", nil, 10); len(rows) != 0 {
		t.Fatalf("a removed copy is still shared: %+v", rows)
	}
	if to, err := st.ListReached(ctx, c.Owner); err != nil || len(to) != 0 {
		t.Fatalf("a removed copy still reaches %+v %v", to, err)
	}
	sent.Remove(at)
	must(t, st.RemoveSent(ctx, sent.Owner, sent.ID, at))
	checkSent(t, st, sent, 0)
	lane := sharing.SyncLane{Owner: sent.Owner, HostID: sent.HostID}
	if auto, err := st.ListAutoSync(ctx, lane, time.Time{}, "", 10); err != nil || len(auto) != 0 {
		t.Fatalf("a removed copy still syncs: %+v %v", auto, err)
	}
	if lanes, err := st.ListSyncLanes(ctx); err != nil || len(lanes) != 0 {
		t.Fatalf("a removed copy still has a lane: %+v %v", lanes, err)
	}
	bySlug, err := st.GetCopyBySlug(ctx, c.Slug)
	if err != nil || !bySlug.Removed() {
		t.Fatalf("by slug: %+v %v", bySlug, err)
	}
}

// Profiles keep handles unique; contacts, blocks and invites round-trip.
func testPeople(t *testing.T, s Store) {
	ctx, st := context.Background(), sharingOf(t, s)
	if p, err := st.GetProfile(ctx, "nobody"); err != nil || p.WhoCanSend != sharingdomain.SendersApprove {
		t.Fatalf("default profile: %+v %v", p, err)
	}
	must(t, st.SaveProfile(ctx, sharingdomain.Profile{Owner: "mai", Handle: "mai", Email: "mai@example.com", WhoCanSend: sharingdomain.SendersApprove}))
	profiles, err := st.Profiles(ctx, []kernel.OwnerID{"mai", "nobody", "mai"})
	must(t, err)
	if own, err := st.GetProfile(ctx, "mai"); err != nil || own.Email != "mai@example.com" {
		t.Fatalf("mai's own profile: %+v %v", own, err)
	}
	if len(profiles) != 2 || profiles["mai"].Handle != "mai" || profiles["mai"].Email != "" || profiles["nobody"] != sharingdomain.DefaultProfile("nobody") {
		t.Fatalf("profiles: %+v", profiles)
	}
	if err := st.SaveProfile(ctx, sharingdomain.Profile{Owner: "bao", Handle: "mai", WhoCanSend: sharingdomain.SendersApprove}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a taken handle: %v", err)
	}
	must(t, st.SaveProfile(ctx, sharingdomain.Profile{Owner: "bao", WhoCanSend: sharingdomain.SendersApprove})) // no handle yet: no clash
	must(t, st.AddContact(ctx, "bao", "mai", at))
	must(t, st.AddContact(ctx, "bao", "mai", at))
	must(t, st.AddBlock(ctx, "bao", "eve", at))
	must(t, st.SaveProfile(ctx, sharingdomain.Profile{Owner: "eve", Email: "eve@example.com", WhoCanSend: sharingdomain.SendersApprove}))
	testPeopleLists(t, st)
	if ok, _ := st.IsBlocked(ctx, "bao", "eve"); !ok {
		t.Fatal("blocked")
	}
	testStanding(t, st)
}

// The lists of contacts and blocked people leave out the emails.
func testPeopleLists(t *testing.T, st sharing.Store) {
	t.Helper()
	contacts, err := st.ListContacts(t.Context(), "bao")
	must(t, err)
	blocked, err := st.ListBlocked(t.Context(), "bao")
	must(t, err)
	if len(contacts) != 1 || contacts[0].Handle != "mai" || len(blocked) != 1 || blocked[0].Owner != "eve" ||
		contacts[0].Email+blocked[0].Email != "" {
		t.Fatalf("contacts %+v blocked %+v", contacts, blocked)
	}
}

// Of the people bao knows, mai is a contact and eve is blocked.
func testStanding(t *testing.T, st sharing.Store) {
	for _, person := range []kernel.OwnerID{"mai", "eve", "unseen"} {
		got, err := st.Standing(context.Background(), "bao", person)
		if want := (sharing.Standing{Contact: person == "mai", Blocked: person == "eve"}); err != nil || got != want {
			t.Errorf("standing of %s: %+v, want %+v: %v", person, got, want, err)
		}
	}
	if got, err := st.Standing(context.Background(), "eve", "bao"); err != nil || got != (sharing.Standing{BlockedBy: true}) {
		t.Errorf("standing of who blocked eve: %+v, %v", got, err)
	}
}

// Share invites round-trip, are counted per sender and close when their
// address stops invites.
func testShareInvites(t *testing.T, s Store) {
	ctx, st := context.Background(), sharingOf(t, s)
	inv, token := sharingdomain.NewInvite("mai", "new@example.com", "c_1", at)
	must(t, st.CreateShareInvite(ctx, inv))
	for email, want := range map[string]bool{"new@example.com": true, "other@example.com": false} {
		if open, err := st.OpenShareInviteTo(ctx, email, at); err != nil || open != want {
			t.Fatalf("an invite to %s: %v %v", email, open, err)
		}
	}
	// Of what waits for an address, an invite for whoever has the link is not listed.
	anyone, _ := sharingdomain.NewInvite("mai", "new@example.com", "c_2", at)
	anyone.EmailOnly = false
	must(t, st.CreateShareInvite(ctx, anyone))
	for _, c := range []struct {
		email string
		now   time.Time
		want  int
	}{{"new@example.com", at, 1}, {"other@example.com", at, 0}, {"new@example.com", inv.ExpiresAt, 0}} {
		got, err := st.ListOpenShareInvitesTo(ctx, c.email, c.now)
		if err != nil || len(got) != c.want || c.want == 1 && *got[0] != *inv {
			t.Fatalf("waiting for %s at %s: %+v %v", c.email, c.now, got, err)
		}
	}
	if open, _ := st.OpenShareInviteTo(ctx, "new@example.com", inv.ExpiresAt); open {
		t.Fatal("an invite that ran out")
	}
	must(t, s.Account().CancelShareInvites(ctx, "new@example.com", at.Add(time.Minute)))
	if open, _ := st.OpenShareInviteTo(ctx, "new@example.com", at.Add(time.Minute)); open {
		t.Fatal("stopping closes the invites to an address")
	}
	if got, err := st.ShareInviteByHash(ctx, kernel.HashSecret(token)); err != nil || got.Email != "new@example.com" {
		t.Fatalf("invite by hash: %+v %v", got, err)
	}
	if n, _ := st.CountShareInvitesSince(ctx, "mai", at); n != 2 {
		t.Fatalf("invites counted: %d", n)
	}
}

// Concurrent claims of one share invite: the conditional update lets exactly
// one win; every other claim is not found. On Postgres the updates really
// run side by side; on SQLite they queue on its one writer.
func testShareInviteClaimRace(t *testing.T, s Store) {
	const claims = 12
	st := sharingOf(t, s)
	content := sharing.CopyContent{Title: "Checkout", Kind: "post", Version: 1}
	c, err := sharing.NewCopy("mai", sharingdomain.AudiencePerson, content, sharing.CopyOrigin{ArtifactID: "t_1", Version: 1}, at)
	must(t, err)
	must(t, st.CreateCopy(ctx, c))
	inv, token := sharingdomain.NewInvite("mai", "race@example.com", c.ID, at)
	must(t, st.CreateShareInvite(ctx, inv))
	hash := kernel.HashSecret(token)

	ready := make(chan struct{}, claims)
	start := make(chan struct{})
	errs := make([]error, claims)
	var wg sync.WaitGroup
	for i := range claims {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := st.ShareInviteByHash(ctx, hash)
			if err != nil {
				errs[i] = err
				ready <- struct{}{}
				return
			}
			ready <- struct{}{}
			<-start
			claimed := at.Add(time.Duration(i) * time.Second)
			got.ClaimedAt = &claimed
			errs[i] = st.UpdateShareInvite(ctx, got)
		}()
	}
	for range claims {
		<-ready
	}
	close(start)
	wg.Wait()

	won := 0
	for i, err := range errs {
		switch {
		case err == nil:
			won++
		case !kernel.Is(err, kernel.KindNotFound):
			t.Fatalf("claim %d: %v", i, err)
		}
	}
	if won != 1 {
		t.Fatalf("%d claims won, want exactly one", won)
	}
	if got, err := st.ShareInviteByHash(ctx, hash); err != nil || got.ClaimedAt == nil {
		t.Fatalf("the invite is claimed: %+v %v", got, err)
	}
}

// A publish request is answered once.
func testPublishRequests(t *testing.T, s Store) {
	ctx, st := context.Background(), sharingOf(t, s)
	r := &sharingdomain.PublishRequest{ID: "pr_1", Owner: "o1", SessionID: "s1", ArtifactID: "t_1", Dest: sharingdomain.DestHost, HostID: "h1",
		Status: sharingdomain.RequestOpen, CreatedAt: at}
	must(t, st.CreatePublishRequest(ctx, r))
	if open, _ := st.ListOpenPublishRequests(ctx, "o1"); len(open) != 1 {
		t.Fatalf("open: %+v", open)
	}
	must(t, r.Decide(sharingdomain.PublishAllow, at))
	must(t, st.UpdatePublishRequest(ctx, r))
	if err := st.UpdatePublishRequest(ctx, r); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("answered twice: %v", err)
	}
	if open, _ := st.ListOpenPublishRequests(ctx, "o1"); len(open) != 0 {
		t.Fatalf("still open: %+v", open)
	}
	// An artifact's requests are listed newest first, answered ones too.
	later := &sharingdomain.PublishRequest{ID: "pr_2", Owner: "o1", SessionID: "s1", ArtifactID: "t_1", Dest: sharingdomain.DestPerson, To: "@bao",
		Status: sharingdomain.RequestOpen, CreatedAt: at.Add(time.Minute)}
	must(t, st.CreatePublishRequest(ctx, later))
	must(t, st.CreatePublishRequest(ctx, &sharingdomain.PublishRequest{ID: "pr_3", Owner: "o1", SessionID: "s1", ArtifactID: "t_2",
		Dest: sharingdomain.DestPerson, To: "@bao", Status: sharingdomain.RequestOpen, CreatedAt: at}))
	of, err := st.ListArtifactPublishRequests(ctx, "o1", "t_1")
	must(t, err)
	if len(of) != 2 || of[0].ID != "pr_2" || of[1].ID != "pr_1" || of[1].Status != sharingdomain.RequestAllowed {
		t.Fatalf("the artifact's requests: %+v", of)
	}
	if other, _ := st.ListArtifactPublishRequests(ctx, "o2", "t_1"); len(other) != 0 {
		t.Fatalf("another owner's requests: %+v", other)
	}
	testPublishVersion(t, st)
	testPublishReasonAndUndo(t, st, later)
}

// testPublishVersion: a request keeps the version it stands for; an open one
// can move to another, an allow keeps the one it claimed and the one that
// went out, and a claimed one is neither moved nor closed.
func testPublishVersion(t *testing.T, st sharing.Repo) {
	ctx := context.Background()
	r := &sharingdomain.PublishRequest{ID: "pr_v", Owner: "o1", SessionID: "s1", ArtifactID: "t_9", Dest: sharingdomain.DestPerson, To: "@chi",
		Sync: true, Version: 3, Status: sharingdomain.RequestOpen, CreatedAt: at}
	must(t, st.CreatePublishRequest(ctx, r))
	want := func(status string, version int) {
		t.Helper()
		got, err := st.GetPublishRequest(ctx, "o1", "pr_v")
		must(t, err)
		if got.Status != status || got.Version != version || !got.Sync {
			t.Fatalf("request is %s for version %d (sync %v), want %s for version %d", got.Status, got.Version, got.Sync, status, version)
		}
	}
	changed := func(what string, want bool) func(bool, error) {
		return func(ok bool, err error) {
			t.Helper()
			if err != nil || ok != want {
				t.Fatalf("%s: %v %v, want %v", what, ok, err, want)
			}
		}
	}
	want(sharingdomain.RequestOpen, 3)
	changed("another owner closes it", false)(st.ExpirePublishRequest(ctx, "o2", "pr_v", at))
	changed("claim for version 5", true)(st.ClaimPublishRequest(ctx, "o1", "pr_v", at, 5))
	want(sharingdomain.RequestPublishing, 5)
	changed("close a claimed request", false)(st.ExpirePublishRequest(ctx, "o1", "pr_v", at))
	r.Status, r.Version, r.DecidedAt = sharingdomain.RequestAllowed, 6, at
	must(t, st.FinishPublishRequest(ctx, r))
	want(sharingdomain.RequestAllowed, 6)

	// An open request closes unanswered and keeps its version.
	r.ID, r.Version, r.Status = "pr_w", 1, sharingdomain.RequestOpen
	must(t, st.CreatePublishRequest(ctx, r))
	changed("close", true)(st.ExpirePublishRequest(ctx, "o1", "pr_w", at))
	got, err := st.GetPublishRequest(ctx, "o1", "pr_w")
	must(t, err)
	if got.Status != sharingdomain.RequestExpired || got.Version != 1 {
		t.Fatalf("closed request: %+v", got)
	}
}

// testPublishReasonAndUndo: a reason is kept and only an open request's
// changes; only a denied request reopens.
func testPublishReasonAndUndo(t *testing.T, st sharing.Repo, r *sharingdomain.PublishRequest) {
	ctx := context.Background()
	want := func(what string, ok bool, err error, wantOK bool, status, reason string) {
		t.Helper()
		must(t, err)
		got, err := st.GetPublishRequest(ctx, r.Owner, r.ID)
		must(t, err)
		if ok != wantOK || got.Status != status || got.Reason != reason {
			t.Fatalf("%s: %v, %+v", what, ok, got)
		}
	}
	ok, err := st.ReopenPublishRequest(ctx, r.Owner, r.ID)
	want("reopen an open one", ok, err, false, sharingdomain.RequestOpen, "")
	ok, err = st.SetPublishRequestReason(ctx, "o2", r.ID, "x")
	want("another owner's reason", ok, err, false, sharingdomain.RequestOpen, "")
	ok, err = st.SetPublishRequestReason(ctx, r.Owner, r.ID, "for finance")
	want("a new reason", ok, err, true, sharingdomain.RequestOpen, "for finance")
	must(t, r.Decide(sharingdomain.PublishDeny, at))
	must(t, st.UpdatePublishRequest(ctx, r))
	ok, err = st.SetPublishRequestReason(ctx, r.Owner, r.ID, "too late")
	want("a reason after the answer", ok, err, false, sharingdomain.RequestDenied, "for finance")
	ok, err = st.ReopenPublishRequest(ctx, "o2", r.ID)
	want("another owner's undo", ok, err, false, sharingdomain.RequestDenied, "for finance")
	ok, err = st.ReopenPublishRequest(ctx, r.Owner, r.ID)
	want("undo a no", ok, err, true, sharingdomain.RequestOpen, "for finance")
	stored := &sharingdomain.PublishRequest{ID: "pr_4", Owner: "o1", SessionID: "s1", ArtifactID: "t_3", Dest: sharingdomain.DestPerson, To: "@bao",
		Reason: "<b>why</b>", Status: sharingdomain.RequestOpen, CreatedAt: at}
	must(t, st.CreatePublishRequest(ctx, stored))
	if got, err := st.GetPublishRequest(ctx, "o1", "pr_4"); err != nil || got.Reason != stored.Reason {
		t.Fatalf("stored reason: %+v %v", got, err)
	}
}

// A list belongs to one recipient. Sorting or filtering it must not change
// the next read. A new title counts even if the clock has not advanced.
func checkSharedListRefresh(t *testing.T, st sharing.Store, c *sharing.Copy, rows []sharing.SharedRow) {
	t.Helper()
	rows[0].Title = "local edit"
	check := func(title string) {
		t.Helper()
		got, err := st.ListShared(ctx, "bao", "", nil, 10)
		must(t, err)
		if len(got) != 1 || got[0].Title != title {
			t.Fatalf("want one shared row named %q", title)
		}
	}
	check(c.Content.Title)
	c.Content.Title = "New title"
	must(t, st.UpdateCopy(ctx, c))
	check(c.Content.Title)
	other, err := st.ListShared(ctx, "someone-else", "", nil, 10)
	must(t, err)
	if len(other) != 0 {
		t.Fatal("another recipient received the saved page")
	}
}
