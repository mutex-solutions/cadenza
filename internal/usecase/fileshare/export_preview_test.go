package fileshare_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math/rand/v2"
	"testing"

	"github.com/gen2brain/webp"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/fileshare"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func sharpPictures(t *testing.T, s *side) (media.FileRef, media.FileRef, []byte) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 2550, 2550))
	_, _ = rand.NewChaCha8([32]byte{1}).Read(img.Pix)
	var pixels bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	if err := enc.Encode(&pixels, img); err != nil {
		t.Fatal(err)
	}
	sharp := s.Upload("sharp.png", media.TypePNG, pixels.Bytes())
	picture := func(side int, name string) media.FileRef {
		var buf bytes.Buffer
		if err := webp.Encode(&buf, img.SubImage(image.Rect(0, 0, side, side)), webp.Options{Quality: 80, Method: 1}); err != nil {
			t.Fatal(err)
		}
		return s.Upload(name, media.TypeWebP, buf.Bytes())
	}
	small := picture(96, "small.webp")
	small.PreviewSHA256 = picture(32, "tiny.webp").SHA256
	sharp.PreviewSHA256 = picture(640, "preview.webp").SHA256
	return small, sharp, pixels.Bytes()
}

func TestExportDropsOnlyTheLargestPreviewThatMakesANoteTooBig(t *testing.T) {
	s := newSide(t, 1)
	small, sharp, pixels := sharpPictures(t, s)
	body := "![Small](small.webp)\n\n![Sharp](sharp.png)"
	d, err := s.Library.SaveDraft(ctx, s.owner, library.DraftInput{Title: "Pictures", Body: body, Files: []media.FileRef{small, sharp}})
	if err != nil {
		t.Fatal(err)
	}
	pub, err := s.Library.PublishDraft(ctx, s.owner, library.PublishDraftInput{ID: d.ID})
	if err != nil {
		t.Fatal(err)
	}
	ex, err := s.share.Export(ctx, s.owner, pub.ArtifactID, fileshare.ExportFileInput{})
	if err != nil {
		t.Fatal(err)
	}
	file, _ := s.Blobs.Get(ex.File.SHA256)
	reader := newSide(t, 2)
	out, err := reader.open(t, file, true)
	if err != nil {
		t.Fatal(err)
	}
	view, err := reader.Library.ThreadView(ctx, reader.owner, out.ArtifactID)
	if err != nil {
		t.Fatal(err)
	}
	atts := view.Posts[0].Attachments
	sharp.PreviewSHA256 = ""
	if len(atts) != 2 || *atts[0].File != small || *atts[1].File != sharp {
		t.Fatalf("opened pictures: %+v", atts)
	}
	if got, ok := reader.Blobs.Get(sharp.SHA256); !ok || !bytes.Equal(got, pixels) {
		t.Fatal("original picture missing or changed")
	}
}

func TestExportDropsPreviewsFromFilledTemplates(t *testing.T) {
	s := newSide(t, 1)
	a := s.agent(t)
	rng := rand.NewChaCha8([32]byte{2})
	upload := func(name, typ string, size int) media.FileRef {
		b := make([]byte, size)
		_, _ = rng.Read(b)
		return s.UploadAs(t, a, name, typ, b)
	}
	sharp := upload("sharp.png", media.TypePNG, 25<<20-180000)
	sharp.PreviewSHA256 = upload("preview.webp", media.TypeWebP, 300000).SHA256
	small := upload("small.webp", media.TypeWebP, 4096)
	small.PreviewSHA256 = upload("other.webp", media.TypeWebP, 200000).SHA256
	data, _ := json.Marshal(map[string]any{"summary": "x", "after": map[string]any{"file": sharp}, "changes": []string{"y"}})
	show, err := s.Library.Show(ctx, a, library.ShowInput{Title: "Redesign", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: "ui-change", Data: data}, {File: &small}}})
	if err != nil {
		t.Fatal(err)
	}
	var file bytes.Buffer
	if _, err := s.share.ExportTo(ctx, s.owner, show.ThreadID, fileshare.ExportFileInput{}, &file); err != nil {
		t.Fatal(err)
	}
	reader := newSide(t, 2)
	if _, err := reader.open(t, file.Bytes(), true); err != nil {
		t.Fatal(err)
	}
	for _, f := range []media.FileRef{sharp, small} {
		if _, ok := reader.Blobs.Get(f.SHA256); !ok {
			t.Errorf("missing %s", f.Name)
		}
	}
}

func TestExportStillTooLargeWithoutPreviews(t *testing.T) {
	s := newSide(t, 1)
	_, sharp, _ := sharpPictures(t, s)
	// The preview is also a separate attachment. Its bytes must stay.
	preview, _ := s.Blobs.Get(sharp.PreviewSHA256)
	original := s.Upload("another.webp", media.TypeWebP, preview)
	up, err := s.Library.Upload(ctx, s.owner, library.UploadArtifactInput{Title: "Both", Files: []media.FileRef{sharp, original}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.share.Export(ctx, s.owner, up.ArtifactID, fileshare.ExportFileInput{})
	if !kernel.Is(err, kernel.KindInvalid) || err.Error() != "the file would be over 25 MB, which is the limit (fix: export an artifact with smaller files)" {
		t.Fatalf("export: %v", err)
	}
}
