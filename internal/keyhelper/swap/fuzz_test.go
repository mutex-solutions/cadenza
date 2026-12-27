package swap

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
)

// FuzzOutgoing: whatever a program writes, only the listed headers go to the
// one address, with the key once and without the pass.
func FuzzOutgoing(f *testing.F) {
	f.Add("GET /a HTTP/1.1\r\nHost: x\r\n" + shown + "Accept: a\r\nnpm-command: ci\r\n\r\n")
	f.Add("HEAD //evil.example/%2f?x=%41 HTTP/1.1\r\nHost: x\r\n" + shown + "Connection: npm-a\r\nnpm-a: 1\r\n\r\n")
	f.Add("GET https://evil.example/ HTTP/1.0\r\n" + shown + "\r\n")
	f.Add("GET /a HTTP/1.1\r\nHost: x\r\n" + shown + "Transfer-Encoding: chunked\r\n\r\n1\r\nx\r\n0\r\n\r\n")
	f.Add("POST /a HTTP/1.1\r\nHost: x\r\n" + shown + "\r\n")
	f.Fuzz(func(t *testing.T, raw string) {
		r, err := http.ReadRequest(bufio.NewReader(strings.NewReader(raw)))
		if err != nil {
			return
		}
		right := slices.Equal(r.Header["Authorization"], []string{"Bearer " + thePass})
		out, err := New().Outgoing(r, grant(theKey))
		if err != nil {
			if out != nil || errors.Is(err, keyhelper.ErrPass) == right {
				t.Fatalf("%v, with the right pass: %v", err, right)
			}
			return
		}
		if !right || out.URL.Host != "registry.npmjs.org:443" || out.URL.Scheme != "https" {
			t.Fatalf("sent to %s, with the right pass: %v", out.URL, right)
		}
		checkArrived(t, out)
	})
}

func checkArrived(t *testing.T, out *http.Request) {
	t.Helper()
	got, wire := arrives(t, out)
	if got.Method != "GET" && got.Method != "HEAD" || got.Host != "registry.npmjs.org" || got.ContentLength != 0 {
		t.Fatalf("the service gets %q", wire)
	}
	if strings.Contains(wire, thePass) || strings.Count(wire, theKey) != 1 {
		t.Fatalf("the service gets %q", wire)
	}
	allowed := append([]string{"Accept-Encoding", "Authorization"}, passedOn...)
	for name := range got.Header {
		if !slices.Contains(allowed, name) && !strings.HasPrefix(name, "Npm-") {
			t.Fatalf("%s reaches the service", name)
		}
	}
}

// FuzzIncoming: whatever a service writes, the program never gets the key, a
// cookie, an address to go to or a trailer.
func FuzzIncoming(f *testing.F) {
	f.Add("HTTP/1.1 200 OK\r\nContent-Length: 5\r\n\r\nhello")
	f.Add("HTTP/1.1 302 " + theKey + "\r\nLocation: /\r\nSet-Cookie: a=b\r\n\r\n")
	f.Add("HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\nTrailer: X-End\r\n\r\n4\r\nnpm_\r\n16\r\n" + theKey[4:] + "\r\n0\r\nX-End: 1\r\n\r\n")
	f.Add("HTTP/1.0 200 OK\r\nX-" + theKey + ": 1\r\n\r\nx" + theKey)
	f.Add("HTTP/1.1 200 OK\r\nLocation : /\r\nContent-Length: 0\r\n\r\n")
	f.Fuzz(func(t *testing.T, raw string) {
		resp, err := http.ReadResponse(bufio.NewReader(strings.NewReader(raw)), nil)
		if err != nil {
			return
		}
		if New().Incoming(resp, grant(theKey)) != nil {
			checkClosed(t, resp)
			return
		}
		unread, _ := http.ReadResponse(bufio.NewReader(strings.NewReader(raw)), nil)
		_ = New().Incoming(unread, grant(theKey))
		checkClosed(t, unread)
		var wire bytes.Buffer
		err = resp.Write(&wire)
		if err != nil && strings.Contains(err.Error(), theKey) {
			t.Fatalf("the error has the key: %v", err)
		}
		if bytes.Contains(wire.Bytes(), []byte(theKey)) {
			t.Fatalf("the program gets the key: %q", wire.String())
		}
		for name := range resp.Header {
			if name = strings.ToLower(strings.TrimSpace(name)); name == "set-cookie" || name == "location" {
				t.Fatalf("the program gets %v", resp.Header)
			}
		}
		if len(resp.Trailer) != 0 {
			t.Fatalf("the program gets %v", resp.Trailer)
		}
	})
}

// checkClosed closes a reply nobody read.
func checkClosed(t *testing.T, resp *http.Response) {
	t.Helper()
	if err := resp.Body.Close(); err != nil && strings.Contains(err.Error(), theKey) || len(resp.Trailer) != 0 {
		t.Fatalf("closing tells %v, %v", err, resp.Trailer)
	}
}

// FuzzBody: in whatever pieces a body comes and is read, it arrives unchanged,
// or it ends before the first letter of the key.
func FuzzBody(f *testing.F) {
	f.Add([]byte("abcabd"), []byte("abd"), uint8(1), uint8(2))
	f.Add([]byte("aaaaaaaa"), []byte("aaab"), uint8(3), uint8(1))
	f.Add([]byte("x\x01\x01"), []byte("\x01"), uint8(0), uint8(200))
	f.Fuzz(func(t *testing.T, body, key []byte, from, to uint8) {
		wanted := bytes.Trim(key, " \x00")
		if len(wanted) == 0 || len(key) > 512 {
			return
		}
		resp := reading(t, string(key), inSteps{bytes.NewReader(body), int(from) + 1})
		var got []byte
		var err error
		for err == nil {
			var n int
			p := make([]byte, int(to)+1)
			n, err = resp.Body.Read(p)
			got = append(got, p[:n]...)
		}
		at := bytes.Index(body, wanted)
		if at < 0 && (err != io.EOF || !bytes.Equal(got, body)) {
			t.Fatalf("%q became %q, %v", body, got, err)
		}
		if at >= 0 && (!errors.Is(err, keyhelper.ErrEcho) || len(got) > at || !bytes.HasPrefix(body, got)) {
			t.Fatalf("%q with the key at %d: %q got out, %v", body, at, got, err)
		}
	})
}
