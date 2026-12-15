package access_test

import (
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
// an event each: its grants go and its open access requests close. Minting
// again with the same agent session id gets none of it back.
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
	if out, err := e.Permission.Request(ctx, v, art, "need it"); err != nil || out.Status != permissiondomain.OpenWaiting {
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
	if err != nil || again.SessionID == reader.SessionID {
		t.Fatalf("minting again starts a new session: %+v %v", again, err)
	}
	if err := e.Access.RevokeSession(ctx, owner, "s_missing"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("missing session: %v", err)
	}
}
