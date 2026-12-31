package access_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// Revoking a session ends what it was given, in the same transaction, with
// an event each: its grants go and its open access requests close. Its agent
// session id gets no new key from the machine's pairing.
func TestRevokeEndsTheSessionsAccess(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	_, author := e.Session(t, e.Machine(t, "vm0"), "author")
	macKey := e.Machine(t, "macbook")
	_, reader := e.Session(t, macKey, "reader")
	ref := e.UploadAs(t, author, "a.html", media.TypeHTML, []byte("<p>a"))
	one, _ := e.Library.Show(ctx, author, library.ShowInput{Title: "one", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
	two, _ := e.Library.Show(ctx, author, library.ShowInput{Title: "two", NewThread: true, RetryID: "r2", Attachments: []library.AttachmentInput{{File: &ref}}})
	if _, err := e.Permission.AddGrant(ctx, owner, permission.GrantInput{ArtifactID: one.ThreadID, Scope: permissiondomain.ScopeSession, SubjectID: reader.SessionID}); err != nil {
		t.Fatal(err)
	}
	v := permissiondomain.Viewer{Owner: owner, MachineID: reader.MachineID, SessionID: reader.SessionID}
	art := permissiondomain.Artifact{ID: two.ThreadID, Owner: owner, Author: permissiondomain.AuthorAgent, MachineID: author.MachineID, SessionID: author.SessionID}
	if out, err := e.Permission.Request(ctx, v, art, "need it", false); err != nil || out.Status != permissiondomain.OpenWaiting {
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
	if !kinds[eventlogdomain.EventAccessRevoked] || !kinds[eventlogdomain.EventAccessDecided] {
		t.Fatalf("events %+v", evs)
	}
	m, _ := e.Access.Authenticate(ctx, macKey)
	again, err := e.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: "reader"})
	if !kernel.Is(err, kernel.KindUnauthorized) || again.SessionKey != "" {
		t.Fatalf("a revoked session gets no new key: %+v %v", again, err)
	}
	if err := e.Access.RevokeSession(ctx, owner, "s_missing"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("missing session: %v", err)
	}
}

// Every revoke says once that the session's machine changed, also when the
// session held no access: the apps read what they show of it again.
func TestRevokeSaysTheMachineChanged(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	_, s := e.Session(t, e.Machine(t, "vm-03"), "abc")
	before, err := e.Store.Events().LatestSeq(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second finds it revoked and changes nothing
		if err := e.Access.RevokeSession(ctx, owner, s.SessionID); err != nil {
			t.Fatal(err)
		}
	}
	evs, err := e.Store.Events().ListEvents(ctx, owner, before, 10)
	if err != nil || len(evs) != 1 || evs[0].Kind != eventlogdomain.EventMachineChanged || evs[0].RefID != s.MachineID {
		t.Fatalf("want one machine.changed for %s: %+v %v", s.MachineID, evs, err)
	}
	if ms, err := e.Access.Machines(ctx, person(owner)); err != nil || len(ms.Machines) != 1 {
		t.Fatalf("the machine stays: %+v %v", ms, err)
	}
}

// A revoke holds for the agent session id on that machine: the machine's key
// mints nothing for it, however often it asks, and the session stays out of
// the list. Other sessions on the machine carry on, and pairing the computer
// again lets the same agent session id start fresh.
func TestRevokedSessionStaysRevoked(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	mk := e.Machine(t, "vm-03")
	key, s := e.Session(t, mk, "abc")
	_, other := e.Session(t, mk, "other")
	if err := e.Access.RevokeSession(ctx, owner, s.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.Authenticate(ctx, key); !kernel.Is(err, kernel.KindUnauthorized) || !strings.Contains(err.Error(), "revoked it in Settings → Devices") {
		t.Fatalf("the revoked key must say it was revoked, and where: %v", err)
	}
	m, _ := e.Access.Authenticate(ctx, mk)
	for range 2 {
		out, err := e.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: "abc"})
		if !kernel.Is(err, kernel.KindUnauthorized) || !strings.Contains(err.Error(), "revoked") || out != (access.SessionKeyOutput{}) {
			t.Fatalf("a revoked session must get no key: %+v %v", out, err)
		}
	}
	if list, _ := e.Access.Sessions(ctx, person(owner)); len(list.Sessions) != 1 || list.Sessions[0].ID != other.SessionID {
		t.Fatalf("the revoked session must not come back: %+v", list.Sessions)
	}
	if again, err := e.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: "other"}); err != nil || again.SessionID != other.SessionID {
		t.Fatalf("other sessions keep their keys: %+v %v", again, err)
	}
	// Another agent with the same session id is another session.
	if _, err := e.Access.MintSessionKey(ctx, m, access.SessionKeyInput{Agent: "codex", AgentSessionID: "abc"}); err != nil {
		t.Fatalf("another agent's session: %v", err)
	}
	paired, _ := e.Access.Authenticate(ctx, e.Machine(t, "vm-03"))
	fresh, err := e.Access.MintSessionKey(ctx, paired, access.SessionKeyInput{Agent: "claude-code", AgentSessionID: "abc"})
	if err != nil || fresh.SessionID == s.SessionID {
		t.Fatalf("pairing again starts the session fresh: %+v %v", fresh, err)
	}
}
