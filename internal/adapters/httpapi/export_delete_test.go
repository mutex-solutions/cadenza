package httpapi_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// pausedBlobs stops at the first file read until resume is closed.
type pausedBlobs struct {
	*testkit.Blobs
	once            sync.Once
	reading, resume chan struct{}
}

func (b *pausedBlobs) ReadBlob(ctx context.Context, sha string) (io.ReadCloser, error) {
	b.once.Do(func() {
		close(b.reading)
		<-b.resume
	})
	return b.Blobs.ReadBlob(ctx, sha)
}

// Deleting your account waits for the export you took first: while its files
// are being read the deletion is refused, and the export has them all.
func TestDeletingYourAccountDoesNotOvertakeItsExport(t *testing.T) {
	e := testkit.New(t)
	blobs := &pausedBlobs{Blobs: e.Blobs, reading: make(chan struct{}), resume: make(chan struct{})}
	h := harnessFor(t, e, func(d *httpapi.Deps) {
		d.Accounts = account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Archive: e.Store.Archive(),
			Blobs: blobs, Sweeper: files.NewDropper(e.Store.Files(), e.Blobs), Renderer: testkit.Markdown{}, Clock: e.Clock})
	})
	h.Public(t)
	member, token := h.Member(t, "mai@example.com", account.RoleMember)
	refs := uploadedPlan(t, h, member)

	type download struct {
		body []byte
		err  error
	}
	got := make(chan download, 1)
	req, err := http.NewRequestWithContext(t.Context(), "GET", h.srv.URL+"/api/v1/account/export?id=first", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	go func() {
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			got <- download{err: err}
			return
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		got <- download{body, err}
	}()
	select {
	case <-blobs.reading:
	case d := <-got:
		t.Fatalf("the export ended before it read a file: %q %v", d.body, d.err)
	}
	code, refused := h.call(t, "POST", "/api/v1/account/delete", token, spec.AccountDeleteInput{Confirm: "mai@example.com"}, nil)
	close(blobs.resume)
	if code != http.StatusConflict || refused.Kind != string(kernel.KindConflict) || refused.Fix == "" {
		t.Errorf("deleting the account during its export: %d %+v, want a conflict that says what to do", code, refused)
	}
	d := <-got
	if d.err != nil {
		t.Fatal(d.err)
	}
	z, err := zip.NewReader(bytes.NewReader(d.body), int64(len(d.body)))
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range refs {
		if _, err := z.Open("files/" + ref.SHA256); err != nil {
			t.Errorf("the export lacks a file: %v", err)
		}
	}
	if t.Failed() {
		return
	}
	h.mustCall(t, "POST", "/api/v1/account/delete", token, spec.AccountDeleteInput{Confirm: "mai@example.com"}, nil)
}

// uploadedPlan is an artifact of member's with two files.
func uploadedPlan(t *testing.T, h *harness, member kernel.OwnerID) []media.FileRef {
	t.Helper()
	var refs []media.FileRef
	for _, text := range []string{"<p>one</p>", "<p>two</p>"} {
		ref := media.FileRef{SHA256: sha(text), Size: int64(len(text)), Type: media.TypeHTML, Name: "page.html"}
		if _, err := h.Files.PrepareUpload(t.Context(), member, []media.FileRef{ref}); err != nil {
			t.Fatal(err)
		}
		h.Blobs.Put(ref.SHA256, []byte(text))
		refs = append(refs, ref)
	}
	if _, err := h.Library.Upload(t.Context(), member, library.UploadArtifactInput{Title: "Plan", Files: refs}); err != nil {
		t.Fatal(err)
	}
	return refs
}
