package sharing_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// incoming is a copy another server sends, with template data rendered
// there and HTML in its summary that must never be kept.
func incoming(audience, to string, file media.FileRef) sharing.IncomingCopy {
	return sharing.IncomingCopy{Audience: audience, To: to,
		Content: sharing.CopyContent{Title: "From afar", Kind: "post", Version: 1, Summary: "**hi**",
			Post: library.PostView{SummaryHTML: "<script>x</script>", Attachments: []library.AttachmentView{
				{Index: 0, File: &file}, {Index: 1, Template: "notes", Data: json.RawMessage(`{"html":"<b>x</b>"}`)}}}},
		Origin: sharing.CopyOrigin{Source: "https://home.test", ArtifactID: "t_1", Version: 1}}
}

// Copies other servers send are stored for their key's owner; the summary
// is rendered here; only the key that made a copy changes it.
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
	copyIn := incoming(sharingdomain.AudiencePublic, "", f.file)
	copyIn.Content.Post.Lang = "vi"
	pub, err := f.Sharing.Receive(ctx, k, copyIn)
	must(t, err)
	c, err := f.Sharing.PublicCopy(ctx, slugOf(pub.Link))
	must(t, err)
	if c.Content.Post.Lang != "vi" {
		t.Error("copy lost language")
	}
	if c.Content.Post.SummaryHTML != "<p>**hi**</p>" || c.Owner != f.ana || pub.State != sharingdomain.CopyPublic {
		t.Fatalf("public copy %+v", c.Content.Post)
	}
	in := incoming(sharingdomain.AudiencePublic, "", f.file)
	in.Content.Version = 2
	in.Content.Post.Lang = "vi_VN"
	if _, err := f.Sharing.ReceiveUpdate(ctx, k, pub.ID, in); err == nil {
		t.Error("accepted invalid language")
	}
	in.Content.Post.Lang = "en-GB"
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
	if sent.State != sharingdomain.CopySent || len(items) != 1 {
		t.Fatalf("a person copy %+v %+v", sent, items)
	}
	_, err = f.Sharing.Decide(ctx, f.bao, items[0].ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	got, err := f.Sharing.SharedCopy(ctx, f.bao, items[0].ID)
	must(t, err)
	if got.Content.Post.Attachments[1].Data != nil {
		t.Fatalf("another server's template data is left out of the viewer: %+v", got.Content.Post.Attachments)
	}
	if got.Origin.Source != "" || got.Origin.ArtifactID != "" || got.Origin.Version != 1 {
		t.Fatalf("the recipient is told only the version and time: %+v", got.Origin)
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

// view is a filled template's view with one slot.
func view(block, value string) json.RawMessage {
	return json.RawMessage(`{"template":"t","slots":[{"name":"x","block":"` + block + `","label":"X","value":` + value + `}]}`)
}

// A chart's rows are data: one that looks like a file neither stops the copy
// nor opens that file on its page. A real file slot with a malformed hash is
// refused.
func TestReceiveReadsNoFilesFromCharts(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AddHostKey(ctx, f.ana, "Home")
	must(t, err)
	k, err := f.Sharing.AuthenticateHostKey(ctx, out.Key)
	must(t, err)
	with := func(data json.RawMessage) sharing.IncomingCopy {
		in := incoming(sharingdomain.AudiencePublic, "", f.file)
		in.Content.Post.Attachments = []library.AttachmentView{{Index: 0, Template: "t", Data: data}}
		return in
	}
	// f.file is Ana's, but this copy doesn't show it.
	pub, err := f.Sharing.Receive(ctx, k, with(view("chart",
		`{"data":{"values":[{"file":{"sha256":"abc123"}},{"file":{"sha256":"`+f.file.SHA256+`"}}]}}`)))
	must(t, err)
	c, err := f.Sharing.PublicCopy(ctx, slugOf(pub.Link))
	must(t, err)
	_, err = f.Sharing.CopyFile(ctx, c, f.file.SHA256)
	wantKind(t, err, kernel.KindNotFound, "a file only named in a chart")

	bad := with(view("image", `{"file":{"sha256":"abc123"}}`))
	_, err = f.Sharing.Receive(ctx, k, bad)
	wantKind(t, err, kernel.KindInvalid, "a malformed hash")
	_, err = f.Sharing.ReceiveUpdate(ctx, k, pub.ID, bad)
	wantKind(t, err, kernel.KindInvalid, "a malformed hash in an update")
}

// A summary's image that names one of the copy's files points at it, on
// arrival, on an update and in a copy sent to a person here.
func TestCopiesKeepInlinePictures(t *testing.T) {
	f := setup(t)
	d, err := f.Library.SaveDraft(ctx, f.ana, library.DraftInput{Title: "Pictures", Body: "Here ![red](a.png)", Files: []media.FileRef{f.file}})
	must(t, err)
	canvas, err := f.Library.PublishDraft(ctx, f.ana, library.PublishDraftInput{ID: d.ID})
	must(t, err)
	want := "(" + library.FileScheme + f.file.SHA256 + ")"
	host, err := f.Sharing.PublishHere(ctx, f.ana)
	must(t, err)
	pub, err := f.Sharing.Publish(ctx, f.ana, canvas.ArtifactID, sharing.PublishInput{HostID: host.ID})
	must(t, err)
	check := func(what string) {
		t.Helper()
		c, err := f.Sharing.PublicCopy(ctx, slugOf(pub.Link))
		must(t, err)
		if got := c.Content.Post.SummaryHTML; !strings.Contains(got, want) {
			t.Fatalf("%s: %s", what, got)
		}
	}
	check("published")
	_, err = f.Sharing.UpdateCopy(ctx, f.ana, pub.ID)
	must(t, err)
	check("updated")
	f.sendOf(t, canvas.ArtifactID, "@bao")
	_, err = f.Sharing.Decide(ctx, f.bao, f.shared(t, f.bao)[0].ID, sharingdomain.ShareAcceptOnce)
	must(t, err)
	got, err := f.Sharing.SharedCopy(ctx, f.bao, f.shared(t, f.bao)[0].ID)
	must(t, err)
	if !strings.Contains(got.Content.Post.SummaryHTML, want) {
		t.Fatalf("sent to a person: %s", got.Content.Post.SummaryHTML)
	}
}

// A copy from another server has the bounds of an artifact written here, when
// it is sent and when it is updated.
func TestReceiveTakesNoMoreThanIsWrittenHere(t *testing.T) {
	f := setup(t)
	out, err := f.Sharing.AddHostKey(ctx, f.ana, "Home")
	must(t, err)
	k, err := f.Sharing.AuthenticateHostKey(ctx, out.Key)
	must(t, err)
	filled := func(templates, slots, items int) sharing.IncomingCopy {
		in := incoming(sharingdomain.AudiencePublic, "", f.file)
		list := `{"name":"x","block":"list","label":"X","value":["a"` + strings.Repeat(`,"a"`, items-1) + `]}`
		view := json.RawMessage(`{"template":"t","slots":[` + list + strings.Repeat(","+list, slots-1) + `]}`)
		in.Content.Post.Attachments = nil
		for i := range templates {
			in.Content.Post.Attachments = append(in.Content.Post.Attachments, library.AttachmentView{Index: i, Template: "t", Data: view})
		}
		return in
	}
	// A full layout has more places than a template, on several pages.
	full := filled(20, 1, 1)
	layout := template.View{Template: template.LayoutName}
	for i := range 4 {
		page := template.Page{ID: fmt.Sprintf("p%d", i), Title: "Page"}
		for range template.MaxLayoutBlocks / 4 {
			name := fmt.Sprintf("s%d", len(layout.Slots))
			page.Slots = append(page.Slots, name)
			layout.Slots = append(layout.Slots, template.ViewSlot{Name: name, Block: template.BlockList, Value: strings.Fields(strings.Repeat("a ", template.MaxListItems))})
		}
		layout.Pages = append(layout.Pages, page)
	}
	data, err := json.Marshal(layout)
	must(t, err)
	for i := range full.Content.Post.Attachments {
		full.Content.Post.Attachments[i] = library.AttachmentView{Index: i, Template: layout.Template, Data: data}
	}
	pub, err := f.Sharing.Receive(ctx, k, full)
	must(t, err)
	for name, in := range map[string]sharing.IncomingCopy{"templates": filled(21, 1, 1), "parts": filled(1, 31, 1), "over layout": filled(1, 97, 1), "items": filled(1, 1, 101)} {
		_, err := f.Sharing.Receive(ctx, k, in)
		wantKind(t, err, kernel.KindInvalid, "a copy with too many "+name)
		_, err = f.Sharing.ReceiveUpdate(ctx, k, pub.ID, in)
		wantKind(t, err, kernel.KindInvalid, "an update with too many "+name)
	}
}
