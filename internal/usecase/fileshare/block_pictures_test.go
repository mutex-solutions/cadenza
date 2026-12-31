package fileshare_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"slices"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/cadenzafile"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestNoteBlockPicturesRoundTrip(t *testing.T) {
	owner := newSide(t, 1)
	block, red, blue := photoCard(t, owner)
	body := "Colors\n\n![Pair](" + block.Name + ")\n\n![Blue](blue.webp)"
	d, err := owner.Library.SaveDraft(ctx, owner.owner, library.DraftInput{Title: "Pair", Body: body, Files: []media.FileRef{block, blue}})
	if err != nil {
		t.Fatal(err)
	}
	pub, err := owner.Library.PublishDraft(ctx, owner.owner, library.PublishDraftInput{ID: d.ID})
	if err != nil {
		t.Fatal(err)
	}
	ex, err := owner.share.Export(ctx, owner.owner, pub.ArtifactID, fileshare.ExportFileInput{})
	if err != nil {
		t.Fatal(err)
	}
	file, _ := owner.Blobs.Get(ex.File.SHA256)
	check := func(t *testing.T, reader *side, id, wantBody string) {
		t.Helper()
		v, err := reader.Library.ThreadView(ctx, reader.owner, id)
		if err != nil {
			t.Fatal(err)
		}
		p := v.Posts[0]
		if p.Summary != wantBody || len(p.Attachments) != 2 || p.Attachments[0].File.SHA256 != block.SHA256 ||
			!slices.Equal(p.Attachments[0].File.Related(), []media.FileRef{red, blue}) {
			t.Fatalf("opened note: %+v", p)
		}
		for _, hash := range block.Hashes() {
			want, _ := owner.Blobs.Get(hash)
			if got, ok := reader.Blobs.Get(hash); !ok || !bytes.Equal(got, want) {
				t.Errorf("missing or changed bytes for %s", hash)
			}
		}
	}
	// Earlier exports listed the block but carried only top-level files.
	old := cadenzafile.Artifact{ID: pub.ArtifactID, Title: "Pair", Kind: "canvas", Version: 1, Files: []media.FileRef{block, blue}}
	page, _ := owner.Blobs.Get(block.SHA256)
	pixels, _ := owner.Blobs.Get(blue.SHA256)
	contents := map[string][]byte{block.SHA256: page, blue.SHA256: pixels}
	t.Run("old file on another server", func(t *testing.T) {
		checkMissingPicture(t, signedArtifact(t, old, contents))
	})
	id := openSignedArtifact(t, owner, old, contents)
	check(t, owner, id, "")
	open := func(t *testing.T, reader *side) {
		out, err := reader.open(t, file, true)
		if err != nil {
			t.Fatal(err)
		}
		check(t, reader, out.ArtifactID, body)
		if out.Files != 3 {
			t.Errorf("got %d files, want the block and two pictures", out.Files)
		}
	}
	t.Run("owner", func(t *testing.T) { open(t, owner) })
	t.Run("new reader", func(t *testing.T) { open(t, newSide(t, 2)) })
}

func checkMissingPicture(t *testing.T, file []byte) {
	t.Helper()
	_, err := newSide(t, 3).open(t, file, true)
	if err == nil || err.Error() != "this file was made by an older version and lacks a picture (red.webp) (fix: ask for a new export)" {
		t.Errorf("old file on another server: %v", err)
	}
}

func photoCard(t *testing.T, owner *side) (media.FileRef, media.FileRef, media.FileRef) {
	t.Helper()
	const card = `{"name":"photo-card","fields":[{"name":"left","type":"picture"},{"name":"right","type":"picture"}],"html":"<img data-cz-file='{{left}}'><img data-cz-file='{{right}}'>","sample":{}}`
	if _, err := owner.Catalog.Save(ctx, owner.owner, "pasted", []byte(card), "", nil); err != nil {
		t.Fatal(err)
	}
	webp := func(name, encoded string) media.FileRef {
		b, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			t.Fatal(err)
		}
		return owner.Upload(name, media.TypeWebP, b)
	}
	red := webp("red.webp", "UklGRhwAAABXRUJQVlA4TA8AAAAvAUAAAAcQ/Y/+ByKi/wEA")
	blue := webp("blue.webp", "UklGRhwAAABXRUJQVlA4TA8AAAAvAUAAAAcQ0f/+ByKi/wEA")
	red.PreviewSHA256 = webp("small.webp", "UklGRhwAAABXRUJQVlA4TA8AAAAvAAAAAAcQ/Y/+ByKi/wEA").SHA256
	data, _ := json.Marshal(map[string]any{"left": map[string]any{"file": red}, "right": map[string]any{"file": blue}})
	block, err := owner.Library.FillBlock(ctx, owner.owner, "photo-card", data)
	if err != nil {
		t.Fatal(err)
	}
	return block, red, blue
}
