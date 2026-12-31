package library_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// Deleting hides the artifact everywhere at once and takes its stars,
// grants, rule, open requests and draft with it.
func TestDeleteHidesEverywhere(t *testing.T) {
	f := setup(t)
	c := f.canvas(t, "Secret plan", "plan")
	file := f.Upload("plan.pdf", media.TypePDF, []byte("plan"))
	d, _ := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: c.ArtifactID, Title: "Secret plan", Body: "v2",
		Files: []media.FileRef{file}})
	kept := f.canvas(t, "Other plan", "other")
	_ = f.Library.Star(ctx, f.owner, c.ArtifactID)
	_ = f.Library.Star(ctx, f.owner, kept.ArtifactID)
	_, mac := f.Session(t, f.Machine(t, "macbook"), "mac-1")
	if _, err := f.Permission.AddGrant(ctx, f.owner, permission.GrantInput{ArtifactID: c.ArtifactID, Scope: permissiondomain.ScopeMachine,
		SubjectID: f.a.MachineID}); err != nil {
		t.Fatal(err)
	}
	if err := f.Permission.SetArtifactAccess(ctx, f.owner, c.ArtifactID, permission.ArtifactAccessInput{Rule: permissiondomain.RuleAllAgents}); err != nil {
		t.Fatal(err)
	}
	f.setLevel(t, permissiondomain.LevelOwnWork)
	_ = f.Permission.SetArtifactAccess(ctx, f.owner, c.ArtifactID, permission.ArtifactAccessInput{Rule: permissiondomain.RuleOwnerOnly})
	if out, err := f.Library.RequestAccess(ctx, mac, c.ArtifactID, "to read it", false); err != nil || out.Status != permissiondomain.OpenWaiting {
		t.Fatalf("a request waits: %+v %v", out, err)
	}

	if err := f.Library.Delete(ctx, f.owner, c.ArtifactID); err != nil {
		t.Fatal(err)
	}
	assertDeleted(t, f, c.ArtifactID, kept.ArtifactID, d.ID)
	if _, err := f.Library.RequestAccess(ctx, mac, c.ArtifactID, "again", false); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("to agents it does not exist: %v", err)
	}
	agents := f.post(t, "Checkout")
	if err := f.Library.Delete(ctx, f.owner, agents); err != nil {
		t.Fatalf("the owner deletes an agent's artifact too: %v", err)
	}
	if _, err := f.Library.ThreadView(ctx, f.owner, agents); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the agent's artifact is gone: %v", err)
	}
}

// assertDeleted checks that id is gone for the owner, with its grants,
// requests, draft and star, and that only kept is left in the library.
func assertDeleted(t *testing.T, f *fixture, id, kept, draft string) {
	t.Helper()
	if _, err := f.Library.ThreadView(ctx, f.owner, id); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("the owner no longer sees it: %v", err)
	}
	for _, q := range []library.Query{{}, {Archived: true}, {Q: "plan"}, {Starred: true}, {Who: librarydomain.WhoYours}} {
		p := f.page(t, q)
		if len(p.Items) != 1 || p.Items[0].ID != kept || p.Counts.Total != 1 || p.Counts.Starred != 1 {
			t.Fatalf("%+v: only the other canvas is left: %+v %+v", q, ids(p.Items), p.Counts)
		}
	}
	if gs, _ := f.Permission.Grants(ctx, f.owner); len(gs.Grants) != 0 {
		t.Fatalf("its grants go: %+v", gs)
	}
	if rs, _ := f.Permission.Requests(ctx, f.owner); len(rs.Requests) != 0 {
		t.Fatalf("its requests close: %+v", rs)
	}
	if _, err := f.Library.Draft(ctx, f.owner, draft); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("its draft goes: %v", err)
	}
	if err := f.Library.Star(ctx, f.owner, id); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("it can't be starred again: %v", err)
	}
	if err := f.Library.Delete(ctx, f.owner, id); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("deleting twice: %v", err)
	}
}

// Who can read the owner's artifacts: nothing below level 4 unless a rule or
// a grant opens them.
func TestWhoCanReadOwnerArtifacts(t *testing.T) {
	f := setup(t)
	up := f.upload(t, "Mockups", "m")
	for l := permissiondomain.LevelOwnWork; l <= permissiondomain.LevelAllAgents; l++ {
		f.setLevel(t, l)
		if readable(t, f, f.a, up.ArtifactID, kernel.KindForbidden) {
			t.Fatalf("level %d opened the owner's upload", l)
		}
	}
	f.setLevel(t, permissiondomain.LevelEverything)
	if !readable(t, f, f.a, up.ArtifactID, kernel.KindForbidden) {
		t.Fatal("level 4 opens it")
	}
	_ = f.Permission.SetArtifactAccess(ctx, f.owner, up.ArtifactID, permission.ArtifactAccessInput{Rule: permissiondomain.RuleOwnerOnly})
	if readable(t, f, f.a, up.ArtifactID, kernel.KindForbidden) {
		t.Fatal("Only you narrows level 4")
	}
	f.setLevel(t, permissiondomain.LevelSameMachine)
	_ = f.Permission.SetArtifactAccess(ctx, f.owner, up.ArtifactID, permission.ArtifactAccessInput{Rule: permissiondomain.RuleMachine, MachineID: f.a.MachineID})
	if !readable(t, f, f.a, up.ArtifactID, kernel.KindForbidden) {
		t.Fatal("a machine rule opens it below level 4")
	}
	if p := f.page(t, library.Query{Also: librarydomain.AlsoReadable}); len(p.Items) != 1 {
		t.Fatalf("it counts as readable beyond the level: %+v", p.Items)
	}
	_ = f.Permission.SetArtifactAccess(ctx, f.owner, up.ArtifactID, permission.ArtifactAccessInput{Rule: permissiondomain.RuleFollow, Hidden: true})
	if readable(t, f, f.a, up.ArtifactID, kernel.KindNotFound) {
		t.Fatal("Hidden looks missing")
	}
}

// Attaching one of your artifacts to a reply gives the agents on that
// agent's machine access to it, and tells the agent which.
func TestAttachToReplyGrantsTheMachine(t *testing.T) {
	f := setup(t)
	up := f.upload(t, "Brand guide", "guide")
	_, sibling := f.Session(t, f.mk, "session-2")
	_, mac := f.Session(t, f.Machine(t, "macbook"), "mac-1")
	thread := f.post(t, "Checkout")
	q, err := f.Library.Ask(ctx, f.a, library.AskInput{ThreadID: thread, Text: "Which colours?", RetryID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	if readable(t, f, f.a, up.ArtifactID, kernel.KindForbidden) {
		t.Fatal("level 2 does not cover the owner's upload")
	}
	ans, err := f.Library.Answer(ctx, f.owner, q.QuestionID, library.AnswerInput{Text: "See the guide",
		Artifacts: []string{up.ArtifactID, up.ArtifactID}})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		who   string
		agent library.Actor
		reads bool
	}{{"the asking agent", f.a, true}, {"its machine's other session", sibling, true}, {"another machine", mac, false}} {
		if readable(t, f, c.agent, up.ArtifactID, kernel.KindForbidden) != c.reads {
			t.Fatalf("%s reads it: %v", c.who, !c.reads)
		}
	}
	gs, _ := f.Permission.Grants(ctx, f.owner)
	if len(gs.Grants) != 1 || gs.Grants[0].Origin != permissiondomain.OriginReply || gs.Grants[0].ReplyID != ans.ReplyID ||
		gs.Grants[0].Scope != permissiondomain.ScopeMachine || gs.Grants[0].SubjectID != f.a.MachineID {
		t.Fatalf("one grant from the reply: %+v", gs)
	}
	in, err := f.Library.Responses(ctx, f.a)
	if err != nil || len(in.Items) != 1 || len(in.Items[0].Artifacts) != 1 || in.Items[0].Artifacts[0] != up.ArtifactID {
		t.Fatalf("the agent learns what was attached: %+v %v", in, err)
	}
	attachAgainKeepsOneGrant(t, f, thread, up.ArtifactID)
}

// attachAgainKeepsOneGrant attaches artifact to a note on thread again: the
// machine's grant stays the one it had.
func attachAgainKeepsOneGrant(t *testing.T, f *fixture, thread, artifact string) {
	t.Helper()
	posts, _ := f.Library.ThreadView(ctx, f.owner, thread)
	if _, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: posts.Posts[0].ID, Kind: librarydomain.ReplyNote, Text: "again",
		Artifacts: []string{artifact}}); err != nil {
		t.Fatal(err)
	}
	if gs, _ := f.Permission.Grants(ctx, f.owner); len(gs.Grants) != 1 {
		t.Fatalf("still one grant: %+v", gs)
	}
}

func TestAttachToReplyRefusals(t *testing.T) {
	f := setup(t)
	up := f.upload(t, "Brand guide", "guide")
	other := f.post(t, "Other work")
	thread := f.post(t, "Checkout")
	view, _ := f.Library.ThreadView(ctx, f.owner, thread)
	note := func(post string, ids ...string) error {
		_, err := f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: post, Kind: librarydomain.ReplyNote, Text: "see", Artifacts: ids})
		return err
	}
	if err := note(view.Posts[0].ID, other); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("an agent's work: %v", err)
	}
	if err := note(view.Posts[0].ID, "t_missing"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a missing artifact: %v", err)
	}
	hidden := f.upload(t, "Taken back", "t")
	_ = f.Library.SetPublished(ctx, f.owner, hidden.ArtifactID, false)
	if err := note(view.Posts[0].ID, hidden.ArtifactID); !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "unpublished") {
		t.Fatalf("an unpublished artifact: %v", err)
	}
	gone := f.upload(t, "Gone", "g")
	_ = f.Library.Delete(ctx, f.owner, gone.ArtifactID)
	if err := note(view.Posts[0].ID, gone.ArtifactID); !kernel.Is(err, kernel.KindConflict) || !strings.Contains(err.Error(), "deleted") {
		t.Fatalf("a deleted artifact: %v", err)
	}
	own, _ := f.Library.ThreadView(ctx, f.owner, up.ArtifactID)
	if err := note(own.Posts[0].ID, up.ArtifactID); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a note on your own upload has no agent to share with: %v", err)
	}
	m, err := f.Access.Machines(ctx, &accessdomain.Principal{Owner: f.owner})
	if err != nil || len(m.Machines) != 1 {
		t.Fatalf("machines %+v %v", m, err)
	}
	if err := f.Access.RemoveMachine(ctx, f.owner, m.Machines[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := note(view.Posts[0].ID, up.ArtifactID); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a removed machine gets no grant (R21): %v", err)
	}
	if gs, _ := f.Permission.Grants(ctx, f.owner); len(gs.Grants) != 0 {
		t.Fatalf("a refused reply grants nothing: %+v", gs)
	}
	if v, _ := f.Library.ThreadView(ctx, f.owner, thread); len(v.Replies) != 0 {
		t.Fatalf("and is not stored: %+v", v.Replies)
	}
}
