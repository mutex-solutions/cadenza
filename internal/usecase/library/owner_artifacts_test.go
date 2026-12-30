package library_test

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
)

// upload adds a file the owner uploaded as one artifact.
func (f *fixture) upload(t *testing.T, title string, data string) library.PublishOutput {
	t.Helper()
	f.Clock.Advance(time.Second)
	ref := f.Upload("mockup.pdf", media.TypePDF, []byte(data))
	out, err := f.Library.Upload(ctx, f.owner, library.UploadArtifactInput{Title: title, Files: []media.FileRef{ref}})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// canvas saves a draft of a new canvas and publishes it as version 1.
func (f *fixture) canvas(t *testing.T, title, body string) library.PublishOutput {
	t.Helper()
	f.Clock.Advance(time.Second)
	d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: title, Body: body})
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (f *fixture) setLevel(t *testing.T, level int) {
	t.Helper()
	if _, err := f.Permission.SetLevel(ctx, f.owner, level); err != nil {
		t.Fatal(err)
	}
}

// readable reports whether agent a may read the artifact, and that a
// refusal is "ask" (403) or "not found" (404) as expected.
func readable(t *testing.T, f *fixture, a library.Actor, id string, refused kernel.Kind) bool {
	t.Helper()
	_, err := f.Library.ReadArtifact(ctx, a, id, "")
	if err == nil {
		return true
	}
	if !kernel.Is(err, refused) {
		t.Fatalf("reading %s: %v, want %s", id, err, refused)
	}
	return false
}

func kinds(t *testing.T, sub *eventlog.Subscription, n int) []string {
	t.Helper()
	var out []string
	for range n {
		out = append(out, (<-sub.C).Kind)
	}
	return out
}

func TestUploadIsOneArtifactAtVersionOne(t *testing.T) {
	f := setup(t)
	sub := f.Bus.Subscribe(10)
	defer sub.Close()
	a := f.Upload("before.webp", media.TypeWebP, []byte("before"))
	b := f.Upload("after.webp", media.TypeWebP, []byte("after"))
	in := library.UploadArtifactInput{Files: []media.FileRef{a, b}, RetryID: "u1"}
	out, err := f.Library.Upload(ctx, f.owner, in)
	if err != nil || out.Version != 1 {
		t.Fatalf("%+v %v", out, err)
	}
	if got := kinds(t, sub, 2); got[0] != eventlogdomain.EventThreadCreated || got[1] != eventlogdomain.EventArtifactPublished {
		t.Fatalf("events %v", got)
	}
	if again, err := f.Library.Upload(ctx, f.owner, in); err != nil || again != out {
		t.Fatalf("a retry returns the first upload: %+v %v", again, err)
	}
	v, err := f.Library.ThreadView(ctx, f.owner, out.ArtifactID)
	if err != nil {
		t.Fatal(err)
	}
	if v.Thread.Kind != librarydomain.KindUpload || v.Thread.Title != "before" || len(v.Posts) != 1 || len(v.Posts[0].Attachments) != 2 ||
		v.Thread.Unread {
		t.Fatalf("one artifact named after its first file, both files in it: %+v", v)
	}
}

// Your artifacts are in the same library, under Yours.
func TestUploadsAreYours(t *testing.T) {
	f := setup(t)
	f.post(t, "Checkout")
	up := f.upload(t, "Mockups", "m")
	p := f.page(t, library.Query{Who: librarydomain.WhoYours})
	if len(p.Items) != 1 || p.Items[0].ID != up.ArtifactID || p.Items[0].Author != permissiondomain.AuthorOwner || p.Counts.Matching != 1 ||
		p.Counts.Total != 2 {
		t.Fatalf("Yours keeps it: %+v", p)
	}
	it := p.Items[0]
	if it.Groups.Client != librarydomain.GroupYours || it.Groups.Author != librarydomain.GroupYours || it.Kind != librarydomain.KindUpload || it.Posts != 1 {
		t.Fatalf("grouped as yours: %+v", it)
	}
}

// A retry id replays the first upload until it is deleted, and each owner
// has their own retry ids.
func TestUploadRetries(t *testing.T) {
	f := setup(t)
	testkit.AddAccounts(t, f.Store, "o_other")
	ref := f.Upload("plan.pdf", media.TypePDF, []byte("plan"))
	in := library.UploadArtifactInput{Files: []media.FileRef{ref}, RetryID: "u1"}
	first, err := f.Library.Upload(ctx, f.owner, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Files.PrepareUpload(ctx, "o_other", []media.FileRef{ref}); err != nil {
		t.Fatal(err)
	}
	f.Blobs.Put(ref.SHA256, []byte("plan")) // o_other uploads the same bytes through its grant
	other, err := f.Library.Upload(ctx, "o_other", in)
	if err != nil || other.ArtifactID == first.ArtifactID {
		t.Fatalf("another owner's upload with the same retry id is its own: %+v %v", other, err)
	}
	if err := f.Library.Delete(ctx, f.owner, first.ArtifactID); err != nil {
		t.Fatal(err)
	}
	if out, err := f.Library.Upload(ctx, f.owner, in); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a replay after the delete: %+v %v", out, err)
	}
}

func TestUploadRefusals(t *testing.T) {
	f := setup(t)
	stored := f.Upload("plan.pdf", media.TypePDF, []byte("plan"))
	notStored := stored
	notStored.SHA256 = "ab" + stored.SHA256[2:]
	secret := f.Upload(".env", media.TypeOctetStream, []byte("KEY=1"))
	for name, in := range map[string]library.UploadArtifactInput{
		"no files":     {Title: "Empty"},
		"not uploaded": {Files: []media.FileRef{notStored}},
		"secrets file": {Files: []media.FileRef{stored, secret}},
	} {
		if _, err := f.Library.Upload(ctx, f.owner, in); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if p := f.page(t, library.Query{}); len(p.Items) != 0 {
		t.Fatalf("nothing was made: %+v", p.Items)
	}
}

// Drafts are private; agents see a canvas only once it is published.
func TestDraftsArePrivate(t *testing.T) {
	f := setup(t)
	f.setLevel(t, permissiondomain.LevelEverything)
	img := f.Upload("chart.webp", media.TypeWebP, []byte("chart"))
	d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: "Copy rules", Body: "![c](file:" + img.SHA256 + ")",
		Files: []media.FileRef{img}})
	if err != nil {
		t.Fatal(err)
	}
	list, _ := f.Library.Artifacts(ctx, f.a)
	if len(list.Artifacts) != 0 {
		t.Fatalf("a draft is never listed to agents: %+v", list)
	}
	if _, err := f.Library.AgentFileURL(ctx, f.a, img.SHA256, ""); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a draft's file is not an agent's to download: %v", err)
	}
	v1, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID})
	if err != nil || v1.Version != 1 {
		t.Fatalf("%+v %v", v1, err)
	}
	if _, err := f.Library.Draft(ctx, f.owner, d.ID); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("publishing removes the draft: %v", err)
	}
	u, err := f.Library.AgentFileURL(ctx, f.a, img.SHA256, "")
	if err != nil {
		t.Fatalf("a published file is readable with its canvas: %v", err)
	}
	if strings.Contains(u.URL, img.Name) {
		t.Fatalf("the link names the file, which the agent did not: %s", u.URL)
	}
	if u, err = f.Library.AgentFileURL(ctx, f.a, img.SHA256, "c.webp"); err != nil || !strings.HasSuffix(u.URL, "/c.webp") {
		t.Fatalf("the link is %s, %v", u.URL, err)
	}
}

// Each publish is a version; agents read only the latest one.
func TestCanvasVersions(t *testing.T) {
	f := setup(t)
	f.setLevel(t, permissiondomain.LevelEverything)
	v1 := f.canvas(t, "Copy rules", "Draft one")
	draft := f.saveTwice(t, v1.ArtifactID)
	got, err := f.Library.ReadArtifact(ctx, f.a, v1.ArtifactID, "")
	if err != nil || len(got.Posts) != 1 || got.Posts[0].SummaryHTML != "<p>Draft one</p>" {
		t.Fatalf("agents read version 1 while the draft waits: %+v %v", got, err)
	}
	v2, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: draft})
	if err != nil || v2.Version != 2 || v2.ArtifactID != v1.ArtifactID {
		t.Fatalf("%+v %v", v2, err)
	}
	got, _ = f.Library.ReadArtifact(ctx, f.a, v1.ArtifactID, "")
	if len(got.Posts) != 1 || got.Posts[0].Seq != 2 || got.Artifact.Version != 2 || got.Artifact.Title != "Copy rules v2" ||
		got.Artifact.Kind != librarydomain.KindCanvas {
		t.Fatalf("agents read the latest version only: %+v", got)
	}
	view, _ := f.Library.ThreadView(ctx, f.owner, v1.ArtifactID)
	if len(view.Posts) != 2 {
		t.Fatalf("the owner keeps every version: %+v", view.Posts)
	}
}

// saveTwice saves changes to a canvas twice: both go to its one draft,
// whose id it returns.
func (f *fixture) saveTwice(t *testing.T, canvas string) string {
	t.Helper()
	first, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: canvas, Title: "Copy rules", Body: "Draft two"})
	if err != nil {
		t.Fatal(err)
	}
	f.Clock.Advance(time.Second)
	second, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ID: first.ID, ArtifactID: canvas, Title: "Copy rules v2", Body: "Second"})
	if err != nil || second.ID != first.ID || second.UpdatedAt <= first.UpdatedAt {
		t.Fatalf("one draft per canvas: %+v %+v %v", first, second, err)
	}
	return second.ID
}

// Agents read only the latest version, so a file dropped from a canvas is
// neither linkable nor attachable any more.
func TestDroppedFilesCloseWithTheVersion(t *testing.T) {
	f := setup(t)
	f.setLevel(t, permissiondomain.LevelEverything)
	img := f.Upload("chart.webp", media.TypeWebP, []byte("old chart"))
	d, _ := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: "Plan", Body: "v1", Files: []media.FileRef{img}})
	v1, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.AgentFileURL(ctx, f.a, img.SHA256, ""); err != nil {
		t.Fatalf("version 1's file is readable: %v", err)
	}
	d, _ = f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: v1.ArtifactID, Title: "Plan", Body: "v2 without the chart"})
	if _, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.AgentFileURL(ctx, f.a, img.SHA256, ""); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a file version 2 dropped has no link: %v", err)
	}
	_, err = f.Library.Show(ctx, f.a, library.ShowInput{Title: "Copy", RetryID: "copy", Attachments: []library.AttachmentInput{{File: &img}}})
	if !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("nor can an agent attach it: %v", err)
	}
}

// Drafts are capped per owner, and the list holds every one of them.
// The file check reads all of a file's threads, not a first page: the owner
// uploading one file to many artifacts must not hide the one an agent reads.
func TestFileInManyArtifactsStaysLinkable(t *testing.T) {
	f := setup(t)
	f.setLevel(t, permissiondomain.LevelEverything)
	var ids []string
	for i := range 101 {
		ids = append(ids, f.upload(t, fmt.Sprintf("Mockups %d", i), "same file").ArtifactID)
	}
	sort.Strings(ids)
	for _, id := range ids[:len(ids)-1] {
		if err := f.Library.SetPublished(ctx, f.owner, id, false); err != nil {
			t.Fatal(err)
		}
	}
	sha := f.Upload("mockup.pdf", media.TypePDF, []byte("same file")).SHA256
	if _, err := f.Library.AgentFileURL(ctx, f.a, sha, ""); err != nil {
		t.Fatalf("the one published artifact, past the first 100, still links its file: %v", err)
	}
	if err := f.Library.SetPublished(ctx, f.owner, ids[len(ids)-1], false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.AgentFileURL(ctx, f.a, sha, ""); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("with every artifact taken back, the file is not found: %v", err)
	}
}

func TestDraftCap(t *testing.T) {
	f := setup(t)
	c := f.canvas(t, "Plan", "Ship")
	for i := range library.MaxDrafts {
		if _, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: fmt.Sprint("Draft ", i)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: "One more"}); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("a new draft past the cap: %v", err)
	}
	ds, err := f.Library.Drafts(ctx, f.owner)
	if err != nil || len(ds.Drafts) != library.MaxDrafts {
		t.Fatalf("the list holds all %d drafts: %d %v", library.MaxDrafts, len(ds.Drafts), err)
	}
	if _, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ID: ds.Drafts[0].ID, Title: "Still saves"}); err != nil {
		t.Fatalf("saving into an existing draft: %v", err)
	}
	// The cap is on canvases never published, not on editing.
	if _, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: c.ArtifactID, Title: "Plan"}); err != nil {
		t.Fatalf("a published canvas's draft past the cap: %v", err)
	}
	if _, err := f.Library.DiscardDraft(ctx, f.owner, ds.Drafts[1].ID, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{Title: "Room again"}); err != nil {
		t.Fatalf("after a discard: %v", err)
	}
}

func TestDraftRules(t *testing.T) {
	f := setup(t)
	up := f.upload(t, "Mockups", "m")
	agents := f.post(t, "Checkout")
	for name, in := range map[string]library.DraftInput{"an upload": {ArtifactID: up.ArtifactID}, "an agent's": {ArtifactID: agents}} {
		if _, err := f.Library.SaveDraft(ctx, f.owner, in); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("a draft of %s: %v", name, err)
		}
	}
	empty, _ := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{})
	if _, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: empty.ID}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("an empty draft does not publish: %v", err)
	}
	c := f.canvas(t, "Plan", "Ship")
	d, _ := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: c.ArtifactID, Title: "Plan", Body: "Ship later"})
	ds, _ := f.Library.Drafts(ctx, f.owner)
	if len(ds.Drafts) != 2 || ds.Drafts[0].ID != d.ID || ds.Drafts[0].ArtifactID != c.ArtifactID {
		t.Fatalf("drafts, newest first: %+v", ds)
	}
	if _, err := f.Library.DiscardDraft(ctx, f.owner, d.ID, 0); err != nil {
		t.Fatal(err)
	}
	if v, err := f.Library.ThreadView(ctx, f.owner, c.ArtifactID); err != nil || len(v.Posts) != 1 {
		t.Fatalf("discarding leaves the canvas as published: %+v %v", v, err)
	}
	if _, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID}); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("a discarded draft is gone: %v", err)
	}
}

// Rename: search finds the new name only; an agent's work keeps the
// name its posts give it.
func TestRename(t *testing.T) {
	f := setup(t)
	c := f.canvas(t, "Quarterly roadmap", "Q1")
	if err := f.Library.Rename(ctx, f.owner, c.ArtifactID, "Launch checklist"); err != nil {
		t.Fatal(err)
	}
	if p := f.page(t, library.Query{Q: "launch"}); len(p.Items) != 1 || p.Items[0].Title != "Launch checklist" {
		t.Fatalf("the new name is found: %+v", p.Items)
	}
	if p := f.page(t, library.Query{Q: "roadmap"}); len(p.Items) != 0 {
		t.Fatalf("the old name is not: %+v", p.Items)
	}
	agents := f.post(t, "Checkout")
	if err := f.Library.Rename(ctx, f.owner, agents, "Mine now"); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("an agent's artifact: %v", err)
	}
	if err := f.Library.Rename(ctx, f.owner, c.ArtifactID, ""); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("no name: %v", err)
	}
}

// Unpublishing hides the artifact from every agent, grants and rules
// included, until it is published again as it was.
func TestUnpublish(t *testing.T) {
	f := setup(t)
	f.setLevel(t, permissiondomain.LevelEverything)
	up := f.upload(t, "Mockups", "m")
	if _, err := f.Permission.AddGrant(ctx, f.owner, permission.GrantInput{ArtifactID: up.ArtifactID, Scope: permissiondomain.ScopeSession,
		SubjectID: f.a.SessionID}); err != nil {
		t.Fatal(err)
	}
	sub := f.Bus.Subscribe(10)
	defer sub.Close()
	if err := f.Library.SetPublished(ctx, f.owner, up.ArtifactID, false); err != nil {
		t.Fatal(err)
	}
	if err := f.Library.SetPublished(ctx, f.owner, up.ArtifactID, false); err != nil {
		t.Fatal(err)
	}
	if readable(t, f, f.a, up.ArtifactID, kernel.KindNotFound) {
		t.Fatal("an unpublished artifact looks missing to agents")
	}
	if list, _ := f.Library.Artifacts(ctx, f.a); len(list.Artifacts) != 0 {
		t.Fatalf("and is not listed: %+v", list)
	}
	if v, _ := f.Library.ThreadView(ctx, f.owner, up.ArtifactID); !v.Thread.Unpublished {
		t.Fatal("the owner sees it is unpublished")
	}
	if err := f.Library.SetPublished(ctx, f.owner, up.ArtifactID, true); err != nil {
		t.Fatal(err)
	}
	if got := kinds(t, sub, 2); got[0] != eventlogdomain.EventArtifactUnpublished || got[1] != eventlogdomain.EventArtifactPublished {
		t.Fatalf("one event per change: %v", got)
	}
	if !readable(t, f, f.a, up.ArtifactID, kernel.KindNotFound) {
		t.Fatal("published again, it reads as before")
	}
}
