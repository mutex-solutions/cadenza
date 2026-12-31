package library_test

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// What counts as having seen a version, and the pictures of a canvas version.

// A question has a number of its own but is no version of the work: asking
// one names no version to build on, and its number is not taken as one.
func TestAQuestionIsNoVersionToBuildOn(t *testing.T) {
	f := setupTogether(t)
	f.allowEdit(t, f.ed)
	_, err := f.post(f.ed, "two", 1)
	mustOK(t, err)
	decision := func() library.ShowOutput {
		t.Helper()
		out, err := f.Library.Show(ctx, f.a, library.ShowInput{Title: "OK?", ThreadID: f.art, RetryID: "d", Attachments: []library.AttachmentInput{
			{Template: library.DecisionTemplate, Data: []byte(`{"what":"OK?","why":"check","if_yes":"go","if_no":"stop"}`)}}})
		mustOK(t, err)
		return out
	}
	eq(t, "the version a question became, and again on a retry", []int{decision().Version, decision().Version}, []int{0, 0})
	for _, base := range []int{0, 1, 3} {
		_, err := f.post(f.a, "old", base)
		wantKind(t, "the maker, who never opened version 2", err, kernel.KindConflict, "version 2")
	}
	c, err := f.Library.ReadArtifact(ctx, f.a, f.art, "")
	mustOK(t, err)
	eq(t, "what reading gives", []any{c.Version, len(c.Posts), c.Posts[1].QuestionOnly, c.Posts[2].QuestionOnly}, []any{2, 3, false, true})
	f.wantVersion(t, "the maker after reading", f.a, c.Version, 4)
}

// A draft that knows it was made from version 1 is not published over an
// agent's version 2, also by an app that names only the saved revision. The
// draft stays.
func TestADraftsOwnBaseIsCheckedWhenTheAppNamesNone(t *testing.T) {
	f, _ := canvasWith(t)
	d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: f.art, Title: "Notes", Body: "from version 1", BaseVersion: 1})
	mustOK(t, err)
	_, err = f.post(f.ed, "two", 1)
	mustOK(t, err)
	_, err = f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID, Revision: d.Revision})
	wantKind(t, "publishing a draft made from version 1 over version 2", err, kernel.KindConflict, "version 2")
	kept, err := f.Library.Draft(ctx, f.owner, d.ID)
	mustOK(t, err)
	eq(t, "the draft and the versions", []any{kept.Body, f.versions(t)}, []any{"from version 1", 2})
}

// A draft of an app that never says a version is not published over one an
// agent added since the draft was begun; with nothing newer it is.
func TestADraftWithoutABaseIsNotPublishedOverANewerVersion(t *testing.T) {
	f, _ := canvasWith(t)
	draft := func() library.DraftOutput {
		t.Helper()
		d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: f.art, Title: "Notes", Body: "typed on an old phone"})
		mustOK(t, err)
		f.Clock.Advance(1e9)
		return d
	}
	d := draft()
	_, err := f.post(f.ed, "two", 1)
	mustOK(t, err)
	_, err = f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID, Revision: d.Revision})
	wantKind(t, "over an agent's version", err, kernel.KindConflict, "your draft is kept")
	mustOK(t, discarded(f.Library.DiscardDraft(ctx, f.owner, d.ID, d.Revision)))
	f.Clock.Advance(1e9)
	d = draft()
	out, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID, Revision: d.Revision})
	mustOK(t, err)
	eq(t, "with nothing newer", out.Version, 3)
}

// withPicture posts text and one file to the canvas as the editor.
func (f *together) withPicture(retry, text string, base int, file media.FileRef) (library.ShowOutput, error) {
	return f.Library.Show(ctx, f.ed, library.ShowInput{Title: "Notes", Summary: text, ThreadID: f.art, RetryID: retry, BaseVersion: base,
		Attachments: []library.AttachmentInput{{File: &file}}})
}

// An agent posts a new picture under the name the canvas already uses: the
// text shows the new one, and the old one is gone from the newest version. An
// old one the text still names by its hash stays.
func TestANewPictureReplacesTheOneOfItsName(t *testing.T) {
	f, old := canvasWith(t)
	fresh := f.UploadAs(t, f.ed, "map.webp", media.TypeWebP, []byte("new-map-bytes"))
	last := func() library.PostView {
		t.Helper()
		v, err := f.Library.ThreadView(ctx, f.owner, f.art)
		mustOK(t, err)
		return v.Posts[len(v.Posts)-1]
	}
	shows := func(what string, want ...string) {
		t.Helper()
		var got []string
		for _, sha := range []string{old.SHA256, fresh.SHA256} {
			if strings.Contains(last().SummaryHTML, sha) {
				got = append(got, sha)
			}
		}
		eq(t, what, got, want)
	}
	_, err := f.withPicture("c2", "![map](map.webp)", 1, fresh)
	mustOK(t, err)
	eq(t, "the files of version 2", pictures(last()), []string{fresh.SHA256})
	shows("version 2 shows", fresh.SHA256)

	f, old = canvasWith(t)
	fresh = f.UploadAs(t, f.ed, "map.webp", media.TypeWebP, []byte("new-map-bytes"))
	_, err = f.withPicture("c2", "before ![map](file:"+old.SHA256+") after ![map](map.webp)", 1, fresh)
	mustOK(t, err)
	shows("a text that names both shows", old.SHA256, fresh.SHA256)
}

// An agent adds pictures to a canvas, no other files; those the owner put
// there stay.
func TestACanvasTakesOnlyPictures(t *testing.T) {
	f := setupTogether(t)
	brief := f.Upload("brief.pdf", media.TypePDF, []byte("%PDF-1.4 brief"))
	d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: "", Title: "Notes", Body: "text", Files: []media.FileRef{brief}})
	mustOK(t, err)
	pub, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID, Revision: d.Revision})
	mustOK(t, err)
	f.art = pub.ArtifactID
	f.allowEdit(t, f.ed)
	pdf := f.UploadAs(t, f.ed, "other.pdf", media.TypePDF, []byte("%PDF-1.4 other"))
	_, err = f.withPicture("pdf", "text", 1, pdf)
	wantKind(t, "a PDF from the agent", err, kernel.KindInvalid, "other.pdf")
	eq(t, "versions after the refused post", f.versions(t), 1)
	pic := f.UploadAs(t, f.ed, "map.webp", media.TypeWebP, []byte("map"))
	_, err = f.withPicture("pic", "text", 1, pic)
	mustOK(t, err)
	v, err := f.Library.ThreadView(ctx, f.owner, f.art)
	mustOK(t, err)
	eq(t, "the files of version 2", pictures(v.Posts[1]), []string{brief.SHA256, pic.SHA256})
}

// Two pictures of a canvas can have the same contents under two names. An
// agent's picture with these contents takes the place of one of them, and two
// such pictures of an agent both stay.
func TestPicturesWithTheSameContentsStayTwo(t *testing.T) {
	f, pic := canvasWith(t)
	as := func(name string) media.FileRef {
		named := pic
		named.Name = name
		return named
	}
	names := func() []string {
		t.Helper()
		v, err := f.Library.ThreadView(ctx, f.owner, f.art)
		mustOK(t, err)
		var out []string
		for _, at := range v.Posts[len(v.Posts)-1].Attachments {
			out = append(out, at.File.Name)
		}
		return out
	}
	save := func(files ...media.FileRef) int {
		t.Helper()
		d, err := f.Library.SaveDraft(ctx, f.owner, library.DraftInput{ArtifactID: f.art, Title: "Notes", Body: "![a](map.webp) ![b](map-2.webp)", Files: files})
		mustOK(t, err)
		pub, err := f.Library.PublishDraft(ctx, f.owner, library.PublishDraftInput{ID: d.ID})
		mustOK(t, err)
		return pub.Version
	}
	both := []string{"map.webp", "map-2.webp"}
	v := save(pic, as("map-2.webp"))
	eq(t, "the owner's pictures", names(), both)
	f.UploadAs(t, f.ed, "map.webp", media.TypeWebP, []byte("map-bytes"))

	_, err := f.withPicture("same", "![a](map.webp) ![b](map-2.webp)", v, pic)
	mustOK(t, err)
	eq(t, "after the agent sent one again", names(), []string{"map-2.webp", "map.webp"})

	v = save(as("map-2.webp"))
	eq(t, "after the owner removed one", names(), []string{"map-2.webp"})

	two := as("new-2.webp")
	one := as("new.webp")
	_, err = f.Library.Show(ctx, f.ed, library.ShowInput{Title: "Notes", Summary: "![a](new.webp) ![b](new-2.webp)", ThreadID: f.art, RetryID: "two",
		BaseVersion: v, Attachments: []library.AttachmentInput{{File: &one}, {File: &two}}})
	mustOK(t, err)
	eq(t, "after the agent sent two", names(), []string{"new.webp", "new-2.webp"})
}
