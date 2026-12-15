package storetest

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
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
	_, other := seedOn(t, s, mID)
	if _, err := a.RevokeAgentSession(ctx, owner, sID, now); err != nil {
		t.Fatal(err)
	}
	if live(owner, spec.ScopeSession, sID) || !live(owner, spec.ScopeSession, other) {
		t.Fatal("a revoked session is not live; the others on its machine are")
	}
	must(t, a.RemoveMachine(ctx, owner, mID, now))
	if live(owner, spec.ScopeMachine, mID) || live(owner, spec.ScopeSession, other) {
		t.Fatal("a removed machine is not live, nor its sessions")
	}
	if ok, _ := r.SessionLive(ctx, owner, other); ok {
		t.Fatal("a session of a removed machine is not live")
	}
}
