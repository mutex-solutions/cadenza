package library_test

import (
	"encoding/json"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A session that names the hash of a file it didn't upload gets no file, in
// whatever field it names it: neither another session's upload that waits for
// its post nor the owner's own. The one who uploaded it still posts it.
func TestNamingAHashGetsNoFile(t *testing.T) {
	inTemplate := func(f media.FileRef) library.AttachmentInput {
		data, _ := json.Marshal(map[string]any{"summary": "x", "after": map[string]any{"file": f}})
		return library.AttachmentInput{Template: "ui-change", Data: data}
	}
	asFile := func(f media.FileRef) library.AttachmentInput { return library.AttachmentInput{File: &f} }
	withPreview := func(own, named media.FileRef) media.FileRef {
		own.PreviewSHA256 = named.SHA256
		return own
	}
	fields := map[string]func(own, named media.FileRef) library.AttachmentInput{
		"a file":                         func(_, named media.FileRef) library.AttachmentInput { return asFile(named) },
		"a file's preview":               func(own, named media.FileRef) library.AttachmentInput { return asFile(withPreview(own, named)) },
		"a template's picture":           func(_, named media.FileRef) library.AttachmentInput { return inTemplate(named) },
		"a template's picture's preview": func(own, named media.FileRef) library.AttachmentInput { return inTemplate(withPreview(own, named)) },
	}
	for field, naming := range fields {
		for _, by := range []string{"another session", "the owner"} {
			t.Run(field+" of "+by, func(t *testing.T) {
				f := setup(t)
				_, other := f.Session(t, f.mk, "session-other")
				own := f.UploadAs(t, f.a, "own.webp", media.TypeWebP, []byte("own"))
				var named media.FileRef
				if by == "the owner" {
					named = f.Upload("waiting.webp", media.TypeWebP, []byte("not posted yet"))
				} else {
					named = f.UploadAs(t, other, "waiting.webp", media.TypeWebP, []byte("not posted yet"))
				}
				in := library.ShowInput{Title: "Mine", RetryID: "r1", Attachments: []library.AttachmentInput{naming(own, named)}}
				if _, err := f.Library.Show(ctx, f.a, in); !kernel.HasReason(err, kernel.ReasonNotUploaded) {
					t.Errorf("the post: %v, want the file not uploaded", err)
				}
				if link, err := f.Library.AgentFileURL(ctx, f.a, named.SHA256, ""); !kernel.Is(err, kernel.KindNotFound) {
					t.Errorf("a link to the file: %+v, %v", link, err)
				}
				if use, err := f.Files.FileUse(ctx, f.owner, named.SHA256, f.a.SessionID); err != nil || use != (files.Use{}) {
					t.Errorf("the session's use of the file: %+v, %v", use, err)
				}
				if by == "the owner" {
					mustOK(t, f.Files.Confirm(ctx, f.owner, []media.FileRef{named}))
					return
				}
				_, err := f.Library.Show(ctx, other, library.ShowInput{Title: "Theirs", RetryID: "r2", Attachments: []library.AttachmentInput{asFile(named)}})
				mustOK(t, err)
			})
		}
	}
}
