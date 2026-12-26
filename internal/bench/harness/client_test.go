package harness

import (
	"errors"
	"io"
	"net/http"
	"testing"
)

// The client must time the last byte and propagate a broken transfer, but
// must not build a second library in memory just to throw it away.
func TestTimedReadDrainsLargeListsInBoundedSpace(t *testing.T) {
	for _, end := range []error{io.EOF, io.ErrUnexpectedEOF} {
		body := &largeList{left: 1 << 20, end: end}
		c := NewClient("http://bench.invalid")
		c.http = &http.Client{Transport: body}
		_, err := c.Do(t.Context(), Call{Method: "GET", Path: "/api/v1/shared"}, nil)
		want := end
		if errors.Is(end, io.EOF) {
			want = nil
		}
		if body.left != 0 || !body.closed || !errors.Is(err, want) {
			t.Fatalf("read left %d bytes, closed %t, error %v", body.left, body.closed, err)
		}
		if body.largest > 64<<10 {
			t.Errorf("unused response grew a read buffer to %d bytes", body.largest)
		}
	}
}

type largeList struct {
	left, largest int
	closed        bool
	end           error
}

func (b *largeList) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Body: b, Request: r}, nil
}

func (b *largeList) Read(p []byte) (int, error) {
	b.largest = max(b.largest, len(p))
	if b.left == 0 {
		return 0, b.end
	}
	n := min(b.left, len(p))
	clear(p[:n])
	b.left -= n
	return n, nil
}

func (b *largeList) Close() error { b.closed = true; return nil }
