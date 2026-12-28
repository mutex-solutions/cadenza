package storetest

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// wantCatalogUses checks the titles of what uses a template or block, the
// newest use first.
func wantCatalogUses(t *testing.T, s Store, who kernel.OwnerID, name string, limit int, want ...string) {
	t.Helper()
	found, err := s.Catalog().Threads(ctx, who, name, limit)
	must(t, err)
	got := make([]string, len(found))
	for i, th := range found {
		got[i] = th.Title
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q of %s is used in %q, want %q", name, who, got, want)
	}
}

// The page of a template or block names what uses it: in any version, as the
// template, a block of it, a block on a page or one that stands alone.
func testCatalogUses(t *testing.T, s Store) {
	uses := func(who kernel.OwnerID, name string, limit int, want ...string) {
		t.Helper()
		wantCatalogUses(t, s, who, name, limit, want...)
	}
	filled := func(name string) library.Attachment {
		return library.Attachment{Template: name, Version: 1, Data: json.RawMessage(`{}`), View: json.RawMessage(`{}`)}
	}
	old := newContent(t, s, owner, "Old")
	old.post(library.Post{Attachments: []library.Attachment{filled("report"),
		{Template: "sheet", Version: 1, Data: json.RawMessage(`{}`), View: json.RawMessage(`{"slots":[{"name":"a","block":"text","value":"day-card"},
			{"name":"b","block":{"name":"day-card","version":1}},{"name":"c","block":{"name":"day-card","version":1}}],
			"pages":[{"slots":[{"name":"d","block":{"name":"week-card","version":2}}]}]}`)}}})
	old.post(library.Post{Attachments: []library.Attachment{filled("note")}})
	file := newContent(t, s, owner, "File")
	file.at = t0.Add(time.Hour)
	file.post(library.Post{Attachments: []library.Attachment{filled("report"),
		{File: &media.FileRef{SHA256: sha('c'), Size: 1, Type: "text/html", Name: "day.html", Block: &media.BlockUse{Name: "day-card", Version: 1}}}}})
	theirs := newContent(t, s, "o_2", "Theirs")
	theirs.post(library.Post{Attachments: []library.Attachment{filled("report")}})

	uses(owner, "report", 9, "File", "Old")
	uses(owner, "report", 1, "File")
	uses(owner, "day-card", 9, "File", "Old")
	uses(owner, "week-card", 9, "Old")
	uses(owner, "note", 9, "Old")
	uses(owner, "text", 9)
	uses("o_2", "report", 9, "Theirs")
	old.at = t0.Add(2 * time.Hour)
	old.post(library.Post{Attachments: []library.Attachment{filled("report")}})
	uses(owner, "report", 9, "Old", "File")
	file.at = t0.Add(-time.Hour) // an import may bring versions in any order
	file.post(library.Post{Attachments: []library.Attachment{filled("report"), filled("note")}})
	uses(owner, "report", 9, "Old", "File")

	lib := libraryOver(s.Library())
	must(t, lib.Delete(ctx, owner, old.th.ID))
	uses(owner, "report", 1, "File")
	must(t, lib.Restore(ctx, owner, old.th.ID))
	uses(owner, "report", 9, "Old", "File")
}
