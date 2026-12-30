package sharing

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type sceneFiles struct{ Files }

func (sceneFiles) ConfirmCopy(context.Context, kernel.OwnerID, []media.FileRef) (files.CopyReader, error) {
	return func(context.Context, string, int64) ([]byte, error) {
		return []byte(`{"type":"excalidraw","elements":[]}`), nil
	}, nil
}

func TestIncomingSceneLimit(t *testing.T) {
	s := Service{d: Deps{Files: sceneFiles{}}}
	for _, opened := range []bool{false, true} {
		c := CopyContent{Kind: librarydomain.KindDrawing}
		for i, h := range []string{"first", "second"} {
			f := media.FileRef{SHA256: h, Name: "plan.excalidraw", Type: media.TypeOctetStream}
			if opened {
				f.Drawing = &media.DrawingPictures{}
			}
			c.Post.Attachments = append(c.Post.Attachments, library.AttachmentView{File: &f})
			err := s.confirmCopy(t.Context(), "owner", c)
			if i == 0 && err != nil || i == 1 && !kernel.Is(err, kernel.KindInvalid) {
				t.Errorf("opened=%t scenes=%d: %v", opened, i+1, err)
			}
		}
	}
}

// An agent's artifact may hold several drawings as files: none of them is
// read, so they cost nothing.
func TestIncomingPageWithSeveralSceneFiles(t *testing.T) {
	s := Service{d: Deps{Files: sceneFiles{}}}
	var c CopyContent
	for _, h := range []string{"first", "second", "third"} {
		c.Post.Attachments = append(c.Post.Attachments, library.AttachmentView{File: &media.FileRef{SHA256: h, Name: h + ".excalidraw", Type: media.TypeOctetStream}})
	}
	if err := s.confirmCopy(t.Context(), "owner", c); err != nil {
		t.Fatal(err)
	}
}

// One scene attached again and again must not bring new pictures to read.
func TestIncomingSceneWithOtherPictures(t *testing.T) {
	at := func(pictures *media.DrawingPictures) library.AttachmentView {
		return library.AttachmentView{File: &media.FileRef{SHA256: "scene", Name: "plan.excalidraw", Type: media.TypeOctetStream, Drawing: pictures}}
	}
	one, other := &media.DrawingPictures{SVG: "one"}, &media.DrawingPictures{SVG: "other"}
	for name, c := range map[string]struct {
		attached []library.AttachmentView
		ok       bool
	}{
		"the same":              {[]library.AttachmentView{at(one), at(nil), at(one)}, true},
		"another":               {[]library.AttachmentView{at(one), at(other)}, false},
		"another, after a file": {[]library.AttachmentView{at(nil), at(one), at(nil), at(other)}, false},
	} {
		content := CopyContent{Kind: librarydomain.KindDrawing, Post: library.PostView{Attachments: c.attached}}
		if err := checkCopyScenes(content); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}
