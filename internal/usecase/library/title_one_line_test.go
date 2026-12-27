package library

import (
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
)

func TestDraftTitlePreservesSpacingAndHasAReadableFallback(t *testing.T) {
	for typed, want := range map[string]string{
		"": "", "\n": "", "  A  B ": "  A  B ", "\u202e": "Untitled",
	} {
		d, err := NewDraft("o", "", DraftContent{Title: typed}, time.Time{})
		if err != nil {
			t.Fatal(err)
		}
		if d.Title != want {
			t.Errorf("title %q saved as %q, want %q", typed, d.Title, want)
		}
	}
}

func TestArtifactTitlesAreOneLine(t *testing.T) {
	const title, want = "Đề\n\u202E案", "Đề 案"
	var now time.Time
	check := func(where, got string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: title %q, want %q", where, got, want)
		}
	}
	check("question", NewThread(Actor{}, title, now).Title)
	d, err := NewDraft("o", "", DraftContent{Title: title}, now)
	if err != nil {
		t.Fatal(err)
	}
	check("new draft", d.Title)
	if err := d.Update(DraftContent{Title: title, Body: title}, now); err != nil {
		t.Fatal(err)
	}
	check("updated draft", d.Title)
	if !d.holds(DraftContent{Title: title, Body: title}) || d.Body != title {
		t.Error("draft retry must match and body must stay intact")
	}
	check("from body", (&Draft{Body: "Đề\u2028案"}).versionTitle())
	c, err := NewOwnerArtifact("o", librarydomain.KindCanvas, title, now)
	if err != nil {
		t.Fatal(err)
	}
	check("new canvas", c.Title)
	if _, err := c.PublishVersion(title, now); err != nil {
		t.Fatal(err)
	}
	check("version", c.Title)
	if err := c.Rename(title, now); err != nil {
		t.Fatal(err)
	}
	check("rename", c.Title)
	if _, err := c.PutBack(title, now); err != nil {
		t.Fatal(err)
	}
	check("restored version", c.Title)
}
