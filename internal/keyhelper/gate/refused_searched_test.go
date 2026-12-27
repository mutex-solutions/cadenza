package gate

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	kh "github.com/mutex-solutions/cadenza/internal/keyhelper"
)

// searching finds the key in the headers at once and in the body while it is
// read, like the real swapper.
func searching(resp *http.Response) error {
	if strings.Contains(fmt.Sprint(resp.Header), theKey) {
		return kh.ErrEcho
	}
	resp.Body = &searchedBody{ReadCloser: resp.Body}
	return nil
}

type searchedBody struct {
	io.ReadCloser
	seen []byte
}

func (s *searchedBody) Read(p []byte) (int, error) {
	n, err := s.ReadCloser.Read(p)
	if s.seen = append(s.seen, p[:n]...); bytes.Contains(s.seen, []byte(theKey)) {
		return 0, kh.ErrEcho
	}
	return n, err
}

// refusedFor asks once and wants a 502 and this end.
func refusedFor(t *testing.T, w *world, raw string, end error) {
	t.Helper()
	w.swap.in = searching
	w.reply = says(raw)
	l := w.tunnel()
	if code := l.ask(get); code != 502 {
		t.Errorf("got %d", code)
	}
	if err := l.over(); !errors.Is(err, end) {
		t.Errorf("ended with %v", err)
	}
	w.want(1, 0, 1)
}

// The body of a reply the gate refuses is searched too, to its end.
func TestTheBodyOfARefusedReplyIsSearched(t *testing.T) {
	body := strings.Repeat("x", 90000) + theKey
	length := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(body))
	each(t, map[string]string{
		"one value on two lines": "HTTP/1.1 200 OK\r\nX-Mine: a\r\n b\r\n" + length + body,
		"a space after the name": "HTTP/1.1 200 OK\r\nX-Mine : a\r\n" + length + body,
		"another version":        "HTTP/2.0 200 OK\r\n" + length + body,
	}, func(t *testing.T, w *world, raw string) { refusedFor(t, w, raw, kh.ErrEcho) })
}

// A head that can't be read as a reply is searched as far as it came.
func TestAHeadNobodyCanReadIsSearched(t *testing.T) {
	const ok = "HTTP/1.1 200 OK\r\n"
	each(t, map[string]string{
		"Content-Length":        ok + "Content-Length: " + theKey + "\r\n\r\n",
		"Transfer-Encoding":     ok + "Transfer-Encoding: " + theKey + ", chunked\r\n\r\n",
		"a line without colon":  ok + theKey + "\r\n\r\n",
		"the first line":        theKey + "\r\n\r\n",
		"a line feed alone":     ok + "X-Mine: " + theKey + "\nX-Two: a\r\n\r\n",
		"more than 16 KiB":      ok + "X-Mine: " + theKey + "\r\nX-Fill: " + strings.Repeat("x", maxHead) + "\r\n\r\n",
		"it ends in the middle": ok + "X-Mine: " + theKey,
	}, func(t *testing.T, w *world, raw string) { refusedFor(t, w, raw, kh.ErrEcho) })
}

// Without a key in it such a reply is a 502 and the grant goes on.
func TestARefusedReplyWithoutTheKeyEndsNothing(t *testing.T) {
	each(t, map[string]string{
		"one value on two lines": "HTTP/1.1 200 OK\r\nX-Mine: a\r\n b\r\nContent-Length: 2\r\n\r\nok",
		"no reply":               "hello\r\n\r\n",
		"nothing":                "",
		"a body too long":        fmt.Sprintf("HTTP/2.0 200 OK\r\nContent-Length: %d\r\n\r\n%s", maxReply+1, strings.Repeat("x", maxReply+1)),
	}, func(t *testing.T, w *world, raw string) { refusedFor(t, w, raw, nil) })
}

// Searching a refused reply has the minute of every request, and no more.
func TestARefusedReplyThatNeverEndsIsCut(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.reply = func(c net.Conn, q *http.Request) {
			says("HTTP/1.1 200 OK\r\nX-Mine: a\r\n b\r\nContent-Length: 90000\r\n\r\nok")(c, q)
			_, _ = io.Copy(io.Discard, c)
		}
		l := w.tunnel()
		began := time.Now()
		if code := l.ask(get); code != 0 || time.Since(began) != requestTime {
			t.Errorf("got %d after %v", code, time.Since(began))
		}
		if err := l.over(); err != nil {
			t.Error(err)
		}
		w.want(1, 0, 1)
	})
}
