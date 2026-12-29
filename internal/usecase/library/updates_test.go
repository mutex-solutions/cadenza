package library_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// An agent that opened another's artifact hears of its new versions in the
// inbox, once, and only while it can still read it.
func TestInboxReportsNewVersionsOfWhatTheAgentRead(t *testing.T) {
	f := setup(t)
	_, reader := f.Session(t, f.mk, "session-2")
	first, _ := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Checkout copy rules", RetryID: "r1", Attachments: []library.AttachmentInput{f.progress(t)}})
	c, err := f.Library.ReadArtifact(ctx, reader, first.ThreadID, "")
	if err != nil || c.Version != 1 || len(c.Posts) != 1 {
		t.Fatalf("read: %+v %v", c, err)
	}
	// As `cadenza open` does once the files are saved.
	if err := f.Library.Acknowledge(ctx, reader, library.AckInput{Versions: []library.ArtifactVersion{{ArtifactID: first.ThreadID, Version: c.Version}}}); err != nil {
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
		!strings.Contains(resp.NextStep, `"Checkout copy rules": version 3`) {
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

// A question asked on the artifact has a number of its own but is no version:
// the list and the inbox name the version that opening gives, and a question
// alone is no news.
func TestAQuestionIsNoNewVersion(t *testing.T) {
	f := setup(t)
	_, reader := f.Session(t, f.mk, "session-2")
	first := showRound(t, f, "", "r1", false)
	ask := func(id string) {
		t.Helper()
		_, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "OK?", ThreadID: first.ThreadID, RetryID: id, Attachments: []library.AttachmentInput{
			{Template: library.DecisionTemplate, Data: []byte(`{"what":"OK?","why":"check","if_yes":"go","if_no":"stop"}`)}}})
		mustOK(t, err)
	}
	mustOK(t, f.Library.Acknowledge(ctx, reader, library.AckInput{Versions: []library.ArtifactVersion{{ArtifactID: first.ThreadID, Version: 1}}}))
	ask("q1")
	resp, err := f.Library.Responses(ctx, reader)
	mustOK(t, err)
	if len(resp.Updates) != 0 {
		t.Fatalf("a question is told as a new version: %+v", resp.Updates)
	}
	f.postVersions(t, first.ThreadID, "r2") // number 3
	ask("q2")
	opened, err := f.Library.ReadArtifact(ctx, reader, first.ThreadID, "")
	mustOK(t, err)
	list, err := f.Library.Artifacts(ctx, reader)
	mustOK(t, err)
	if resp, err = f.Library.Responses(ctx, reader); err != nil || len(resp.Updates) != 1 {
		t.Fatalf("updates %+v %v", resp.Updates, err)
	}
	if opened.Version != 3 || list.Artifacts[0].Version != opened.Version || resp.Updates[0].Version != opened.Version {
		t.Fatalf("opening gives version %d, the list %d, the inbox %d", opened.Version, list.Artifacts[0].Version, resp.Updates[0].Version)
	}
	toldOnce(t, f, reader, resp.Updates[0].ArtifactVersion)
}

// The version an agent adds to another's artifact is known to it as soon as it
// is stored, without a word from the agent; one that somebody adds is news.
func TestInboxLeavesOutTheVersionTheAgentAdded(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	mustOK(t, f.Library.Acknowledge(ctx, f.ed, library.AckInput{Versions: []library.ArtifactVersion{{ArtifactID: f.art, Version: 1}}}))
	told := func() []int {
		t.Helper()
		resp, err := f.Library.Responses(ctx, f.ed)
		mustOK(t, err)
		var versions []int
		for _, u := range resp.Updates {
			versions = append(versions, u.Version)
		}
		return versions
	}
	_, err := f.post(f.ed, "v2", 1)
	mustOK(t, err)
	if got := told(); len(got) != 0 {
		t.Fatalf("the inbox tells of versions %v, the agent's own", got)
	}
	_, err = f.post(f.a, "v3", 2)
	mustOK(t, err)
	if _, err = f.post(f.ed, "late", 2); err == nil {
		t.Fatal("a post over an unseen version was taken")
	}
	_, err = f.post(f.ed, "v2", 1) // sent again
	mustOK(t, err)
	if got := told(); !slices.Equal(got, []int{3}) {
		t.Fatalf("the inbox tells of versions %v, want the maker's 3", got)
	}
}

// postVersions posts a new version to thread for each retry id.
func (f *fixture) postVersions(t *testing.T, thread string, retryIDs ...string) {
	t.Helper()
	for _, id := range retryIDs {
		if _, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Round " + id, ThreadID: thread, RetryID: id,
			Attachments: []library.AttachmentInput{f.progress(t)}}); err != nil {
			t.Fatal(err)
		}
	}
}

// toldOnce acknowledges v and checks the inbox stops reporting it, that an
// older version changes nothing, and that a bad version is refused.
func toldOnce(t *testing.T, f *fixture, reader library.Actor, v library.ArtifactVersion) {
	t.Helper()
	if err := f.Library.Acknowledge(ctx, reader, library.AckInput{Versions: []library.ArtifactVersion{v}}); err != nil {
		t.Fatal(err)
	}
	if again, _ := f.Library.Responses(ctx, reader); len(again.Updates) != 0 {
		t.Fatal("told once")
	}
	if err := f.Library.Acknowledge(ctx, reader, library.AckInput{Versions: []library.ArtifactVersion{{ArtifactID: v.ArtifactID, Version: 1}}}); err != nil {
		t.Fatal(err)
	}
	if again, _ := f.Library.Responses(ctx, reader); len(again.Updates) != 0 {
		t.Fatal("an older version never lowers what the session knows")
	}
	if err := f.Library.Acknowledge(ctx, reader, library.AckInput{Versions: []library.ArtifactVersion{{ArtifactID: "", Version: 1}}}); err == nil {
		t.Fatal("a version without an artifact is refused")
	}
}
