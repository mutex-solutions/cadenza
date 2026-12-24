package sharing_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/linkbase"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

func slugOf(link string) string { return link[strings.LastIndex(link, "/")+1:] }

// A file downloads under the name the copy gives it, whatever the same bytes
// are called in another artifact.
func TestACopysFileKeepsItsNameInTheCopy(t *testing.T) {
	f := setup(t) // the bytes are stored as a.png first
	f.file.Name = "chart.png"
	id := f.sharedFor(t, f.bao)
	_, err := f.Sharing.Decide(ctx, f.bao, id, sharingdomain.ShareAcceptOnce)
	must(t, err)
	u, err := f.Sharing.SharedFile(ctx, f.bao, id, f.file.SHA256)
	must(t, err)
	if !strings.HasSuffix(u.URL, "/chart.png") {
		t.Fatalf("the link is %s", u.URL)
	}
}

// /s/ opens only for the person once accepted, and for its sender; files
// are signed only for the copy's own.
func TestPersonCopyAndItsFiles(t *testing.T) {
	f := setup(t)
	sent := f.send(t, "@bao")
	slug := slugOf(sent.Link)
	_, err := f.Sharing.PersonCopy(ctx, f.bao, slug)
	wantKind(t, err, kernel.KindNotFound, "a request's page")
	items := f.shared(t, f.bao)
	_, err = f.Sharing.Decide(ctx, f.bao, items[0].ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	c, err := f.Sharing.PersonCopy(ctx, f.bao, slug)
	must(t, err)
	if _, err := f.Sharing.PersonCopy(ctx, f.ana, slug); err != nil {
		t.Fatalf("the sender: %v", err)
	}
	_, err = f.Sharing.PersonCopy(ctx, f.chi, slug)
	wantKind(t, err, kernel.KindNotFound, "someone else")
	_, err = f.Sharing.PublicCopy(ctx, slug)
	wantKind(t, err, kernel.KindNotFound, "a person's copy as a public page")
	if u, err := f.Sharing.CopyFile(ctx, c, f.file.SHA256); err != nil || u.URL == "" {
		t.Fatalf("file %+v %v", u, err)
	}
	_, err = f.Sharing.CopyFile(ctx, c, strings.Repeat("a", 64))
	wantKind(t, err, kernel.KindNotFound, "a file not in the copy")
	if u, err := f.Sharing.SharedFile(ctx, f.bao, items[0].ID, f.file.SHA256); err != nil || u.URL == "" {
		t.Fatalf("shared file %+v %v", u, err)
	}
	title, err := f.Sharing.SharedTitle(ctx, f.bao, items[0].ID)
	must(t, err)
	if title.Title != "Plan" {
		t.Fatalf("title %+v", title)
	}
	_, err = f.Sharing.PublicCopy(ctx, "")
	wantKind(t, err, kernel.KindNotFound, "no slug")
}

// In Local mode a copy's link uses the address the request came in on, as
// file links do, so a phone or browser on the LAN can open it.
func TestCopyLinksFollowTheRequestAddress(t *testing.T) {
	f := setup(t)
	lan := linkbase.With(ctx, "http://192.168.1.20:8080")
	out, err := f.Sharing.Send(lan, f.ana, f.artifact, sharing.SendInput{To: "@bao"})
	must(t, err)
	if !strings.HasPrefix(out.Link, "http://192.168.1.20:8080/s/") {
		t.Fatalf("link = %s", out.Link)
	}
	if plain := f.send(t, "@chi"); strings.HasPrefix(plain.Link, "http://192.168.1.20") {
		t.Fatalf("without a request address: %s", plain.Link)
	}
}
