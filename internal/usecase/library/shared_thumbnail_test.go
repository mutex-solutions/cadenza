package library

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

type thumbnailFiles struct {
	Files
	preview bool
}

func (f thumbnailFiles) RowURL(_ context.Context, ref media.FileRef) (files.FileURL, error) {
	return files.FileURL{URL: ref.SHA256}, nil
}

func (f thumbnailFiles) DownloadURL(_ context.Context, owner kernel.OwnerID, sha, _ string) (files.FileURL, error) {
	if owner != "sender" || !f.preview {
		return files.FileURL{}, kernel.NotFound("missing preview")
	}
	return files.FileURL{URL: sha}, nil
}

func TestReceivedDrawingUsesOnlySendersStoredPreview(t *testing.T) {
	r := PageRow{SharedSlug: "copy", From: &SharedBy{ID: "sender"}, SharedPicture: &media.FileRef{Type: media.TypePNG, SHA256: "picture", PreviewSHA256: "preview"}}
	for stored, want := range map[bool]string{true: "preview", false: "picture"} {
		s := Service{files: thumbnailFiles{preview: stored}}
		items, err := s.items(t.Context(), []PageRow{r}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := items[0].ThumbURL; got != want {
			t.Errorf("thumbnail %q, want %q", got, want)
		}
	}
}
