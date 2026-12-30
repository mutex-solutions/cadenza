// A storage response can stop after the headers, on either kind of file request.
package cli

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

type idleBody struct{ ctx context.Context }

func (b idleBody) Read([]byte) (int, error) {
	select {
	case <-b.ctx.Done():
		return 0, b.ctx.Err()
	case <-time.After(time.Hour):
		return 0, io.ErrUnexpectedEOF
	}
}

func TestFileBodyStandstill(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a, _, _ := fakeApp(t)
				a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: 200, Body: io.NopCloser(idleBody{r.Context()})}, nil
				})}
				start := time.Now()
				const url = "https://store.example/file"
				if method == http.MethodGet {
					if _, err := a.download(t.Context(), url, a.Cwd, "one", ""); err == nil {
						t.Fatal("stalled download succeeded")
					}
				} else {
					c := client{a: a}
					if err := c.put(t.Context(), spec.Upload{URL: url}, func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("a")), nil }, 1); err == nil {
						t.Fatal("half an answer counts as stored")
					}
				}
				if time.Since(start) >= time.Hour {
					t.Fatal("file body stalled for an hour")
				}
			})
		})
	}
}
