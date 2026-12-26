package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// viewers for the permission tests: two sessions on one machine.
var (
	pv1 = permissiondomain.Viewer{Owner: owner, MachineID: "m_vm0", SessionID: "s_1"}
	pv2 = permissiondomain.Viewer{Owner: owner, MachineID: "m_vm0", SessionID: "s_2"}
)

func permissionTests() map[string]func(*testing.T, Store) {
	return map[string]func(*testing.T, Store){
		"Levels":           testLevelsAndSettings,
		"MachineGrants":    testMachineGrants,
		"Grants":           testGrants,
		"PolicyFor":        testPolicyFor,
		"ReaderCounts":     testReaderCounts,
		"Requests":         testRequests,
		"RequestDecisions": testRequestDecisions,
		"RequestDenials":   testRequestDenials,
		"Mutes":            testMutes,
	}
}

func testLevelsAndSettings(t *testing.T, s Store) {
	r := s.Permission()
	if l, err := r.GetLevel(ctx, owner); err != nil || l != permissiondomain.DefaultLevel {
		t.Fatalf("unset level = %d, %v", l, err)
	}
	must(t, r.SetLevel(ctx, owner, permissiondomain.LevelOwnWork, t0))
	must(t, r.SetLevel(ctx, owner, permissiondomain.LevelEverything, t0))
	if l, _ := r.GetLevel(ctx, owner); l != permissiondomain.LevelEverything {
		t.Fatalf("level = %d", l)
	}
	for who, want := range map[kernel.OwnerID]int{owner: permissiondomain.LevelEverything, "o_2": int(permissiondomain.DefaultLevel)} {
		ids := []string{"t_1", "t_2"}
		facts, err := s.Library().LibraryRowFacts(ctx, who, ids, t0)
		must(t, err)
		for _, id := range ids {
			if got := facts[id].Level; got != want {
				t.Errorf("%s row %s: level %d, want %d", who, id, got, want)
			}
		}
	}
	if set, err := r.GetArtifactSetting(ctx, owner, "t_1"); err != nil || !set.IsDefault() || set.ArtifactID != "t_1" {
		t.Fatalf("unset setting = %+v, %v", set, err)
	}
	rule, _ := permissiondomain.NewRule(permissiondomain.RuleMachine, "m_mac")
	must(t, r.SaveArtifactSetting(ctx, owner, permissiondomain.Setting{ArtifactID: "t_1", Rule: rule, Hidden: true, UpdatedAt: t0}))
	set, err := r.GetArtifactSetting(ctx, owner, "t_1")
	must(t, err)
	if set.Rule.Kind() != permissiondomain.RuleMachine || set.Rule.MachineID() != "m_mac" || !set.Hidden {
		t.Fatalf("setting round trip: %+v", set)
	}
	if other, _ := r.GetArtifactSetting(ctx, "o_2", "t_1"); !other.IsDefault() {
		t.Fatal("settings are per owner")
	}
	must(t, r.SaveArtifactSetting(ctx, owner, permissiondomain.Setting{ArtifactID: "t_1"}))
	if set, _ := r.GetArtifactSetting(ctx, owner, "t_1"); !set.IsDefault() {
		t.Fatal("saving the default must reset the setting")
	}
}

func testGrants(t *testing.T, s Store) {
	r := s.Permission()
	g := newGrant(t, "t_1", permissiondomain.ScopeSession, pv1.SessionID)
	must(t, r.CreateGrant(ctx, g))
	if err := r.CreateGrant(ctx, newGrant(t, "t_1", permissiondomain.ScopeSession, pv1.SessionID)); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("the same grant twice: %v", err)
	}
	must(t, r.CreateGrant(ctx, newGrant(t, "t_2", permissiondomain.ScopeMachine, pv1.MachineID)))
	got, err := r.GetGrant(ctx, owner, g.ID)
	must(t, err)
	if got.ArtifactID != "t_1" || got.Scope != permissiondomain.ScopeSession || got.SubjectID != "s_1" || !got.CreatedAt.Equal(t0) {
		t.Fatalf("grant round trip: %+v", got)
	}
	_, err = r.GetGrant(ctx, "o_2", g.ID)
	wantNotFound(t, err)
	all, _ := r.ListGrants(ctx, owner, "")
	one, _ := r.ListGrants(ctx, owner, "t_2")
	if len(all) != 2 || len(one) != 1 || one[0].Scope != permissiondomain.ScopeMachine {
		t.Fatalf("lists: all %d, t_2 %d", len(all), len(one))
	}
	must(t, r.DeleteGrant(ctx, owner, g.ID))
	_, err = r.GetGrant(ctx, owner, g.ID)
	wantNotFound(t, err)
}

// PolicyFor loads, in one query, exactly what decides one session's reads.
func testPolicyFor(t *testing.T, s Store) {
	r := s.Permission()
	must(t, r.SetLevel(ctx, owner, permissiondomain.LevelOwnWork, t0))
	must(t, r.SaveArtifactSetting(ctx, owner, permissiondomain.Setting{ArtifactID: "t_1", Hidden: true, UpdatedAt: t0}))
	must(t, r.SaveArtifactSetting(ctx, owner, permissiondomain.Setting{ArtifactID: "t_2", Hidden: true, UpdatedAt: t0}))
	must(t, r.CreateGrant(ctx, newGrant(t, "t_1", permissiondomain.ScopeSession, pv1.SessionID)))
	must(t, r.CreateGrant(ctx, newGrant(t, "t_2", permissiondomain.ScopeMachine, pv1.MachineID)))
	must(t, r.CreateGrant(ctx, newGrant(t, "t_3", permissiondomain.ScopeSession, "s_other")))
	d, err := r.PolicyFor(ctx, pv1, "")
	must(t, err)
	if d.Level != permissiondomain.LevelOwnWork || len(d.Settings) != 2 || len(d.Grants) != 2 {
		t.Fatalf("all: level %d, %d settings, %d grants", d.Level, len(d.Settings), len(d.Grants))
	}
	checkSinglePolicies(t, r, d)
	d, _ = r.PolicyFor(ctx, pv2, "t_1")
	if len(d.Settings) != 1 || !d.Settings[0].Hidden || len(d.Grants) != 0 {
		t.Fatalf("s_2 on t_1: %+v %+v", d.Settings, d.Grants)
	}
	d, _ = r.PolicyFor(ctx, pv2, "t_2")
	if len(d.Grants) != 1 || d.Grants[0].Scope != permissiondomain.ScopeMachine || d.Grants[0].Owner != owner {
		t.Fatalf("s_2 shares vm0's machine grant on t_2: %+v", d.Grants)
	}
	d, _ = r.PolicyFor(ctx, permissiondomain.Viewer{Owner: "o_2", MachineID: "m_vm0", SessionID: "s_1"}, "")
	if d.Level != permissiondomain.DefaultLevel || len(d.Settings) != 0 || len(d.Grants) != 0 {
		t.Fatal("another owner sees nothing of these")
	}
}

func checkSinglePolicies(t *testing.T, r permission.Repo, d permissiondomain.PolicyData) {
	t.Helper()
	for _, id := range []string{"t_1", "t_2", "t_3"} {
		want := permissiondomain.PolicyData{Level: d.Level, AgentsEdit: d.AgentsEdit}
		for _, setting := range d.Settings {
			if setting.ArtifactID == id {
				want.Settings = append(want.Settings, setting)
			}
		}
		for _, grant := range d.Grants {
			if grant.ArtifactID == id {
				want.Grants = append(want.Grants, grant)
			}
		}
		one, err := r.PolicyFor(ctx, pv1, id)
		must(t, err)
		same(t, "policy for "+id, one, want)
	}
}

// seedRequests stores an open request from each of vm0's two sessions.
func seedRequests(t *testing.T, r permission.Repo) (fromS1, fromS2 *permission.Request) {
	t.Helper()
	fromS1, err := permission.NewRequest(pv1, "t_1", "why", false, t0)
	must(t, err)
	must(t, r.CreateRequest(ctx, fromS1))
	fromS2, err = permission.NewRequest(pv2, "t_2", "", false, t0)
	must(t, err)
	must(t, r.CreateRequest(ctx, fromS2))
	return fromS1, fromS2
}

func testRequests(t *testing.T, s Store) {
	r := s.Permission()
	req, _ := seedRequests(t, r)
	dup, _ := permission.NewRequest(pv1, "t_1", "again", false, t0)
	if err := r.CreateRequest(ctx, dup); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("one open request per session and artifact: %v", err)
	}
	otherOwner := pv1
	otherOwner.Owner = "o_2"
	theirs, _ := permission.NewRequest(otherOwner, "t_1", "", false, t0)
	must(t, r.CreateRequest(ctx, theirs)) // the uniqueness is per owner
	if rows, _ := r.ListOpenRequests(ctx, "o_2", t0); len(rows) != 1 || !rows[0].DeniedAt.IsZero() {
		t.Fatalf("another owner's requests: %+v", rows)
	}
	open, err := r.OpenRequest(ctx, owner, pv1.SessionID, "t_1")
	must(t, err)
	if open.ID != req.ID || open.Reason != "why" || !open.ExpiresAt.Equal(t0.Add(permission.RequestTTL)) {
		t.Fatalf("open request %+v", open)
	}
	if ns, nm, err := r.CountOpenRequests(ctx, owner, pv1.SessionID, pv1.MachineID, t0); err != nil || ns != 1 || nm != 2 {
		t.Fatalf("counts %d %d %v", ns, nm, err)
	}
	if ns, nm, _ := r.CountOpenRequests(ctx, owner, pv1.SessionID, pv1.MachineID, t0.Add(permission.RequestTTL)); ns != 0 || nm != 0 {
		t.Fatal("expired requests don't count")
	}
}

// A denied request closes; the next one shows when the machine was told no.
func testRequestDecisions(t *testing.T, s Store) {
	r := s.Permission()
	req, other := seedRequests(t, r)
	if _, err := req.Decide(permissiondomain.DecisionDeny, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	must(t, r.UpdateRequest(ctx, req))
	_, err := r.OpenRequest(ctx, owner, pv1.SessionID, "t_1")
	wantNotFound(t, err)
	got, err := r.GetRequest(ctx, owner, req.ID)
	must(t, err)
	if got.Status != permissiondomain.RequestDenied || got.DecidedAt == nil {
		t.Fatalf("decided request %+v", got)
	}
	again, _ := permission.NewRequest(pv1, "t_1", "", false, t0.Add(2*time.Minute))
	must(t, r.CreateRequest(ctx, again))
	rows, err := r.ListOpenRequests(ctx, owner, t0.Add(3*time.Minute))
	must(t, err)
	if len(rows) != 2 || rows[0].ID != other.ID || !rows[0].DeniedAt.IsZero() ||
		rows[1].ID != again.ID || !rows[1].DeniedAt.Equal(t0.Add(time.Minute)) {
		t.Fatalf("open requests %+v", rows)
	}
}

// A no is found again for its session and artifact until it is forgotten,
// for one artifact or for all; a reason is set on open requests only.
func testRequestDenials(t *testing.T, s Store) {
	r := s.Permission()
	req, other := seedRequests(t, r)
	_, err := r.DeniedRequest(ctx, owner, pv1.SessionID, "t_1", false)
	wantNotFound(t, err)
	req.Reason = "for the prices"
	must(t, r.SetRequestReason(ctx, req))
	deny := func(x *permission.Request, at time.Time) {
		t.Helper()
		if _, err := x.Decide(permissiondomain.DecisionDeny, at); err != nil {
			t.Fatal(err)
		}
		must(t, r.UpdateRequest(ctx, x))
	}
	deny(req, t0.Add(time.Minute))
	deny(other, t0.Add(time.Minute))
	req.Reason = "too late"
	must(t, r.SetRequestReason(ctx, req))
	got, err := r.DeniedRequest(ctx, owner, pv1.SessionID, "t_1", false)
	must(t, err)
	if got.ID != req.ID || got.Reason != "for the prices" || got.Status != permissiondomain.RequestDenied {
		t.Fatalf("the denied request %+v", got)
	}
	for _, miss := range [][3]string{{string(owner), pv2.SessionID, "t_1"}, {string(owner), pv1.SessionID, "t_2"}, {"o_2", pv1.SessionID, "t_1"}} {
		_, err := r.DeniedRequest(ctx, kernel.OwnerID(miss[0]), miss[1], miss[2], false)
		wantNotFound(t, err)
	}
	must(t, r.ForgetDenials(ctx, "o_2", ""))
	must(t, r.ForgetDenials(ctx, owner, "t_1"))
	_, err = r.DeniedRequest(ctx, owner, pv1.SessionID, "t_1", false)
	wantNotFound(t, err)
	if got, err := r.GetRequest(ctx, owner, req.ID); err != nil || got.Status != permissiondomain.RequestExpired {
		t.Fatalf("a forgotten no is expired: %+v %v", got, err)
	}
	if got, err := r.DeniedRequest(ctx, owner, pv2.SessionID, "t_2", false); err != nil || got.ID != other.ID {
		t.Fatalf("the no for another artifact stays: %+v %v", got, err)
	}
	must(t, r.ForgetDenials(ctx, owner, ""))
	_, err = r.DeniedRequest(ctx, owner, pv2.SessionID, "t_2", false)
	wantNotFound(t, err)
}

func testMutes(t *testing.T, s Store) {
	r := s.Permission()
	if m, err := r.Muted(ctx, owner, pv1.SessionID, pv1.MachineID); err != nil || m {
		t.Fatalf("muted before any mute: %v %v", m, err)
	}
	mu, _ := permission.NewMute(owner, permissiondomain.ScopeMachine, pv1.MachineID, t0)
	must(t, r.CreateMute(ctx, mu))
	again, _ := permission.NewMute(owner, permissiondomain.ScopeMachine, pv1.MachineID, t0)
	must(t, r.CreateMute(ctx, again))
	if list, _ := r.ListMutes(ctx, owner); len(list) != 1 || list[0].ID != mu.ID {
		t.Fatalf("a repeated mute is kept once: %+v", list)
	}
	if m, _ := r.Muted(ctx, owner, pv2.SessionID, pv2.MachineID); !m {
		t.Fatal("a muted machine mutes all its sessions")
	}
	if m, _ := r.Muted(ctx, owner, "s_9", "m_mac"); m {
		t.Fatal("other machines are not muted")
	}
	got, err := r.GetMute(ctx, owner, mu.ID)
	must(t, err)
	if got.Scope != permissiondomain.ScopeMachine || got.SubjectID != pv1.MachineID {
		t.Fatalf("mute round trip %+v", got)
	}
	must(t, r.DeleteMute(ctx, owner, mu.ID))
	_, err = r.GetMute(ctx, owner, mu.ID)
	wantNotFound(t, err)
}

// Posts and replies record their files, previews included; FileThreads
// finds the threads, with who made them, a page at a time.
func testArtifactFiles(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "x", t0)
	must(t, r.CreateThread(ctx, th))
	if got, _ := r.GetThread(ctx, owner, th.ID); got.Author != permissiondomain.AuthorAgent {
		t.Fatalf("author %q", got.Author)
	}
	shaA, shaB, shaC := sha('a'), sha('b'), sha('c')
	must(t, r.CreatePost(ctx, &library.Post{ID: "p_1", Owner: owner, ThreadID: th.ID, Seq: 1, Title: "t", SessionID: sID,
		RetryID: "r1", CreatedAt: t0, Files: []string{shaA, shaB}}))
	must(t, r.CreateReply(ctx, &library.Reply{ID: "r_1", Owner: owner, ThreadID: th.ID, SessionID: sID, Kind: librarydomain.ReplyNote,
		Files: []media.FileRef{{SHA256: shaC, PreviewSHA256: shaA, Size: 1, Type: media.TypeWebP, Name: "c.webp"}}, CreatedAt: t0}))
	for _, h := range []string{shaA, shaB, shaC} {
		ts, err := r.FileThreads(ctx, owner, h, "", 100)
		must(t, err)
		if len(ts) != 1 || ts[0].ID != th.ID || ts[0].MachineID != mID || ts[0].SessionID != sID || ts[0].Author != permissiondomain.AuthorAgent {
			t.Fatalf("%s: %+v", h[:4], ts)
		}
	}
	th2 := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "y", t0)
	must(t, r.CreateThread(ctx, th2))
	must(t, r.CreatePost(ctx, &library.Post{ID: "p_2", Owner: owner, ThreadID: th2.ID, Seq: 1, Title: "t", SessionID: sID,
		RetryID: "r2", CreatedAt: t0, Files: []string{shaA}}))
	ts, err := r.FileThreads(ctx, owner, shaA, "", 100)
	must(t, err)
	if len(ts) != 2 || ts[0].ID > ts[1].ID {
		t.Fatalf("a file's threads come in a fixed order (by id): %+v", ts)
	}
	fileThreadPages(t, r, shaA, ts)
	if ts, _ := r.FileThreads(ctx, "o_2", shaA, "", 100); len(ts) != 0 {
		t.Fatal("files are per owner")
	}
	if ts, _ := r.FileThreads(ctx, owner, sha('d'), "", 100); len(ts) != 0 {
		t.Fatal("an unknown file belongs to no thread")
	}
}

// fileThreadPages reads a file's threads one at a time: each page starts
// after the last thread id of the one before.
func fileThreadPages(t *testing.T, r library.Store, sha string, want []library.Thread) {
	t.Helper()
	after := ""
	for _, w := range want {
		page, err := r.FileThreads(ctx, owner, sha, after, 1)
		must(t, err)
		if len(page) != 1 || page[0].ID != w.ID {
			t.Fatalf("page after %q: %+v, want %s", after, page, w.ID)
		}
		after = page[0].ID
	}
	if last, _ := r.FileThreads(ctx, owner, sha, after, 1); len(last) != 0 {
		t.Fatalf("nothing after the last thread: %+v", last)
	}
}

// A revoked session is final: its agent session id can start a new live
// session, never two live ones; and ending its access drops its grants and
// closes its open requests.
func testRevokedSessions(t *testing.T, s Store) {
	a := s.Access()
	mID, sID := seed(t, s)
	old, err := a.GetAgentSession(ctx, owner, sID)
	must(t, err)
	if live, err := s.Permission().SessionLive(ctx, owner, sID); err != nil || !live {
		t.Fatalf("a new session is live: %v %v", live, err)
	}
	if was, err := a.AgentSessionRevoked(ctx, mID, old.Agent, old.ExternalID); err != nil || was {
		t.Fatalf("a live session is not revoked: %v %v", was, err)
	}
	if ok, err := a.RevokeAgentSession(ctx, owner, sID, t0.Add(time.Hour)); err != nil || !ok {
		t.Fatalf("revoke: %v %v", ok, err)
	}
	if live, _ := s.Permission().SessionLive(ctx, owner, sID); live {
		t.Fatal("a revoked session is not live")
	}
	if live, _ := s.Permission().SessionLive(ctx, "o_2", sID); live {
		t.Fatal("sessions are per owner")
	}
	_, err = a.GetAgentSessionByExternal(ctx, mID, old.Agent, old.ExternalID)
	wantNotFound(t, err)
	if was, err := a.AgentSessionRevoked(ctx, mID, old.Agent, old.ExternalID); err != nil || !was {
		t.Fatalf("the revoke is recorded for its agent session id: %v %v", was, err)
	}
	for _, other := range [][3]string{{"m_other", old.Agent, old.ExternalID}, {mID, "other-agent", old.ExternalID}, {mID, old.Agent, "other-id"}} {
		if was, err := a.AgentSessionRevoked(ctx, other[0], other[1], other[2]); err != nil || was {
			t.Fatalf("%v was never revoked: %v %v", other, was, err)
		}
	}
	testSessionAfterRevoke(t, s, mID, old)
}

// After a revoke the agent session id starts one new live session; ending
// that session's access drops its grants and closes its open requests.
func testSessionAfterRevoke(t *testing.T, s Store, mID string, old *accessdomain.AgentSession) {
	a := s.Access()
	fresh := *old
	fresh.ID, fresh.KeyHash, fresh.RevokedAt = kernel.NewID("s"), kernel.NewID("k"), nil
	must(t, a.CreateAgentSession(ctx, &fresh))
	got, err := a.GetAgentSessionByExternal(ctx, mID, old.Agent, old.ExternalID)
	must(t, err)
	if got.ID != fresh.ID {
		t.Fatalf("the live session is the new one, got %s", got.ID)
	}
	twin := fresh
	twin.ID, twin.KeyHash = kernel.NewID("s"), kernel.NewID("k")
	if err := a.CreateAgentSession(ctx, &twin); err == nil {
		t.Fatal("two live sessions for one agent session id")
	}

	r := s.Permission()
	v := permissiondomain.Viewer{Owner: owner, MachineID: mID, SessionID: fresh.ID}
	must(t, r.CreateGrant(ctx, newGrant(t, "t_1", permissiondomain.ScopeSession, fresh.ID)))
	must(t, r.CreateGrant(ctx, newGrant(t, "t_2", permissiondomain.ScopeMachine, mID)))
	req, _ := permission.NewRequest(v, "t_3", "", false, t0)
	must(t, r.CreateRequest(ctx, req))
	ended, err := a.EndSessionAccess(ctx, owner, fresh.ID)
	must(t, err)
	if len(ended) != 2 {
		t.Fatalf("ended %+v", ended)
	}
	if gs, _ := r.ListGrants(ctx, owner, ""); len(gs) != 1 || gs[0].Scope != permissiondomain.ScopeMachine {
		t.Fatalf("only the session's own grants go: %+v", gs)
	}
	if rows, _ := r.ListOpenRequests(ctx, owner, t0); len(rows) != 0 {
		t.Fatalf("its open requests close: %+v", rows)
	}
}

// ListThreadsPage pages through every thread, archived too, newest first.
func testThreadPages(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	a := library.Actor{Owner: owner, SessionID: sID, MachineID: mID}
	var ids []string
	for i := range 3 {
		th := library.NewThread(a, "x", t0.Add(time.Duration(i)*time.Minute))
		if i == 0 {
			must(t, th.SetStatus(librarydomain.ThreadArchived, th.UpdatedAt))
		}
		must(t, r.CreateThread(ctx, th))
		ids = append([]string{th.ID}, ids...)
	}
	for offset, want := range ids {
		page, err := r.ListThreadsPage(ctx, owner, offset, 1)
		must(t, err)
		if len(page) != 1 || page[0].ID != want {
			t.Fatalf("page at %d: %+v, want %s", offset, page, want)
		}
	}
	if page, _ := r.ListThreadsPage(ctx, owner, 3, 1); len(page) != 0 {
		t.Fatal("past the end is empty")
	}
	// A machine's list names each thread's agent.
	onMachine, err := r.ListThreads(ctx, owner, mID, false, 10)
	must(t, err)
	if len(onMachine) != 2 || onMachine[0].Agent != "claude-code" {
		t.Fatalf("the machine's list %+v", onMachine)
	}
}

func sha(c byte) string {
	b := make([]byte, 64)
	for i := range b {
		b[i] = c
	}
	return string(b)
}

func newGrant(t *testing.T, artifactID, scope, subject string) *permissiondomain.Grant {
	t.Helper()
	g, err := permissiondomain.NewGrant(permissiondomain.GrantSpec{Owner: owner, ArtifactID: artifactID, Scope: scope, SubjectID: subject,
		Origin: permissiondomain.OriginDirect}, t0)
	must(t, err)
	return g
}

// A file only a reply has went to that reply's session: for others it is not
// the artifact's, previews included. One a version shows, or that went to both,
// is theirs too.
func testSentToOthers(t *testing.T, s Store) {
	r := s.Library()
	mID, sID := seed(t, s)
	th := library.NewThread(library.Actor{Owner: owner, SessionID: sID, MachineID: mID}, "x", t0)
	must(t, r.CreateThread(ctx, th))
	sent, preview, shown, both := sha('a'), sha('b'), sha('c'), sha('d')
	file := func(s string) media.FileRef {
		return media.FileRef{SHA256: s, Size: 1, Type: media.TypeWebP, Name: "a.webp"}
	}
	withPreview, posted := file(sent), file(shown)
	withPreview.PreviewSHA256 = preview
	must(t, r.CreatePost(ctx, &library.Post{ID: "p_1", Owner: owner, ThreadID: th.ID, Seq: 1, Title: "t", SessionID: sID, RetryID: "r1",
		CreatedAt: t0, Files: []string{shown}, Attachments: []library.Attachment{{File: &posted}}}))
	for id, to := range map[string]string{"r_1": sID, "r_2": "s_other"} {
		files := []media.FileRef{file(both)}
		if to == sID {
			files = append(files, withPreview, posted)
		}
		must(t, r.CreateReply(ctx, &library.Reply{ID: id, Owner: owner, ThreadID: th.ID, SessionID: to, Kind: librarydomain.ReplyNote, Files: files, CreatedAt: t0}))
	}
	for _, c := range []struct {
		name, sha, session string
		want               bool
	}{
		{"its own", sent, sID, false}, {"its own preview", preview, sID, false},
		{"another's", sent, "s_other", true}, {"another's preview", preview, "s_other", true},
		{"one a version shows", shown, "s_other", false}, {"one sent to both", both, "s_other", false},
		{"one sent to two others", both, "s_third", true},
	} {
		if got, err := r.SentToOthers(ctx, owner, library.FileFor{ThreadID: th.ID, SessionID: c.session, SHA256: c.sha}); err != nil || got != c.want {
			t.Errorf("%s: %v, %v", c.name, got, err)
		}
	}
}
