package account_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestImportKeepsAddedBlock(t *testing.T) {
	for _, name := range []string{"week-card", "text"} {
		t.Run(name, func(t *testing.T) { importAdded(t, name) })
	}
}
func importAdded(t *testing.T, name string) {
	src := testkit.New(t)
	owner, _ := src.Owner(t)
	_, err := src.Catalog.Make(ctx, owner, "owner", []byte(`{"name":"week-card","fields":[],"html":"<p>Week</p>","sample":{}}`))
	must(t, err)
	made, err := src.Library.NewPage(ctx, owner, library.UploadArtifactInput{Title: "Report"}, "bug-fix", []byte(`{"symptom":"x","cause":"y"}`))
	must(t, err)
	data := json.RawMessage(`{}`)
	if name == "text" {
		data = json.RawMessage(`"Extra"`)
	}
	_, err = src.Library.SavePage(ctx, owner, made.ArtifactID, library.PageChange{BaseVersion: 1, Add: true, Block: name, Data: data})
	must(t, err)
	var buf bytes.Buffer
	must(t, src.Accounts.Export(ctx, owner, &buf))
	dst := testkit.New(t)
	dest, _ := dst.Owner(t)
	must(t, importInto(t, dst, dest, buf.Bytes()))
	post, err := dst.Store.Library().LatestPost(ctx, dest, made.ArtifactID)
	must(t, err)
	if !bytes.Contains(post.Attachments[0].View, []byte(`"added":true`)) {
		t.Fatal("import dropped the added block")
	}
}

func TestEditImportedBlock(t *testing.T) {
	for _, step := range []string{"changed", "removed"} {
		t.Run(step, func(t *testing.T) {
			src := testkit.New(t)
			owner, _ := src.Owner(t)
			const name = "week-card"
			_, err := src.Catalog.Make(ctx, owner, "owner", []byte(`{"name":"week-card","fields":[],"html":"Week","sample":{}}`))
			must(t, err)
			data := json.RawMessage(`{}`)
			page, err := src.Library.NewPage(ctx, owner, library.UploadArtifactInput{Title: "Week"}, name, data)
			must(t, err)
			f, err := src.Library.FillBlock(ctx, owner, name, data)
			must(t, err)
			in := library.DraftInput{Title: "Note", Body: "One", Files: []media.FileRef{f}}
			draft, err := src.Library.SaveDraft(ctx, owner, in)
			must(t, err)
			note, err := src.Library.PublishDraft(ctx, owner, library.PublishDraftInput{ID: draft.ID})
			must(t, err)
			if step == "removed" {
				must(t, src.Catalog.Change(ctx, owner, "block", name, "delete", 0))
			} else {
				_, err = src.Catalog.Make(ctx, owner, "owner", []byte(`{"name":"week-card","fields":[],"html":"Changed","sample":{}}`))
				must(t, err)
			}
			var buf bytes.Buffer
			must(t, src.Accounts.Export(ctx, owner, &buf))
			dst := testkit.New(t)
			dest, _ := dst.Owner(t)
			must(t, importInto(t, dst, dest, buf.Bytes()))
			_, err = dst.Library.SavePage(ctx, dest, page.ArtifactID, library.PageChange{BaseVersion: 1, Data: data})
			must(t, err)
			in.ArtifactID = note.ArtifactID
			in.Body = "Two"
			in.BaseVersion = 1
			_, err = dst.Library.SaveDraft(ctx, dest, in)
			must(t, err)
		})
	}
}
