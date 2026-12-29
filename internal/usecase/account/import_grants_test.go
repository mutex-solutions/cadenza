package account_test

import (
	"bytes"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// grantedArtifact makes an artifact one computer may open, by a reply that
// needs the grant, and returns the ids of the artifact and the grant.
func grantedArtifact(t *testing.T, e *testkit.Env, owner kernel.OwnerID) (artifact, grant string) {
	t.Helper()
	m := &accessdomain.Machine{ID: kernel.NewID("m"), Owner: owner, Name: "laptop", KeyHash: kernel.NewID("k"), CreatedAt: e.Clock.Now(), LastSeenAt: e.Clock.Now()}
	must(t, e.Store.Access().CreateMachine(ctx, m))
	d, err := e.Library.SaveDraft(ctx, owner, library.DraftInput{Title: "Plan", Body: "words"})
	must(t, err)
	pub, err := e.Library.PublishDraft(ctx, owner, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	reply := &library.Reply{ID: kernel.NewID("r"), Owner: owner, ThreadID: pub.ArtifactID, Kind: "note", Text: "see", CreatedAt: e.Clock.Now()}
	must(t, e.Store.Library().CreateReply(ctx, reply))
	g, err := permissiondomain.NewGrant(permissiondomain.GrantSpec{Owner: owner, ArtifactID: pub.ArtifactID,
		Scope: permissiondomain.ScopeMachine, SubjectID: m.ID, Origin: permissiondomain.OriginReply, ReplyID: reply.ID}, e.Clock.Now())
	must(t, err)
	must(t, e.Store.Permission().CreateGrant(ctx, g))
	return pub.ArtifactID, g.ID
}

// A deleted artifact comes back with its grants, whatever ids an import into
// another account brought meanwhile; the import keeps which reply needs which.
func TestImportGivesGrantsNewIDs(t *testing.T) {
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	moved, old := grantedArtifact(t, src, owner)
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, owner, &buf))

	e := testkit.New(t)
	ana, _ := e.Public(t)
	bob, _ := e.Member(t, "bob@example.com", account.RoleMember)
	deleted, kept := grantedArtifact(t, e, ana)
	must(t, e.Library.Delete(ctx, ana, deleted))
	same := func(column string) func(map[string]any) {
		return func(r map[string]any) {
			if r[column] != old {
				t.Fatalf("the export has the grant %v, want %s", r[column], old)
			}
			r[column] = kept
		}
	}
	file := editJSONL(t, editJSONL(t, buf.Bytes(), "grants", same("id")), "reply_grants", same("grant_id"))
	must(t, importInto(t, e, bob, file))
	must(t, e.Library.Restore(ctx, ana, deleted))

	for id, who := range map[string]kernel.OwnerID{deleted: ana, moved: bob} {
		gs, err := e.Store.Permission().ListGrants(ctx, who, id)
		must(t, err)
		if len(gs) != 1 || (gs[0].ID == kept) != (who == ana) {
			t.Errorf("%s has the grants %+v", who, gs)
		}
	}
	var out bytes.Buffer
	must(t, e.Accounts.Export(ctx, bob, &out))
	gs, err := e.Store.Permission().ListGrants(ctx, bob, moved)
	must(t, err)
	editJSONL(t, out.Bytes(), "reply_grants", func(r map[string]any) {
		if r["grant_id"] != gs[0].ID {
			t.Errorf("the reply needs the grant %v, want %s", r["grant_id"], gs[0].ID)
		}
	})
	if len(bytes.TrimSpace(zipEntry(t, out.Bytes(), "tables/reply_grants.jsonl"))) == 0 {
		t.Error("the reply no longer needs a grant")
	}
}
