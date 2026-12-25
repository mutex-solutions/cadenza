package permission

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// reopen makes GetRequest return the request as it was before it closed: a
// decision that read it before another one committed.
func reopen(r *Request) { r.Status, r.DecidedAt = permissiondomain.RequestOpen, nil }

// An allow and a deny of one request at once: the one that read the request
// before the other committed gets a Conflict and changes nothing, so no
// grant is left on a denied request, and no denial on an allowed one.
func TestDecideAfterAnotherDecisionConflicts(t *testing.T) {
	for _, c := range []struct{ first, second, status string }{
		{permissiondomain.DecisionDeny, permissiondomain.DecisionAllow, permissiondomain.RequestDenied},
		{permissiondomain.DecisionAllowSession, permissiondomain.DecisionDeny, permissiondomain.RequestAllowed},
	} {
		f := newFixture()
		out, err := f.svc.Request(ctx, s3, canvas, "", false)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.svc.DecideRequest(ctx, owner, out.RequestID, c.first); err != nil {
			t.Fatal(err)
		}
		grants := len(f.store.grants)
		f.store.staleRead = reopen
		if err := f.svc.DecideRequest(ctx, owner, out.RequestID, c.second); !kernel.Is(err, kernel.KindConflict) {
			t.Fatalf("%s after %s: %v", c.second, c.first, err)
		}
		if got := f.store.requests[out.RequestID].Status; got != c.status || len(f.store.grants) != grants {
			t.Fatalf("%s after %s: status %s, %d grants", c.second, c.first, got, len(f.store.grants))
		}
	}
}

// Allowing a request for the machine after a revoke closed it (the request
// read before the revoke committed) is a Conflict and grants nothing.
func TestAllowAfterRevokeClosedTheRequest(t *testing.T) {
	f := newFixture()
	out, err := f.svc.Request(ctx, s3, canvas, "", false)
	if err != nil {
		t.Fatal(err)
	}
	f.store.dead = map[string]bool{s3.SessionID: true}
	f.store.requests[out.RequestID].Status = permissiondomain.RequestExpired // as revoking closes it
	f.store.staleRead = reopen
	if err := f.svc.DecideRequest(ctx, owner, out.RequestID, permissiondomain.DecisionAllow); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("allowing a closed request: %v", err)
	}
	if len(f.store.grants) != 0 || f.store.requests[out.RequestID].Status != permissiondomain.RequestExpired {
		t.Fatalf("grants %+v, status %s", f.store.grants, f.store.requests[out.RequestID].Status)
	}
}

// A grant names a session or a machine in its own scope only.
func TestGrantSubjectInItsScope(t *testing.T) {
	f := newFixture()
	for _, in := range []GrantInput{
		{ArtifactID: canvas.ID, Scope: permissiondomain.ScopeMachine, SubjectID: s1.SessionID},
		{ArtifactID: canvas.ID, Scope: permissiondomain.ScopeSession, SubjectID: s1.MachineID},
	} {
		if _, err := f.svc.AddGrant(ctx, owner, in); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s grant to %s: %v", in.Scope, in.SubjectID, err)
		}
	}
	if len(f.store.grants) != 0 {
		t.Fatalf("grants %+v", f.store.grants)
	}
}

// A session on a removed machine can't ask and is granted nothing.
func TestNoAccessForSessionsOfRemovedMachines(t *testing.T) {
	f := newFixture()
	out, err := f.svc.Request(ctx, s3, canvas, "", false)
	if err != nil {
		t.Fatal(err)
	}
	f.store.dead = map[string]bool{s3.MachineID: true}
	if _, err := f.svc.Request(ctx, s3, post, "", false); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("a removed machine's session asked: %v", err)
	}
	for _, d := range []string{permissiondomain.DecisionAllowSession, permissiondomain.DecisionAllow} {
		if err := f.svc.DecideRequest(ctx, owner, out.RequestID, d); !kernel.Is(err, kernel.KindNotFound) {
			t.Fatalf("%s for a removed machine: %v", d, err)
		}
	}
	in := GrantInput{ArtifactID: canvas.ID, Scope: permissiondomain.ScopeSession, SubjectID: s3.SessionID}
	if _, err := f.svc.AddGrant(ctx, owner, in); !kernel.Is(err, kernel.KindNotFound) || len(f.store.grants) != 0 {
		t.Fatalf("grant to a removed machine's session: %v %+v", err, f.store.grants)
	}
}

// Undo after an answer takes its permission back and puts the request back
// in the owner's list; undoing twice, or once it expired, is a Conflict.
func TestUndoDecisionReopensTheRequest(t *testing.T) {
	for _, d := range []string{permissiondomain.DecisionAllowSession, permissiondomain.DecisionAllow, permissiondomain.DecisionDeny} {
		f := newFixture()
		out, err := f.svc.Request(ctx, s3, canvas, "", false)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.svc.DecideRequest(ctx, owner, out.RequestID, d); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.UndoDecision(ctx, owner, out.RequestID); err != nil {
			t.Fatalf("undo %s: %v", d, err)
		}
		list, err := f.svc.Requests(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		if len(f.store.grants) != 0 || len(list.Requests) != 1 || list.Requests[0].ID != out.RequestID {
			t.Fatalf("after undo %s: grants %+v, requests %+v", d, f.store.grants, list.Requests)
		}
		if err := f.svc.UndoDecision(ctx, owner, out.RequestID); !kernel.Is(err, kernel.KindConflict) {
			t.Fatalf("undo of an open request: %v", err)
		}
		if err := f.svc.DecideRequest(ctx, owner, out.RequestID, d); err != nil {
			t.Fatalf("answering again after undo: %v", err)
		}
		f.clock.Advance(RequestTTL)
		if err := f.svc.UndoDecision(ctx, owner, out.RequestID); !kernel.Is(err, kernel.KindConflict) {
			t.Fatalf("undo after expiry: %v", err)
		}
	}
}

// The delete closed the artifact's requests; an answer given before it can't
// be undone into a request for an artifact that is gone.
func TestUndoDecisionOnADeletedArtifact(t *testing.T) {
	f := newFixture()
	out, err := f.svc.Request(ctx, s3, canvas, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DecideRequest(ctx, owner, out.RequestID, permissiondomain.DecisionDeny); err != nil {
		t.Fatal(err)
	}
	f.store.deleted = map[string]bool{canvas.ID: true}
	if err := f.svc.UndoDecision(ctx, owner, out.RequestID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("undo: %v", err)
	}
	if list, err := f.svc.Requests(ctx, owner); err != nil || len(list.Requests) != 0 {
		t.Fatalf("requests %+v %v", list.Requests, err)
	}
}
