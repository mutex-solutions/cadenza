package library_test

import (
	"context"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/permissiondomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// beforeConfirm runs fn once, as an agent's post is about to confirm its files.
type beforeConfirm struct {
	*files.Service
	fn func()
}

func (b *beforeConfirm) ConfirmAgent(ctx context.Context, owner kernel.OwnerID, session string, refs []media.FileRef) error {
	if fn := b.fn; fn != nil {
		b.fn = nil
		fn()
	}
	return b.Service.ConfirmAgent(ctx, owner, session, refs)
}

// Two sessions post the same new file, and the other one's post lands while
// this one's files are checked. This one still needs an upload of its own:
// with it the post is made, without it the post is refused.
func TestAFilePostedMeanwhileNeedsAnUploadOfItsOwn(t *testing.T) {
	f := setup(t)
	f.setLevel(t, permissiondomain.LevelOwnWork)
	_, b := f.Session(t, f.mk, "session-2")
	data := []byte("<p>same page</p>")
	file := f.UploadAs(t, f.a, "page.html", media.TypeHTML, data)
	racing := &beforeConfirm{f.Files, func() { f.postFile(t, file) }}
	lib := library.NewService(library.Deps{Store: f.Store.Library(), Files: racing, Templates: f.Catalog, Renderer: testkit.Markdown{},
		Clock: f.Clock, Publisher: f.Bus, Permissions: f.Permission, Sessions: f.Access, Quota: f.Accounts, BaseURL: f.BaseURL})
	in := library.ShowInput{Title: "Mine", NewThread: true, RetryID: "b", Attachments: []library.AttachmentInput{{File: &file}}}
	if _, err := lib.Show(ctx, b, in); !kernel.HasReason(err, kernel.ReasonNotUploaded) {
		t.Fatalf("posted a file only the other session uploaded: %v", err)
	}
	f.UploadAs(t, b, "page.html", media.TypeHTML, data)
	if _, err := lib.Show(ctx, b, in); err != nil {
		t.Fatalf("with its own upload: %v", err)
	}
}
