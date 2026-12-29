package s3

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestWriteBlobFromStreamOverHTTP(t *testing.T) {
	const data = "an attachment from a zip"
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	sha := shaHex([]byte(data))
	raw, err := hex.DecodeString(sha)
	must(t, err)
	var written atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != data || r.ContentLength != int64(len(data)) {
			t.Errorf("PUT body = %q, length = %d, read error = %v", body, r.ContentLength, err)
		}
		if got, want := r.Header.Get("X-Amz-Checksum-Sha256"), base64.StdEncoding.EncodeToString(raw); got != want {
			t.Errorf("PUT checksum = %q, want %q", got, want)
		}
		written.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	store := newStore(t, testConfig(srv.URL))
	source := strings.NewReader(data)
	reader := blobReaderFunc(func(p []byte) (int, error) {
		if runtime.GOOS != "windows" {
			assertEmptyDir(t, dir)
		}
		return source.Read(p)
	})
	if err := store.WriteBlob(context.Background(), sha, int64(len(data)), reader); err != nil {
		t.Fatalf("WriteBlob from a non-seekable reader: %v", err)
	}
	if !written.Load() {
		t.Fatal("no attachment PUT was sent")
	}
	assertEmptyDir(t, dir)
}

func TestWriteBlobRejectsStreamLengthMismatch(t *testing.T) {
	for _, size := range []int64{2, 4} {
		ctx := context.Background()
		dir := t.TempDir()
		t.Setenv("TMPDIR", dir)
		store := noBlobPUT(t)
		input := &io.LimitedReader{R: strings.NewReader("abc"), N: 3}
		err := store.WriteBlob(ctx, shaHex([]byte("abc")), size, input)
		var invalid *kernel.Error
		if !errors.As(err, &invalid) || invalid.Kind != kernel.KindInvalid || invalid.Fix == "" {
			t.Fatalf("declared %d bytes: want a size error, got %v", size, err)
		}
		assertEmptyDir(t, dir)
	}
}

func TestWriteBlobCleansUpWhenStreamStops(t *testing.T) {
	for _, cause := range []error{context.Canceled, kernel.Invalid("attachment did not match its SHA-256")} {
		t.Run(cause.Error(), func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("TMPDIR", dir)
			store := noBlobPUT(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			input := io.MultiReader(strings.NewReader("abc"), blobReaderFunc(func([]byte) (int, error) {
				if errors.Is(cause, context.Canceled) {
					cancel()
					return 0, io.EOF
				}
				return 0, cause
			}))
			err := store.WriteBlob(ctx, shaHex([]byte("abc")), 3, input)
			if !errors.Is(err, cause) {
				t.Fatalf("want %v, got %v", cause, err)
			}
			assertEmptyDir(t, dir)
		})
	}
}

func TestWriteBlobRejectsDamagedZipAttachment(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	var archive bytes.Buffer
	z := zip.NewWriter(&archive)
	w, err := z.CreateHeader(&zip.FileHeader{Name: "attachment", Method: zip.Store})
	must(t, err)
	_, err = io.WriteString(w, "abc")
	must(t, err)
	must(t, z.Close())
	r, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
	must(t, err)
	start, err := r.File[0].DataOffset()
	must(t, err)
	archive.Bytes()[start] ^= 1
	input, err := r.File[0].Open()
	must(t, err)
	defer input.Close()
	err = noBlobPUT(t).WriteBlob(context.Background(), shaHex([]byte("abc")), 3, input)
	var invalid *kernel.Error
	if !errors.Is(err, zip.ErrChecksum) || !errors.As(err, &invalid) || invalid.Kind != kernel.KindInvalid || invalid.Fix == "" {
		t.Fatalf("want a damaged attachment error with a fix, got %v", err)
	}
	assertEmptyDir(t, dir)
}

func TestSpoolBlobReportsDiskFull(t *testing.T) {
	err := spoolBlob(context.Background(), writeError{syscall.ENOSPC}, strings.NewReader("abc"), 3)
	var unavailable *kernel.Error
	if !errors.Is(err, syscall.ENOSPC) || !errors.As(err, &unavailable) || unavailable.Kind != kernel.KindUnavailable || unavailable.Fix == "" {
		t.Fatalf("want a disk-full error with a fix, got %v", err)
	}
}

type writeError struct{ err error }

func (w writeError) Write([]byte) (int, error) { return 0, w.err }

func TestWriteBlobSeekableReaderNeedsNoTemporaryDirectory(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.Copy(io.Discard, r.Body)
		if err != nil {
			t.Errorf("reading PUT: %v", err)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	store := newStore(t, testConfig(srv.URL))
	must(t, store.WriteBlob(context.Background(), shaHex([]byte("abc")), 3, strings.NewReader("abc")))
}

func TestWriteBlobOverHTTPSNeedsNoTemporaryDirectory(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	var written atomic.Bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || string(body) != "abc" {
			t.Errorf("PUT body = %q, error = %v", body, err)
		}
		written.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	cfg := testConfig(srv.URL)
	cfg.HTTPClient = srv.Client()
	store := newStore(t, cfg)
	must(t, store.WriteBlob(context.Background(), shaHex([]byte("abc")), 3, io.LimitReader(strings.NewReader("abc"), 3)))
	if !written.Load() {
		t.Fatal("no attachment PUT was sent")
	}
}

func TestWriteBlobOverHTTPSPreservesDamagedAttachmentError(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer srv.Close()
	cfg := testConfig(srv.URL)
	cfg.HTTPClient = srv.Client()
	invalid := kernel.Invalid("not a valid Cadenza file: file cannot be read").WithFix("ask the sender to export it again")
	input := blobReaderFunc(func([]byte) (int, error) { return 0, invalid })
	err := newStore(t, cfg).WriteBlob(context.Background(), shaHex([]byte("abc")), 3, input)
	if !kernel.Is(err, kernel.KindInvalid) || !errors.Is(err, invalid) {
		t.Fatalf("want the original damaged-file error, got %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The store's answer to the broken-off upload comes before the client's own
// error here, as it sometimes does on a real connection.
func TestWriteBlobNamesTheDamageWhenTheStoreAnswersFirst(t *testing.T) {
	cfg := testConfig("https://s3.example.com")
	cfg.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if _, err := io.Copy(io.Discard, r.Body); err == nil {
			t.Error("the damaged body was read to its end")
		}
		return &http.Response{StatusCode: http.StatusBadRequest, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
	})}
	invalid := kernel.Invalid("not a valid Cadenza file: file cannot be read")
	input := blobReaderFunc(func([]byte) (int, error) { return 0, invalid })
	if err := newStore(t, cfg).WriteBlob(context.Background(), shaHex([]byte("abc")), 3, input); !errors.Is(err, invalid) {
		t.Fatalf("want the damaged-file error, got %v", err)
	}
}

func TestWriteBlobLimitsConcurrentStaging(t *testing.T) {
	store := noBlobPUT(t)
	sha := shaHex([]byte("abc"))
	active, release := context.WithCancel(context.Background())
	reading := make(chan struct{}, 2)
	var uploads sync.WaitGroup
	defer func() { release(); uploads.Wait() }()
	for range 2 {
		uploads.Go(func() {
			input := blobReaderFunc(func([]byte) (int, error) {
				reading <- struct{}{}
				<-active.Done()
				return 0, active.Err()
			})
			if err := store.WriteBlob(active, sha, 3, input); !errors.Is(err, context.Canceled) {
				t.Errorf("active upload: %v", err)
			}
		})
	}
	<-reading
	<-reading
	waiting, cancel := context.WithCancel(context.Background())
	defer cancel()
	observed := waitingContext{Context: waiting, observed: make(chan struct{}, 1)}
	result := make(chan error, 1)
	otherStore := noBlobPUT(t)
	go func() {
		input := blobReaderFunc(func([]byte) (int, error) {
			t.Error("third upload began reading before a staging slot freed up")
			return 0, io.EOF
		})
		result <- otherStore.WriteBlob(observed, sha, 3, input)
	}()
	select {
	case <-observed.observed:
		cancel()
		if err := <-result; !errors.Is(err, context.Canceled) {
			t.Fatalf("waiting upload: %v", err)
		}
	case err := <-result:
		t.Fatalf("third upload returned without waiting: %v", err)
	}
}

type waitingContext struct {
	context.Context
	observed chan struct{}
}

func (c waitingContext) Done() <-chan struct{} {
	select {
	case c.observed <- struct{}{}:
	default:
	}
	return c.Context.Done()
}

func TestWriteBlobCleansUpWhenS3RejectsChecksum(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("reading PUT: %v", err)
		}
		raw, err := hex.DecodeString(shaHex(body))
		if err != nil {
			t.Error(err)
		}
		if r.Header.Get("X-Amz-Checksum-Sha256") != base64.StdEncoding.EncodeToString(raw) {
			http.Error(w, `<Error><Code>BadDigest</Code></Error>`, http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	store := newStore(t, testConfig(srv.URL))
	input := io.LimitReader(strings.NewReader("bad"), 3)
	err := store.WriteBlob(context.Background(), shaHex([]byte("abc")), 3, input)
	var apiError interface{ ErrorCode() string }
	if !kernel.Is(err, kernel.KindUnavailable) || !errors.As(err, &apiError) || apiError.ErrorCode() != "BadDigest" {
		t.Fatalf("want checksum rejection from S3, got %v", err)
	}
	assertEmptyDir(t, dir)
}

type blobReaderFunc func([]byte) (int, error)

func (f blobReaderFunc) Read(p []byte) (int, error) { return f(p) }

func noBlobPUT(t *testing.T) *Store {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(srv.Close)
	return newStore(t, testConfig(srv.URL))
}

func assertEmptyDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary directory contains %v, error = %v", entries, err)
	}
}

func TestWriteBlobChecksBytesBeforeSendingWithoutChecksums(t *testing.T) {
	cfg := testConfig("https://s3.example.com")
	cfg.ChecksumMode = ChecksumNone
	cfg.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		t.Error("sent an unchecked body")
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
	})}
	store := newStore(t, cfg)
	for _, input := range []io.Reader{strings.NewReader("xyz"), io.LimitReader(strings.NewReader("xyz"), 3), strings.NewReader("abcd")} {
		if err := store.WriteBlob(t.Context(), shaHex([]byte("abc")), 3, input); !kernel.Is(err, kernel.KindInvalid) {
			t.Errorf("expected invalid bytes, got %v", err)
		}
	}
}
