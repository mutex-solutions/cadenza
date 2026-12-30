package storetest

import (
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// ownerCanvas stores one of the owner's canvases with a version.
func ownerCanvas(t *testing.T, s Store, title string) *library.Thread {
	haveAccount(s, owner)
	t.Helper()
	c, err := library.NewOwnerArtifact(owner, librarydomain.KindCanvas, title, t0)
	must(t, err)
	_, err = c.PublishVersion(title, t0)
	must(t, err)
	must(t, s.Library().CreateThread(ctx, c))
	return c
}

// testOwnerArtifacts: an owner's artifact keeps its kind and Unpublished
// through every read.
func testOwnerArtifacts(t *testing.T, s Store) {
	r := s.Library()
	c := ownerCanvas(t, s, "Copy rules")
	_, err := c.SetPublished(false, t0.Add(time.Minute))
	must(t, err)
	must(t, r.UpdateThread(ctx, c))
	got, err := r.GetThread(ctx, owner, c.ID)
	must(t, err)
	row, err := r.GetThreadRow(ctx, owner, c.ID)
	must(t, err)
	rows, err := r.LibraryPage(ctx, owner, library.PageQuery{Limit: 10})
	must(t, err)
	list, err := r.AgentList(ctx, pv1, 10)
	must(t, err)
	if len(list) != 0 {
		t.Fatalf("the agents' list leaves out what no agent may see: %+v", list)
	}
	for name, th := range map[string]library.Thread{"get": *got, "row": row.Thread, "page": rows[0].Thread} {
		if th.Kind != librarydomain.KindCanvas || !th.Unpublished || th.Author != permissiondomain.AuthorOwner || th.Version() != 1 {
			t.Fatalf("%s: %+v", name, th)
		}
	}
	files, err := r.FileThreads(ctx, pv1, "", "", 100)
	must(t, err)
	if len(files) != 0 {
		t.Fatalf("no files: %+v", files)
	}
}

// testDrafts: drafts round-trip, one per canvas, and the list leaves out
// their content.
func testDrafts(t *testing.T, s Store) {
	r := s.Library()
	f := media.FileRef{SHA256: sha('c'), Size: 5, Type: media.TypeWebP, Name: "chart.webp"}
	fresh, err := library.NewDraft(owner, "", library.DraftContent{Title: "New", Body: "# Hi", Files: []media.FileRef{f}}, t0)
	must(t, err)
	must(t, r.CreateDraft(ctx, fresh))
	of, _ := library.NewDraft(owner, "t_canvas", library.DraftContent{Title: "Changes"}, t0.Add(time.Minute))
	must(t, r.CreateDraft(ctx, of))
	second, _ := library.NewDraft(owner, "t_canvas", library.DraftContent{}, t0)
	if err := r.CreateDraft(ctx, second); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a canvas has one draft: %v", err)
	}
	got, err := r.GetDraft(ctx, owner, fresh.ID)
	must(t, err)
	if got.Body != "# Hi" || len(got.Files) != 1 || got.Files[0] != f || got.ArtifactID != "" {
		t.Fatalf("draft %+v", got)
	}
	_, err = r.ArtifactDraft(ctx, owner, "")
	wantNotFound(t, err)
	must(t, fresh.Update(library.DraftContent{Title: "New title"}, t0.Add(time.Hour)))
	must(t, r.UpdateDraft(ctx, fresh))
	list, err := r.ListDrafts(ctx, owner)
	must(t, err)
	if len(list) != 2 || list[0].ID != fresh.ID || list[0].Title != "New title" || list[0].Body != "" || list[1].ID != of.ID {
		t.Fatalf("newest first, without content: %+v", list)
	}
	byArtifact, err := r.ArtifactDraft(ctx, owner, "t_canvas")
	must(t, err)
	must(t, r.DeleteDraft(ctx, owner, byArtifact.ID))
	_, err = r.GetDraft(ctx, owner, of.ID)
	wantNotFound(t, err)
	if _, err := r.GetDraft(ctx, "o_2", fresh.ID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("another owner's draft: %v", err)
	}
}

// testDeletedArtifacts: a deleted artifact is gone from every read,
// search included, and what removal takes with it goes.
func testDeletedArtifacts(t *testing.T, s Store) {
	r := s.Library()
	c := ownerCanvas(t, s, "Secret plan")
	kept := ownerCanvas(t, s, "Other plan")
	sha := sha('p')
	must(t, r.CreatePost(ctx, &library.Post{ID: "p_del", Owner: owner, ThreadID: c.ID, Seq: 1, RetryID: "owner:p_del", CreatedAt: t0,
		Files: []string{sha}}))
	for _, o := range []kernel.OwnerID{owner, "o_2"} {
		_, err := r.AddStar(ctx, o, c.ID, t0)
		must(t, err)
	}
	_, err := r.AddStar(ctx, owner, kept.ID, t0)
	must(t, err)
	endAccessFixture(t, s, c.ID)

	must(t, r.RemoveArtifact(ctx, c, t0.Add(time.Hour)))
	wantNotFound(t, r.RemoveArtifact(ctx, c, t0.Add(time.Hour)))
	must(t, r.RemoveStars(ctx, c.ID))
	ended, err := r.EndArtifactAccess(ctx, owner, c.ID)
	must(t, err)
	if len(ended) != 2 || ended[0].Kind != eventlogdomain.EventAccessRevoked || ended[1].Kind != eventlogdomain.EventAccessDecided {
		t.Fatalf("one grant removed, one request closed: %+v", ended)
	}
	_, err = r.GetThread(ctx, owner, c.ID)
	wantNotFound(t, err)
	if err.Error() != "artifact not found" {
		t.Fatalf("missing artifact: %v", err)
	}
	_, err = r.GetThreadRow(ctx, owner, c.ID)
	wantNotFound(t, err)
	if threads, _ := r.FileThreads(ctx, pv1, sha, "", 100); len(threads) != 0 {
		t.Fatalf("its files belong to no artifact an agent can read: %+v", threads)
	}
	list, _ := r.AgentList(ctx, pv1, 10)
	all, _ := r.ListThreads(ctx, owner, true, 10)
	for _, f := range []library.Filter{{}, {Archived: true}, {Words: library.SearchWords("plan")}} {
		if got := walk(t, s, f, 5); !slices.Equal(got, []string{kept.ID}) || len(list) != 1 || len(all) != 1 {
			t.Fatalf("%+v: %v %d %d", f, got, len(list), len(all))
		}
		rows, err := r.LibraryCounts(ctx, owner, f)
		must(t, err)
		if c := library.FoldCounts(rows); c.Total != 1 || c.Starred != 1 {
			t.Fatalf("%+v: counts %+v", f, c)
		}
	}
	assertAccessEnded(t, s, c.ID)
}

// endAccessFixture gives the artifact a grant, a rule and an open request.
func endAccessFixture(t *testing.T, s Store, artifactID string) {
	t.Helper()
	p := s.Permission()
	mID, sID := seed(t, s)
	g, err := permissiondomain.NewGrant(permissiondomain.GrantSpec{Owner: owner, ArtifactID: artifactID, Scope: permissiondomain.ScopeMachine, SubjectID: mID,
		Origin: permissiondomain.OriginReply, ReplyID: "r_1"}, t0)
	must(t, err)
	must(t, p.CreateGrant(ctx, g))
	rule, _ := permissiondomain.NewRule(permissiondomain.RuleAllAgents, "")
	must(t, p.SaveArtifactSetting(ctx, owner, permissiondomain.Setting{ArtifactID: artifactID, Rule: rule, UpdatedAt: t0}))
	req, err := permission.NewRequest(permissiondomain.Viewer{Owner: owner, MachineID: mID, SessionID: sID}, artifactID, "", false, t0)
	must(t, err)
	must(t, p.CreateRequest(ctx, req))
	gs, err := p.ListGrants(ctx, owner, artifactID)
	must(t, err)
	if len(gs) != 1 || gs[0].ReplyID != "r_1" || gs[0].Origin != permissiondomain.OriginReply {
		t.Fatalf("a reply grant keeps its reply: %+v", gs)
	}
}

// assertAccessEnded checks the artifact has no grant, rule or open request
// left, and that no owner's star on it remains.
func assertAccessEnded(t *testing.T, s Store, artifactID string) {
	t.Helper()
	p := s.Permission()
	if gs, _ := p.ListGrants(ctx, owner, artifactID); len(gs) != 0 {
		t.Fatalf("grants left: %+v", gs)
	}
	if set, _ := p.GetArtifactSetting(ctx, owner, artifactID); !set.IsDefault() {
		t.Fatalf("rule left: %+v", set)
	}
	if rs, _ := p.ListOpenRequests(ctx, owner, t0); len(rs) != 0 {
		t.Fatalf("requests left: %+v", rs)
	}
	for _, o := range []kernel.OwnerID{owner, "o_2"} {
		if added, err := s.Library().AddStar(ctx, o, artifactID, t0); err != nil || !added {
			t.Fatalf("%s's star was left behind: %v", o, err)
		}
	}
}

// testDeleteReplyGrants: taking back a reply removes only that reply's
// grants and returns them for their revocation events.
func testDeleteReplyGrants(t *testing.T, s Store) {
	p := s.Permission()
	mID, _ := seed(t, s)
	grant := func(reply, artifact string, origin string) *permissiondomain.Grant {
		g, err := permissiondomain.NewGrant(permissiondomain.GrantSpec{Owner: owner, ArtifactID: artifact,
			Scope: permissiondomain.ScopeMachine, SubjectID: mID, Origin: origin, ReplyID: reply}, t0)
		must(t, err)
		must(t, p.CreateGrant(ctx, g))
		return g
	}
	first := grant("r_1", "t_a", permissiondomain.OriginReply)
	other := grant("r_2", "t_b", permissiondomain.OriginReply)
	direct := grant("r_1", "t_c", permissiondomain.OriginDirect)
	removed, err := s.Library().DeleteReplyGrants(ctx, owner, "r_1")
	must(t, err)
	if len(removed) != 1 || removed[0].ID != first.ID || removed[0].ArtifactID != first.ArtifactID {
		t.Fatalf("removed %+v, want only %s", removed, first.ID)
	}
	left, err := p.ListGrants(ctx, owner, "")
	must(t, err)
	if len(left) != 2 {
		t.Fatalf("left %+v", left)
	}
	for _, g := range left {
		if g.ID == first.ID || (g.ID != other.ID && g.ID != direct.ID) {
			t.Fatalf("wrong grant left: %+v", g)
		}
	}
}

// testReplyGrantIndependence: two replies attaching the same artifact to one
// machine share a grant; taking back one reply keeps the grant for the
// other, and taking back the last revokes it.
func testReplyGrantIndependence(t *testing.T, s Store) {
	mID, sID := seed(t, s)
	v := permissiondomain.Viewer{Owner: owner, MachineID: mID, SessionID: sID}
	first, created := replyGrant(t, s, mID, "r_1", "t_shared")
	if !created {
		t.Fatal("the first reply must create the grant")
	}
	second, created := replyGrant(t, s, mID, "r_2", "t_shared")
	if created {
		t.Fatalf("the second reply must reuse the grant: %+v", second)
	}
	if gs := replyGrantRows(t, s, "t_shared"); len(gs) != 1 || gs[0].ID != first.ID {
		t.Fatalf("both replies share one grant: %+v", gs)
	}
	if n := replyPolicyGrants(t, s, v, "t_shared"); n != 1 {
		t.Fatalf("the machine reads through the shared grant: %d grants", n)
	}
	removed, err := s.Library().DeleteReplyGrants(ctx, owner, "r_1")
	must(t, err)
	if len(removed) != 0 {
		t.Fatalf("taking back r_1 removed %+v, want nothing", removed)
	}
	if n := replyPolicyGrants(t, s, v, "t_shared"); n != 1 {
		t.Fatalf("r_2 still needs the grant: %d grants", n)
	}
	removed, err = s.Library().DeleteReplyGrants(ctx, owner, "r_2")
	must(t, err)
	if !slices.Equal(replyGrantIDs(removed), []string{first.ID}) {
		t.Fatalf("taking back r_2 removed %+v, want %s", removed, first.ID)
	}
	if n := replyPolicyGrants(t, s, v, "t_shared"); n != 0 {
		t.Fatalf("both replies taken back, access must go: %d grants", n)
	}
}

// RepliesLeaveTogether takes back the two replies that share one grant at the
// same moment, on an engine that runs transactions side by side: the second
// waits for the first, so the grant goes with the last of them. wait returns
// once a transaction waits for a lock.
func RepliesLeaveTogether(t *testing.T, s Store, wait func()) {
	mID, _ := seed(t, s)
	replyGrant(t, s, mID, "r_1", "t_shared")
	replyGrant(t, s, mID, "r_2", "t_shared")
	takeBack := func(r library.Repo, reply string) error {
		_, err := r.DeleteReplyGrants(ctx, owner, reply)
		return err
	}
	second := make(chan error, 1)
	must(t, s.Library().InTx(ctx, func(r library.Repo) error {
		if err := takeBack(r, "r_1"); err != nil {
			return err
		}
		go func() {
			second <- s.Library().InTx(ctx, func(r library.Repo) error { return takeBack(r, "r_2") })
		}()
		wait()
		return nil
	}))
	must(t, <-second)
	if left := replyGrantRows(t, s, "t_shared"); len(left) != 0 {
		t.Fatalf("both replies are taken back, but their grant stays: %+v", left)
	}
}

// testReplyGrantLeavesDirectGrant: taking back a reply leaves a direct grant
// for the same artifact and machine in place.
func testReplyGrantLeavesDirectGrant(t *testing.T, s Store) {
	p := s.Permission()
	mID, _ := seed(t, s)
	direct := newGrant(t, "t_direct", permissiondomain.ScopeMachine, mID)
	must(t, p.CreateGrant(ctx, direct))
	third, created := replyGrant(t, s, mID, "r_3", "t_direct")
	if created {
		t.Fatalf("a reply must not create a second grant beside a direct one: %+v", third)
	}
	removed, err := s.Library().DeleteReplyGrants(ctx, owner, "r_3")
	must(t, err)
	if len(removed) != 0 {
		t.Fatalf("taking back r_3 removed %+v", removed)
	}
	if gs := replyGrantRows(t, s, "t_direct"); len(gs) != 1 || gs[0].ID != direct.ID {
		t.Fatalf("the direct grant stays: %+v", gs)
	}
}

func replyGrant(t *testing.T, s Store, machineID, reply, artifact string) (*permissiondomain.Grant, bool) {
	t.Helper()
	g, err := permissiondomain.NewGrant(permissiondomain.GrantSpec{Owner: owner, ArtifactID: artifact,
		Scope: permissiondomain.ScopeMachine, SubjectID: machineID, Origin: permissiondomain.OriginReply, ReplyID: reply}, t0)
	must(t, err)
	created, err := s.Library().GrantForReply(ctx, g)
	must(t, err)
	return g, created
}

func replyGrantRows(t *testing.T, s Store, artifact string) []permissiondomain.Grant {
	t.Helper()
	gs, err := s.Permission().ListGrants(ctx, owner, artifact)
	must(t, err)
	return gs
}

func replyPolicyGrants(t *testing.T, s Store, v permissiondomain.Viewer, artifact string) int {
	t.Helper()
	d, err := s.Permission().PolicyFor(ctx, v, artifact)
	must(t, err)
	return len(d.Grants)
}

func replyGrantIDs(grants []permissiondomain.Grant) []string {
	ids := make([]string, 0, len(grants))
	for _, g := range grants {
		ids = append(ids, g.ID)
	}
	return ids
}

// testReplyArtifacts: a reply keeps the artifacts it attached.
func testReplyArtifacts(t *testing.T, s Store) {
	r := s.Library()
	_, sID := seed(t, s)
	rep := &library.Reply{ID: "r_art", Owner: owner, ThreadID: "t_1", SessionID: sID, Kind: librarydomain.ReplyNote, Text: "see",
		Artifacts: []string{"t_a", "t_b"}, Seq: 1, CreatedAt: t0}
	must(t, r.CreateReply(ctx, rep))
	got, err := r.GetReply(ctx, owner, rep.ID)
	must(t, err)
	if !slices.Equal(got.Artifacts, rep.Artifacts) {
		t.Fatalf("artifacts %v", got.Artifacts)
	}
	plain := &library.Reply{ID: "r_plain", Owner: owner, ThreadID: "t_1", SessionID: sID, Kind: librarydomain.ReplyNote, Seq: 2, CreatedAt: t0}
	must(t, r.CreateReply(ctx, plain))
	if got, _ := r.GetReply(ctx, owner, plain.ID); got.Artifacts != nil {
		t.Fatalf("none attached: %v", got.Artifacts)
	}
}
