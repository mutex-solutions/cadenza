//go:build linux || darwin

package cli

import (
	"bufio"
	"context"
	"crypto/sha1" //nolint:gosec // RFC 6455 requires SHA-1 for the upgrade handshake
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/mutex-solutions/cadenza/internal/cli/keyfill"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const testTab = "0123456789abcdef0123456789abcdef"

// fakeBrowser answers as a browser that wrote its name into dir does. pages
// are its tabs; replies answer the calls to the first one, by their method.
func fakeBrowser(t *testing.T, dir, pages string, reply func(method string) string) (stop func()) {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/json/list":
			_, _ = io.WriteString(out, pages)
		case r.Header.Get("Upgrade") != "":
			fakeTab(t, out, r, reply)
		default:
			_, _ = io.WriteString(out, `{"webSocketDebuggerUrl":"ws://`+r.Host+`/devtools/browser/this"}`) //nolint:gosec // to this test only
		}
	}))
	srv.Start()
	t.Cleanup(srv.Close)
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	must(t, os.WriteFile(filepath.Join(dir, "DevToolsActivePort"), []byte(port+"\n/devtools/browser/this"), 0o600))
	return srv.Close
}

func fakeTab(t *testing.T, out http.ResponseWriter, r *http.Request, reply func(method string) string) {
	c, rw, err := out.(http.Hijacker).Hijack()
	if err != nil {
		t.Error(err)
		return
	}
	defer c.Close()
	sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11")) //nolint:gosec // as above
	_, _ = io.WriteString(c, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Accept: "+base64.StdEncoding.EncodeToString(sum[:])+"\r\n\r\n")
	for {
		message, ok := fakeFrame(rw.Reader)
		if !ok {
			return
		}
		var call struct {
			ID     int
			Method string
		}
		if json.Unmarshal(message, &call) != nil {
			t.Error("a message no browser reads")
			return
		}
		b, _ := json.Marshal(map[string]any{"id": call.ID, "result": json.RawMessage(reply(call.Method))})
		_, _ = c.Write(append(binary.BigEndian.AppendUint16([]byte{129, 126}, uint16(len(b))), b...)) //nolint:gosec // short
	}
}

// fakeFrame reads one masked message.
func fakeFrame(r *bufio.Reader) ([]byte, bool) {
	var h [2]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, false
	}
	n := uint64(h[1] & 127)
	if n >= 126 {
		size := make([]byte, map[uint64]int{126: 2, 127: 8}[n])
		_, _ = io.ReadFull(r, size)
		n = 0
		for _, b := range size {
			n = n<<8 | uint64(b)
		}
	}
	b := make([]byte, 4+n)
	if _, err := io.ReadFull(r, b); err != nil {
		return nil, false
	}
	for i := range b[4:] {
		b[4+i] ^= b[i%4]
	}
	return b[4:], true
}

func ownFolder(t *testing.T, h *keeper) string {
	t.Helper()
	state, e := h.a.keyState()
	must(t, e)
	dir, e := keyfill.NewProfile(state)
	must(t, e)
	return dir
}

// noLockedMemory makes this process one that may lock none, with a swap others
// may read, until the test ends.
func noLockedMemory(t *testing.T) {
	t.Helper()
	var old unix.Rlimit
	must(t, unix.Getrlimit(unix.RLIMIT_MEMLOCK, &old))
	must(t, unix.Setrlimit(unix.RLIMIT_MEMLOCK, &unix.Rlimit{Max: old.Max}))
	safe := swapIsSafe
	swapIsSafe = func() bool { return false }
	t.Cleanup(func() {
		swapIsSafe = safe
		must(t, unix.Setrlimit(unix.RLIMIT_MEMLOCK, &old))
	})
}

// Whatever ends the question before it is asked, the folder of the browser
// goes once that has ended.
func TestKeyBrowserFolderGoesWhateverFails(t *testing.T) {
	for _, reason := range []string{w.WrongSite, keyUnlocked} {
		t.Run(reason, func(t *testing.T) {
			if reason == keyUnlocked {
				if os.Geteuid() == 0 {
					t.Skip("root may lock as much as it likes")
				}
				noLockedMemory(t)
			}
			h, _ := testKeeper(t)
			dir := ownFolder(t, h)
			stop := fakeBrowser(t, dir, `[]`, nil)
			h.a.Sleep = func(context.Context, time.Duration) error { return nil }
			sender, caller := testKeySocket(t)
			tidy := h.keep(t.Context(), keyArgs{Op: "use", Port: dir, Plan: h.plan}, sender)
			var reply keyReply
			if !keyRead(caller, &reply) || reply.Error != reason || tidy == nil {
				t.Fatalf("%+v, folder to remove: %t", reply, tidy != nil)
			}
			stop()
			<-tidy
			if _, e := os.Stat(dir); e == nil {
				t.Error("the folder is still there")
			}
		})
	}
}

// The person hears it when something of a browser that was filled in could not
// be removed after all.
func TestKeyBrowserThatStaysIsSaidAfterwards(t *testing.T) {
	for _, gives := range []bool{false, true} {
		h, f := testKeeper(t)
		dir := ownFolder(t, h)
		stop := fakeBrowser(t, dir, `[]`, nil)
		h.a.Sleep = func(context.Context, time.Duration) error { return nil }
		if gives { // more folders in each other than are followed
			must(t, os.MkdirAll(filepath.Join(dir, strings.Repeat("d/", 200)), 0o700))
		}
		_, tidy := h.browser(t.Context(), dir)
		sender, _ := testKeySocket(t)
		h.fillResult(t.Context(), sender, keyfill.Result{Filled: true, Submitted: true, Wrote: 1}, 1)
		stop()
		<-tidy
		f.Lock()
		last := f.receipts[len(f.receipts)-1]
		if len(f.receipts) != map[bool]int{false: 1, true: 2}[gives] || (last.Reason == w.BrowserKept) != gives || last.Result != w.Worked || !last.Submitted {
			t.Errorf("stays %t: %d reports, the last %+v", gives, len(f.receipts), last)
		}
		f.Unlock()
	}
}

// pageKey is a key that a page puts, whole, in parts and in other writings,
// into all that a browser says of it.
const pageKey = "Kestrel7Quill"

var pageParts = []string{pageKey, "Kestrel7", "7Quill", hex.EncodeToString([]byte(pageKey)), base64.RawStdEncoding.EncodeToString([]byte(pageKey)), "kestrel7", "7quill"}

// pageText is all of them as a JSON string.
func pageText() string {
	text, _ := json.Marshal(strings.Join(pageParts, " "))
	return string(text)
}

// pageSays is what the browser answers about such a page. value is what the
// script in it returns, "" for a page at another address.
func pageSays(value string) func(string) string {
	return func(method string) string {
		switch method {
		case "Page.getFrameTree":
			at := `https://example.test/` + pageKey + `","SecurityOrigin":"https://example.test`
			if value == "" {
				host := "https://kestrel7.7quill." + pageParts[3] + ".test"
				at = host + `/` + pageKey + `","SecurityOrigin":"` + host
			}
			return `{"frameTree":{"frame":{"id":"f","loaderId":"l","name":` + pageText() + `,"URL":"` + at + `"}}}`
		case "Page.createIsolatedWorld":
			return `{"executionContextId":1}`
		case "Runtime.evaluate":
			return `{"result":{"objectId":"d","description":` + pageText() + `}}`
		}
		return `{"result":{"value":` + value + `}}`
	}
}

// keepSent writes down all that goes to the server.
func keepSent(h *keeper) *strings.Builder {
	var sent strings.Builder
	next := h.a.HTTP.Transport
	h.a.HTTP.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(strings.NewReader(string(b)))
		_ = r.Header.Write(&sent)
		sent.WriteString(r.URL.String() + string(b))
		return next.RoundTrip(r)
	})
	return &sent
}

// After it was filled a page has the key. Nothing that it wrote is sent to the
// server or said to the agent.
func TestKeyNothingAPageWroteIsSent(t *testing.T) {
	text := pageText()
	for name, c := range map[string]struct {
		value, reason string
		fits          int
	}{
		"another address": {"", w.WrongSite, 0},
		"labels":          {`{"reason":"field_missing","fits":2,"candidates":[["Kestrel7",` + text + `,"7Quill"]],"page":` + text + `}`, w.FieldMissing, 2},
		"a count":         {`{"reason":"field_ambiguous","fits":7571051176}`, w.FieldAmbiguous, 9},
		"a reason":        {`{"reason":` + text + `}`, w.PageChanged, 0},
		"an error":        {`{},"exceptionDetails":{"text":` + text + `}`, w.PageChanged, 0},
	} {
		t.Run(name, func(t *testing.T) {
			h, f := testKeeper(t)
			sent := keepSent(h)
			pinBeside(t, h, c.value)
			sender, caller := testKeySocket(t)
			h.start(t.Context(), sender, w.Request{Name: h.plan.Name}, false)
			var reply keyReply
			if !keyRead(caller, &reply) || reply.Error != c.reason || reply.Fits != c.fits {
				t.Errorf("the agent hears %+v", reply)
			}
			a, _, errs, _ := newHelpApp(t)
			h.a = a
			_ = h.deliver(t.Context(), nil, keyArgs{Plan: h.plan}, reply)
			f.Lock()
			defer f.Unlock()
			if len(f.receipts) != 1 || f.receipts[0].Reason != c.reason || f.receipts[0].Page != "" {
				t.Fatalf("reports %+v", f.receipts)
			}
			raw, _ := json.Marshal(reply)
			for where, said := range map[string]string{"server": sent.String(), "agent": errs.String() + string(raw)} {
				for _, part := range pageParts {
					if strings.Contains(said, part) {
						t.Errorf("the %s got %q: %s", where, part, said)
					}
				}
			}
		})
	}
}

// pinBeside gives h the approved page, filled for a time. From then on it says
// what pageSays says.
func pinBeside(t *testing.T, h *keeper, value string) {
	t.Helper()
	now := func(string) string { return `{"result":{"value":{"checked":true}}}` }
	dir := ownFolder(t, h)
	fakeBrowser(t, dir, `[{"id":"`+testTab+`","type":"page","title":`+pageText()+`,"url":"https://example.test/`+pageKey+`"}]`, func(method string) string {
		if method == "Runtime.callFunctionOn" || method == "Page.getFrameTree" && value == "" {
			return now(method)
		}
		return pageSays(`{}`)(method)
	})
	if value == "" {
		now = pageSays(`{"checked":true}`)
	}
	state, e := h.a.keyState()
	must(t, e)
	port, profile := keyfill.OpenProfile(state, dir)
	t.Cleanup(profile.Close)
	pinned, res := keyfill.Pin(t.Context(), port, h.plan)
	if pinned == nil {
		t.Fatal(res.Reason)
	}
	t.Cleanup(func() { _ = pinned.Close() })
	h.page, h.once, h.values = pinned, false, [][]byte{[]byte(pageKey)}
	now = pageSays(value)
	h.deadline = h.automatic
}

// An agent gets the folder for its browser from the command.
func TestKeyBrowserCommandMakesTheFolder(t *testing.T) {
	_, run, dir := newKeyRunner(t)
	made := strings.TrimSpace(run(0, "browser"))
	info, e := os.Stat(made)
	if e != nil || !info.IsDir() || info.Mode().Perm() != 0o700 || filepath.Dir(filepath.Dir(made)) != dir {
		t.Errorf("made %q: %v", made, e)
	}
	run(3, "browser", "mine")
}
