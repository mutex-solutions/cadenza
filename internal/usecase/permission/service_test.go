package permission

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

type fixture struct {
	svc   *Service
	store *memStore
	clock *kernel.FakeClock
}

func newFixture() fixture {
	st := newMemStore()
	clock := kernel.NewFakeClock(t0)
	arts := fakeArtifacts{post.ID: post, canvas.ID: canvas}
	for i := range 30 {
		id := fmt.Sprintf("t_%02d", i)
		arts[id] = permissiondomain.Artifact{ID: id, Owner: owner, Author: permissiondomain.AuthorOwner}
	}
	st.sessions = map[string]string{s1.SessionID: s1.MachineID, s2.SessionID: s2.MachineID, s3.SessionID: s3.MachineID}
	st.machines = map[string]bool{s1.MachineID: true, s3.MachineID: true}
	svc := NewService(Deps{Store: st, Artifacts: arts, Clock: clock, Publisher: eventlog.NewBus(0)})
	return fixture{svc: svc, store: st, clock: clock}
}

var ctx = context.Background()

func TestRequestReadableNeedsNone(t *testing.T) {
	f := newFixture()
	out, err := f.svc.Request(ctx, s2, post, "need it")
	if err != nil || out.Status != permissiondomain.OpenReadable || out.RequestID != "" {
		t.Fatalf("readable at level 2: %+v, %v", out, err)
	}
	if len(f.store.requests) != 0 || len(f.store.events) != 0 {
		t.Fatal("a readable artifact must not create a request")
	}
}

// An artifact deleted after the caller looked it up takes no request,
// grant or rule: its delete already removed those (Fable's review of #49).
func TestNothingOutlivesADelete(t *testing.T) {
	f := newFixture()
	f.store.deleted = map[string]bool{canvas.ID: true}
	if _, err := f.svc.Request(ctx, s2, canvas, "stale"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("request: %v", err)
	}
	if _, err := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: canvas.ID, Scope: permissiondomain.ScopeMachine, SubjectID: s1.MachineID}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("grant: %v", err)
	}
	if err := f.svc.SetArtifactAccess(ctx, owner, canvas.ID, ArtifactAccessInput{Rule: permissiondomain.RuleAllAgents}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("rule: %v", err)
	}
	if len(f.store.requests)+len(f.store.grants)+len(f.store.settings)+len(f.store.events) != 0 {
		t.Fatal("nothing is written for a deleted artifact")
	}
}

// Hidden is "not found", exactly as for a missing artifact (R9).
func TestRequestHiddenIsNotFound(t *testing.T) {
	f := newFixture()
	if err := f.svc.SetArtifactAccess(ctx, owner, canvas.ID, ArtifactAccessInput{Rule: permissiondomain.RuleFollow, Hidden: true}); err != nil {
		t.Fatal(err)
	}
	_, hiddenErr := f.svc.Request(ctx, s3, canvas, "")
	missing := permissiondomain.Artifact{ID: "t_missing"}
	_, missingErr := f.svc.Request(ctx, s3, missing, "")
	if !kernel.Is(hiddenErr, kernel.KindNotFound) || !kernel.Is(missingErr, kernel.KindNotFound) {
		t.Fatalf("hidden %v, missing %v", hiddenErr, missingErr)
	}
	if hiddenErr.Error() != NotFound(canvas.ID).Error() || missingErr.Error() != NotFound(missing.ID).Error() {
		t.Fatalf("the errors must read the same: %q vs %q", hiddenErr, missingErr)
	}
	if len(f.store.requests) != 0 {
		t.Fatal("no request for a hidden artifact")
	}
}

// One open request per session and artifact: a repeat merges (R10).
func TestRequestMergesAndExpires(t *testing.T) {
	f := newFixture()
	first, err := f.svc.Request(ctx, s3, canvas, "to match the style")
	if err != nil || first.Status != permissiondomain.OpenWaiting || first.RequestID == "" {
		t.Fatalf("first: %+v, %v", first, err)
	}
	again, err := f.svc.Request(ctx, s3, canvas, "again")
	if err != nil || again.RequestID != first.RequestID || len(f.store.requests) != 1 {
		t.Fatalf("a repeat must merge: %+v, %v (%d requests)", again, err, len(f.store.requests))
	}
	if got := f.store.kinds(); !reflect.DeepEqual(got, []string{eventlogdomain.EventAccessRequested}) {
		t.Fatalf("events %v", got)
	}
	f.clock.Advance(RequestTTL)
	later, err := f.svc.Request(ctx, s3, canvas, "")
	if err != nil || later.RequestID == first.RequestID {
		t.Fatalf("after 24 hours a new request replaces the expired one: %+v, %v", later, err)
	}
	if f.store.requests[first.RequestID].Status != permissiondomain.RequestExpired {
		t.Fatal("the expired request must be closed")
	}
}

// At most 5 open requests per session and 20 per machine (R70).
func TestRequestLimits(t *testing.T) {
	f := newFixture()
	for i := range MaxOpenPerSession {
		if _, err := f.svc.Request(ctx, s3, art(i), ""); err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}
	}
	if _, err := f.svc.Request(ctx, s3, art(5), ""); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("the 6th request in a session must be refused, got %v", err)
	}
	for i := 5; i < MaxOpenPerMachine; i++ {
		v := permissiondomain.Viewer{Owner: owner, MachineID: s3.MachineID, SessionID: fmt.Sprintf("s_x%d", i)}
		if _, err := f.svc.Request(ctx, v, art(i), ""); err != nil {
			t.Fatalf("machine request %d: %v", i+1, err)
		}
	}
	other := permissiondomain.Viewer{Owner: owner, MachineID: s3.MachineID, SessionID: "s_new"}
	if _, err := f.svc.Request(ctx, other, art(25), ""); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("the 21st request on a machine must be refused, got %v", err)
	}
	if _, err := f.svc.Request(ctx, s2, art(26), ""); err != nil {
		t.Fatalf("another machine is not limited by macbook's requests: %v", err)
	}
	f.clock.Advance(RequestTTL)
	if _, err := f.svc.Request(ctx, s3, art(5), ""); err != nil {
		t.Fatalf("expired requests no longer count: %v", err)
	}
}

func art(i int) permissiondomain.Artifact {
	return permissiondomain.Artifact{ID: fmt.Sprintf("t_%02d", i), Owner: owner, Author: permissiondomain.AuthorOwner}
}

func TestRequestReasonLimit(t *testing.T) {
	f := newFixture()
	long := make([]rune, MaxReason+1)
	for i := range long {
		long[i] = 'x'
	}
	if _, err := f.svc.Request(ctx, s3, canvas, string(long)); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("an over-long reason must be refused: %v", err)
	}
}

// Allow gives the machine a grant by default; allow-session only the session.
func TestDecideAllow(t *testing.T) {
	for _, c := range []struct {
		decision, scope, subject string
	}{{permissiondomain.DecisionAllow, permissiondomain.ScopeMachine, s3.MachineID}, {permissiondomain.DecisionAllowSession, permissiondomain.ScopeSession, s3.SessionID}} {
		f := newFixture()
		out, _ := f.svc.Request(ctx, s3, canvas, "")
		if err := f.svc.DecideRequest(ctx, owner, out.RequestID, c.decision); err != nil {
			t.Fatal(err)
		}
		gs, _ := f.svc.Grants(ctx, owner)
		if len(gs.Grants) != 1 || gs.Grants[0].Scope != c.scope || gs.Grants[0].SubjectID != c.subject ||
			gs.Grants[0].Origin != permissiondomain.OriginRequest || gs.Grants[0].RequestID != out.RequestID {
			t.Fatalf("%s: grants %+v", c.decision, gs.Grants)
		}
		again, err := f.svc.Request(ctx, s3, canvas, "")
		if err != nil || again.Status != permissiondomain.OpenReadable {
			t.Fatalf("%s: once allowed it is readable: %+v, %v", c.decision, again, err)
		}
		want := []string{eventlogdomain.EventAccessRequested, eventlogdomain.EventAccessGranted, eventlogdomain.EventAccessDecided}
		if got := f.store.kinds(); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: events %v", c.decision, got)
		}
		if err := f.svc.DecideRequest(ctx, owner, out.RequestID, permissiondomain.DecisionDeny); !kernel.Is(err, kernel.KindConflict) {
			t.Fatalf("a request is answered once: %v", err)
		}
	}
}

// Deny and mute: no more requests from the session, or from the machine.
func TestDecideDenyAndMute(t *testing.T) {
	f := newFixture()
	out, _ := f.svc.Request(ctx, s3, canvas, "")
	if err := f.svc.DecideRequest(ctx, owner, out.RequestID, permissiondomain.DecisionDeny); err != nil {
		t.Fatal(err)
	}
	again, err := f.svc.Request(ctx, s3, canvas, "please")
	if err != nil || again.Status != permissiondomain.OpenWaiting {
		t.Fatalf("after a plain no the agent may ask again: %+v, %v", again, err)
	}
	reqs, _ := f.svc.Requests(ctx, owner)
	if len(reqs.Requests) != 1 || reqs.Requests[0].DeniedAt != kernel.Millis(t0) {
		t.Fatalf("the new request must show the earlier no (R14): %+v", reqs.Requests)
	}
	if err := f.svc.DecideRequest(ctx, owner, again.RequestID, permissiondomain.DecisionDenyMuteMachine); err != nil {
		t.Fatal(err)
	}
	other := permissiondomain.Viewer{Owner: owner, MachineID: s3.MachineID, SessionID: "s_other"}
	if _, err := f.svc.Request(ctx, other, canvas, ""); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("a muted machine's sessions can't ask: %v", err)
	}
	if _, err := f.svc.Request(ctx, s2, canvas, ""); err != nil {
		t.Fatalf("other machines still can: %v", err)
	}
	mutes, _ := f.svc.Mutes(ctx, owner)
	if len(mutes.Mutes) != 1 || mutes.Mutes[0].Scope != permissiondomain.ScopeMachine {
		t.Fatalf("mutes %+v", mutes)
	}
	if err := f.svc.RemoveMute(ctx, owner, mutes.Mutes[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Request(ctx, other, canvas, ""); err != nil {
		t.Fatalf("unmuted: %v", err)
	}
	if err := f.svc.DecideRequest(ctx, owner, "ar_missing", permissiondomain.DecisionDeny); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("missing request: %v", err)
	}
	if err := f.svc.RemoveMute(ctx, owner, "mu_missing"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("missing mute: %v", err)
	}
}

func TestDecideMuteSession(t *testing.T) {
	f := newFixture()
	out, _ := f.svc.Request(ctx, s3, canvas, "")
	if err := f.svc.DecideRequest(ctx, owner, out.RequestID, "maybe"); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("unknown decision: %v", err)
	}
	if err := f.svc.DecideRequest(ctx, owner, out.RequestID, permissiondomain.DecisionDenyMuteSession); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Request(ctx, s3, art(1), ""); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("a muted session can't ask: %v", err)
	}
	other := permissiondomain.Viewer{Owner: owner, MachineID: s3.MachineID, SessionID: "s_other"}
	if _, err := f.svc.Request(ctx, other, art(1), ""); err != nil {
		t.Fatalf("muting a session leaves the machine's other sessions: %v", err)
	}
}

// Changing the level keeps grants and reports them (R69).
func TestSetLevelKeepsGrants(t *testing.T) {
	f := newFixture()
	g, err := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: post.ID, Scope: permissiondomain.ScopeMachine, SubjectID: s3.MachineID})
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.svc.SetLevel(ctx, owner, permissiondomain.LevelOwnWork)
	if err != nil || out.Level != permissiondomain.LevelOwnWork || len(out.Grants) != 1 || out.Grants[0].ID != g.GrantID {
		t.Fatalf("narrowing: %+v, %v", out, err)
	}
	p, _ := f.svc.Policy(ctx, s3, "")
	if p.Level() != permissiondomain.LevelOwnWork || p.Decide(post) != permissiondomain.Read || p.Decide(canvas) != permissiondomain.Ask {
		t.Fatal("after narrowing, the grant still opens the post and nothing else")
	}
	if _, err := f.svc.SetLevel(ctx, owner, 7); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("bad level: %v", err)
	}
	if s, _ := f.svc.Settings(ctx, owner); s.Level != permissiondomain.LevelOwnWork {
		t.Fatalf("settings %+v", s)
	}
}

func TestGrantsAddRemove(t *testing.T) {
	f := newFixture()
	in := GrantInput{ArtifactID: canvas.ID, Scope: permissiondomain.ScopeSession, SubjectID: s3.SessionID}
	g, err := f.svc.AddGrant(ctx, owner, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.AddGrant(ctx, owner, in); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("the same grant twice: %v", err)
	}
	if _, err := f.svc.AddGrant(ctx, owner, GrantInput{ArtifactID: "t_missing", Scope: permissiondomain.ScopeSession, SubjectID: "s"}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a grant on a missing artifact: %v", err)
	}
	acc, err := f.svc.ArtifactAccess(ctx, owner, canvas.ID)
	if err != nil || len(acc.Grants) != 1 || acc.Rule != permissiondomain.RuleFollow || acc.Hidden {
		t.Fatalf("artifact access %+v, %v", acc, err)
	}
	if err := f.svc.RemoveGrant(ctx, owner, g.GrantID); err != nil {
		t.Fatal(err)
	}
	if p, _ := f.svc.Policy(ctx, s3, canvas.ID); p.Decide(canvas) != permissiondomain.Ask {
		t.Fatal("a removed grant stops reads at once")
	}
	if err := f.svc.RemoveGrant(ctx, owner, g.GrantID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("removing twice: %v", err)
	}
	want := []string{eventlogdomain.EventAccessGranted, eventlogdomain.EventAccessRevoked}
	if got := f.store.kinds(); !reflect.DeepEqual(got, want) {
		t.Fatalf("events %v", got)
	}
}

func TestSetArtifactAccess(t *testing.T) {
	f := newFixture()
	in := ArtifactAccessInput{Rule: permissiondomain.RuleMachine, MachineID: s3.MachineID, Hidden: true}
	if err := f.svc.SetArtifactAccess(ctx, owner, post.ID, in); err != nil {
		t.Fatal(err)
	}
	acc, _ := f.svc.ArtifactAccess(ctx, owner, post.ID)
	if acc.Rule != permissiondomain.RuleMachine || acc.MachineID != s3.MachineID || !acc.Hidden {
		t.Fatalf("access %+v", acc)
	}
	if p, _ := f.svc.Policy(ctx, s2, post.ID); p.Decide(post) != permissiondomain.Unseen {
		t.Fatal("hidden, and vm0's other sessions are not on the machine the rule names")
	}
	if err := f.svc.SetArtifactAccess(ctx, owner, post.ID, ArtifactAccessInput{Rule: permissiondomain.RuleFollow}); err != nil {
		t.Fatal(err)
	}
	if len(f.store.settings) != 0 {
		t.Fatal("back to the default, nothing is stored")
	}
	if err := f.svc.SetArtifactAccess(ctx, owner, "t_missing", ArtifactAccessInput{}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("missing artifact: %v", err)
	}
	if err := f.svc.SetArtifactAccess(ctx, owner, post.ID, ArtifactAccessInput{Rule: "anyone"}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("bad rule: %v", err)
	}
	if _, err := f.svc.ArtifactAccess(ctx, owner, "t_missing"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("missing artifact: %v", err)
	}
}

// A request's status follows the clock.
func TestRequestStatusAt(t *testing.T) {
	r, err := NewRequest(s3, canvas.ID, "", t0)
	if err != nil {
		t.Fatal(err)
	}
	if r.StatusAt(t0.Add(RequestTTL-time.Second)) != permissiondomain.RequestOpen || r.StatusAt(t0.Add(RequestTTL)) != permissiondomain.RequestExpired {
		t.Fatal("requests expire after 24 hours")
	}
	if r.Expire(t0) || !r.Expire(t0.Add(RequestTTL)) || r.Expire(t0.Add(RequestTTL)) {
		t.Fatal("Expire closes an expired request once")
	}
	if _, err := NewRequest(permissiondomain.Viewer{Owner: owner}, canvas.ID, "", t0); err == nil {
		t.Fatal("a request needs a whole session")
	}
	if _, err := r.Decide(permissiondomain.DecisionAllow, t0.Add(RequestTTL)); !kernel.Is(err, kernel.KindConflict) {
		t.Fatal("an expired request can't be answered")
	}
}

// A grant or a machine rule names a session or machine that exists.
func TestGrantSubjectsMustExist(t *testing.T) {
	f := newFixture()
	for _, in := range []GrantInput{
		{ArtifactID: canvas.ID, Scope: permissiondomain.ScopeSession, SubjectID: "s_nobody"},
		{ArtifactID: canvas.ID, Scope: permissiondomain.ScopeMachine, SubjectID: "m_nowhere"},
	} {
		if _, err := f.svc.AddGrant(ctx, owner, in); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("grant to %s: %v", in.SubjectID, err)
		}
	}
	in := ArtifactAccessInput{Rule: permissiondomain.RuleMachine, MachineID: "m_nowhere"}
	if err := f.svc.SetArtifactAccess(ctx, owner, post.ID, in); !kernel.Is(err, kernel.KindNotFound) {
		t.Errorf("rule for a missing machine: %v", err)
	}
	if gs, _ := f.svc.Grants(ctx, owner); len(gs.Grants) != 0 || len(f.store.settings) != 0 {
		t.Fatal("nothing is stored for a missing subject")
	}
}

// A revoked session can't ask, and is never granted what it asked for.
func TestNoAccessForEndedSessions(t *testing.T) {
	f := newFixture()
	f.store.dead = map[string]bool{"s_gone": true}
	gone := permissiondomain.Viewer{Owner: owner, MachineID: s3.MachineID, SessionID: "s_gone"}
	if _, err := f.svc.Request(ctx, gone, canvas, ""); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("a revoked session asked: %v", err)
	}
	// A session that asked, then was revoked before the owner allowed it.
	late := permissiondomain.Viewer{Owner: owner, MachineID: s3.MachineID, SessionID: "s_late"}
	out, err := f.svc.Request(ctx, late, canvas, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DecideRequest(ctx, owner, out.RequestID, permissiondomain.DecisionAllowSession); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("allowing a revoked session: %v", err)
	}
	if gs, _ := f.svc.Grants(ctx, owner); len(gs.Grants) != 0 {
		t.Fatalf("grants %+v", gs.Grants)
	}
	if err := f.svc.DecideRequest(ctx, owner, out.RequestID, permissiondomain.DecisionAllow); err != nil {
		t.Fatalf("its machine is still paired, so allowing the machine works: %v", err)
	}
}
