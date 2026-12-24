package s3

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/files"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func TestImportReturnsWhenS3UploadAndCleanupStall(t *testing.T) {
	ctx := context.Background()
	archive, sha := attachmentExport(t)
	var recovered atomic.Bool
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodHead:
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodDelete && recovered.Load():
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut || r.Method == http.MethodDelete:
			_, _ = io.Copy(io.Discard, r.Body)
			select {
			case <-r.Context().Done():
			case <-stop:
			}
		default:
			t.Errorf("unexpected S3 request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)
	cfg := testConfig(srv.URL)
	cfg.HTTPClient = &http.Client{Transport: shortDeleteDeadline{http.DefaultTransport}}
	store := newStore(t, cfg)
	store.spoolTimeout = func(int64) time.Duration { return 200 * time.Millisecond }
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	dropper := files.NewDropper(e.Store.Files(), store)
	svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Archive: e.Store.Archive(),
		Blobs: store, Sweeper: dropper, Renderer: testkit.Markdown{}, Clock: e.Clock})
	must(t, svc.Load(ctx))
	err := runImportWithStalledCleanup(ctx, t, svc, owner, archive, stop)
	var unavailable *kernel.Error
	if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &unavailable) || unavailable.Kind != kernel.KindUnavailable ||
		unavailable.Fix != "check that the object store is responding, then try again" {
		t.Fatalf("want the upload timeout and fix after cleanup, got %v", err)
	}
	release, err := svc.StartImport(owner)
	must(t, err)
	release()
	pending, err := e.Store.Library().PendingFiles(ctx, 10)
	must(t, err)
	if !slices.Equal(pending, []string{sha}) {
		t.Fatalf("pending deletions after a stalled DELETE = %v, want %s", pending, sha)
	}
	recovered.Store(true)
	must(t, dropper.DropUnused(ctx, pending))
	pending, err = e.Store.Library().PendingFiles(ctx, 10)
	must(t, err)
	if len(pending) != 0 {
		t.Fatalf("pending deletions after S3 acknowledged retry = %v", pending)
	}
}

func attachmentExport(t *testing.T) ([]byte, string) {
	t.Helper()
	ctx := context.Background()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	f := e.Upload("attachment.bin", media.TypeOctetStream, []byte("attachment"))
	_, err := e.Library.Upload(ctx, owner, library.UploadArtifactInput{Title: "Attachment", Files: []media.FileRef{f}})
	must(t, err)
	var archive bytes.Buffer
	must(t, e.Accounts.Export(ctx, owner, &archive))
	return archive.Bytes(), f.SHA256
}

func runImportWithStalledCleanup(ctx context.Context, t *testing.T, svc *account.Service, owner kernel.OwnerID, archive []byte, stop chan struct{}) error {
	t.Helper()
	release, err := svc.StartImport(owner)
	must(t, err)
	result := make(chan error, 1)
	go func() {
		_, err := svc.Import(ctx, owner, "", bytes.NewReader(archive), int64(len(archive)))
		release()
		result <- err
	}()
	select {
	case err := <-result:
		close(stop)
		return err
	case <-time.After(4 * time.Second):
		close(stop)
		t.Fatalf("import did not return while S3 cleanup was stalled; after releasing the store: %v", <-result)
		return nil
	}
}

// Shorten the real DELETE deadline for the test; a request without one must still hang.
type shortDeleteDeadline struct{ http.RoundTripper }

func (t shortDeleteDeadline) RoundTrip(r *http.Request) (*http.Response, error) {
	if deadline, ok := r.Context().Deadline(); r.Method == http.MethodDelete && ok && time.Until(deadline) <= 30*time.Second {
		ctx, cancel := context.WithTimeout(r.Context(), 200*time.Millisecond)
		defer cancel()
		return t.RoundTripper.RoundTrip(r.WithContext(ctx))
	}
	return t.RoundTripper.RoundTrip(r)
}
