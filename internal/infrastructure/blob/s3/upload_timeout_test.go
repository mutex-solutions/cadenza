package s3

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
)

func TestStagedUploadTimeoutScalesWithSize(t *testing.T) {
	for size, want := range map[int64]time.Duration{
		0:             30 * time.Second,
		1:             31 * time.Second,
		media.MB:      31 * time.Second,
		64 * media.MB: 94 * time.Second,
		1 << 32:       10 * time.Minute,
	} {
		if got := stagedUploadTimeout(size); got != want {
			t.Errorf("timeout for %d bytes = %v, want %v", size, got, want)
		}
	}
}

func TestStagedUploadTimeoutAlsoCoversReading(t *testing.T) {
	store := noBlobPUT(t)
	store.spoolTimeout = func(int64) time.Duration { return 0 }
	input := blobReaderFunc(func([]byte) (int, error) {
		t.Error("read started after the staging deadline")
		return 0, io.EOF
	})
	err := store.WriteBlob(context.Background(), shaHex([]byte("abc")), 3, input)
	if !errors.Is(err, context.DeadlineExceeded) || !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("want a storage timeout before reading, got %v", err)
	}
}

func TestStagedBlobTimeoutLetsNextUploadThrough(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	hung := make(chan struct{}, 2)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("reading PUT: %v", err)
			return
		}
		switch string(body) {
		case "abc":
			hung <- struct{}{}
			select {
			case <-r.Context().Done():
			case <-ctx.Done():
			}
		case "next":
			w.WriteHeader(http.StatusOK)
		default:
			t.Errorf("unexpected upload: %q", body)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	defer cancel()
	store := newStore(t, testConfig(srv.URL))
	store.spoolTimeout = func(int64) time.Duration { return time.Second }
	stuck := make(chan error, 2)
	for range 2 {
		go func() {
			stuck <- store.WriteBlob(ctx, shaHex([]byte("abc")), 3, io.LimitReader(strings.NewReader("abc"), 3))
		}()
	}
	for range 2 {
		select {
		case <-hung:
		case err := <-stuck:
			t.Fatalf("upload returned before the server received both PUTs: %v", err)
		case <-ctx.Done():
			t.Fatal("server did not receive both PUTs")
		}
	}
	if got := len(blobSpoolSlots); got != 2 {
		t.Fatalf("%d staging slots held during two PUTs, want 2", got)
	}
	waiting := waitingContext{Context: ctx, observed: make(chan struct{}, 1)}
	next := make(chan error, 1)
	go func() {
		next <- store.WriteBlob(waiting, shaHex([]byte("next")), 4, io.LimitReader(strings.NewReader("next"), 4))
	}()
	<-waiting.observed
	for range 2 {
		err := <-stuck
		var unavailable *kernel.Error
		if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || !errors.As(err, &unavailable) ||
			unavailable.Kind != kernel.KindUnavailable || unavailable.Fix == "" {
			t.Errorf("want a storage timeout with a fix, got %v", err)
		}
	}
	if err := <-next; err != nil {
		t.Fatalf("upload waiting for a staging slot: %v", err)
	}
	assertEmptyDir(t, dir)
}
