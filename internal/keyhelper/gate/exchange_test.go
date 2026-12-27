package gate

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	kh "github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/safedial"
)

// What the service answers, and what the program gets of it: 0 when it was
// cut in the middle.
func TestReplies(t *testing.T) {
	each(t, map[string]struct {
		reply string
		want  int
		body  string
	}{
		"with a length":            {okay, 200, "ok"},
		"in pieces":                {"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n2\r\nab\r\n1\r\nc\r\n0\r\n\r\n", 200, "abc"},
		"empty":                    {"HTTP/1.1 200 OK\r\nContent-Length: 0\r\n\r\n", 200, ""},
		"not changed":              {"HTTP/1.1 304 Not Modified\r\nEtag: a\r\n\r\n", 304, ""},
		"not found":                {"HTTP/1.1 404 Not Found\r\nContent-Length: 2\r\n\r\nno", 404, "no"},
		"identity":                 {"HTTP/1.1 200 OK\r\nContent-Encoding: identity\r\nContent-Length: 2\r\n\r\nok", 200, "ok"},
		"a redirect":               {"HTTP/1.1 302 Found\r\nLocation: https://evil.example/\r\nContent-Length: 0\r\n\r\n", 302, ""},
		"gzip":                     {"HTTP/1.1 200 OK\r\nContent-Encoding: gzip\r\nContent-Length: 2\r\n\r\nok", 502, ""},
		"gzip on the way":          {"HTTP/1.1 200 OK\r\nTransfer-Encoding: gzip, chunked\r\n\r\n0\r\n\r\n", 502, ""},
		"an interim reply":         {"HTTP/1.1 103 Early Hints\r\nLink: a\r\n\r\n" + okay, 502, ""},
		"another protocol":         {"HTTP/1.1 101 Switching Protocols\r\nUpgrade: x\r\n\r\n", 502, ""},
		"HTTP/2":                   {"HTTP/2.0 200 OK\r\nContent-Length: 2\r\n\r\nok", 502, ""},
		"no HTTP":                  {"220 mail.example ESMTP\r\n\r\n", 502, ""},
		"nothing":                  {"", 502, ""},
		"half a head":              {"HTTP/1.1 200 OK\r\nContent-", 502, ""},
		"a line end of one letter": {"HTTP/1.1 200 OK\nContent-Length: 2\n\nok", 502, ""},
		"two lengths":              {"HTTP/1.1 200 OK\r\nContent-Length: 2\r\nContent-Length: 3\r\n\r\nok", 502, ""},
		"a control character":      {"HTTP/1.1 200 OK\r\nX-A: \x1b[2J\r\nContent-Length: 2\r\n\r\nok", 502, ""},
		"half a small body":        {"HTTP/1.1 200 OK\r\nContent-Length: 9\r\n\r\nok", 502, ""},
		"half a large body":        {"HTTP/1.1 200 OK\r\nContent-Length: 99999\r\n\r\n" + strings.Repeat("x", 70000), 0, "?"},
		"pieces without an end":    {"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n11170\r\n" + strings.Repeat("x", 70000) + "\r\n", 0, "?"},
	}, func(t *testing.T, w *world, c struct {
		reply string
		want  int
		body  string
	}) {
		w.reply = says(c.reply)
		l := w.tunnel()
		l.send(get)
		resp, body := l.take("GET")
		if resp.StatusCode != c.want || c.body != "?" && body != c.body {
			t.Errorf("%d %q, want %d %q", resp.StatusCode, body, c.want, c.body)
		}
		status := c.want
		if c.want == 502 {
			status = 0 // that reply is the gate's own
		}
		w.want(1, status, 1)
		if status != 0 { // a whole reply leaves the connection usable
			w.reply = says(okay)
			if code := l.ask(get); code != 200 {
				t.Errorf("the next one: %d", code)
			}
		} else if err := l.over(); err != nil {
			t.Error(err)
		}
	})
}

// The program sees status, headers and body. The rest is the service's word
// for the gate alone.
func TestOnlyTheReplyItselfIsPassedOn(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.reply = says("HTTP/1.1 200 secret-reason\r\nX-Mine: yes\r\nConnection: close\r\nKeep-Alive: secret-alive\r\n" +
			"Upgrade: secret-up\r\nTrailer: X-Secret\r\nTransfer-Encoding: chunked\r\n\r\n2\r\nok\r\n0\r\nX-Secret: secret-trailer\r\n\r\n")
		l := w.tunnel()
		l.send(get)
		resp, body := l.take("GET")
		if resp.Status != "200 OK" || body != "ok" || resp.Header.Get("X-Mine") != "yes" || resp.Close {
			t.Errorf("%q %q %v", resp.Status, body, resp.Header)
		}
		if all := fmt.Sprint(resp.Status, resp.Header, resp.Trailer); strings.Contains(strings.ToLower(all), "secret") {
			t.Errorf("passed on: %s", all)
		}
	})
}

// What the service says about its own connection ends at the gate.
func TestHeadersOfTheOtherConnectionStay(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.reply = says("HTTP/1.1 200 OK\r\nConnection: x-one, X-Two\r\nConnection: X-Three\r\nX-One: 1\r\nX-Two: 2\r\nX-Three: 3\r\n" +
			"Proxy-Authenticate: Basic\r\nX-Mine: yes\r\nContent-Length: 2\r\n\r\nok")
		l := w.tunnel()
		l.send(get)
		resp, body := l.take("GET")
		if body != "ok" || len(resp.Header) != 2 || resp.Header.Get("X-Mine") != "yes" || resp.ContentLength != 2 {
			t.Errorf("passed on: %q %v", body, resp.Header)
		}
	})
}

func TestHeadKeepsTheLength(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.reply = says("HTTP/1.1 200 OK\r\nContent-Length: 99999999\r\n\r\n")
		l := w.tunnel()
		head := strings.Replace(get, "GET", "HEAD", 1)
		for range 2 {
			l.send(head)
			if resp, body := l.take("HEAD"); resp.StatusCode != 200 || resp.ContentLength != 99999999 || body != "" {
				t.Errorf("%d, %d bytes, %q", resp.StatusCode, resp.ContentLength, body)
			}
		}
	})
}

// The key goes nowhere when the service can't be reached or doesn't prove
// that it is the one.
func TestTheServiceProvesItself(t *testing.T) {
	now := func() time.Time { return time.Now() }
	each(t, map[string]func(t *testing.T, w *world){
		"nobody answers": func(_ *testing.T, w *world) {
			w.dial = func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("down") }
		},
		"a private address": func(_ *testing.T, w *world) {
			w.dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
				c, err := safedial.Dialer(safedial.Options{})(ctx, network, "10.0.0.1:443")
				if !errors.Is(err, safedial.ErrNotPublic) {
					t.Errorf("dialled: %v", err)
				}
				return c, err
			}
		},
		"an unknown issuer": func(t *testing.T, w *world) {
			w.cert, _ = issue(t, name, now().Add(-time.Minute), now().Add(time.Hour))
		},
		"the program's issuer": func(_ *testing.T, w *world) { w.cert = w.g.Leaf },
		"another name": func(t *testing.T, w *world) {
			w.cert, w.service = issue(t, "evil.example", now().Add(-time.Minute), now().Add(time.Hour))
		},
		"out of date": func(t *testing.T, w *world) {
			w.cert, w.service = issue(t, name, now().Add(-time.Hour), now().Add(-time.Minute))
		},
		"no TLS": func(_ *testing.T, w *world) {
			w.dial = func(context.Context, string, string) (net.Conn, error) {
				near, far := net.Pipe()
				go func() {
					_, _ = far.Read(make([]byte, 9))
					_, _ = io.WriteString(far, okay)
					far.Close()
				}()
				return buffer(near), nil
			}
		},
		"an old version": func(t *testing.T, w *world) {
			w.dial = func(context.Context, string, string) (net.Conn, error) {
				near, far := net.Pipe()
				go func() {
					defer far.Close()
					c := tls.Server(far, &tls.Config{Certificates: []tls.Certificate{w.cert}, MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS11}) //nolint:gosec // the gate must refuse it
					if c.Handshake() == nil {
						t.Error("an old version of TLS works")
					}
				}()
				return buffer(near), nil
			}
		},
	}, func(t *testing.T, w *world, spoil func(t *testing.T, w *world)) {
		spoil(t, w)
		l := w.tunnel()
		if code := l.ask(get); code != 502 {
			t.Errorf("got %d", code)
		}
		if err := l.over(); err != nil {
			t.Error(err)
		}
		w.want(1, 0, 1)
		if len(w.heads) != 0 {
			t.Errorf("it got %q", w.heads)
		}
	})
}

// failing is a body that fails after so many bytes.
type failing struct {
	io.ReadCloser
	left int
	err  error
}

func (f *failing) Read(p []byte) (int, error) {
	if f.left <= 0 {
		return 0, f.err
	}
	n, err := f.ReadCloser.Read(p[:min(len(p), f.left)])
	f.left -= n
	return n, err
}

// A reply that was refused before any of it went out is a 502, later a cut.
// Only a key in it is told, and nothing the error said.
func TestRefusedReplies(t *testing.T) {
	key := fmt.Errorf("at %s: %w", theKey, kh.ErrEcho)
	other := errors.New("saw " + theKey)
	body := func(after int, err error) func(*http.Response) error {
		return func(r *http.Response) error {
			r.Body = &failing{r.Body, after, err}
			return nil
		}
	}
	now := func(err error) func(*http.Response) error { return func(*http.Response) error { return err } }
	type refused struct {
		in     func(*http.Response) error
		packed bool
		want   int
		echo   bool
	}
	each(t, map[string]refused{
		"the key in the head":         {now(key), false, 502, true},
		"the key in a packed reply":   {now(key), true, 502, true},
		"the key early in the body":   {body(100, key), false, 502, true},
		"the key late in the body":    {body(90000, key), false, 0, true},
		"the key at the very end":     {body(100000, key), false, 0, true},
		"something else in the head":  {now(other), false, 502, false},
		"something else in the body":  {body(100, other), false, 502, false},
		"something else late in it":   {body(90000, other), false, 0, false},
		"nothing, but it is packed":   {now(nil), true, 502, false},
		"an unpacker hides the words": {func(r *http.Response) error { r.Header.Del("Content-Encoding"); return nil }, true, 502, false},
	}, func(t *testing.T, w *world, c refused) {
		w.swap.in = c.in
		head := "HTTP/1.1 200 OK\r\nContent-Length: 100000\r\n"
		if c.packed {
			head += "Content-Encoding: br\r\n"
		}
		w.reply = says(head + "\r\n" + strings.Repeat("x", 100000))
		l := w.tunnel()
		if code := l.ask(get); code != c.want {
			t.Errorf("%d, want %d", code, c.want)
		}
		if err := l.over(); c.echo && err != kh.ErrEcho || !c.echo && err != nil { //nolint:errorlint // it must be ErrEcho itself, with no words around it
			t.Errorf("ended with %v", err)
		}
		w.want(1, 0, 1)
	})
}

// The gate doesn't wait for the rest of a packed reply: no key can be seen in it.
func TestAPackedReplyIsNotReadOn(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.reply = func(c net.Conn, q *http.Request) {
			says("HTTP/1.1 200 OK\r\nContent-Encoding: gzip\r\nContent-Length: 90000\r\n\r\nok")(c, q)
			_, _ = io.Copy(io.Discard, c)
		}
		l := w.tunnel()
		if code := l.ask(get); code != 502 {
			t.Errorf("got %d", code)
		}
		if err := l.over(); err != nil {
			t.Error(err)
		}
	})
}

// A program that doesn't take its refusal can't hold back the news.
func TestEchoIsToldThoughNobodyReads(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.swap.in = func(*http.Response) error { return kh.ErrEcho }
		l := w.tunnel()
		l.send(get)
		time.Sleep(2 * time.Second)
		if err := l.over(); !errors.Is(err, kh.ErrEcho) {
			t.Errorf("ended with %v", err)
		}
	})
}

func TestSizeOfAHead(t *testing.T) {
	fill := func(raw string, size int) string {
		return strings.Replace(raw, "\r\n\r\n", "\r\nX-Fill: "+strings.Repeat("x", size-len(raw)-len("X-Fill: \r\n"))+"\r\n\r\n", 1)
	}
	const connect = "CONNECT " + name + ":443 HTTP/1.1\r\nHost: " + name + "\r\n\r\n"
	const reply = "HTTP/1.1 204 No Content\r\n\r\n"
	for size, fine := range map[int]bool{16 << 10: true, 16<<10 + 1: false} {
		pick := func(yes, no int) int {
			if fine {
				return yes
			}
			return no
		}
		each(t, map[string]func(w *world) (int, int){
			fmt.Sprint("CONNECT of ", size):   func(w *world) (int, int) { return w.open().ask(fill(connect, size)), pick(200, 400) },
			fmt.Sprint("a request of ", size): func(w *world) (int, int) { return w.tunnel().ask(fill(get, size)), pick(200, 400) },
			fmt.Sprint("a reply of ", size): func(w *world) (int, int) {
				w.reply = says(fill(reply, size))
				return w.tunnel().ask(get), pick(204, 502)
			},
		}, func(t *testing.T, w *world, ask func(w *world) (int, int)) {
			if got, want := ask(w); got != want {
				t.Errorf("%d, want %d", got, want)
			}
		})
	}
}

func TestSizeOfAReply(t *testing.T) {
	each(t, map[string]struct{ size, want int }{"32 MiB": {32 << 20, 200}, "one byte more": {32<<20 + 1, 0}}, func(t *testing.T, w *world, c struct{ size, want int }) {
		w.reply = says(fmt.Sprintf("HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n%s", c.size, strings.Repeat("x", c.size)))
		l := w.tunnel()
		l.send(get)
		resp, body := l.take("GET")
		if resp.StatusCode != c.want || len(body) > 32<<20 || c.want == 200 && len(body) != c.size {
			t.Errorf("%d with %d bytes", resp.StatusCode, len(body))
		}
		w.want(1, c.want, 1)
	})
}
