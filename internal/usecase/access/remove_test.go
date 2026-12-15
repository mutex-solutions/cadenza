package access_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// Removing a machine ends what it and its sessions were given, in the same
// transaction, with an event each: the grants to the machine and to its
// sessions go, and its sessions' open requests close. Another machine's
// grants stay, and the removed machine's sessions can't ask again.
func TestRemoveMachineEndsItsAccess(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	_, author := e.Session(t, e.Machine(t, "vm0"), "author")
	_, reader := e.Session(t, e.Machine(t, "macbook"), "reader")
	_, other := e.Session(t, e.Machine(t, "vm1"), "other")
	ref := e.UploadAs(t, author, "a.html", media.TypeHTML, []byte("<p>a"))
	one, _ := e.Library.Show(ctx, author, library.ShowInput{Title: "one", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
	two, _ := e.Library.Show(ctx, author, library.ShowInput{Title: "two", NewThread: true, RetryID: "r2", Attachments: []library.AttachmentInput{{File: &ref}}})
	for _, g := range []permission.GrantInput{
		{ArtifactID: one.ThreadID, Scope: permissiondomain.ScopeSession, SubjectID: reader.SessionID},
		{ArtifactID: one.ThreadID, Scope: permissiondomain.ScopeMachine, SubjectID: reader.MachineID},
		{ArtifactID: one.ThreadID, Scope: permissiondomain.ScopeMachine, SubjectID: other.MachineID},
	} {
		if _, err := e.Permission.AddGrant(ctx, owner, g); err != nil {
			t.Fatal(err)
		}
	}
	v := permission.Viewer{Owner: owner, MachineID: reader.MachineID, SessionID: reader.SessionID}
	art := permission.Artifact{ID: two.ThreadID, Owner: owner, Author: permission.AuthorAgent, MachineID: author.MachineID, SessionID: author.SessionID}
	if out, err := e.Permission.Request(ctx, v, art, "need it"); err != nil || out.Status != permissiondomain.OpenWaiting {
		t.Fatalf("request: %+v %v", out, err)
	}
	before, _ := e.Store.Events().LatestSeq(ctx, owner)
	if err := e.Access.RemoveMachine(ctx, owner, reader.MachineID); err != nil {
		t.Fatal(err)
	}
	if gs, _ := e.Permission.Grants(ctx, owner); len(gs.Grants) != 1 || gs.Grants[0].SubjectID != other.MachineID {
		t.Fatalf("only another machine's grant stays: %+v", gs.Grants)
	}
	if rs, _ := e.Permission.Requests(ctx, owner); len(rs.Requests) != 0 {
		t.Fatalf("a removed machine's requests close: %+v", rs.Requests)
	}
	evs, _ := e.Store.Events().ListEvents(ctx, owner, before, 10)
	counts := map[string]int{}
	for _, ev := range evs {
		counts[ev.Kind]++
	}
	if counts[eventlogdomain.EventAccessRevoked] != 2 || counts[eventlogdomain.EventAccessDecided] != 1 || counts[spec.EventMachineChanged] != 1 {
		t.Fatalf("events %+v", evs)
	}
	if _, err := e.Permission.Request(ctx, v, art, "again"); !kernel.Is(err, kernel.KindUnauthorized) {
		t.Fatalf("a removed machine's session asked: %v", err)
	}
	if err := e.Access.RemoveMachine(ctx, owner, reader.MachineID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("removing twice: %v", err)
	}
}
