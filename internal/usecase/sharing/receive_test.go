package sharing_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// incoming is a copy another server sends, with template data rendered
// there and HTML in its summary that must never be kept.
func incoming(audience, to string, file media.FileRef) sharing.IncomingCopy {
	return sharing.IncomingCopy{Audience: audience, To: to, SentBy: "Claude Code",
		Content: sharing.CopyContent{Title: "From afar", Kind: "post", Author: "Claude Code", Version: 1, Summary: "**hi**",
			Post: library.PostView{SummaryHTML: "<script>x</script>", Attachments: []library.AttachmentView{
				{Index: 0, File: &file}, {Index: 1, Template: "notes", Data: json.RawMessage(`{"html":"<b>x</b>"}`)}}}},
		Origin: sharing.CopyOrigin{Source: "https://home.test", ArtifactID: "t_1", Version: 1}}
}

// Copies other servers send are stored for their key's owner; the summary
// is rendered here; only the key that made a copy changes it (T11).
func TestReceiveWithAHostKey(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AddHostKey(ctx, f.ana, "Home")
	must(t, err)
	k, err := f.Sharing.AuthenticateHostKey(ctx, out.Key)
	must(t, err)
	up, err := f.Sharing.IncomingUpload(ctx, k, []media.FileRef{f.file})
	must(t, err)
	if len(up.Existing) != 1 {
		t.Fatalf("the file is already stored for the key's owner: %+v", up)
	}
	pub, err := f.Sharing.Receive(ctx, k, incoming(sharingdomain.AudiencePublic, "", f.file))
	must(t, err)
	c, err := f.Sharing.PublicCopy(ctx, slugOf(pub.Link))
	must(t, err)
	if c.Content.Post.SummaryHTML != "<p>**hi**</p>" || c.Owner != f.ana || pub.State != sharingdomain.CopyPublic {
		t.Fatalf("public copy %+v", c.Content.Post)
	}
	in := incoming(sharingdomain.AudiencePublic, "", f.file)
	in.Content.Version = 2
	if _, err := f.Sharing.ReceiveUpdate(ctx, k, pub.ID, in); err != nil {
		t.Fatal(err)
	}
	other, err := f.Sharing.AddHostKey(ctx, f.bao, "")
	must(t, err)
	ok, err := f.Sharing.AuthenticateHostKey(ctx, other.Key)
	must(t, err)
	wantKind(t, f.Sharing.ReceiveRemove(ctx, ok, pub.ID), kernel.KindNotFound, "another key's copy")
	must(t, f.Sharing.ReceiveRemove(ctx, k, pub.ID))
	_, err = f.Sharing.PublicCopy(ctx, slugOf(pub.Link))
	wantKind(t, err, kernel.KindNotFound, "a removed page")

	sent, err := f.Sharing.Receive(ctx, k, incoming(sharingdomain.AudiencePerson, "@bao", f.file))
	must(t, err)
	items := f.shared(t, f.bao)
	if sent.State != sharingdomain.CopySent || len(items) != 1 || items[0].SentBy != "Claude Code" {
		t.Fatalf("a person copy %+v %+v", sent, items)
	}
	_, err = f.Sharing.Decide(ctx, f.bao, items[0].ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	got, err := f.Sharing.SharedCopy(ctx, f.bao, items[0].ID)
	must(t, err)
	if got.Content.Post.Attachments[1].Data != nil || got.Origin.Source != "https://home.test" {
		t.Fatalf("another server's template data is left out of the viewer: %+v", got.Content.Post.Attachments)
	}
}

// Files a copy's templates point to are stored with it, like attached
// ones: one that wasn't uploaded refuses the copy, and an uploaded one is
// served on its page.
func TestReceiveKeepsTemplateFiles(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AddHostKey(ctx, f.ana, "Home")
	must(t, err)
	k, err := f.Sharing.AuthenticateHostKey(ctx, out.Key)
	must(t, err)
	withImage := func(ref media.FileRef) sharing.IncomingCopy {
		in := incoming(sharingdomain.AudiencePublic, "", f.file)
		b, _ := json.Marshal(ref)
		in.Content.Post.Attachments = []library.AttachmentView{{Index: 0, Template: "ui-change",
			Data: json.RawMessage(`{"template":"ui-change","slots":[{"name":"after","block":"image","label":"After","value":{"file":` + string(b) + `}}]}`)}}
		return in
	}
	missing := media.FileRef{SHA256: strings.Repeat("e", 64), Size: 3, Type: media.TypeWebP, Name: "gone.webp"}
	if _, err := f.Sharing.Receive(ctx, k, withImage(missing)); err == nil {
		t.Fatal("a copy whose template file was never uploaded was kept")
	}
	pub, err := f.Sharing.Receive(ctx, k, withImage(f.file))
	must(t, err)
	c, err := f.Sharing.PublicCopy(ctx, slugOf(pub.Link))
	must(t, err)
	if _, err := f.Sharing.CopyFile(ctx, c, f.file.SHA256); err != nil {
		t.Fatalf("the template's file on its page: %v", err)
	}
}
