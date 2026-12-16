package library_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// More than one page of rows filtered out (the session's own work) must not
// hide a readable artifact's update behind them.
func TestInboxUpdatesPagePastFilteredRows(t *testing.T) {
	f := setup(t)
	_, reader := f.Session(t, f.mk, "session-2")
	shared, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Shared plan", RetryID: "r1",
		Attachments: []library.AttachmentInput{f.progress(t)}})
	if err != nil {
		t.Fatal(err)
	}
	c, err := f.Library.ReadArtifact(ctx, reader, shared.ThreadID)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Library.Acknowledge(ctx, reader, library.AckInput{Versions: []library.ArtifactVersion{{
		ArtifactID: shared.ThreadID, Version: c.Version}}}); err != nil {
		t.Fatal(err)
	}
	// One readable update, older than the filtered own work below.
	f.postVersions(t, shared.ThreadID, "r2")

	// 50 newer rows that the reader owns (so the policy is not even asked):
	// they fill the first ArtifactUpdates page and must be skipped.
	for i := range 50 {
		f.Clock.Advance(time.Second)
		th := library.NewThread(reader, fmt.Sprintf("Own work %d", i), f.Clock.Now())
		th.NextSeq = 3 // two versions; the session knows version 1
		if err := f.Store.Library().CreateThread(ctx, th); err != nil {
			t.Fatal(err)
		}
		if err := f.Store.Library().RecordRead(ctx, f.owner, reader.SessionID,
			library.ReadVersion{ArtifactID: th.ID, Version: 1}, f.Clock.Now()); err != nil {
			t.Fatal(err)
		}
	}
	resp, err := f.Library.Responses(ctx, reader)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Updates) != 1 || resp.Updates[0].ArtifactID != shared.ThreadID || resp.Updates[0].Version != 2 {
		t.Fatalf("readable update behind filtered rows: %+v", resp.Updates)
	}
}
