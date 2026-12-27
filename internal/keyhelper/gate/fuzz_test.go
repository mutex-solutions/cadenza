package gate

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	kh "github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// Go's own reader must see the same request as the gate, without a body.
func FuzzRequest(f *testing.F) {
	for _, s := range []string{get, "CONNECT a:443 HTTP/1.1\r\nHost: a\r\n\r\n", "GET / HTTP/1.1\r\nHost: a\r\nContent-Length: 0\r\n\r\nGET", "GET //a HTTP/1.1\r\nHost: a\r\n\r\n",
		"GET / HTTP/1.1\r\nHost: a\r\nTransfer-Encoding : chunked\r\n\r\n", "GET / HTTP/1.1\r\nHost: a\r\nX: a\r\n b\r\n\r\n", "GET /?a#b HTTP/1.1\r\nhOST: a\r\n\r\n"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		q, err := readRequest(bufio.NewReader(bytes.NewReader(raw)))
		if err != nil {
			if q != nil || !errors.Is(err, errRefused) && !errors.Is(err, io.EOF) {
				t.Errorf("%v, %v", q, err)
			}
			return
		}
		if q.Method != "GET" && q.Method != "HEAD" && (q.Method != "CONNECT" || q.RequestURI != "a:443") {
			return // refused by its method or address, whatever else it says
		}
		sameAsGo(t, raw, q)
	})
}

func sameAsGo(t *testing.T, raw []byte, q *http.Request) {
	end := bytes.Index(raw, []byte("\r\n\r\n")) + 4
	if end > maxHead {
		t.Errorf("a head of %d bytes", end)
	}
	rest := bufio.NewReader(bytes.NewReader(raw))
	std, err := http.ReadRequest(rest)
	if err != nil {
		t.Fatalf("Go refuses it: %v", err)
	}
	if std.ContentLength != 0 || len(std.TransferEncoding) != 0 || std.Method != q.Method || std.RequestURI != q.RequestURI || len(std.Header) > len(q.Header)+1 {
		t.Errorf("Go reads %+v, the gate %+v", std, q)
	}
	if after, _ := io.ReadAll(rest); !bytes.Equal(after, raw[end:]) {
		t.Errorf("Go reads on after %q", after)
	}
	if q.Method != http.MethodConnect && (q.URL.Host != "" || q.URL.Scheme != "" || std.Host != q.Host) {
		t.Errorf("another host: %+v", q)
	}
}

// Whatever a service sends, the program gets one well-formed reply, a 502 or
// a cut, and never the reason text or a trailer.
func FuzzReply(f *testing.F) {
	for _, s := range []string{okay, "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n2\r\nab\r\n0\r\nX: y\r\n\r\n", "HTTP/1.1 304 x\r\n\r\n", "HTTP/1.0 200 x\r\n\r\nabc",
		"HTTP/1.1 200 x\r\nContent-Length: 3\r\nX: a\r\n b\r\n\r\nab", "HTTP/1.1 103 x\r\n\r\n" + okay, "HTTP/1.1 999 x\r\nContent-Length: 0\r\n\r\n"} {
		f.Add([]byte(s), false)
		f.Add([]byte(s), true)
	}
	f.Fuzz(func(t *testing.T, raw []byte, head bool) {
		q := &http.Request{Method: "GET"}
		if head {
			q.Method = "HEAD"
		}
		resp, plain := readReply(bufio.NewReader(bytes.NewReader(raw)), q)
		c := &conn{Deps: Deps{Swap: keytest.Swapper{}}, g: &kh.Grant{Profile: keywire.Profiles()[0]}}
		var out bytes.Buffer
		status, err := c.pass(t.Context(), &out, resp, plain)
		if err != nil {
			t.Fatal(err)
		}
		if status == 0 {
			return
		}
		r := bufio.NewReader(&out)
		got, err := http.ReadResponse(r, q)
		if err != nil {
			t.Fatalf("not a reply: %v", err)
		}
		if _, err = io.Copy(io.Discard, got.Body); err != nil || got.StatusCode != status || len(got.Trailer) != 0 || got.Close {
			t.Errorf("%d %+v: %v", status, got, err)
		}
		if want := strings.TrimSpace(got.Status[3:]); want != http.StatusText(status) && !strings.HasPrefix(want, "status code ") {
			t.Errorf("reason %q", got.Status)
		}
		if n, _ := io.Copy(io.Discard, r); n != 0 {
			t.Errorf("%d bytes after the reply", n)
		}
	})
}

// A program that sends anything gets no further than a refusal.
func FuzzProgram(f *testing.F) {
	const connect = "CONNECT " + name + ":443 HTTP/1.1\r\nHost: " + name + "\r\n\r\n"
	for _, s := range []string{get, connect, connect + "\x16\x03\x01\x00\x05hello", ""} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		client := &script{Reader: bytes.NewReader(raw)}
		g := &kh.Grant{Profile: keywire.Profiles()[0], Use: &keytest.Use{}, Permit: keytest.NewPermit(nil), Pass: pass,
			Key: &keytest.Secret{Value: []byte(theKey)}, Leaf: tls.Certificate{Certificate: [][]byte{{1}}}}
		if err := serve(t.Context(), client, g, Deps{}, nil); err != nil { // any request would panic without a swapper
			t.Error(err)
		}
		if !client.closed {
			t.Error("left open")
		}
	})
}
