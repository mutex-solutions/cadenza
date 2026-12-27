// Transfers stop on silence, not on elapsed time.
package cli

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestStalledUploadRetries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, _ := fakeApp(t)
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
		defer cancel()
		attempts := 0
		a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			defer r.Body.Close()
			attempts++
			_, err := io.ReadFull(r.Body, make([]byte, 1))
			must(t, err)
			<-r.Context().Done()
			return nil, r.Context().Err()
		})}
		open := func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("xy")), nil }
		err := (&client{a: a}).put(ctx, spec.Upload{URL: "https://example.test/file"}, open, 2)
		if ctx.Err() != nil || !kernel.Is(err, kernel.KindUnavailable) || attempts != 3 {
			t.Errorf("%d attempts: caller=%v, upload=%v", attempts, ctx.Err(), err)
		}
	})
}

func TestSlowTransfersKeepGoing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, _ := fakeApp(t)
		a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.Method == http.MethodPut {
				defer r.Body.Close()
				for range 12 {
					select {
					case <-r.Context().Done():
						return nil, r.Context().Err()
					case <-time.After(20 * time.Second):
					}
					_, err := io.ReadFull(r.Body, make([]byte, 1))
					must(t, err)
				}
				return agentResponse(""), nil
			}
			reader, writer := io.Pipe()
			go func() {
				defer writer.Close()
				for range 12 {
					select {
					case <-r.Context().Done():
						_ = writer.CloseWithError(r.Context().Err())
						return
					case <-time.After(20 * time.Second):
					}
					_, _ = writer.Write([]byte("x"))
				}
			}()
			return &http.Response{StatusCode: http.StatusOK, Body: reader}, nil
		})}
		open := func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("hello world!")), nil }
		const url = "https://example.test/file"
		must(t, (&client{a: a}).put(t.Context(), spec.Upload{URL: url}, open, 12))
		_, err := a.download(t.Context(), url, a.Cwd, "report.html")
		must(t, err)
	})
}
