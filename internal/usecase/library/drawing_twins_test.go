package library_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A drawing's picture that a later version of the note no longer has comes from
// the version that had it: what leaves the server shows the drawing. The stored
// version stays as it is.
func TestADrawingKeepsItsPictureFromAnEarlierVersion(t *testing.T) {
	f := setup(t)
	scene := func(name, shape string) media.FileRef {
		return f.Upload(name, media.TypeOctetStream, []byte(`{"type":"excalidraw","elements":[{"id":"`+shape+`","type":"rectangle"}]}`))
	}
	first, second, changed := scene("map.excalidraw", "a"), scene("copy.excalidraw", "a"), scene("copy.excalidraw", "b")
	old := f.Upload("drawing-"+first.SHA256+".webp", media.TypeWebP, []byte("old picture"))
	fresh := f.Upload("drawing-"+changed.SHA256+".webp", media.TypeWebP, []byte("new picture"))
	note := f.canvas(t, "Trip", "one")
	x, err := f.Library.Resolve(ctx, library.Caller{Account: f.owner}, note.ArtifactID, librarydomain.RoleEdit)
	mustOK(t, err)
	const both = "![Map](map.excalidraw)\n\n![Map](copy.excalidraw)"
	save := func(base int, body string, files ...media.FileRef) {
		t.Helper()
		_, err := f.Library.SaveNote(ctx, x, library.NoteSave{BaseVersion: base, Body: body, Files: files})
		mustOK(t, err)
	}
	save(1, both, first, old, second)
	save(2, both, first, fresh, changed)
	save(3, "No drawing in the text.", first)

	names := func(files []media.FileRef) (out []string) {
		for _, f := range files {
			out = append(out, f.Name)
		}
		return out
	}
	for version, want := range map[int][]string{
		2: {first.Name, old.Name, second.Name},
		3: {first.Name, fresh.Name, changed.Name, old.Name},
		4: {first.Name},
	} {
		snap, err := f.Library.Snapshot(ctx, f.owner, note.ArtifactID, version)
		mustOK(t, err)
		if got := names(snap.Files); !slices.Equal(got, want) {
			t.Errorf("version %d as a copy has %q, want %q", version, got, want)
		}
		var shown []media.FileRef
		for i, a := range snap.Post.Attachments {
			same(t, "index", a.Index, i)
			shown = append(shown, *a.File)
		}
		if got := names(shown); !slices.Equal(got, want) {
			t.Errorf("version %d as a copy shows %q, want %q", version, got, want)
		}
		out, err := f.Library.Export(ctx, f.owner, note.ArtifactID, version)
		mustOK(t, err)
		if got := names(out.Files); !slices.Equal(got, want) {
			t.Errorf("version %d as a file has %q, want %q", version, got, want)
		}
	}
	posts, err := f.Store.Library().ListPosts(ctx, f.owner, note.ArtifactID)
	mustOK(t, err)
	same(t, "files of the stored version", len(posts[2].Attachments), 3)
}

// A full note has no room for a picture from before: it goes out with its own
// files, and doesn't fail.
func TestAFullNoteGoesOutWithoutALostPicture(t *testing.T) {
	f := setup(t)
	scene := f.Upload("map.excalidraw", media.TypeOctetStream, []byte(`{"type":"excalidraw","elements":[]}`))
	picture := f.Upload("drawing-"+scene.SHA256+".webp", media.TypeWebP, []byte("picture"))
	body, full := "![Map](map.excalidraw)", []media.FileRef{scene}
	for i := len(full); i < library.MaxAttachments; i++ {
		name := fmt.Sprintf("p%d.webp", i)
		full = append(full, f.Upload(name, media.TypeWebP, []byte(name)))
		body += "\n\n![](" + name + ")"
	}
	note := f.canvas(t, "Trip", "one")
	x, err := f.Library.Resolve(ctx, library.Caller{Account: f.owner}, note.ArtifactID, librarydomain.RoleEdit)
	mustOK(t, err)
	for i, files := range [][]media.FileRef{{scene, picture}, full} {
		text := body
		if i == 0 {
			text = "![Map](map.excalidraw)"
		}
		_, err := f.Library.SaveNote(ctx, x, library.NoteSave{BaseVersion: i + 1, Body: text, Files: files})
		mustOK(t, err)
	}
	snap, err := f.Library.Snapshot(ctx, f.owner, note.ArtifactID, 3)
	mustOK(t, err)
	same(t, "files of the copy", len(snap.Files), library.MaxAttachments)
	out, err := f.Library.Export(ctx, f.owner, note.ArtifactID, 3)
	mustOK(t, err)
	same(t, "files of the export", len(out.Files), library.MaxAttachments)
}
