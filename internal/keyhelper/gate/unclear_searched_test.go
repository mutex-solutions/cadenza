package gate

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	kh "github.com/mutex-solutions/cadenza/internal/keyhelper"
)

// A header the gate refuses because it could be read in two ways is searched
// like every other: a service that sends the key back in one ends the grant.
func TestAnUnclearHeaderIsSearchedBeforeItIsRefused(t *testing.T) {
	each(t, map[string]string{
		"a space after the name":   "X-Mine : " + theKey + "\r\n",
		"one value on two lines":   "X-Mine: " + theKey + "\r\n more\r\n",
		"the key on line two":      "X-Mine: more\r\n " + theKey + "\r\n",
		"beside another header":    "X-Mine: " + theKey + "\r\nX-Other: a\r\n b\r\n",
		"beside a line with a tab": "X-Mine: " + theKey + "\r\nX-Other: a\r\n\tb\r\n",
	}, func(t *testing.T, w *world, lines string) {
		w.swap.in = func(resp *http.Response) error {
			for _, values := range resp.Header {
				if strings.Contains(strings.Join(values, "\n"), theKey) {
					return kh.ErrEcho
				}
			}
			return nil
		}
		w.reply = says("HTTP/1.1 200 OK\r\n" + lines + "Content-Length: 2\r\n\r\nok")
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
