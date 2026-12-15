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
	if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", Summary: "two", RetryID: "r2", Attachments: []library.AttachmentInput{f.uiChange(t)}}); err != nil {
		t.Fatal(err)
	}
	snap, err := f.Library.Snapshot(ctx, f.owner, first.ThreadID)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Version != 2 || snap.Summary != "two" || snap.Kind != librarydomain.KindPost || snap.Author != "Claude Code" ||
		len(snap.Files) != 2 || snap.Own {
		t.Fatalf("snapshot %+v", snap)
	}
	if v, err := f.Library.LatestVersion(ctx, f.owner, first.ThreadID); err != nil || v != 2 {
		t.Fatalf("latest %d %v", v, err)
	}
	if _, err := f.Library.Snapshot(ctx, f.owner, "t_missing"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("missing: %v", err)
	}
}

func TestAgentSnapshotChecksPermission(t *testing.T) {
	f := setup(t)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Mine", Summary: "x", RetryID: "r1", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := f.Library.AgentSnapshot(ctx, f.a, out.ThreadID)
	if err != nil || !snap.Own {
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
