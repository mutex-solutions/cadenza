package s3

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// mismatched reads data and, where it ends, says it is not the file asked for,
// as the readers of .cadenza files and exports do.
func mismatched(data []byte, damage error) io.Reader {
	r := bytes.NewReader(data)
	return blobReaderFunc(func(p []byte) (int, error) {
		n, err := r.Read(p)
		if errors.Is(err, io.EOF) {
			err = damage
		}
		return n, err
	})
}

// A store that checks nothing keeps an object as soon as its declared bytes
// are there, so a file that doesn't match its hash must never arrive whole.
func TestWriteBlobNeverSendsAMismatchedFileWhole(t *testing.T) {
	for _, size := range []int{0, 1, 5000, 1 << 20} {
		stored := false
		cfg := testConfig("https://s3.example.com")
		cfg.ChecksumMode = ChecksumNone
		cfg.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var got int64
			if r.Body != nil {
				n, err := io.CopyN(io.Discard, r.Body, r.ContentLength)
				if err != nil {
					return nil, err
				}
				got = n
			}
			stored = got == int64(size)
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
		})}
		store := newStore(t, cfg)
		data := bytes.Repeat([]byte("x"), size)
		damage := kernel.Invalid("the file does not match its SHA-256")
		err := store.WriteBlob(context.Background(), shaHex([]byte("another file")), int64(size), mismatched(data, damage))
		if !errors.Is(err, damage) || stored {
			t.Errorf("%d bytes that don't match: stored %v, %v", size, stored, err)
		}
		if err := store.WriteBlob(context.Background(), shaHex(data), int64(size), io.LimitReader(bytes.NewReader(data), 2<<20)); err != nil || !stored {
			t.Errorf("%d bytes that match: stored %v, %v", size, stored, err)
		}
		stored = false
		for _, wrong := range []int64{int64(size) + 1, int64(size) - 1} {
			if wrong < 0 {
				continue
			}
			err := store.WriteBlob(context.Background(), shaHex(data), wrong, io.LimitReader(bytes.NewReader(data), 2<<20))
			if !kernel.Is(err, kernel.KindInvalid) {
				t.Errorf("%d bytes declared as %d: %v", size, wrong, err)
			}
		}
	}
}
