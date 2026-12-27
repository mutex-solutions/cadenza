package gate

import "testing"

// The gate asks the service to close, so a reply says "close" as a rule. What
// else its Connection lines name stays behind then too.
func TestHeadersNamedBesideCloseStay(t *testing.T) {
	each(t, map[string]string{
		"on one line":  "Connection: close, X-One\r\n",
		"on two lines": "Connection: close\r\nConnection: X-One\r\n",
	}, func(t *testing.T, w *world, lines string) {
		w.reply = says("HTTP/1.1 200 OK\r\n" + lines + "X-One: 1\r\nX-Mine: yes\r\nContent-Length: 2\r\n\r\nok")
		l := w.tunnel()
		l.send(get)
		resp, body := l.take("GET")
		if body != "ok" || resp.Header.Get("X-Mine") != "yes" || resp.Header.Get("X-One") != "" {
			t.Errorf("passed on: %q %v", body, resp.Header)
		}
	})
}

// Go reads "Pragma: no-cache" as a Cache-Control too. The service sent none, so
// the program gets none.
func TestTheProgramGetsOnlyTheHeadersSent(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.reply = says("HTTP/1.1 200 OK\r\nPragma: no-cache\r\nContent-Length: 2\r\n\r\nok")
		l := w.tunnel()
		l.send(get)
		head, err := readHead(l.r)
		if want := "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nPragma: no-cache\r\n\r\n"; err != nil || string(head) != want {
			t.Errorf("the program read %q, %v; want %q", head, err, want)
		}
	})
}

// A header that could be read in two ways is refused in a reply as in a request.
func TestUnclearHeadersOfAReply(t *testing.T) {
	each(t, map[string]string{
		"a space after the name": "Connection : X-One\r\nX-One: 1\r\n",
		"one value on two lines": "X-Mine: a\r\n b\r\n",
	}, func(t *testing.T, w *world, lines string) {
		w.reply = says("HTTP/1.1 200 OK\r\n" + lines + "Content-Length: 2\r\n\r\nok")
		if code := w.tunnel().ask(get); code != 502 {
			t.Errorf("got %d", code)
		}
	})
}
