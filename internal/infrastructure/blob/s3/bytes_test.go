package s3

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
	reader := io.LimitReader(strings.NewReader(data), int64(len(data)))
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
		if !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("declared %d bytes: want a size error, got %v", size, err)
		}
		assertEmptyDir(t, dir)
	}
}

func TestWriteBlobCleansUpWhenStreamStops(t *testing.T) {
	for _, cause := range []error{context.Canceled, syscall.ENOSPC, kernel.Invalid("attachment did not match its SHA-256")} {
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
			if errors.Is(cause, syscall.ENOSPC) {
				var userErr *kernel.Error
				if !errors.As(err, &userErr) || !strings.Contains(userErr.Msg, "temporary disk is full") || userErr.Fix == "" {
					t.Fatalf("want a visible disk-full error with a fix, got %v", err)
				}
			}
			assertEmptyDir(t, dir)
		})
	}
}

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
	if err == nil || !strings.Contains(err.Error(), "BadDigest") {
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
