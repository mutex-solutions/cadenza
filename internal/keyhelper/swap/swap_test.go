package swap

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	theKey  = "npm_EXAMPLE_not_a_real_key"
	thePass = "cdzpass_example"
	shown   = "Authorization: Bearer " + thePass + "\r\n"
)

func grant(key string) *keyhelper.Grant {
	return &keyhelper.Grant{Profile: keywire.Profiles()[0], Pass: thePass, Key: &keytest.Secret{Value: []byte(key)}}
}

// asks reads what a program wrote, as the gate does.
func asks(t *testing.T, raw string) *http.Request {
	t.Helper()
	r, err := http.ReadRequest(bufio.NewReader(strings.NewReader(raw)))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// arrives is what the service reads of a request.
func arrives(t testing.TB, out *http.Request) (*http.Request, string) {
	t.Helper()
	var wire bytes.Buffer
	if err := out.Write(&wire); err != nil {
		t.Fatal(err)
	}
	raw := wire.String()
	r, err := http.ReadRequest(bufio.NewReader(&wire))
	if err != nil {
		t.Fatal(err)
	}
	return r, raw
}

// replies reads what the service wrote, as the gate does.
func replies(t *testing.T, raw string) *http.Response {
	t.Helper()
	resp, err := http.ReadResponse(bufio.NewReader(strings.NewReader(raw)), nil)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestTheServiceGetsTheKeyAndNotThePass(t *testing.T) {
	for _, method := range []string{"GET", "HEAD"} {
		r := asks(t, method+" /@shop%2fapp?a=1&b=%20 HTTP/1.1\r\nHost: registry.npmjs.org\r\n"+shown+"\r\n")
		out, err := New().Outgoing(r, grant(theKey))
		if err != nil {
			t.Fatal(err)
		}
		if out.URL.Scheme != "https" || out.URL.Host != "registry.npmjs.org:443" {
			t.Errorf("goes to %s://%s", out.URL.Scheme, out.URL.Host)
		}
		got, raw := arrives(t, out)
		if auth := got.Header["Authorization"]; !slices.Equal(auth, []string{"Bearer " + theKey}) {
			t.Errorf("the service gets %q", auth)
		}
		if strings.Contains(raw, thePass) {
			t.Errorf("the service gets the pass: %q", raw)
		}
		if got.Method != method || got.RequestURI != "/@shop%2fapp?a=1&b=%20" || got.Host != "registry.npmjs.org" {
			t.Errorf("the service gets %s %s for %s", got.Method, got.RequestURI, got.Host)
		}
		if r.Header.Get("Authorization") != "Bearer "+thePass {
			t.Error("the program's own request was changed")
		}
	}
}

func get(target, headers string) string {
	return "GET " + target + " HTTP/1.1\r\nHost: x\r\n" + headers + "\r\n"
}

func TestOnlyTheRightPassIsTaken(t *testing.T) {
	for name, raw := range map[string]string{
		"no pass":                   get("/a", ""),
		"another pass":              get("/a", "Authorization: Bearer cdzpass_examplf\r\n"),
		"a longer pass":             get("/a", "Authorization: Bearer "+thePass+"x\r\n"),
		"the beginning of the pass": get("/a", "Authorization: Bearer cdzpass_\r\n"),
		"no Bearer":                 get("/a", "Authorization: "+thePass+"\r\n"),
		"Basic":                     get("/a", "Authorization: Basic "+thePass+"\r\n"),
		"another header":            get("/a", "X-Auth: Bearer "+thePass+"\r\n"),
		"the proxy's header":        get("/a", "Proxy-Authorization: Bearer "+thePass+"\r\n"),
		"twice":                     get("/a", shown+shown),
		"twice, one wrong":          get("/a", shown+"Authorization: Bearer x\r\n"),
		"twice in one line":         get("/a", "Authorization: Bearer "+thePass+", Bearer "+thePass+"\r\n"),
		"only in the path":          get("/"+thePass, ""),
		"a space before the colon":  get("/a", "Authorization : Bearer "+thePass+"\r\n"),
		"POST with a wrong pass":    strings.Replace(get("/a", "Authorization: Bearer x\r\n"), "GET", "POST", 1),
	} {
		out, err := New().Outgoing(asks(t, raw), grant(theKey))
		if !errors.Is(err, keyhelper.ErrPass) || out != nil {
			t.Errorf("%s: %v, want the pass refused", name, err)
		}
	}
}

// TestARequestIsRefusedForMoreThanItsPass: with the right pass the refusal is
// another one than ErrPass, for the gate answers it with another status.
func TestARequestIsRefusedForMoreThanItsPass(t *testing.T) {
	for name, raw := range map[string]string{
		"also in another header":       get("/a", shown+"Npm-Session: "+thePass+"\r\n"),
		"also in the name of a header": get("/a", shown+"Npm-"+thePass+": 1\r\n"),
		"also in the path":             get("/"+thePass, shown),
		"also in the query":            get("/a?token="+thePass, shown),
		"also in the path, escaped":    get("/%63dzpass_example", shown),
		"also in the query, escaped":   get("/a?t=%63dzpass_example", shown),
		"a query nobody can read":      get("/a?t=%zz", shown),
		"POST":                         "POST /a HTTP/1.1\r\nHost: x\r\nContent-Length: 0\r\n" + shown + "\r\n",
		"DELETE":                       "DELETE /a HTTP/1.1\r\nHost: x\r\n" + shown + "\r\n",
		"a method in small letters":    "get /a HTTP/1.1\r\nHost: x\r\n" + shown + "\r\n",
		"a body":                       get("/a", shown+"Content-Length: 1\r\n") + "x",
		"a body in chunks":             get("/a", shown+"Transfer-Encoding: chunked\r\n") + "0\r\n\r\n",
		"a body behind a space":        get("/a", shown+"Content-Length : 1\r\n") + "x",
		"a whole address":              get("https://registry.npmjs.org/a", shown),
		"no path":                      get("mailto:a", shown),
	} {
		out, err := New().Outgoing(asks(t, raw), grant(theKey))
		if err == nil || errors.Is(err, keyhelper.ErrPass) || out != nil {
			t.Errorf("%s: %v, want it refused, but not for its pass", name, err)
		} else if strings.Contains(err.Error(), thePass) || strings.Contains(err.Error(), theKey) {
			t.Errorf("%s: the error says too much: %v", name, err)
		}
	}
}

func TestAGrantThatCannotWorkSendsNothing(t *testing.T) {
	for name, change := range map[string]func(g *keyhelper.Grant){
		"a wiped key":                  func(g *keyhelper.Grant) { g.Key.Wipe() },
		"a key of spaces":              func(g *keyhelper.Grant) { g.Key = &keytest.Secret{Value: []byte("  ")} },
		"a key wiped to zeros":         func(g *keyhelper.Grant) { g.Key = &keytest.Secret{Value: make([]byte, len(theKey))} },
		"a service without https":      func(g *keyhelper.Grant) { g.Profile.Address = "http://registry.npmjs.org" },
		"a service without a name":     func(g *keyhelper.Grant) { g.Profile.Address = "https://" },
		"a service that is no address": func(g *keyhelper.Grant) { g.Profile.Address = "https://a b" },
	} {
		g := grant(theKey)
		change(g)
		r := asks(t, "GET /a HTTP/1.1\r\nHost: x\r\nAuthorization: Bearer "+g.Pass+"\r\n\r\n")
		if out, err := New().Outgoing(r, g); err == nil || errors.Is(err, keyhelper.ErrPass) || out != nil {
			t.Errorf("%s: %v, want it refused, but not for the pass", name, err)
		}
	}
}

// TestAWrongPassIsAWrongPassAlsoWithoutAKey: the pass comes before the key.
func TestAWrongPassIsAWrongPassAlsoWithoutAKey(t *testing.T) {
	g := grant(theKey)
	g.Key.Wipe()
	if out, err := New().Outgoing(asks(t, get("/a", "Authorization: Bearer x\r\n")), g); !errors.Is(err, keyhelper.ErrPass) || out != nil {
		t.Errorf("a wrong pass and no key: %v, want the pass refused", err)
	}
}

func TestAnEmptyPassIsNoPass(t *testing.T) {
	r := asks(t, get("/a", ""))
	r.Header["Authorization"] = []string{bearer} // reading takes the space away
	g := grant(theKey)
	g.Pass = ""
	if out, err := New().Outgoing(r, g); !errors.Is(err, keyhelper.ErrPass) || out != nil {
		t.Errorf("a grant without a pass takes a program that shows none: %v", err)
	}
}

func TestOnlyListedHeadersReachTheService(t *testing.T) {
	r := asks(t, "GET /a HTTP/1.1\r\nHost: evil.example\r\n"+shown+
		"Accept: application/json\r\nUser-Agent: npm/11\r\nIf-None-Match: \"1\"\r\nIf-Modified-Since: Fri, 01 Jan 2027 00:00:00 GMT\r\n"+
		"npm-command: install\r\nNpm-Session: abc\r\nnpm-named: 1\r\nConnection: keep-alive, NPM-Named\r\nAccept-Encoding: gzip, br\r\n"+
		"X-HTTP-Method-Override: DELETE\r\nRange: bytes=0-1\r\nCookie: a=b\r\nExpect: 100-continue\r\nUpgrade: h2c\r\nTE: trailers\r\n"+
		"X-Forwarded-Host: evil.example\r\nReferer: install\r\nPacote-Version: 1\r\n\r\n")
	out, err := New().Outgoing(r, grant(theKey))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := arrives(t, out)
	want := http.Header{"Accept": {"application/json"}, "User-Agent": {"npm/11"}, "If-None-Match": {`"1"`},
		"If-Modified-Since": {"Fri, 01 Jan 2027 00:00:00 GMT"}, "Npm-Command": {"install"}, "Npm-Session": {"abc"},
		"Accept-Encoding": {"identity"}, "Authorization": {"Bearer " + theKey}}
	for name, values := range got.Header {
		if !slices.Equal(values, want[name]) {
			t.Errorf("%s: %q reaches the service, want %q", name, values, want[name])
		}
	}
	for name := range want {
		if got.Header[name] == nil {
			t.Errorf("%s doesn't reach the service", name)
		}
	}
	if got.Host != "registry.npmjs.org" {
		t.Errorf("Host is %q", got.Host)
	}
}

// TestNothingIsAddedForAProgramThatNamesItselfNot: Go would name itself.
func TestNothingIsAddedForAProgramThatNamesItselfNot(t *testing.T) {
	out, err := New().Outgoing(asks(t, get("/a", shown)), grant(theKey))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := arrives(t, out); got.Header["User-Agent"] != nil {
		t.Errorf("the service gets the User-Agent %q", got.Header["User-Agent"])
	}
}

func TestTheReplyLosesWhatTheProgramMustNotGet(t *testing.T) {
	resp := replies(t, "HTTP/1.1 200 Words of the service\r\nSet-Cookie: a=b\r\nset-cookie: c=d\r\nLocation: https://evil.example/\r\n"+
		"Etag: \"1\"\r\nContent-Encoding: identity\r\nTransfer-Encoding: chunked\r\nTrailer: X-End\r\n\r\n5\r\nhello\r\n0\r\nX-End: "+theKey+"\r\n\r\n")
	if err := New().Incoming(resp, grant(theKey)); err != nil {
		t.Fatal(err)
	}
	if len(resp.Trailer) != 0 {
		t.Errorf("trailers are announced: %v", resp.Trailer)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil || string(body) != "hello" {
		t.Fatalf("%q, %v", body, err)
	}
	if len(resp.Trailer) != 0 {
		t.Errorf("trailers came with the end of the body: %v", resp.Trailer)
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	var wire bytes.Buffer
	if err := resp.Write(&wire); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"Words of the service", "Cookie", "Location", "evil.example", "X-End", theKey} {
		if strings.Contains(wire.String(), gone) {
			t.Errorf("%q reaches the program: %q", gone, wire.String())
		}
	}
	if !strings.HasPrefix(wire.String(), "HTTP/1.1 200 OK\r\n") || !strings.Contains(wire.String(), "Etag: \"1\"") {
		t.Errorf("the rest is gone: %q", wire.String())
	}
}

func TestAKeyInTheHeadIsFound(t *testing.T) {
	const hexKey = "0a1b2c3d-aaaa" + "-bbbb-cccc-0123456789ab" // an older kind: small letters only
	for name, c := range map[string]struct{ key, head string }{
		"in the status line":           {theKey, "HTTP/1.1 401 no " + theKey + " here\r\n"},
		"in a header":                  {theKey, "HTTP/1.1 200 OK\r\nX-Token: Bearer " + theKey + ";\r\n"},
		"in the second of two":         {theKey, "HTTP/1.1 200 OK\r\nX-A: 1\r\nX-A: " + theKey + "\r\n"},
		"in one that is taken out":     {theKey, "HTTP/1.1 200 OK\r\nSet-Cookie: k=" + theKey + "\r\n"},
		"in the address of a redirect": {theKey, "HTTP/1.1 302 Found\r\nLocation: https://a.example/?" + theKey + "\r\n"},
		"in an encoded reply":          {theKey, "HTTP/1.1 200 OK\r\nContent-Encoding: gzip\r\nX-A: " + theKey + "\r\n"},
		"in the name of a header":      {hexKey, "HTTP/1.1 200 OK\r\nX-" + hexKey + "-A: 1\r\n"},
		"as a name and its value":      {"x-key: 0a1b", "HTTP/1.1 200 OK\r\nX-Key: 0a1b\r\n"},
		"without its spaces":           {" " + theKey + "  ", "HTTP/1.1 200 OK\r\nX-A: " + theKey + "\r\n"},
	} {
		resp := replies(t, c.head+"Content-Length: 0\r\n\r\n")
		if err := New().Incoming(resp, grant(c.key)); !errors.Is(err, keyhelper.ErrEcho) {
			t.Errorf("%s: %v, want an echo", name, err)
		}
	}
}

func TestAnEncodedReplyIsRefused(t *testing.T) {
	for _, encoding := range []string{"gzip", "br", "identity, gzip", ""} {
		resp := replies(t, "HTTP/1.1 200 OK\r\nContent-Encoding: "+encoding+"\r\nContent-Length: 0\r\n\r\n")
		if err := New().Incoming(resp, grant(theKey)); !errors.Is(err, errEncoded) {
			t.Errorf("%q: %v, want it refused", encoding, err)
		}
	}
	resp := replies(t, "HTTP/1.1 200 OK\r\nContent-Encoding: identity\r\nContent-Encoding: gzip\r\nContent-Length: 0\r\n\r\n")
	if err := New().Incoming(resp, grant(theKey)); !errors.Is(err, errEncoded) {
		t.Errorf("the second of two: %v, want it refused", err)
	}
}

// TestASpaceInANameHidesNothing: Go keeps the name with its space, so it is
// not the name that is taken out or looked at.
func TestASpaceInANameHidesNothing(t *testing.T) {
	for _, line := range []string{"Location : https://evil.example/", "Set-Cookie : a=b", "Content-Encoding : gzip", "Transfer-Encoding : chunked"} {
		resp := replies(t, "HTTP/1.1 200 OK\r\n"+line+"\r\nContent-Length: 0\r\n\r\n")
		if err := New().Incoming(resp, grant(theKey)); err == nil || errors.Is(err, keyhelper.ErrEcho) {
			t.Errorf("%s: %v, want it refused, but not as an echo", line, err)
		}
	}
	resp := replies(t, "HTTP/1.1 200 OK\r\nX : "+theKey+"\r\nContent-Length: 0\r\n\r\n")
	if err := New().Incoming(resp, grant(theKey)); !errors.Is(err, keyhelper.ErrEcho) {
		t.Errorf("the key behind such a name: %v, want an echo", err)
	}
}

// reading passes body through Incoming, step bytes at a time from the service.
func reading(t testing.TB, key string, body io.Reader) *http.Response {
	t.Helper()
	resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(body)}
	if err := New().Incoming(resp, grant(key)); err != nil {
		t.Fatal(err)
	}
	return resp
}

// inSteps gives at most size bytes at once.
type inSteps struct {
	io.Reader
	size int
}

func (s inSteps) Read(p []byte) (int, error) { return s.Reader.Read(p[:min(s.size, len(p))]) }

func TestNoPartOfAKeyInTheBodyGetsOut(t *testing.T) {
	big := strings.Repeat("npm_EXAMPLE_not_a_real_ke ", 3*bufferSize/26) // the key but for its last letter, again and again
	for _, before := range []string{"", "x", "npm_EXAMPLE_npm_", big, big[:bufferSize-5], big[:bufferSize+13]} {
		for _, after := range []string{"", "and more"} {
			for _, step := range []int{1, 2, 7, len(theKey) - 1, len(theKey), 4096, 1 << 20} {
				if step < 7 && len(before) > 100 {
					continue
				}
				resp := reading(t, theKey, inSteps{strings.NewReader(before + theKey + after), step})
				got, err := io.ReadAll(resp.Body)
				if !errors.Is(err, keyhelper.ErrEcho) {
					t.Fatalf("%d before, in steps of %d: %v, want an echo", len(before), step, err)
				}
				if !strings.HasPrefix(before, string(got)) {
					t.Fatalf("%d before, in steps of %d: %d bytes got out, with a part of the key", len(before), step, len(got))
				}
				if n, err := resp.Body.Read(make([]byte, 100)); n != 0 || !errors.Is(err, keyhelper.ErrEcho) {
					t.Fatalf("read again after the echo: %d, %v", n, err)
				}
			}
		}
	}
}

func TestAKeyAcrossChunksIsFound(t *testing.T) {
	resp := replies(t, "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n8\r\nbefore: \r\n8\r\n"+theKey[:8]+"\r\n12\r\n"+theKey[8:]+"\r\n0\r\n\r\n")
	if err := New().Incoming(resp, grant(theKey)); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(resp.Body)
	if !errors.Is(err, keyhelper.ErrEcho) || !strings.HasPrefix("before: ", string(got)) {
		t.Errorf("%q, %v", got, err)
	}
}

func TestAKeyIsFoundWithoutItsSpaces(t *testing.T) {
	g := grant(" " + theKey + " ")
	out, err := New().Outgoing(asks(t, "GET /a HTTP/1.1\r\nHost: x\r\n"+shown+"\r\n"), g)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := arrives(t, out); got.Header.Get("Authorization") != "Bearer "+theKey {
		t.Errorf("the service gets %q", got.Header.Get("Authorization"))
	}
	if got, err := io.ReadAll(reading(t, " "+theKey+" ", strings.NewReader("["+theKey+"]")).Body); !errors.Is(err, keyhelper.ErrEcho) {
		t.Errorf("%q, %v, want an echo", got, err)
	}
}

func TestABodyWithoutTheKeyIsUnchanged(t *testing.T) {
	long := strings.Repeat("npm_EXAMPLE_not_a_real_ke", 5000)
	for _, key := range []string{"~", theKey, strings.Repeat("k", 512)} {
		for _, body := range []string{"", "x", theKey[:len(theKey)-1], long} {
			for name, wrap := range map[string]func(io.Reader) io.Reader{
				"one byte at a time": iotest.OneByteReader, "the end with the last bytes": iotest.DataErrReader,
				"plain": func(r io.Reader) io.Reader { return r },
			} {
				resp := reading(t, key, wrap(strings.NewReader(body)))
				if err := iotest.TestReader(resp.Body, []byte(body)); err != nil {
					t.Errorf("key of %d, body of %d, %s: %v", len(key), len(body), name, err)
				}
			}
		}
	}
}

// TestTheLastBytesWait: what is still held is never more than the key could
// need, and it is held whatever it is, so that nobody learns from the wait how
// the key begins.
func TestTheLastBytesWait(t *testing.T) {
	for _, sent := range []string{strings.Repeat("x", 100), strings.Repeat("x", 100-len(theKey)+1) + theKey[:len(theKey)-1]} {
		first := make(chan struct{})
		from, to := io.Pipe()
		resp := reading(t, theKey, from)
		go func() {
			_, _ = to.Write([]byte(sent))
			close(first)
		}()
		got := make([]byte, 200)
		n, err := resp.Body.Read(got)
		<-first
		if want := 100 - len(theKey) + 1; n != want || err != nil {
			t.Errorf("%d bytes go on before the next arrive (%v), want %d", n, err, want)
		}
		_ = resp.Body.Close()
	}
}

func TestAReplyThatBreaksOffKeepsWhatItHeld(t *testing.T) {
	const secret = "words of the service"
	begin := "before " + theKey[:20]
	resp := reading(t, theKey, io.MultiReader(strings.NewReader(begin), iotest.ErrReader(errors.New(secret))))
	got, err := io.ReadAll(resp.Body)
	if !errors.Is(err, io.ErrUnexpectedEOF) || strings.Contains(err.Error(), secret) {
		t.Errorf("%v, want only that it broke off", err)
	}
	if len(got) > len(begin)-len(theKey)+1 {
		t.Errorf("%q got out without being searched to its end", got)
	}
	if buf := resp.Body.(*searched).buf; !bytes.Equal(buf, make([]byte, len(buf))) {
		t.Error("the buffer keeps what was read")
	}
}

// TestAnEndThatIsOnlyWrappedBrokeOff: only io.EOF itself is the end of a body.
func TestAnEndThatIsOnlyWrappedBrokeOff(t *testing.T) {
	begin := "before " + theKey[:20]
	resp := reading(t, theKey, io.MultiReader(strings.NewReader(begin), iotest.ErrReader(fmt.Errorf("words of the service: %w", io.EOF))))
	got, err := io.ReadAll(resp.Body)
	if !errors.Is(err, io.ErrUnexpectedEOF) || len(got) > len(begin)-len(theKey)+1 {
		t.Errorf("%q, %v, want only that it broke off", got, err)
	}
}

func TestABrokenTrailerIsNotRepeated(t *testing.T) {
	resp := replies(t, "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n0\r\n"+theKey+"\r\n\r\n")
	if err := New().Incoming(resp, grant(theKey)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(resp.Body); err == nil || strings.Contains(err.Error(), theKey) {
		t.Errorf("%v, want an error without the key", err)
	}
}

func TestAnEchoLeavesNoKeyInTheBuffer(t *testing.T) {
	resp := reading(t, theKey, strings.NewReader(theKey))
	_, _ = io.ReadAll(resp.Body)
	if bytes.Contains(resp.Body.(*searched).buf, []byte(theKey)[:8]) {
		t.Error("the buffer keeps the key")
	}
}

func TestWithoutAKeyNothingComesBack(t *testing.T) {
	g := grant(theKey)
	resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("hello " + theKey))}
	if err := New().Incoming(resp, g); err != nil {
		t.Fatal(err)
	}
	g.Key.Wipe()
	if got, err := io.ReadAll(resp.Body); len(got) != 0 || !errors.Is(err, errNoKey) {
		t.Errorf("after the wipe: %q, %v", got, err)
	}
	if err := New().Incoming(&http.Response{Body: http.NoBody}, g); !errors.Is(err, errNoKey) {
		t.Errorf("a new reply: %v", err)
	}
	g.Key = &keytest.Secret{Value: make([]byte, len(theKey))}
	if err := New().Incoming(&http.Response{Body: http.NoBody}, g); !errors.Is(err, errNoKey) {
		t.Errorf("a key wiped to zeros: %v", err)
	}
}

type never struct{ io.Reader }

func (never) Read([]byte) (int, error) { return 0, nil }

func TestABodyThatBringsNothingEnds(t *testing.T) {
	if _, err := reading(t, theKey, never{}).Body.Read(make([]byte, 1)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("%v, want it to break off", err)
	}
}

type closing struct {
	io.Reader
	closed int
}

func (c *closing) Close() error { c.closed++; return nil }

func TestClosingReachesTheService(t *testing.T) {
	body := &closing{Reader: strings.NewReader("x")}
	resp := &http.Response{Header: http.Header{}, Body: body}
	if err := New().Incoming(resp, grant(theKey)); err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil || body.closed != 1 {
		t.Errorf("%v, closed %d times", err, body.closed)
	}
}

// TestClosingRepeatsNothingOfTheService: closing reads the body on to its end,
// and Go's error for a broken trailer has the whole line in it.
func TestClosingRepeatsNothingOfTheService(t *testing.T) {
	resp := replies(t, "HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n5\r\nhello\r\n0\r\n"+theKey+"\r\n\r\n")
	if err := New().Incoming(resp, grant(theKey)); err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil && strings.Contains(err.Error(), theKey) {
		t.Errorf("closing tells the key: %v", err)
	}
}

// TestEveryConnectionLineCounts: a header named in the second one stays here too.
func TestEveryConnectionLineCounts(t *testing.T) {
	r := asks(t, get("/a", shown+"Connection: keep-alive\r\nConnection: npm-named\r\nNpm-Named: 1\r\n"))
	out, err := New().Outgoing(r, grant(theKey))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := arrives(t, out); got.Header["Npm-Named"] != nil {
		t.Error("a header named in Connection reaches the service")
	}
}
