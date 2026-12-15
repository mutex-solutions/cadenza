package library_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// An agent that opened another's artifact hears of its new versions in the
// inbox, once, and only while it can still read it (R19).
func TestInboxReportsNewVersionsOfWhatTheAgentRead(t *testing.T) {
	f := setup(t)
	_, reader := f.Session(t, f.mk, "session-2")
	first, _ := f.Library.Show(ctx, f.a, spec.ShowInput{Title: "Checkout copy rules", RetryID: "r1", Attachments: []spec.Attachment{f.progress(t)}})
	c, err := f.Library.ReadArtifact(ctx, reader, first.ThreadID)
	if err != nil || c.Version != 1 || len(c.Posts) != 1 {
		t.Fatalf("read: %+v %v", c, err)
	}
	// As `cadenza open` does once the files are saved.
	if err := f.Library.Acknowledge(ctx, reader, spec.AckInput{Versions: []spec.ArtifactVersion{{ArtifactID: first.ThreadID, Version: c.Version}}}); err != nil {
		t.Fatal(err)
	}
	if resp, _ := f.Library.Responses(ctx, reader); len(resp.Updates) != 0 {
		t.Fatalf("nothing new yet: %+v", resp.Updates)
	}
	f.postVersions(t, first.ThreadID, "r2", "r3")
	resp, err := f.Library.Responses(ctx, reader)
	if err != nil || len(resp.Updates) != 1 {
		t.Fatalf("updates %+v %v", resp, err)
	}
	u := resp.Updates[0]
	if u.ArtifactID != first.ThreadID || u.Version != 3 || u.Text != "Checkout copy rules: version 3" ||
		!strings.Contains(resp.NextStep, "Checkout copy rules: version 3") {
		t.Fatalf("update %+v, next step %q", u, resp.NextStep)
	}
	if mine, _ := f.Library.Responses(ctx, f.a); len(mine.Updates) != 0 {
		t.Fatal("its own posts are not news to the author")
	}
	toldOnce(t, f, reader, u.ArtifactVersion)

	// A new version of something the owner then hides is not reported.
	f.postVersions(t, first.ThreadID, "r4")
	if err := f.Permission.SetArtifactAccess(ctx, f.owner, first.ThreadID, permission.ArtifactAccessInput{Hidden: true}); err != nil {
		t.Fatal(err)
	}
	if hidden, _ := f.Library.Responses(ctx, reader); len(hidden.Updates) != 0 {
		t.Fatalf("hidden from the reader: %+v", hidden.Updates)
	}
}

// postVersions posts a new version to thread for each retry id.
func (f *fixture) postVersions(t *testing.T, thread string, retryIDs ...string) {
	t.Helper()
	for _, id := range retryIDs {
		if _, err := f.Library.Show(ctx, f.a, spec.ShowInput{Title: "Round " + id, ThreadID: thread, RetryID: id,
			Attachments: []spec.Attachment{f.progress(t)}}); err != nil {
			t.Fatal(err)
		}
	}
}

// toldOnce acknowledges v and checks the inbox stops reporting it, that an
// older version changes nothing, and that a bad version is refused.
func toldOnce(t *testing.T, f *fixture, reader library.Actor, v spec.ArtifactVersion) {
	t.Helper()
	if err := f.Library.Acknowledge(ctx, reader, spec.AckInput{Versions: []spec.ArtifactVersion{v}}); err != nil {
		t.Fatal(err)
	}
	if again, _ := f.Library.Responses(ctx, reader); len(again.Updates) != 0 {
		t.Fatal("told once")
	}
	if err := f.Library.Acknowledge(ctx, reader, spec.AckInput{Versions: []spec.ArtifactVersion{{ArtifactID: v.ArtifactID, Version: 1}}}); err != nil {
		t.Fatal(err)
	}
	if again, _ := f.Library.Responses(ctx, reader); len(again.Updates) != 0 {
		t.Fatal("an older version never lowers what the session knows")
	}
	if err := f.Library.Acknowledge(ctx, reader, spec.AckInput{Versions: []spec.ArtifactVersion{{ArtifactID: "", Version: 1}}}); err == nil {
		t.Fatal("a version without an artifact is refused")
	}
}
