package access_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/permission"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
)

// Revoking a session ends what it was given, in the same transaction, with
// an event each: its grants go and its open access requests close. Minting
// again with the same agent session id gets none of it back.
func TestRevokeEndsTheSessionsAccess(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	_, author := e.Session(t, e.Machine(t, "vm0"), "author")
	macKey := e.Machine(t, "macbook")
	_, reader := e.Session(t, macKey, "reader")
	ref := e.UploadAs(t, author, "a.html", media.TypeHTML, []byte("<p>a"))
	one, _ := e.Library.Show(ctx, author, spec.ShowInput{Title: "one", RetryID: "r1", Attachments: []spec.Attachment{{File: &ref}}})
	two, _ := e.Library.Show(ctx, author, spec.ShowInput{Title: "two", NewThread: true, RetryID: "r2", Attachments: []spec.Attachment{{File: &ref}}})
	if _, err := e.Permission.AddGrant(ctx, owner, spec.GrantInput{ArtifactID: one.ThreadID, Scope: spec.ScopeSession, SubjectID: reader.SessionID}); err != nil {
		t.Fatal(err)
	}
	v := permission.Viewer{Owner: owner, MachineID: reader.MachineID, SessionID: reader.SessionID}
	art := permission.Artifact{ID: two.ThreadID, Owner: owner, Author: permission.AuthorAgent, MachineID: author.MachineID, SessionID: author.SessionID}
	if out, err := e.Permission.Request(ctx, v, art, "need it"); err != nil || out.Status != spec.OpenWaiting {
		t.Fatalf("request: %+v %v", out, err)
	}
	before, _ := e.Store.Events().LatestSeq(ctx, owner)
	if err := e.Access.RevokeSession(ctx, owner, reader.SessionID); err != nil {
		t.Fatal(err)
	}
	if gs, _ := e.Permission.Grants(ctx, owner); len(gs.Grants) != 0 {
		t.Fatalf("a revoked session's grants must go: %+v", gs.Grants)
	}
	if rs, _ := e.Permission.Requests(ctx, owner); len(rs.Requests) != 0 {
		t.Fatalf("a revoked session's requests must close: %+v", rs.Requests)
	}
	evs, _ := e.Store.Events().ListEvents(ctx, owner, before, 10)
	kinds := map[string]bool{}
	for _, ev := range evs {
		kinds[ev.Kind] = true
	}
	if !kinds[spec.EventAccessRevoked] || !kinds[spec.EventAccessDecided] {
		t.Fatalf("events %+v", evs)
	}
	m, _ := e.Access.Authenticate(ctx, macKey)
	again, err := e.Access.MintSessionKey(ctx, m, spec.SessionKeyInput{Agent: "claude-code", AgentSessionID: "reader"})
	if err != nil || again.SessionID == reader.SessionID {
		t.Fatalf("minting again starts a new session: %+v %v", again, err)
	}
	if err := e.Access.RevokeSession(ctx, owner, "s_missing"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("missing session: %v", err)
	}
}

// Grants name live sessions and machines that aren't removed.
func TestCheckSubject(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	mk := e.Machine(t, "vm0")
	m, _ := e.Access.Authenticate(ctx, mk)
	_, a := e.Session(t, mk, "a")
	if err := e.Access.CheckSubject(ctx, owner, spec.ScopeSession, a.SessionID); err != nil {
		t.Fatal(err)
	}
	if err := e.Access.CheckSubject(ctx, owner, spec.ScopeMachine, m.MachineID); err != nil {
		t.Fatal(err)
	}
	if err := e.Access.RevokeSession(ctx, owner, a.SessionID); err != nil {
		t.Fatal(err)
	}
	if err := e.Access.RemoveMachine(ctx, owner, m.MachineID); err != nil {
		t.Fatal(err)
	}
	for scope, id := range map[string]string{spec.ScopeSession: a.SessionID, spec.ScopeMachine: m.MachineID} {
		if err := e.Access.CheckSubject(ctx, owner, scope, id); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s %s after removal: %v", scope, id, err)
		}
		if err := e.Access.CheckSubject(ctx, "o_other", scope, id); !kernel.Is(err, kernel.KindNotFound) {
			t.Errorf("%s of another owner: %v", scope, err)
		}
	}
}
