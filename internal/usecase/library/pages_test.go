package library_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// One set of pages, whichever way they were made: an address, a link and a
// pin name a page of the post. Files may come with them.
func TestPostTakesOneSetOfPagesFromTemplates(t *testing.T) {
	f := testkit.New(t)
	_, actor := f.Session(t, f.Machine(t, "vm0"), "s1")
	owner, _ := f.Owner(t)
	if _, err := f.Catalog.Make(ctx, owner, "agent", json.RawMessage(`{"name": "book", "use_for": "A book", "guide": "Fill it.",
		"slots": [{"name": "intro", "block": "text", "required": true}], "pages": [{"id": "start", "title": "Start", "slots": ["intro"]}],
		"example": {"intro": "Hi"}}`)); err != nil {
		t.Fatal(err)
	}
	direct := library.AttachmentInput{Template: template.LayoutName, Data: json.RawMessage(template.LayoutExample)}
	saved := library.AttachmentInput{Template: "book", Data: json.RawMessage(`{"intro": "Hi"}`)}
	shot := f.UploadAs(t, actor, "shot.png", "image/png", []byte("png"))
	for name, tc := range map[string]struct {
		in      []library.AttachmentInput
		refused bool
	}{
		"direct, saved": {[]library.AttachmentInput{direct, saved}, true},
		"saved, direct": {[]library.AttachmentInput{saved, direct}, true},
		"saved twice":   {[]library.AttachmentInput{saved, saved}, true},
		"with a file":   {[]library.AttachmentInput{saved, {File: &shot}}, false},
	} {
		_, err := f.Library.Show(ctx, actor, library.ShowInput{Title: name, RetryID: name, Attachments: tc.in})
		if refused := kernel.Is(err, kernel.KindInvalid) && strings.Contains(err.Error(), "one set of pages"); refused != tc.refused || (!refused && err != nil) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A post takes one set of pages, in a version that exists; a plain file may
// come with it.
func TestPostTakesOneSetOfPages(t *testing.T) {
	f := testkit.New(t)
	_, actor := f.Session(t, f.Machine(t, "vm0"), "s1")
	pages := library.AttachmentInput{Template: template.LayoutName, Data: json.RawMessage(template.LayoutExample)}
	_, err := f.Library.Show(ctx, actor, library.ShowInput{Title: "Twice", RetryID: "r1", Attachments: []library.AttachmentInput{pages, pages}})
	if !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("two sets of pages: %v", err)
	}
	old := pages
	old.Version = 7
	if _, err := f.Library.Show(ctx, actor, library.ShowInput{Title: "Version", RetryID: "r2", Attachments: []library.AttachmentInput{old}}); !kernel.Is(err, kernel.KindInvalid) {
		t.Fatalf("an unknown version of pages: %v", err)
	}
	out, err := f.Library.Show(ctx, actor, library.ShowInput{Title: "Once", RetryID: "r3", Attachments: []library.AttachmentInput{pages}})
	if err != nil {
		t.Fatal(err)
	}
	owner, _ := f.Owner(t)
	posts, err := f.Store.Library().ListPosts(ctx, owner, out.ThreadID)
	if err != nil || len(posts) != 1 || posts[0].Question {
		t.Fatalf("posts = %+v, %v: pages are work, never a question on its own", posts, err)
	}
	if a := posts[0].Attachments[0]; a.Template != template.LayoutName || a.Version != template.LayoutVersion || !template.IsLayout(a.Data) {
		t.Fatalf("stored attachment = %+v", a)
	}
	page, err := f.Library.Library(ctx, owner, library.Query{})
	if err != nil || len(page.Items) != 1 || page.Items[0].Template != "pages" {
		t.Fatalf("the library row must say pages, as old and new apps show it: %+v, %v", page.Items, err)
	}
}
