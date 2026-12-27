package swap

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

func TestClosingAnUnreadReplyDropsTrailersAndKeepsErrorsPlain(t *testing.T) {
	for _, tc := range []struct {
		name, trailer string
		broken        bool
	}{
		{"complete", "X-End: " + theKey, false},
		{"broken", theKey, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := replies(t, "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\nTrailer: X-End\r\n\r\n"+
				"5\r\nhello\r\n0\r\n"+tc.trailer+"\r\n\r\n")
			if err := New().Incoming(resp, grant(theKey)); err != nil {
				t.Fatal(err)
			}
			err := resp.Body.Close()
			if (err != nil) != tc.broken {
				t.Errorf("close returned an error: %t, want %t", err != nil, tc.broken)
			}
			if err != nil && strings.Contains(err.Error(), theKey) {
				t.Error("close error repeats reply data")
			}
			if len(resp.Trailer) != 0 {
				t.Error("trailers returned after close")
			}
		})
	}
}

// TestARefusedReplyRepeatsNothing: who refuses a reply still closes it, and
// that reads it on to its end too.
func TestARefusedReplyRepeatsNothing(t *testing.T) {
	wiped := grant(theKey)
	wiped.Key.Wipe()
	for name, tc := range map[string]struct {
		head  string
		grant *keyhelper.Grant
	}{
		"an echo":           {"X-A: " + theKey + "\r\n", grant(theKey)},
		"encoded":           {"Content-Encoding: gzip\r\n", grant(theKey)},
		"a space in a name": {"X : 1\r\n", grant(theKey)},
		"no key":            {"", wiped},
	} {
		for _, trailer := range []string{theKey, "X-End: " + theKey} {
			resp := replies(t, "HTTP/1.1 200 "+theKey[:8]+"\r\nTransfer-Encoding: chunked\r\nTrailer: X-End\r\n"+tc.head+
				"\r\n5\r\nhello\r\n0\r\n"+trailer+"\r\n\r\n")
			refused := New().Incoming(resp, tc.grant)
			if refused == nil {
				t.Fatalf("%s: not refused", name)
			}
			if n, err := resp.Body.Read(make([]byte, 10)); n != 0 || !errors.Is(err, refused) {
				t.Errorf("%s: reading gives %d bytes, %v, want the refusal again", name, n, err)
			}
			if err := resp.Body.Close(); err != nil && strings.Contains(err.Error(), theKey) {
				t.Errorf("%s: closing tells the key: %v", name, err)
			}
			if resp.Status != "" || len(resp.Trailer) != 0 {
				t.Errorf("%s: the status line %q and the trailers %v stay", name, resp.Status, resp.Trailer)
			}
		}
	}
}

// cutOff is a body whose Read ends only once Close runs. Close finds a
// trailer, as Go's does, and is still at it when the program's Read is over.
type cutOff struct {
	resp          *http.Response
	closing, read chan struct{}
}

func (c cutOff) Read([]byte) (int, error) {
	<-c.closing
	return 0, io.EOF
}

func (c cutOff) Close() error {
	close(c.closing)
	c.resp.Trailer = http.Header{"X-End": {theKey}}
	<-c.read
	return nil
}

// TestClosingWhileReadingDropsTrailers: under -race it also shows that the two
// don't touch the trailers at once.
func TestClosingWhileReadingDropsTrailers(t *testing.T) {
	resp, read := &http.Response{Header: http.Header{}}, make(chan struct{})
	resp.Body = cutOff{resp, make(chan struct{}), read}
	if err := New().Incoming(resp, grant(theKey)); err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(read)
		_, _ = resp.Body.Read(make([]byte, 1))
	}()
	if err := resp.Body.Close(); err != nil {
		t.Error(err)
	}
	if len(resp.Trailer) != 0 {
		t.Errorf("trailers after the close: %v", resp.Trailer)
	}
}
