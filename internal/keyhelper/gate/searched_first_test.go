package gate

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	kh "github.com/mutex-solutions/cadenza/internal/keyhelper"
)

// The reply is searched as the service sent it. A header that stays behind at
// the gate is searched too, so a service can't hide that it sent the key back
// by naming that header in Connection, nor by sending a reply the gate refuses.
func TestAReplyIsSearchedBeforeAHeaderIsDropped(t *testing.T) {
	const fine = "HTTP/1.1 200 OK\r\nContent-Length: 2\r\n"
	each(t, map[string]string{
		"a header Connection names": fine + "Connection: X-Hidden\r\nX-Hidden: " + theKey + "\r\n",
		"Connection itself":         fine + "Connection: " + theKey + "\r\n",
		"Keep-Alive":                fine + "Keep-Alive: " + theKey + "\r\n",
		"Proxy-Authenticate":        fine + "Proxy-Authenticate: Basic realm=\"" + theKey + "\"\r\n",
		"Upgrade":                   fine + "Upgrade: " + theKey + "\r\n",
		"Connection beside close":   fine + "Connection: close, " + theKey + "\r\n",
		"Trailer":                   "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\nTrailer: " + theKey + "\r\n",
		"an interim reply":          "HTTP/1.1 103 Early Hints\r\nX-Mine: " + theKey + "\r\n",
		"another version":           "HTTP/2.0 200 OK\r\nContent-Length: 2\r\nX-Mine: " + theKey + "\r\n",
		"a packed reply":            fine + "Content-Encoding: gzip\r\nX-Mine: " + theKey + "\r\n",
	}, func(t *testing.T, w *world, head string) {
		w.swap.in = func(resp *http.Response) error {
			for _, values := range resp.Header {
				if strings.Contains(strings.Join(values, "\n"), theKey) {
					return kh.ErrEcho
				}
			}
			return nil
		}
		w.reply = says(head + "\r\nok")
		l := w.tunnel()
		if code := l.ask(get); code != 502 {
			t.Errorf("got %d", code)
		}
		if err := l.over(); !errors.Is(err, kh.ErrEcho) {
			t.Errorf("ended with %v", err)
		}
		w.want(1, 0, 1)
	})
}
