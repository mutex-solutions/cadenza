package storetest

import (
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/access"
	"github.com/mutex-solutions/cadenza/internal/eventlog"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/permission"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// SubjectLive answers for live sessions and machines that aren't removed,
// per owner, inside a transaction as outside one.
func testSubjectLive(t *testing.T, s Store) {
	mID, sID := seed(t, s)
	r := s.Permission()
	live := func(o kernel.OwnerID, scope, id string) bool {
		t.Helper()
		var ok bool
		must(t, r.InTx(ctx, func(tx permission.Repo) error {
			var err error
			ok, err = tx.SubjectLive(ctx, o, scope, id)
			return err
		}))
		return ok
	}
	if !live(owner, spec.ScopeSession, sID) || !live(owner, spec.ScopeMachine, mID) {
		t.Fatal("a new session and machine are live")
	}
	for _, c := range [][3]string{{"o_2", spec.ScopeSession, sID}, {"o_2", spec.ScopeMachine, mID},
		{string(owner), spec.ScopeSession, "s_missing"}, {string(owner), spec.ScopeMachine, "m_missing"},
		{string(owner), spec.ScopeSession, mID}, {string(owner), spec.ScopeMachine, sID}} {
		if live(kernel.OwnerID(c[0]), c[1], c[2]) {
			t.Errorf("%s %s of %s is not live", c[1], c[2], c[0])
		}
	}
	if _, err := r.SubjectLive(ctx, owner, "team", sID); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("unknown scope: %v", err)
	}
	a := s.Access()
	now := t0.Add(time.Hour)
	as, err := a.GetAgentSession(ctx, owner, sID)
	must(t, err)
	as.RevokedAt = &now
	must(t, a.UpdateAgentSession(ctx, as))
	m, err := a.GetMachine(ctx, owner, mID)
	must(t, err)
	m.RemovedAt = &now
	must(t, a.UpdateMachine(ctx, m))
	if live(owner, spec.ScopeSession, sID) || live(owner, spec.ScopeMachine, mID) {
		t.Fatal("a revoked session and a removed machine are not live")
	}
}

// racePairs is how many decisions race an ending in testDecideRaces.
const racePairs = raceCalls / 2

// Allowing a request at the same moment as the owner revokes the session
// (or removes the machine) it names never grants to it once it ended (R100):
// a revoked session keeps no grant, and a grant to a removed machine was
// made before the removal. Neither side deadlocks: both take the machine's
// request lock before they read or write what the other checks. On Postgres they really run in
// parallel; on SQLite in memory they serialize on its one connection, and a
// read outside the transaction would hang (#46).
func testDecideRaces(t *testing.T, s Store) {
	for _, c := range []struct {
		name, decision string
		end            func(acc *access.Service, mID, sID string) error
	}{
		{"revoke", spec.DecisionAllowSession, func(acc *access.Service, _, sID string) error { return acc.RevokeSession(ctx, owner, sID) }},
		{"remove", spec.DecisionAllow, func(acc *access.Service, mID, _ string) error { return acc.RemoveMachine(ctx, owner, mID) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			clock, bus := kernel.NewFakeClock(t0), eventlog.NewBus(0)
			acc := access.NewService(s.Access(), clock, bus)
			perms := permission.NewService(permission.Deps{Store: s.Permission(), Clock: clock, Publisher: bus})
			mIDs, sIDs, reqIDs := raceRequests(t, s, c.name)
			errs := make([]error, raceCalls)
			parallel(func(i int) {
				p := i / 2
				if i%2 == 0 {
					errs[i] = perms.DecideRequest(ctx, owner, reqIDs[p], c.decision)
				} else {
					errs[i] = c.end(acc, mIDs[p], sIDs[p])
				}
			})
			for i, err := range errs {
				decided := i%2 == 0 && (kernel.Is(err, kernel.KindNotFound) || kernel.Is(err, kernel.KindConflict))
				if err != nil && !decided {
					t.Fatalf("call %d: %v", i, err)
				}
			}
			grantedBeforeEnd(t, s, c.name == "revoke")
		})
	}
}

// raceRequests stores racePairs machines, each with a live session and an
// open request from it.
func raceRequests(t *testing.T, s Store, prefix string) (mIDs, sIDs, reqIDs []string) {
	t.Helper()
	for i := range racePairs {
		m := &access.Machine{ID: fmt.Sprintf("m_%s_%d", prefix, i), Owner: owner, Name: "vm", KeyHash: kernel.NewID("k"),
			CreatedAt: t0, LastSeenAt: t0}
		must(t, s.Access().CreateMachine(ctx, m))
		sID := fmt.Sprintf("s_%s_%d", prefix, i)
		liveSession(t, s, m.ID, sID)
		req, err := permission.NewRequest(permission.Viewer{Owner: owner, MachineID: m.ID, SessionID: sID}, "t_"+prefix, "", t0)
		must(t, err)
		must(t, s.Permission().CreateRequest(ctx, req))
		mIDs, sIDs, reqIDs = append(mIDs, m.ID), append(sIDs, sID), append(reqIDs, req.ID)
	}
	return mIDs, sIDs, reqIDs
}

// grantedBeforeEnd checks that every grant still stored was made before its
// subject ended, by the order of their events; with none, no grant may be
// left at all.
func grantedBeforeEnd(t *testing.T, s Store, none bool) {
	t.Helper()
	gs, err := s.Permission().ListGrants(ctx, owner, "")
	must(t, err)
	if none && len(gs) != 0 {
		t.Fatalf("grants of revoked sessions: %+v", gs)
	}
	evs, err := s.Events().ListEvents(ctx, owner, 0, 10000)
	must(t, err)
	seq := map[string]int64{} // the event's seq, by kind and ref
	for _, e := range evs {
		seq[e.Kind+" "+e.RefID] = e.Seq
	}
	for _, g := range gs {
		granted, ended := seq[spec.EventAccessGranted+" "+g.ID], seq[spec.EventMachineChanged+" "+g.SubjectID]
		if granted == 0 || ended == 0 || granted > ended {
			t.Errorf("grant %s to %s: granted at %d, ended at %d", g.ID, g.SubjectID, granted, ended)
		}
	}
}
