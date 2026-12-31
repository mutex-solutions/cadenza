package storetest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// racePairs is how many use cases race an end in each round.
const racePairs = raceCalls / 2

// raceSides runs act and end for each of racePairs pairs, all at once. The first
// half of the pairs race head on. In the other half one side waits until the
// other is done, the act first in even pairs and the end first in odd ones,
// so that both orders always occur: on SQLite, which runs one write at a
// time, and where one side is slower (it reads first), a head-on race can
// end in one order every time.
func raceSides(act, end func(p int)) { raceSidesOf(racePairs, act, end) }

// raceSidesOf is raceSides for n pairs.
func raceSidesOf(n int, act, end func(p int)) {
	done := make([]chan struct{}, n)
	for p := range done {
		done[p] = make(chan struct{})
	}
	concurrently(2*n, func(i int) {
		p, side := i/2, i%2
		run := act
		if side == 1 {
			run = end
		}
		switch {
		case p < n/2:
			run(p)
		case side == p%2:
			run(p)
			close(done[p])
		default:
			<-done[p]
			run(p)
		}
	})
}

// racePair is a machine with one live session, their keys, and an open
// access request from the session for the pair's artifact.
type racePair struct {
	machineID, machineKey, sessionID, sessionKey, artifactID, requestID string
}

type raceServices struct {
	access *access.Service
	perms  *permission.Service
	clock  *kernel.FakeClock
}

// endRace is a use case racing the revoke of the session, or the removal of
// the machine, that it names.
type endRace struct {
	name   string
	remove bool // the end removes the machine, else revokes the session
	// act runs the use case; first reports that it committed before the
	// end, false with a nil error that it was refused because of the end.
	act func(svc raceServices, p racePair) (first bool, err error)
}

// anyArtifact describes every id as an owner's canvas.
type anyArtifact struct{}

func (anyArtifact) Artifact(_ context.Context, o kernel.OwnerID, id string) (permissiondomain.Artifact, error) {
	return permissiondomain.Artifact{ID: id, Owner: o, Author: permissiondomain.AuthorOwner}, nil
}

// refusedBy is (true, nil) for no error, (false, nil) for an error of one of
// kinds (the end came first), and the error itself otherwise.
func refusedBy(err error, kinds ...kernel.Kind) (bool, error) {
	if err == nil {
		return true, nil
	}
	for _, k := range kinds {
		if kernel.Is(err, k) {
			return false, nil
		}
	}
	return false, err
}

// Every use case that names a session or a machine, run at the same moment
// as the owner revokes the session or removes the machine: whichever
// commits first, the end holds. The session stays revoked and the machine
// removed, their keys stop working, no grant and no open request is left,
// and a machine rule was set before the removal. Both orders must occur.
func testEndRaces(t *testing.T, s Store) {
	for _, c := range endRaces() {
		t.Run(c.name, func(t *testing.T) { runEndRace(t, s, c) })
	}
}

func endRaces() []endRace {
	decide := func(d string) func(raceServices, racePair) (bool, error) {
		return func(svc raceServices, p racePair) (bool, error) {
			return refusedBy(svc.perms.DecideRequest(ctx, owner, p.requestID, d), kernel.KindNotFound, kernel.KindConflict)
		}
	}
	grant := func(scope string) func(raceServices, racePair) (bool, error) {
		return func(svc raceServices, p racePair) (bool, error) {
			subject := p.sessionID
			if scope == permissiondomain.ScopeMachine {
				subject = p.machineID
			}
			_, err := svc.perms.AddGrant(ctx, owner, permission.GrantInput{ArtifactID: p.artifactID, Scope: scope, SubjectID: subject})
			return refusedBy(err, kernel.KindNotFound)
		}
	}
	request := func(svc raceServices, p racePair) (bool, error) {
		v := permissiondomain.Viewer{Owner: owner, MachineID: p.machineID, SessionID: p.sessionID}
		_, err := svc.perms.Request(ctx, v, permissiondomain.Artifact{ID: p.artifactID + "_2", Owner: owner, Author: permissiondomain.AuthorOwner}, "", false)
		return refusedBy(err, kernel.KindUnauthorized)
	}
	return []endRace{
		{"allow session, revoke", false, decide(permissiondomain.DecisionAllowSession)},
		{"allow machine, remove", true, decide(permissiondomain.DecisionAllow)},
		{"grant session, revoke", false, grant(permissiondomain.ScopeSession)},
		{"grant session, remove", true, grant(permissiondomain.ScopeSession)},
		{"grant machine, remove", true, grant(permissiondomain.ScopeMachine)},
		{"machine rule, remove", true, machineRule},
		{"request, revoke", false, request},
		{"request, remove", true, request},
		{"session key, revoke", false, authWith(false)},
		{"session key, remove", true, authWith(false)},
		{"machine key, remove", true, authWith(true)},
		{"deny, revoke", false, decide(permissiondomain.DecisionDeny)},
		{"mint, revoke", false, mint},
		{"mint, remove", true, mint},
		{"mint new, remove", true, mintNew},
		{"rename, remove", true, rename},
	}
}

func machineRule(svc raceServices, p racePair) (bool, error) {
	in := permission.ArtifactAccessInput{Rule: permissiondomain.RuleMachine, MachineID: p.machineID}
	return refusedBy(svc.perms.SetArtifactAccess(ctx, owner, p.artifactID, in), kernel.KindNotFound)
}

// authWith uses the machine's key, or the session's: it writes the last-used
// touch, as the clock is past the touch interval.
func authWith(machine bool) func(raceServices, racePair) (bool, error) {
	return func(svc raceServices, p racePair) (bool, error) {
		key := p.sessionKey
		if machine {
			key = p.machineKey
		}
		_, err := svc.access.Authenticate(ctx, key)
		return refusedBy(err, kernel.KindUnauthorized)
	}
}

// mint gives the pair's agent session a new key: the same session if the
// mint came first, none after the revoke.
func mint(svc raceServices, p racePair) (bool, error) {
	m := &accessdomain.Principal{Role: accessdomain.RoleMachine, Owner: owner, MachineID: p.machineID}
	out, err := svc.access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: p.sessionID, Cwd: "/w"})
	if err == nil && out.SessionID != p.sessionID {
		return false, fmt.Errorf("the mint started session %s beside %s", out.SessionID, p.sessionID)
	}
	return refusedBy(err, kernel.KindUnauthorized)
}

// mintNew gives another agent session on the pair's machine its first key.
func mintNew(svc raceServices, p racePair) (bool, error) {
	m := &accessdomain.Principal{Role: accessdomain.RoleMachine, Owner: owner, MachineID: p.machineID}
	_, err := svc.access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: newSession})
	return refusedBy(err, kernel.KindUnauthorized)
}

// newSession is the agent session id mintNew uses on each machine.
const newSession = "new-session"

func rename(svc raceServices, p racePair) (bool, error) {
	return refusedBy(svc.access.RenameMachine(ctx, &accessdomain.Principal{Owner: owner}, p.machineID, "renamed "+p.machineID), kernel.KindNotFound)
}

// end revokes the pair's session, or removes its machine.
func (svc raceServices) end(p racePair, remove bool) error {
	if remove {
		return svc.access.RemoveMachine(ctx, owner, p.machineID)
	}
	return svc.access.RevokeSession(ctx, owner, p.sessionID)
}

func newRaceServices(s Store) raceServices {
	clock, bus := kernel.NewFakeClock(t0.Add(2*time.Minute)), eventlog.NewBus(0) // past the touch interval
	return raceServices{clock: clock, access: access.NewService(s.Access(), clock, bus),
		perms: permission.NewService(permission.Deps{Store: s.Permission(), Artifacts: anyArtifact{}, Clock: clock, Publisher: bus})}
}

// runEndRace runs racePairs use cases against the end of what each names,
// and checks the outcome.
func runEndRace(t *testing.T, s Store, c endRace) {
	svc := newRaceServices(s)
	since, err := s.Events().LatestSeq(ctx, owner)
	must(t, err)
	pairs := newRacePairs(t, s)
	errs, wentFirst := make([]error, racePairs), make([]bool, racePairs)
	endErrs := make([]error, racePairs)
	raceSides(
		func(p int) { wentFirst[p], errs[p] = c.act(svc, pairs[p]) },
		func(p int) { endErrs[p] = svc.end(pairs[p], c.remove) })
	var first int
	for p := range pairs {
		if err := orNil(errs[p], endErrs[p]); err != nil {
			t.Fatalf("pair %d: %v", p, err)
		}
		if wentFirst[p] {
			first++
		}
	}
	if first == 0 || first == racePairs {
		t.Fatalf("%d of %d went first: both orders must occur", first, racePairs)
	}
	checkEnded(t, s, svc, pairs, c.remove, since)
}

func newRacePairs(t *testing.T, s Store) []racePair {
	t.Helper()
	out := make([]racePair, racePairs)
	for i := range out {
		mID, mKey, sID, sKey := keyed(t, s)
		p := racePair{machineID: mID, machineKey: mKey, sessionID: sID, sessionKey: sKey, artifactID: "t_" + sID}
		requestTarget(t, s, p.artifactID)
		requestTarget(t, s, p.artifactID+"_2")
		req, err := permission.NewRequest(permissiondomain.Viewer{Owner: owner, MachineID: mID, SessionID: sID}, p.artifactID, "", false, t0)
		must(t, err)
		must(t, s.Permission().CreateRequest(ctx, req))
		p.requestID = req.ID
		out[i] = p
	}
	return out
}

// checkEnded checks one round: every pair ended and its keys fail, no
// grant and no open request is left, and a machine rule was set before its
// machine's removal.
func checkEnded(t *testing.T, s Store, svc raceServices, pairs []racePair, remove bool, since int64) {
	t.Helper()
	for _, p := range pairs {
		wantEnded(t, s, p.machineID, p.sessionID, remove)
		if _, err := svc.access.Authenticate(ctx, p.sessionKey); !kernel.Is(err, kernel.KindUnauthorized) {
			t.Fatalf("session %s's key works after the end: %v", p.sessionID, err)
		}
		if remove {
			_, err := s.Access().GetAgentSessionByExternal(ctx, p.machineID, "claude-code", newSession)
			wantNotFound(t, err) // none is live
			set, err := s.Permission().GetArtifactSetting(ctx, owner, p.artifactID)
			if err != nil {
				t.Fatal(err)
			}
			if set.Rule.MachineID() != "" || (!set.Rule.Follows() && set.Rule.Kind() != permissiondomain.RuleOwnerOnly) {
				t.Fatalf("removed machine %s left rule %+v, want owner-only or none", p.machineID, set)
			}
		}
	}
	gs, err := s.Permission().ListGrants(ctx, owner, "")
	must(t, err)
	open, err := s.Permission().ListOpenRequests(ctx, owner, svc.clock.Now())
	must(t, err)
	if len(gs) != 0 || len(open) != 0 {
		t.Fatalf("left after the end: grants %+v, open requests %+v", gs, open)
	}
	evs, err := s.Events().ListEvents(ctx, owner, since, 100000)
	must(t, err)
	seq := map[string]int64{} // the event's seq, by kind and ref
	for _, e := range evs {
		seq[e.Kind+" "+e.RefID] = e.Seq
	}
	for _, p := range pairs {
		ruled, removed := seq[eventlogdomain.EventAccessChanged+" "+p.artifactID], seq[eventlogdomain.EventMachineChanged+" "+p.machineID]
		if ruled != 0 && (removed == 0 || ruled > removed) {
			t.Errorf("rule naming %s set at %d, after its removal at %d", p.machineID, ruled, removed)
		}
	}
}

// Two polls of each approved pairing at the same moment: one gets the
// machine's key, which works, and the other a Conflict.
func testPairClaimRace(t *testing.T, s Store) {
	svc := access.NewService(s.Access(), kernel.NewFakeClock(t0), eventlog.NewBus(0))
	pairings := make([]access.PairStartOutput, racePairs)
	for i := range pairings {
		start, err := svc.PairStart(ctx, fmt.Sprintf("vm-%d", i), access.PairOrigin{})
		must(t, err)
		_, err = svc.PairApprove(ctx, owner, start.Code, "")
		must(t, err)
		pairings[i] = start
	}
	keys, errs := make([]string, raceCalls), make([]error, raceCalls)
	parallel(func(i int) {
		out, err := svc.PairPoll(ctx, pairings[i/2].PairID, pairings[i/2].Secret)
		keys[i], errs[i] = out.MachineKey, err
	})
	for p := range pairings {
		a, b := 2*p, 2*p+1
		if (errs[a] == nil) == (errs[b] == nil) || !kernel.Is(orNil(errs[a], errs[b]), kernel.KindConflict) {
			t.Fatalf("pairing %d: %v and %v; want one key and one Conflict", p, errs[a], errs[b])
		}
		if _, err := svc.Authenticate(ctx, keys[a]+keys[b]); err != nil {
			t.Fatalf("pairing %d: the key handed out doesn't work: %v", p, err)
		}
	}
}

// An allow and a deny of one request at the same moment: exactly one wins,
// the other gets a Conflict, and a grant is left only on an allowed request.
// Both orders must occur.
func testDecideTwice(t *testing.T, s Store) {
	svc := newRaceServices(s)
	pairs := newRacePairs(t, s)
	allows, denies := make([]error, racePairs), make([]error, racePairs)
	raceSides(
		func(p int) {
			allows[p] = svc.perms.DecideRequest(ctx, owner, pairs[p].requestID, permissiondomain.DecisionAllowSession)
		},
		func(p int) {
			denies[p] = svc.perms.DecideRequest(ctx, owner, pairs[p].requestID, permissiondomain.DecisionDeny)
		})
	allowed := 0
	for i, p := range pairs {
		a, d := allows[i], denies[i]
		if (a == nil) == (d == nil) || !kernel.Is(orNil(a, d), kernel.KindConflict) {
			t.Fatalf("request %s: allow %v, deny %v; want one decision and one Conflict", p.requestID, a, d)
		}
		req, err := s.Permission().GetRequest(ctx, owner, p.requestID)
		must(t, err)
		gs, err := s.Permission().ListGrants(ctx, owner, p.artifactID)
		must(t, err)
		want := permissiondomain.RequestDenied
		if a == nil {
			want, allowed = permissiondomain.RequestAllowed, allowed+1
		}
		if req.Status != want || len(gs) > 1 || (len(gs) == 1) != (a == nil) {
			t.Fatalf("request %s %s (want %s) with grants %+v", p.requestID, req.Status, want, gs)
		}
	}
	if allowed == 0 || allowed == racePairs {
		t.Fatalf("%d of %d allowed: both orders must occur", allowed, racePairs)
	}
}

// orNil is whichever of a and b is not nil.
func orNil(a, b error) error {
	if a != nil {
		return a
	}
	return b
}
