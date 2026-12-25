package library_test

import (
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// An agent reads that a file is Markdown, the owner's apps keep the stored
// type, and the agent can post the file on as it got it.
func TestAgentsReadWhatAFileIs(t *testing.T) {
	f := setup(t)
	f.setLevel(t, permissiondomain.LevelEverything)
	ref := f.Upload("notes.md", media.TypeOctetStream, []byte("# Notes"))
	up := uploadWith(t, f, ref, library.UploadArtifactInput{Rule: permissiondomain.RuleFollow})

	c, err := f.Library.ReadArtifact(ctx, f.a, up.ArtifactID, "")
	mustOK(t, err)
	got := *c.Posts[0].Attachments[0].File
	eq(t, "the type an agent reads", got.Type, "text/markdown")
	v, err := f.Library.ThreadView(ctx, f.owner, up.ArtifactID)
	mustOK(t, err)
	eq(t, "the type the owner's apps get", v.Posts[0].Attachments[0].File.Type, media.TypeOctetStream)

	_, err = f.Library.AgentPrepareUpload(ctx, f.a, []media.FileRef{got})
	mustOK(t, err)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Again", RetryID: "again",
		Attachments: []library.AttachmentInput{{File: &got}}})
	mustOK(t, err)
	v, err = f.Library.ThreadView(ctx, f.owner, out.ThreadID)
	mustOK(t, err)
	eq(t, "the type stored again", v.Posts[0].Attachments[0].File.Type, media.TypeOctetStream)
}

func TestAReplysFilesSayWhatTheyAre(t *testing.T) {
	f := setup(t)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Plan", RetryID: "plan", Attachments: []library.AttachmentInput{f.uiChange(t)}})
	mustOK(t, err)
	ref := f.Upload("rows.csv", media.TypeOctetStream, []byte("a,b"))
	_, err = f.Library.AddReply(ctx, f.owner, library.ReplyInput{PostID: out.PostID, Kind: librarydomain.ReplyNote, Text: "see", Files: []media.FileRef{ref}})
	mustOK(t, err)
	res, err := f.Library.Responses(ctx, f.a)
	mustOK(t, err)
	eq(t, "the type in the reply", res.Items[0].Files[0].Type, "text/csv")
}

func TestAnUploadWithoutATitleIsNamedAfterItsFile(t *testing.T) {
	f := setup(t)
	for _, c := range []struct{ name, typ, title string }{
		{"IMG_0005.webp", media.TypeWebP, "IMG_0005"},
		{"plan.pdf", media.TypePDF, "plan.pdf"},
		// Pictures stored as plain files, as the apps title them.
		{"logo.svg", media.TypeOctetStream, "logo"},
		{"photo.HEIC", media.TypeOctetStream, "photo"},
		{"animation.gif", media.TypeOctetStream, "animation"},
		{"notes.md", media.TypeOctetStream, "notes.md"},
		{"report.2026", media.TypeWebP, "report.2026"},
		// Nothing but an ending: the name stays, a title can't be blank.
		{".png", media.TypePNG, ".png"},
		{" .webp", media.TypeWebP, " .webp"},
	} {
		up := uploadWith(t, f, f.Upload(c.name, c.typ, []byte(c.name)), library.UploadArtifactInput{Rule: permissiondomain.RuleFollow})
		v, err := f.Library.ThreadView(ctx, f.owner, up.ArtifactID)
		mustOK(t, err)
		eq(t, c.name, v.Thread.Title, c.title)
	}
}

// A file inside pages is stored with one type, in the data as in the view,
// also when the agent sent the type it had read.
func TestPagesStoreAFilesStoredType(t *testing.T) {
	f := setup(t)
	ref := f.UploadAs(t, f.a, "notes.md", media.TypeOctetStream, []byte("# Notes"))
	data, err := json.Marshal(map[string]any{"$pages": []any{map[string]any{"id": "start", "title": "Start", "blocks": []any{
		map[string]any{"block": "file", "value": map[string]any{"file": ref.Shown()}}}}}})
	mustOK(t, err)
	out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "Notes", RetryID: "pages",
		Attachments: []library.AttachmentInput{{Template: template.LayoutName, Data: data}}})
	mustOK(t, err)
	posts, err := f.Store.Library().ListPosts(ctx, f.owner, out.ThreadID)
	mustOK(t, err)
	at := posts[0].Attachments[0]
	eq(t, "the type in the view", template.ViewFiles(at.View)[0].Type, media.TypeOctetStream)
	eq(t, "the type in the data", template.DataFiles(at.View, at.Data)[0].Type, media.TypeOctetStream)
}
