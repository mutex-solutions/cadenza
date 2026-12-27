// A long copy is fine as long as the host keeps taking bytes.
package hostclient

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/files"
)

type slowCopy struct{}

func (slowCopy) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodGet {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("abcdef")), ContentLength: 6}, nil
	}
	defer r.Body.Close()
	for range 6 {
		select {
		case <-r.Context().Done():
			return nil, r.Context().Err()
		case <-time.After(time.Minute):
		}
		if _, err := io.ReadFull(r.Body, make([]byte, 1)); err != nil {
			return nil, err
		}
	}
	return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
}

func TestMovingCopyOutlivesFiveMinutes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := New(&http.Client{Transport: slowCopy{}, Timeout: FileTimeout}, "test")
		c.Own = &http.Client{Transport: slowCopy{}}
		if err := c.copyFile(t.Context(), "https://from.example", files.Upload{URL: "https://to.example"}); err != nil {
			t.Fatal(err)
		}
	})
}
