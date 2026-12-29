package s3

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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
	checkStalledImportCleanup(t, 1)
}

func TestImportMarksAllAttachmentsBeforeTryingOneStalledDelete(t *testing.T) {
	checkStalledImportCleanup(t, 3)
}

func checkStalledImportCleanup(t *testing.T, count int) {
	t.Helper()
	ctx := context.Background()
	archive, hashes := attachmentExport(t, count)
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	stalled := stalledImportStore(t, e, hashes)
	dropper := files.NewDropper(e.Store.Files(), stalled.store)
	files.NewService(e.Store.Files(), stalled.store, e.Clock).UseDropper(dropper)
	svc := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Archive: e.Store.Archive(),
		Blobs: stalled.store, Sweeper: dropper, Renderer: testkit.Markdown{}, Clock: e.Clock})
	must(t, svc.Load(ctx))
	err := runImportWithStalledCleanup(ctx, t, svc, owner, archive, stalled.stop)
	var unavailable *kernel.Error
	if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &unavailable) || unavailable.Kind != kernel.KindUnavailable ||
		unavailable.Fix != "check that the object store is responding, then try again" {
		t.Fatalf("want the upload timeout and fix after cleanup, got %v", err)
	}
	if got := stalled.deletes.Load(); got != 1 {
		t.Errorf("sent %d DELETEs before returning the import error, want 1", got)
	}
	release, err := svc.StartImport(owner, nil)
	must(t, err)
	release()
	pending, err := e.Store.Library().PendingFiles(ctx, "", 10)
	must(t, err)
	if !slices.Equal(pending, hashes) {
		t.Fatalf("pending deletions after a stalled DELETE = %v, want %v", pending, hashes)
	}
	stalled.recovered.Store(true)
	e.Clock.Advance(time.Hour) // the stalled DELETE can't be carried out any more
	must(t, dropper.DropUnused(ctx, pending))
	pending, err = e.Store.Library().PendingFiles(ctx, "", 10)
	must(t, err)
	if len(pending) != 0 {
		t.Fatalf("pending deletions after S3 acknowledged retry = %v", pending)
	}
}

type stalledImport struct {
	store     *Store
	stop      chan struct{}
	recovered atomic.Bool
	deletes   atomic.Int32
}

func stalledImportStore(t *testing.T, e *testkit.Env, hashes []string) *stalledImport {
	t.Helper()
	var puts atomic.Int32
	stalled := &stalledImport{stop: make(chan struct{})}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodHead:
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodDelete && stalled.recovered.Load():
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete:
			if stalled.deletes.Add(1) == 1 {
				pending, err := e.Store.Library().PendingFiles(r.Context(), "", 10)
				if err != nil || !slices.Equal(pending, hashes) {
					t.Errorf("pending at first DELETE = %v, want %v (error %v)", pending, hashes, err)
				}
			}
			stallRequest(r, stalled.stop)
		case r.Method == http.MethodPut:
			if int(puts.Add(1)) == len(hashes) {
				stallRequest(r, stalled.stop)
				return
			}
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected S3 request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)
	cfg := testConfig(srv.URL)
	cfg.HTTPClient = &http.Client{Transport: shortObjectDeadline{http.DefaultTransport}}
	stalled.store = newStore(t, cfg)
	stalled.store.spoolTimeout = func(int64) time.Duration { return 200 * time.Millisecond }
	return stalled
}

func stallRequest(r *http.Request, stop <-chan struct{}) {
	_, _ = io.Copy(io.Discard, r.Body)
	select {
	case <-r.Context().Done():
	case <-stop:
	}
}

func attachmentExport(t *testing.T, count int) ([]byte, []string) {
	t.Helper()
	ctx := context.Background()
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	var refs []media.FileRef
	var hashes []string
	for i := range count {
		name := fmt.Sprintf("attachment-%d.bin", i)
		ref := e.Upload(name, media.TypeOctetStream, []byte(name))
		refs = append(refs, ref)
		hashes = append(hashes, ref.SHA256)
	}
	_, err := e.Library.Upload(ctx, owner, library.UploadArtifactInput{Title: "Attachment", Files: refs})
	must(t, err)
	var archive bytes.Buffer
	must(t, e.Accounts.Export(ctx, owner, &archive))
	slices.Sort(hashes)
	return archive.Bytes(), hashes
}

func runImportWithStalledCleanup(ctx context.Context, t *testing.T, svc *account.Service, owner kernel.OwnerID, archive []byte, stop chan struct{}) error {
	t.Helper()
	release, err := svc.StartImport(owner, nil)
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

// Shorten real HEAD and DELETE deadlines; requests without one must still hang.
type shortObjectDeadline struct{ http.RoundTripper }

func (t shortObjectDeadline) RoundTrip(r *http.Request) (*http.Response, error) {
	bounded := r.Method == http.MethodDelete || r.Method == http.MethodHead
	if deadline, ok := r.Context().Deadline(); bounded && ok && time.Until(deadline) <= 30*time.Second {
		ctx, cancel := context.WithTimeout(r.Context(), 200*time.Millisecond)
		defer cancel()
		return t.RoundTripper.RoundTrip(r.WithContext(ctx))
	}
	return t.RoundTripper.RoundTrip(r)
}

func TestStatTimesOutWhenStoreNeverAnswers(t *testing.T) {
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { stallRequest(r, stop) }))
	defer srv.Close()
	defer close(stop)
	cfg := testConfig(srv.URL)
	cfg.HTTPClient = &http.Client{Transport: shortObjectDeadline{http.DefaultTransport}}
	store := newStore(t, cfg)
	result := make(chan error, 1)
	go func() {
		_, _, err := store.Stat(context.Background(), shaHex([]byte("attachment")))
		result <- err
	}()
	select {
	case err := <-result:
		var unavailable *kernel.Error
		if !errors.Is(err, context.DeadlineExceeded) || !errors.As(err, &unavailable) || unavailable.Kind != kernel.KindUnavailable || unavailable.Fix == "" {
			t.Fatalf("want a HEAD timeout with a fix, got %v", err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("HEAD did not return while S3 was stalled")
	}
}
