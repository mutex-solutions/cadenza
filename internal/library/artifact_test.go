package library

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func canvas(t *testing.T) *Thread {
	t.Helper()
	c, err := NewOwnerArtifact("o1", spec.KindCanvas, "Copy rules", t0)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNewOwnerArtifact(t *testing.T) {
	for _, c := range []struct {
		kind, title string
		ok          bool
	}{
		{spec.KindUpload, "Mockups", true},
		{spec.KindCanvas, "Copy rules", true},
		{spec.KindPost, "Copy rules", false},
		{"", "Copy rules", false},
		{spec.KindCanvas, "  ", false},
		{spec.KindCanvas, strings.Repeat("x", MaxTitle+1), false},
	} {
		a, err := NewOwnerArtifact("o1", c.kind, c.title, t0)
		if (err == nil) != c.ok {
			t.Fatalf("%q %q: %v", c.kind, c.title, err)
		}
		if c.ok && (!a.OwnerMade() || a.Kind != c.kind || a.MachineID != "" || a.SessionID != "" || a.Version() != 0 || a.Unread()) {
			t.Fatalf("artifact %+v", a)
		}
	}
}

func TestPublishVersionNumbersAndRepublishes(t *testing.T) {
	c := canvas(t)
	for want := 1; want <= 3; want++ {
		seq, err := c.PublishVersion(fmt.Sprint("Copy rules v", want), t0.Add(time.Duration(want)*time.Minute))
		if err != nil || seq != want || c.Version() != want {
			t.Fatalf("version %d: %d %v", want, seq, err)
		}
	}
	if c.Title != "Copy rules v3" || c.Unread() {
		t.Fatalf("the latest title, and not news to the owner: %+v", c)
	}
	if _, err := c.SetPublished(false, t0); err != nil || !c.Unpublished {
		t.Fatal(err)
	}
	if _, err := c.PublishVersion("Copy rules v4", t0); err != nil || c.Unpublished {
		t.Fatalf("a new version publishes the artifact again: %v", err)
	}
	if _, err := c.PublishVersion("", t0); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("a version needs a title: %v", err)
	}
}

func TestOnlyTheOwnersArtifactsAreManaged(t *testing.T) {
	agents := NewThread(Actor{Owner: "o1", SessionID: "s1", MachineID: "m1"}, "Checkout", t0)
	if _, err := agents.PublishVersion("x", t0); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("publish: %v", err)
	}
	if err := agents.Rename("x", t0); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("rename: %v", err)
	}
	if _, err := agents.SetPublished(false, t0); !kernel.Is(err, kernel.KindForbidden) {
		t.Fatalf("unpublish: %v", err)
	}
	if err := agents.MarkDeleted(t0); !kernel.Is(err, kernel.KindForbidden) || agents.Status != spec.ThreadActive {
		t.Fatalf("delete: %v", err)
	}
}

func TestRenameAndDelete(t *testing.T) {
	c := canvas(t)
	later := t0.Add(time.Hour)
	if err := c.Rename("Checkout copy", later); err != nil || c.Title != "Checkout copy" || !c.UpdatedAt.Equal(later) || c.Unread() {
		t.Fatalf("rename: %+v %v", c, err)
	}
	if err := c.Rename(" ", later); !kernel.Is(err, kernel.KindInvalid) || c.Title != "Checkout copy" {
		t.Fatalf("an empty name is refused: %v", err)
	}
	if err := c.MarkDeleted(later); err != nil || c.Status != spec.ThreadDeleted || !c.UpdatedAt.Equal(later) {
		t.Fatalf("delete: %+v %v", c, err)
	}
}

func TestSetPublished(t *testing.T) {
	c := canvas(t)
	if _, err := c.SetPublished(true, t0); !kernel.Is(err, kernel.KindConflict) {
		t.Fatalf("nothing to publish before the first version: %v", err)
	}
	if _, err := c.PublishVersion("Copy rules", t0); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ on, changed, unpublished bool }{
		{true, false, false}, {false, true, true}, {false, false, true}, {true, true, false},
	} {
		changed, err := c.SetPublished(step.on, t0)
		if err != nil || changed != step.changed || c.Unpublished != step.unpublished {
			t.Fatalf("%+v: changed %v unpublished %v %v", step, changed, c.Unpublished, err)
		}
	}
	if c.Artifact().Unpublished != c.Unpublished {
		t.Fatal("the permission check must see Unpublished")
	}
}

func TestDraftContent(t *testing.T) {
	ok := media.FileRef{SHA256: strings.Repeat("a", 64), Size: 10, Type: media.TypePDF, Name: "plan.pdf"}
	secret := ok
	secret.Name = ".env"
	tooMany := make([]media.FileRef, MaxAttachments+1)
	for i := range tooMany {
		tooMany[i] = ok
	}
	for _, c := range []struct {
		name string
		in   DraftContent
		ok   bool
	}{
		{"empty saves", DraftContent{}, true},
		{"text and a file", DraftContent{Title: "Plan", Body: "# Goal", Files: []media.FileRef{ok}}, true},
		{"long body", DraftContent{Body: strings.Repeat("x", spec.MaxCanvasBody+1)}, false},
		{"long title", DraftContent{Title: strings.Repeat("x", MaxTitle+1)}, false},
		{"secrets file", DraftContent{Files: []media.FileRef{secret}}, false},
		{"too many files", DraftContent{Files: tooMany}, false},
	} {
		if _, err := NewDraft("o1", "", c.in, t0); (err == nil) != c.ok {
			t.Fatalf("%s: %v", c.name, err)
		}
	}
}

func TestDraftPublishable(t *testing.T) {
	d, err := NewDraft("o1", "", DraftContent{}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.publishable(); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("no title: %v", err)
	}
	if err := d.Update(DraftContent{Title: "Plan"}, t0.Add(time.Second)); err != nil || !d.UpdatedAt.After(d.CreatedAt) {
		t.Fatal(err)
	}
	if err := d.publishable(); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("nothing in it: %v", err)
	}
	if err := d.Update(DraftContent{Title: "Plan", Body: "Ship in January"}, t0); err != nil || d.publishable() != nil {
		t.Fatalf("title and body publish: %v", err)
	}
	if w := d.Wire(); w.Files == nil || w.Title != "Plan" || w.ArtifactID != "" {
		t.Fatalf("wire %+v", w)
	}
}

func TestAttachedIDs(t *testing.T) {
	ids, err := attachedIDs([]string{"t1", "t2", "t1"})
	if err != nil || len(ids) != 2 {
		t.Fatalf("repeats count once: %v %v", ids, err)
	}
	if _, err := attachedIDs([]string{""}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("empty id: %v", err)
	}
	if _, err := attachedIDs(make([]string, MaxReplyArtifacts+1)); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("too many: %v", err)
	}
}

func TestAgentsReadTheLatestVersionOnly(t *testing.T) {
	posts := []Post{{Seq: 1}, {Seq: 2}, {Seq: 3}}
	c := canvas(t)
	if got := published(*c, posts); len(got) != 1 || got[0].Seq != 3 {
		t.Fatalf("an owner's artifact: %+v", got)
	}
	agents := NewThread(Actor{Owner: "o1", SessionID: "s1", MachineID: "m1"}, "Checkout", t0)
	if got := published(*agents, posts); len(got) != 3 {
		t.Fatalf("an agent's artifact keeps every round: %+v", got)
	}
	if got := published(*c, nil); len(got) != 0 {
		t.Fatalf("no posts: %+v", got)
	}
}
