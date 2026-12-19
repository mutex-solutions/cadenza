package library_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// A Shared with you row carries the accepted copy's public link, so clients
// open the copy page instead of treating its copy id as a thread id.
func TestSharedRowCarriesCopyLink(t *testing.T) {
	f := setup(t)
	bao, _ := f.Person(t, "bao")
	f.Handle(t, f.owner, "owner")
	ref := f.Upload("plan.html", media.TypeHTML, []byte("<p>copy</p>"))
	up, err := f.Library.Upload(ctx, f.owner, library.UploadArtifactInput{Title: "Plan", Files: []media.FileRef{ref}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Sharing.Send(ctx, f.owner, up.ArtifactID, sharing.SendInput{To: "@bao"}); err != nil {
		t.Fatal(err)
	}
	items, err := f.Sharing.Shared(ctx, bao, "")
	if err != nil || len(items.Items) != 1 {
		t.Fatalf("shared items: %+v %v", items.Items, err)
	}
	if _, err := f.Sharing.Decide(ctx, bao, items.Items[0].ID, sharingdomain.ShareAcceptOnce); err != nil {
		t.Fatal(err)
	}
	items, err = f.Sharing.Shared(ctx, bao, "")
	if err != nil || len(items.Items) != 1 || items.Items[0].Link == "" {
		t.Fatalf("accepted shared item: %+v %v", items.Items, err)
	}
	page, err := f.Library.Library(ctx, bao, library.Query{})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("library rows for the recipient: %+v", page.Items)
	}
	item := page.Items[0]
	if item.ID != items.Items[0].ID || item.SharedURL != items.Items[0].Link ||
		!strings.HasPrefix(item.SharedURL, "https://cadenza.test/s/") {
		t.Fatalf("shared row %+v; copy link %q", item, items.Items[0].Link)
	}
}
