package keyfill

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func TestExactOrigin(t *testing.T) {
	for raw, want := range map[string]string{"https://studio.test:9333/path": "https://studio.test:9333", "http://studio.test": "", "https://name@studio.test": "", "http://localhost:8888/x": "http://localhost:8888", "data:text/plain,hi": ""} {
		if origin(raw) != want {
			t.Error(raw)
		}
	}
}

// newProfile is a folder whose browser may still write while it goes.
func newProfile(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "kp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func chromium(t *testing.T) string {
	t.Helper()
	binary := os.Getenv("CADENZA_TEST_CHROMIUM")
	if binary == "" {
		t.Skip("set CADENZA_TEST_CHROMIUM to a Chromium executable")
	}
	return binary
}

// sendingSite is a site with a form to sign in, and another one. What they are
// asked for arrives in got, but for the browser's own wishes.
type sendingSite struct {
	site, other string
	got         chan string
}

func newSendingSite(t *testing.T) *sendingSite {
	t.Helper()
	s := &sendingSite{got: make(chan string, 20)}
	receive := func(name string) http.HandlerFunc {
		return func(out http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/page":
				out.Header().Set("Content-Type", "text/html")
				_, _ = io.WriteString(out, `<form method="post" action="/ok"><input name="login"><input type="password" name="pass"><button id="send">Go</button></form>
<script>const form=document.forms[0],asked=new URLSearchParams(location.search),away=()=>{form.action=asked.get('away')};
eval(asked.get('do'));onload=()=>fetch('/ready')</script>`)
			case "/favicon.ico":
			default:
				s.got <- name + " " + r.Method + " " + r.URL.Path
			}
		}
	}
	other, site := httptest.NewServer(receive("other")), httptest.NewServer(receive("site"))
	t.Cleanup(other.Close)
	t.Cleanup(site.Close)
	s.site, s.other = strings.Replace(site.URL, "127.0.0.1", "localhost", 1), other.URL
	return s
}

func (s *sendingSite) next(ctx context.Context, t *testing.T) string {
	t.Helper()
	select {
	case got := <-s.got:
		return got
	case <-ctx.Done():
		t.Fatal("nothing arrived")
		return ""
	}
}

// page is the address of the form where the page itself does something.
func (s *sendingSite) page(do string) string {
	return s.site + "/page?away=" + url.QueryEscape(s.other+"/steal") + "&do=" + url.QueryEscape(do)
}

// A page's handlers run between the last look at the form and its sending.
func TestChromiumSendsAFormOnlyWhereItWasApproved(t *testing.T) {
	binary := chromium(t)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	s := newSendingSite(t)
	cmd := exec.CommandContext(ctx, binary, "--headless", "--disable-background-networking", "--no-first-run", "--user-data-dir="+newProfile(t), "--remote-debugging-port=0", s.page(""))
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Wait() }()
	defer func() { _ = cmd.Process.Signal(syscall.SIGTERM) }()
	port := debugPort(t, stderr)
	s.next(ctx, t) // ready
	page, r := Pin(ctx, port, w.Request{Site: s.site, Method: w.Fill, Fields: []w.Field{{Kind: w.Username}, {Kind: w.Password}}, Submit: "send"})
	if page == nil {
		t.Fatal(r.Reason)
	}
	defer page.Close()
	for _, c := range []struct {
		name, do string
		sent     bool
	}{
		{"nothing changes", ``, true},
		{"the button is shut while it sends", `form.onsubmit=()=>{send.disabled=true;send.hidden=true}`, true},
		{"the address of the same site changes", `form.onsubmit=()=>{form.action='/ok?again'}`, true},
		{"on the click", `send.onclick=away`, false},
		{"on the sending", `form.onsubmit=away`, false},
		{"and nobody else hears of it", `form.addEventListener('submit',e=>{e.stopImmediatePropagation();away()})`, false},
		{"by the window, first of all", `addEventListener('submit',e=>{e.stopImmediatePropagation();away()},true)`, false},
		{"while the values are collected", `form.addEventListener('formdata',away)`, false},
		{"a field named addEventListener", named("addEventListener") + aimed, false},
		{"a field named removeEventListener", named("removeEventListener") + aimed, false},
		{"both, on an honest page", named("addEventListener") + named("removeEventListener"), true},
		{"a picture named querySelector as it is sent", `form.addEventListener('submit',()=>{const i=new Image();i.name='querySelector';document.body.append(i);away()})`, false},
		{"and back a moment later", `form.onsubmit=()=>{const was=form.action;away();queueMicrotask(()=>{form.action=was})}`, false},
		{"by the base of the page", `form.onsubmit=()=>{const b=document.createElement('base');b.target='x';document.head.append(b)}`, false},
		{"into an address", `form.onsubmit=()=>{form.method='get'}`, false},
	} {
		t.Run(c.name, func(t *testing.T) { s.fillOne(ctx, t, page, c.do, c.sent) })
	}
}

// aimed sends the form elsewhere where no later listener of the form hears it.
const aimed = `;EventTarget.prototype.addEventListener.call(form,'submit',e=>{e.stopImmediatePropagation();away()});`

// named puts a field into the form that stands in for the form's own method.
func named(method string) string {
	return `;{const i=document.createElement('input');i.type='hidden';i.name='` + method + `';form.append(i)}`
}

// fillOne fills in the form of a page that does something, and looks where it
// went.
func (s *sendingSite) fillOne(ctx context.Context, t *testing.T, page *Page, do string, sent bool) {
	var ok struct{}
	if err := page.call("Page.navigate", object{"url": s.page(do)}, &ok); err != nil {
		t.Fatal(err)
	}
	if got := s.next(ctx, t); got != "site GET /ready" {
		t.Fatal(got)
	}
	if r := page.Prepare(true); !r.Checked {
		t.Fatal(r.Reason)
	}
	r := page.Fill([][]byte{[]byte("tester"), []byte("made-up")}, func() bool { return true })
	if r.Filled != sent || r.Submitted != sent {
		t.Errorf("%+v", r)
	}
	want := "site POST /ok"
	if !sent {
		// Whatever was to be sent comes before this.
		if err := page.call("Runtime.evaluate", object{"expression": "setTimeout(()=>fetch('/after'),300)"}, &ok); err != nil {
			t.Fatal(err)
		}
		want = "site GET /after"
	}
	if got := s.next(ctx, t); got != want {
		t.Errorf("%s, want %s", got, want)
	}
}

func TestChromium(t *testing.T) {
	binary := chromium(t)
	loaded := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			out.Header().Set("Content-Type", "text/html")
			fmt.Fprint(out, `<input id="user"><script>onload=()=>fetch('/ready')</script>`)
		case "/ready":
			select {
			case loaded <- struct{}{}:
			default:
			}
		}
	}))
	defer srv.Close()
	site := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	profile := newProfile(t)
	cmd := exec.CommandContext(ctx, binary, "--headless", "--disable-background-networking", "--disable-sync", "--no-first-run", "--no-default-browser-check", "--user-data-dir="+profile, "--remote-debugging-port=0", site)
	stderr, e := cmd.StderrPipe()
	if e != nil {
		t.Fatal(e)
	}
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	normal := false
	defer func() {
		if !normal {
			_ = cmd.Process.Signal(syscall.SIGTERM)
		}
		_ = cmd.Wait()
	}()
	port := debugPort(t, stderr)
	select {
	case <-loaded:
	case <-ctx.Done():
		t.Fatal("page did not load")
	}
	page := testPage(ctx, t, port, site, srv.URL)
	defer page.Close()
	defer func() { _ = page.call("Browser.close", object{}, &struct{}{}); normal = true }()
	exerciseForms(ctx, t, page, loaded)
	if os.Getenv("CADENZA_TEST_PLAYWRIGHT") == "1" {
		checkReact(ctx, t, port, site)
	}
}

func debugPort(t *testing.T, stderr io.Reader) string {
	scan := bufio.NewReader(stderr)
	re := regexp.MustCompile(`DevTools listening on ws://127.0.0.1:([0-9]+)/`)
	port := ""
	for port == "" {
		line, e := scan.ReadString('\n')
		if e != nil {
			t.Fatal("Chromium did not start")
		}
		if match := re.FindStringSubmatch(line); match != nil {
			port = match[1]
		}
	}
	go func() { _, _ = io.Copy(io.Discard, scan) }()
	return port
}

func testPage(ctx context.Context, t *testing.T, port, site, other string) *Page {
	plan := w.Request{Site: site, Method: w.Fill, Fields: []w.Field{{Kind: w.Username}}}
	if q, _ := Pin(ctx, port, w.Request{Site: other}); q != nil {
		_ = q.Close()
		t.Fatal("similar address matched")
	}
	page, res := Pin(ctx, port, plan)
	if page == nil {
		t.Fatal(res.Reason)
	}
	return page
}

func exerciseForms(ctx context.Context, t *testing.T, page *Page, loaded <-chan struct{}) {
	eval := func(js string) bool {
		var reply struct{ Result struct{ Value bool } }
		if page.call("Runtime.evaluate", object{"expression": "!!eval(" + strconv.Quote(js) + ")", "returnByValue": true}, &reply) != nil {
			t.Fatal("evaluate")
		}
		return reply.Result.Value
	}
	checkFormCases(t, page, eval)
	checkChanges(t, page, eval)
	checkCode(ctx, t, page, eval, loaded)
}

func checkFormCases(t *testing.T, page *Page, eval func(string) bool) {
	const input = `<input name="login"><input type="password" id="pass">`
	const button = `<button id="send">OK</button>`
	for _, tc := range []struct {
		name, html, place, reason string
		click                     bool
	}{
		{"plain", `<form method="post">` + input + button + `</form>`, "", "", true},
		{"default", `<form>` + input + button + `</form>`, "name=login", "", false},
		{"no form", input, "name=login", "", false},
		{"ambiguous", `<input>` + input, "", w.FieldAmbiguous, false},
		{"hint", `<input>` + strings.Replace(input, "name=", `autocomplete="username" name=`, 1), "", "", false},
		{"frame", `<iframe srcdoc='<input>'></iframe>`, "", w.FieldMissing, false},
		{"cross", `<form method="post" action="https://invalid.test">` + input + button + `</form>`, "", w.FieldBlocked, false},
		{"override", `<form method="post">` + input + `<button id="send" formmethod="get"></button></form>`, "", w.FieldBlocked, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			eval(`document.body.innerHTML=` + strconv.Quote(tc.html) + `;window.clicked=false;document.onsubmit=e=>{e.preventDefault();window.clicked=true};window.events=0;document.oninput=()=>window.events++;Object.defineProperty(document.querySelector('input')||{},'value',{get:Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').get,set(){throw Error()}})`)
			page.plan.Fields = []w.Field{{Kind: w.Username, Name: tc.place}, {Kind: w.Password, Name: "pass"}}
			page.plan.Submit = "send"
			got := page.Prepare(true)
			if got.Reason != tc.reason {
				t.Fatalf("prepare: %s", got.Reason)
			}
			if tc.reason != "" {
				if tc.reason == w.FieldAmbiguous && got.Fits != 2 {
					t.Errorf("%d would fit", got.Fits)
				}
				return
			}
			got = page.Fill([][]byte{[]byte("tester"), []byte("made-up")}, func() bool { return true })
			if !got.Filled || got.Submitted != tc.click || !eval(`window.events===2 && document.querySelector('[name=login]').value==='tester'`) || eval(`window.clicked`) != tc.click {
				t.Errorf("fill: %s", got.Reason)
			}
		})
	}
}

func checkCode(ctx context.Context, t *testing.T, page *Page, eval func(string) bool, loaded <-chan struct{}) {
	eval(`document.body.innerHTML='<input autocomplete="one-time-code">'`)
	page.plan.Fields = []w.Field{{Kind: w.OTP}}
	page.plan.Submit = ""
	if !page.Prepare(true).Checked || !page.Fill([][]byte{[]byte("004731")}, func() bool { return true }).Filled || !eval(`document.querySelector('input').value==='004731'`) {
		t.Error("one-time code")
	}
	page.plan.Fields = []w.Field{{Kind: w.Passkey}}
	if got := page.Prepare(true); !got.Checked || got.Reason != "" {
		t.Errorf("passkey: %s", got.Reason)
	}
	page.plan.Fields = []w.Field{{Kind: w.OTP}}
	page.Prepare(true)
	eval(`location.reload()`)
	select {
	case <-loaded:
	case <-ctx.Done():
		t.Fatal("reload")
	}
	if got := page.Fill([][]byte{[]byte("004731")}, func() bool { return true }); got.Filled {
		t.Error("replaced page")
	}
}

func checkReact(ctx context.Context, t *testing.T, port, site string) {
	cmd := exec.CommandContext(ctx, "node", "testdata/react.mjs", port)
	input, e := cmd.StdinPipe()
	if e != nil {
		t.Fatal(e)
	}
	defer input.Close()
	output, e := cmd.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	cmd.Stderr = os.Stderr
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	lines := bufio.NewScanner(output)
	expect := func(s string) {
		t.Helper()
		if !lines.Scan() || lines.Text() != s {
			t.Fatal("Playwright: expected " + s)
		}
	}
	expect("ready")
	plan := w.Request{Site: site, Method: w.Fill, Fields: []w.Field{{Kind: w.Username}, {Kind: w.Password}}, Submit: "next"}
	page, r := Pin(ctx, port, plan)
	if page == nil {
		t.Fatal(r.Reason)
	}
	defer page.Close()
	fmt.Fprintln(input, "next")
	expect("second")
	if other, _ := Pin(ctx, port, plan); other != nil {
		_ = other.Close()
		t.Fatal("ambiguous tab selected")
	}
	if result := page.Fill([][]byte{[]byte("finch"), []byte("made-up-λ")}, func() bool { return true }); !result.Filled {
		t.Fatal(result.Reason)
	}
	expect("ready")
	page.plan.Fields = []w.Field{{Kind: w.OTP}}
	if !page.Prepare(true).Checked || !page.Fill([][]byte{[]byte("004731")}, func() bool { return true }).Filled {
		t.Fatal("code")
	}
	expect("ready")
	_ = input.Close()
	if cmd.Wait() != nil {
		t.Error("Playwright")
	}
}

func checkChanges(t *testing.T, page *Page, eval func(string) bool) {
	eval(`document.body.innerHTML='<form method="post"><label>Account<input id="login" value=""></label><input type="password" id="pass"><button id="send">Go</button></form>'`)
	page.plan.Fields = []w.Field{{Kind: w.Username, Name: "missing"}, {Kind: w.Password, Name: "pass"}}
	page.plan.Submit = "send"
	if r := page.Prepare(true); r.Reason != w.FieldMissing || r.Fits != 1 {
		t.Error("missing lookup should count what would fit")
	}
	page.plan.Fields[0].Name = "login"
	if !page.Prepare(true).Checked {
		t.Fatal("preflight")
	}
	values := [][]byte{[]byte("finch"), []byte("in-memory")}
	if r := page.Fill(values, func() bool { return false }); r.Reason != w.Expired || r.Wrote != 0 {
		t.Error("expired fill")
	}
	eval(`document.querySelector('#pass').addEventListener('beforeinput',e=>{e.target.form.action='https://elsewhere.test'})`)
	if r := page.Fill(values, func() bool { return true }); r.Wrote != 1 || r.Filled || !eval(`Array.from(document.querySelectorAll('input')).every(x=>x.value==='')`) {
		t.Error("a change before the second write must stop and clear the first")
	}
}
