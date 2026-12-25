package library_test

import (
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestSnapshotIsTheLatestVersion(t *testing.T) {
	f := setup(t)
	first, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", Summary: "one", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", Summary: "two", ThreadID: first.ThreadID, RetryID: "r2", Attachments: []library.AttachmentInput{f.uiChange(t)}}); err != nil {
		t.Fatal(err)
	}
	snap, err := f.Library.Snapshot(ctx, f.owner, first.ThreadID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Version != 2 || snap.Summary != "two" || snap.Kind != librarydomain.KindPost || len(snap.Files) != 2 {
		t.Fatalf("snapshot %+v", snap)
	}
	if v, err := f.Library.LatestVersion(ctx, f.owner, first.ThreadID); err != nil || v != 2 {
		t.Fatalf("latest %d %v", v, err)
	}
	if _, err := f.Library.Snapshot(ctx, f.owner, "t_missing", 0); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("missing: %v", err)
	}
}

func TestSnapshotSelectsRequestedVersion(t *testing.T) {
	f := setup(t)
	first, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", Summary: "one", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", Summary: "two", ThreadID: first.ThreadID, RetryID: "r2", Attachments: []library.AttachmentInput{f.uiChange(t)}}); err != nil {
		t.Fatal(err)
	}
	snap, err := f.Library.Snapshot(ctx, f.owner, first.ThreadID, 1)
	if err != nil || snap.Version != 1 || snap.Summary != "one" {
		t.Fatalf("version 1: %+v %v", snap, err)
	}
	agentSnap, err := f.Library.AgentSnapshot(ctx, f.a, first.ThreadID)
	if err != nil || agentSnap.Version != 2 || agentSnap.Summary != "two" {
		t.Fatalf("agent latest: %+v %v", agentSnap, err)
	}
	if _, err := f.Library.Snapshot(ctx, f.owner, first.ThreadID, 3); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("missing version: %v", err)
	}
	if _, err := f.Library.Snapshot(ctx, f.owner, first.ThreadID, -1); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("negative version: %v", err)
	}
}

// A frozen older version carries its own title, not the newest version's.
func TestSnapshotUsesChosenVersionTitle(t *testing.T) {
	f := setup(t)
	first := f.canvas(t, "First plan", "one")
	d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: first.ArtifactID, Title: "Second plan", Body: "two"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID}); err != nil {
		t.Fatal(err)
	}
	snap, err := f.Library.Snapshot(ctx, f.owner, first.ArtifactID, 1)
	if err != nil || snap.Title != "First plan" || snap.Version != 1 {
		t.Fatalf("old version snapshot %+v %v", snap, err)
	}
	latest, err := f.Library.Snapshot(ctx, f.owner, first.ArtifactID, 2)
	if err != nil || latest.Title != "Second plan" || latest.Version != 2 {
		t.Fatalf("latest snapshot %+v %v", latest, err)
	}
}

// The latest snapshot follows the thread's current title (a rename), while an
// older explicit version keeps its own recorded title.
func TestRenamedCanvasSnapshotUsesCurrentTitle(t *testing.T) {
	f := setup(t)
	c := f.canvas(t, "Secret codename", "one")
	d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: c.ArtifactID, Title: "Second name", Body: "two"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID}); err != nil {
		t.Fatal(err)
	}
	if err := f.Library.Rename(ctx, f.owner, c.ArtifactID, "Public name"); err != nil {
		t.Fatal(err)
	}
	latest, err := f.Library.Snapshot(ctx, f.owner, c.ArtifactID, 0)
	if err != nil || latest.Title != "Public name" || latest.Version != 2 {
		t.Fatalf("renamed latest snapshot %+v %v", latest, err)
	}
	older, err := f.Library.Snapshot(ctx, f.owner, c.ArtifactID, 1)
	if err != nil || older.Title != "Secret codename" {
		t.Fatalf("explicit older version title %+v %v", older, err)
	}
	latestExplicit, err := f.Library.Snapshot(ctx, f.owner, c.ArtifactID, 2)
	if err != nil || latestExplicit.Title != "Public name" {
		t.Fatalf("explicit latest version title %+v %v", latestExplicit, err)
	}
}

// Multi-round agent work: the latest snapshot uses the thread title, while
// an older explicit version uses that round's title.
func TestAgentRoundsSnapshotTitles(t *testing.T) {
	f := setup(t)
	first, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", Summary: "one", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if err != nil {
		t.Fatal(err)
	}
	for _, round := range []struct{ title, summary, retry string }{
		{"Round 2", "two", "r2"},
		{"Final", "three", "r3"},
	} {
		if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: round.title, Summary: round.summary, ThreadID: first.ThreadID,
			RetryID: round.retry, Attachments: []library.AttachmentInput{f.uiChange(t)}}); err != nil {
			t.Fatal(err)
		}
	}
	latest, err := f.Library.Snapshot(ctx, f.owner, first.ThreadID, 0)
	if err != nil || latest.Title != "Plan" || latest.Version != 3 || latest.Summary != "three" {
		t.Fatalf("latest agent round %+v %v", latest, err)
	}
	older, err := f.Library.Snapshot(ctx, f.owner, first.ThreadID, 2)
	if err != nil || older.Title != "Round 2" || older.Version != 2 {
		t.Fatalf("older agent round %+v %v", older, err)
	}
}

func TestDecisionDoesNotChangeLatestWorkTitle(t *testing.T) {
	f := setup(t)
	id := f.post(t, "Checkout")
	f.postTo(t, id, "Round 2")
	decision := library.AttachmentInput{Template: library.DecisionTemplate, Data: []byte(`{"what":"Ship it?","why":"Tests pass."}`)}
	_, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Ship it?", ThreadID: id, RetryID: "r3", Attachments: []library.AttachmentInput{decision}})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := f.Library.Snapshot(ctx, f.owner, id, 2)
	if err != nil || snap.Title != "Checkout" {
		t.Fatalf("link for round 2: %q, %v", snap.Title, err)
	}
	for _, version := range []int{2, 3, 0} {
		file, err := f.Library.Export(ctx, f.owner, id, version)
		if err != nil || file.Title != snap.Title {
			t.Errorf("export %d: %q, %v; want %q", version, file.Title, err, snap.Title)
		}
	}
}

func TestAgentSnapshotChecksPermission(t *testing.T) {
	f := setup(t)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Mine", Summary: "x", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := f.Library.AgentSnapshot(ctx, f.a, out.ThreadID)
	if err != nil || snap.Version != 1 {
		t.Fatalf("the agent's own work: %+v %v", snap, err)
	}
	other := f.Machine(t, "vm-04")
	_, b := f.Session(t, other, "session-2")
	if _, err := f.Library.AgentSnapshot(ctx, b, out.ThreadID); err == nil {
		t.Fatal("another machine's agent reads it")
	}
	if _, err := f.Library.AgentSnapshot(ctx, f.a, "t_missing"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("missing: %v", err)
	}
}

func TestSnapshotRefusesAStandaloneDecision(t *testing.T) {
	f := setup(t)
	q, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Delete the old logs?", Why: "the disk is 95% full",
		IfYes: "I delete logs older than 30 days", IfNo: "I leave them", RetryID: "d1"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Library.Snapshot(ctx, f.owner, q.ThreadID, 0)
	if !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("decision snapshot: %v", err)
	}
}

// A copy says what the artifact is, so a request to share a canvas is not
// called a post.
func TestSnapshotKeepsTheKind(t *testing.T) {
	f := setup(t)
	c := f.canvas(t, "Notes", "one")
	snap, err := f.Library.Snapshot(ctx, f.owner, c.ArtifactID, 0)
	if err != nil || snap.Kind != librarydomain.KindCanvas {
		t.Fatalf("canvas snapshot %+v %v", snap, err)
	}
}

// An artifact that only holds a question has nothing to share; the hint says
// when it will.
func TestAQuestionAloneCannotBeShared(t *testing.T) {
	f := setup(t)
	out, err := f.Library.Ask(ctx, f.a, library.AskInput{Text: "Ship?", Why: "ready", IfYes: "I ship", IfNo: "I wait", RetryID: "q"})
	mustOK(t, err)
	_, err = f.Library.AgentSnapshot(ctx, f.a, out.ThreadID)
	wantKind(t, "sharing it", err, kernel.KindConflict, "only holds a question")
	wantKind(t, "the hint", err, kernel.KindConflict, "share it once it has a version")
}
