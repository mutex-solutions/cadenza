// Small object transfers need a way out even when the caller stays connected.
package s3

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestStalledObjectTransferEnds(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				cfg := testConfig("https://store.example")
				cfg.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if r.Method != method {
						t.Fatalf("unexpected method %s", r.Method)
					}
					select {
					case <-r.Context().Done():
						return nil, r.Context().Err()
					case <-time.After(time.Hour):
						t.Fatalf("%s still waiting for headers after one hour", method)
						return nil, nil
					}
				})}
				store := newStore(t, cfg)
				sha := shaHex([]byte("a"))
				if method == http.MethodPut {
					if err := store.WriteBlob(t.Context(), sha, 1, strings.NewReader("a")); err == nil {
						t.Fatal("stalled write succeeded")
					}
				} else if body, err := store.ReadBlob(t.Context(), sha); err == nil {
					body.Close()
					t.Fatal("stalled read succeeded")
				}
			})
		})
	}
}

func TestObjectReadStopsOnlyAtStandstill(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cfg := testConfig("https://store.example")
		cfg.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			n := 0
			body := blobReaderFunc(func(p []byte) (int, error) {
				if n == 6 {
					select {
					case <-r.Context().Done():
						return 0, r.Context().Err()
					case <-time.After(time.Hour):
						t.Fatal("stalled object body still open after one hour")
					}
				}
				select {
				case <-r.Context().Done():
					return 0, r.Context().Err()
				case <-time.After(20 * time.Second):
					n++
					p[0] = 'a'
					return 1, nil
				}
			})
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(body)}, nil
		})}
		body, err := newStore(t, cfg).ReadBlob(t.Context(), shaHex([]byte("aaaaaa")))
		if err != nil {
			t.Fatal(err)
		}
		defer body.Close()
		if n, err := io.Copy(io.Discard, body); n != 6 || err == nil {
			t.Fatalf("read %d bytes before %v, want all six then a timeout", n, err)
		}
	})
}

func TestProgressKeepsObjectUploadAlive(t *testing.T) {
	for _, endpoint := range []string{"https://store.example", "http://store.example"} {
		t.Run(endpoint, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				cfg := testConfig(endpoint)
				cfg.HTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					defer r.Body.Close()
					for range 6 {
						select {
						case <-r.Context().Done():
							return nil, r.Context().Err()
						case <-time.After(20 * time.Second):
						}
						if _, err := io.ReadFull(r.Body, make([]byte, 1)); err != nil {
							return nil, err
						}
					}
					return &http.Response{StatusCode: 200, Header: make(http.Header), Body: http.NoBody}, nil
				})}
				if err := newStore(t, cfg).WriteBlob(t.Context(), shaHex([]byte("aaaaaa")), 6, io.LimitReader(strings.NewReader("aaaaaa"), 6)); err != nil {
					t.Fatal(err)
				}
			})
		})
	}
}
