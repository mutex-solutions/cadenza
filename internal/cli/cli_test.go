package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// world is a real API server (in-memory database, fake storage endpoint)
// plus a CLI configured to talk to it.
type world struct {
	*testkit.Env
	t      *testing.T
	srv    *httptest.Server
	owner  kernel.OwnerID
	env    map[string]string
	stderr *syncBuffer
	dir    string
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }
func (s *syncBuffer) Reset()         { s.mu.Lock(); defer s.mu.Unlock(); s.b.Reset() }

func newWorld(t *testing.T) *world {
	e := testkit.New(t)
	blobSrv := httptest.NewServer(e.Blobs.Handler())
	t.Cleanup(blobSrv.Close)
	e.Blobs.URL = blobSrv.URL
	api := httpapi.New(httpapi.Deps{Access: e.Access, Signin: e.Signin, Accounts: e.Accounts, Library: e.Library, Sharing: e.Sharing, Legal: e.Legal, Permission: e.Permission, Files: e.Files, Catalog: e.Catalog, Notify: e.Notify, FileShare: e.FileShare,
		Events: e.Store.Events(), Bus: e.Bus, Clock: kernel.SystemClock{}, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Version: "test", MinCLIVersion: "0.1.0"})
	srv := httptest.NewServer(api)
	t.Cleanup(srv.Close)
	owner, _ := e.Owner(t)
	dir := t.TempDir()
	return &world{Env: e, t: t, srv: srv, owner: owner, dir: dir, stderr: &syncBuffer{},
		env: map[string]string{"CLAUDE_CODE_SESSION_ID": "sess-1"}}
}

// app returns a CLI whose files live in the world's temp dir.
func (w *world) app(stdout io.Writer) *App {
	cwd := filepath.Join(w.dir, "work")
	if err := os.MkdirAll(cwd, 0o700); err != nil {
		w.t.Fatal(err)
	}
	return &App{JSON: true, Stdin: strings.NewReader(""), Stdout: stdout, Stderr: w.stderr, Getenv: func(k string) string { return w.env[k] },
		HTTP: http.DefaultClient, ConfigDir: filepath.Join(w.dir, "config"), Cwd: cwd, Home: filepath.Join(w.dir, "home"),
		Version: "0.1.0", Hostname: "vm-03", Sleep: w.approveOnSleep}
}

// approveOnSleep stands in for the owner: when login waits, approve the code it printed.
func (w *world) approveOnSleep(ctx context.Context, _ time.Duration) error {
	m := regexp.MustCompile(`Pairing code: (\S+)`).FindStringSubmatch(w.stderr.String())
	if m != nil {
		if _, err := w.Access.PairApprove(ctx, w.owner, m[1], ""); err != nil {
			w.t.Fatal(err)
		}
	}
	return nil
}

// run runs the CLI and returns stdout and the exit code.
func (w *world) run(args ...string) (string, int) {
	w.t.Helper()
	var out bytes.Buffer
	code := w.app(&out).Run(args)
	return out.String(), code
}

func (w *world) mustRun(args ...string) map[string]any {
	w.t.Helper()
	out, code := w.run(args...)
	if code != 0 {
		w.t.Fatalf("cadenza %v: exit %d\nstdout: %s\nstderr: %s", args, code, out, w.stderr.String())
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		w.t.Fatalf("cadenza %v: output is not JSON: %q", args, out)
	}
	return m
}

func (w *world) login() {
	w.t.Helper()
	m := w.mustRun("login", w.srv.URL)
	if m["paired"] != "vm-03" {
		w.t.Fatalf("login: %v", m)
	}
}

func (w *world) writeFile(name string, data []byte) string {
	p := filepath.Join(w.dir, "work", name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o600); err != nil {
		w.t.Fatal(err)
	}
	return name
}

func pngBytes(t *testing.T, w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 128, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestLoginStoresKeysPrivately(t *testing.T) {
	w := newWorld(t)
	w.login()
	if !strings.Contains(w.stderr.String(), "Pairing code:") {
		t.Fatal("login must show the code")
	}
	for _, f := range []string{"config.json", "machine.key"} {
		st, err := os.Stat(filepath.Join(w.dir, "config", f))
		if err != nil || st.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v mode %v", f, err, st.Mode())
		}
	}
	st := w.mustRun("status")
	if st["machine"] != "vm-03" || st["agent"] != "claude-code" || st["agent_session"] != "sess-1" {
		t.Fatalf("status %v", st)
	}
	out := w.mustRun("logout")
	if out["logged_out"] == nil {
		t.Fatal("logout")
	}
	if _, code := w.run("artifacts"); code != spec.ExitError {
		t.Fatal("after logout, commands must fail")
	}
	if !strings.Contains(w.stderr.String(), "cadenza login") {
		t.Fatal("the error must say how to fix it")
	}
}

func TestLoginErrors(t *testing.T) {
	w := newWorld(t)
	if _, code := w.run("login"); code != spec.ExitError {
		t.Fatal("login without URL")
	}
	if _, code := w.run("login", "not a url"); code != spec.ExitError {
		t.Fatal("bad URL")
	}
	if _, code := w.run("login", "http://127.0.0.1:1"); code != spec.ExitUnreachable {
		t.Fatal("unreachable server must exit 5")
	}
}

// A command that takes no positional arguments refuses a stray one, as logout
// does: `cadenza list extra` used to run normally and ignore "extra".
func TestCommandsThatTakeNoneRefuseArguments(t *testing.T) {
	w := newWorld(t)
	w.login()
	for _, args := range [][]string{
		{"list", "extra"},
		{"inbox", "extra"},
		{"artifacts", "bogus"},
		{"hosts", "extra"},
		{"status", "extra"},
		{"version", "extra"},
		{"mcp", "extra"},
		{"upgrade", "extra"},
		{"plan-check", "extra"},
	} {
		out, code := w.run(args...)
		if code != spec.ExitError || !strings.Contains(w.stderr.String(), "takes no arguments, got") {
			t.Errorf("cadenza %v: exit %d, stderr %q, stdout %q", args, code, w.stderr.String(), out)
		}
		w.stderr.Reset()
	}
}

// Post, ask, wait and read the responses, end to end through the CLI.
func TestShowAskWaitResponses(t *testing.T) {
	w := newWorld(t)
	w.login()
	// Over the limit of 2,560 pixels, so it is made smaller; not high, as under -race every pixel costs time.
	w.writeFile("shots/before.png", pngBytes(t, 3000, 200))
	w.writeFile("shots/after.png", pngBytes(t, 400, 300))
	data := `{"summary":"Promo field below total","before":{"file":"./shots/before.png"},"after":{"file":"./shots/after.png"},"changes":["Promo field moved"]}`
	show := w.mustRun("post", "--title", "Checkout redesign", "--template", "ui-change", "--data", data)
	thread, post := show["thread"].(string), show["post"].(string)
	if !strings.HasPrefix(thread, "t_") || !strings.HasPrefix(post, "p_") {
		t.Fatalf("show %v", show)
	}
	again := w.mustRun("post", "--title", "Checkout redesign", "--template", "ui-change", "--data", data)
	if again["post"] != post {
		t.Fatal("repeating the same show must not duplicate it")
	}
	v, err := w.Library.ThreadView(context.Background(), w.owner, thread)
	if err != nil {
		t.Fatal(err)
	}
	view := string(v.Posts[0].Attachments[0].Data)
	if !strings.Contains(view, `"image/webp"`) || !strings.Contains(view, "before.webp") || !strings.Contains(view, "preview_sha256") {
		t.Fatalf("PNG must arrive as WebP with a preview: %s", view)
	}
	ask := w.mustRun("ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "Keep promo visible?", "--choice", "yes", "--choice", "no", "--waiting", "--about", post)
	qid := ask["question"].(string)
	if ask["thread"] != thread || !strings.Contains(ask["next"].(string), "cadenza wait") {
		t.Fatalf("ask %v", ask)
	}
	if out, code := w.run("wait", qid, "--timeout", "0"); code != spec.ExitStillOpen || !strings.Contains(out, `"status":"open"`) {
		t.Fatalf("wait --timeout 0: %d %s", code, out)
	}
	photo := w.Upload("photo.webp", "image/webp", []byte("photo-bytes"))
	go func() {
		time.Sleep(200 * time.Millisecond)
		if _, err := w.Library.Answer(context.Background(), w.owner, qid, library.AnswerInput{Choice: "yes", Text: "make it bold", Files: []media.FileRef{photo}}); err != nil {
			t.Error(err)
		}
	}()
	out, code := w.run("wait", qid, "--timeout", "10s")
	if code != spec.ExitAnswered {
		t.Fatalf("wait: exit %d %s %s", code, out, w.stderr.String())
	}
	var wo spec.WaitOutput
	if err := json.Unmarshal([]byte(out), &wo); err != nil {
		t.Fatal(err)
	}
	if wo.Answer == nil || wo.Answer.Choice != "yes" || len(wo.Answer.Files) != 1 || wo.Answer.Files[0].Path == "" {
		t.Fatalf("answer %s", out)
	}
	saved, err := os.ReadFile(filepath.Join(w.dir, "work", wo.Answer.Files[0].Path))
	if err != nil || string(saved) != "photo-bytes" {
		t.Fatalf("photo not saved: %v %q", err, saved)
	}
	// wait acknowledged the answer after saving the photo: responses does not
	// repeat it, and the owner's app shows it as delivered.
	if items := w.mustRun("inbox")["items"].([]any); len(items) != 0 {
		t.Fatalf("the answer wait returned must not come back in responses: %v", items)
	}
	tv, _ := w.Library.ThreadView(context.Background(), w.owner, thread)
	if len(tv.Replies) != 1 || !tv.Replies[0].Delivered {
		t.Fatalf("the answer must show as delivered: %+v", tv.Replies)
	}
	threads := w.mustRun("artifacts")["threads"].([]any)
	if len(threads) != 1 {
		t.Fatalf("threads %v", threads)
	}
	w.mustRun("done", "--summary", "shipped")
	v, _ = w.Library.ThreadView(context.Background(), w.owner, thread)
	if v.Thread.Status != spec.ThreadReady || v.Thread.Summary != "shipped" {
		t.Fatalf("done: status %s summary %q", v.Thread.Status, v.Thread.Summary)
	}
}

func TestDoneSummaryIsRedacted(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("report.html", []byte("<!doctype html><title>r</title><p>ok"))
	thread := w.mustRun("post", "--title", "Report", "report.html")["thread"].(string)
	secret := "AKIA" + "IOSFODNN7EXAMPLE"
	w.mustRun("done", "--summary", "shipped with "+secret)
	v, err := w.Library.ThreadView(context.Background(), w.owner, thread)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(v.Thread.Summary, secret) || !strings.Contains(v.Thread.Summary, "[redacted aws-access-key]") {
		t.Fatalf("done summary: %q", v.Thread.Summary)
	}
	// MCP's done tool takes the same redaction path.
	w.mustRun("post", "--title", "Round 2", "--thread", thread, "report.html")
	a := w.app(io.Discard)
	backend := &localBackend{a: a, f: &flags{values: map[string][]string{}, bools: map[string]bool{}}}
	if _, err := backend.Done(context.Background(), thread, "mcp "+secret); err != nil {
		t.Fatal(err)
	}
	v, err = w.Library.ThreadView(context.Background(), w.owner, thread)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(v.Thread.Summary, secret) || !strings.Contains(v.Thread.Summary, "[redacted aws-access-key]") {
		t.Fatalf("MCP done summary: %q", v.Thread.Summary)
	}
}

// A file named as an image that is not one is refused, and the person reads
// the name as they gave it.
func TestPostRefusesANonImageNamedAsOne(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("fake.png", []byte("not an image\n"))
	w.stderr.Reset()
	var out bytes.Buffer
	a := w.app(&out)
	a.JSON = false
	if code := a.Run([]string{"post", "./fake.png", "--title", "Fake image"}); code != spec.ExitError {
		t.Fatalf("exit %d: %s %s", code, out.String(), w.stderr.String())
	}
	if got := w.stderr.String(); !strings.HasPrefix(got, "error: fake.png is not a readable image") || !strings.Contains(got, "fix: export the image again as PNG or WebP") {
		t.Fatalf("stderr: %q", got)
	}
	if page, err := w.Library.Library(context.Background(), w.owner, library.Query{}); err != nil || len(page.Items) != 0 {
		t.Fatalf("nothing must be posted: %+v %v", page.Items, err)
	}
}

func TestShowPlainFilesAndTextSummary(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("report.html", []byte("<!doctype html><title>r</title><p>all good"))
	w.writeFile("notes.md", []byte("# Notes\nTwo fixes."))
	show := w.mustRun("post", "--title", "Perf report", "report.html", "notes.md")
	v, _ := w.Library.ThreadView(context.Background(), w.owner, show["thread"].(string))
	p := v.Posts[0]
	if len(p.Attachments) != 1 || p.Attachments[0].File.Type != "text/html" || !strings.Contains(p.SummaryHTML, "Two fixes") {
		t.Fatalf("post %+v", p)
	}
	w.writeFile("flow.mmd", []byte("graph TD; a-->b"))
	if _, code := w.run("post", "--title", "x", "flow.mmd"); code != spec.ExitError || !strings.Contains(w.stderr.String(), "needs a template") {
		t.Fatal("diagram source files must point at templates")
	}
	w.writeFile(".env", []byte("SECRET=1"))
	if _, code := w.run("post", "--title", "x", ".env"); code != spec.ExitError {
		t.Fatal(".env must be refused")
	}
}

func TestShowTextAloneIsANote(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("digest.md", []byte("## Daily news\n\n- One thing happened."))
	show := w.mustRun("post", "--title", "Daily news", "digest.md")
	v, _ := w.Library.ThreadView(context.Background(), w.owner, show["thread"].(string))
	p := v.Posts[0]
	if len(p.Attachments) != 1 || p.Attachments[0].Template != "note" || p.SummaryHTML != "" {
		t.Fatalf("post %+v", p)
	}
	// The next day's text, same title, same artifact: a new version, not a retry.
	w.writeFile("digest.md", []byte("## Daily news\n\n- Another thing happened."))
	next := w.mustRun("post", "--title", "Daily news", "--artifact", show["thread"].(string), "digest.md")
	if next["post"] == show["post"] {
		t.Fatal("a different text was taken for a retry of the first post")
	}
}

// A long Markdown file is posted whole: on its own, and beside other files
// when the summary can't hold it.
func TestShowLongText(t *testing.T) {
	w := newWorld(t)
	w.login()
	const end = "THE-END"
	long := strings.Repeat("chữ ", (template.MaxDocumentChars-len(end))/4) + end
	w.writeFile("handoff.md", []byte(long))
	w.writeFile("page.html", []byte("<h1>hi</h1>"))
	post := func(files ...string) library.PostView {
		show := w.mustRun(append([]string{"post", "--title", "Hand-off", "--summary", "Read this"}, files...)...)
		v, err := w.Library.ThreadView(context.Background(), w.owner, show["thread"].(string))
		if err != nil {
			t.Fatal(err)
		}
		return v.Posts[0]
	}
	for _, p := range []library.PostView{post("handoff.md"), post("page.html", "handoff.md")} {
		last := p.Attachments[len(p.Attachments)-1]
		if last.Template != "note" || !strings.Contains(string(last.Data), end+"</p>") || p.Summary != "Read this" {
			t.Errorf("template %q, summary %.40q, %d bytes of data", last.Template, p.Summary, len(last.Data))
		}
	}

	w.writeFile("handoff.md", []byte(long+"!!!!"))
	if _, code := w.run("post", "--title", "Hand-off", "handoff.md"); code != spec.ExitError ||
		!strings.Contains(w.stderr.String(), "split it into parts") {
		t.Fatalf("exit %d: %s", code, w.stderr.String())
	}
}

func TestShowErrorsGiveFixes(t *testing.T) {
	w := newWorld(t)
	w.login()
	cases := [][]string{
		{"post", "x.png"},                                   // no title
		{"post", "--title", "x"},                            // nothing to show
		{"post", "--title", "x", "--data", "{}"},            // data without template
		{"post", "--title", "x", "--template", "ui-change"}, // template without data
		{"post", "--title", "x", "--template", "ui-change", "--data", "{"},
		{"post", "--title", "x", "--template", "ui-change", "--data", `{"after":{"file":"./a.png"}}`}, // missing required slot
		{"post", "--title", "x", "--bogus"},
	}
	for _, c := range cases {
		before := len(w.stderr.String())
		if _, code := w.run(c...); code != spec.ExitError {
			t.Errorf("%v: want exit 1, got %d", c, code)
			continue
		}
		line := w.stderr.String()[before:]
		var e map[string]string
		if json.Unmarshal([]byte(strings.TrimSpace(line)), &e) != nil || e["error"] == "" {
			t.Errorf("%v: stderr is not a JSON error: %q", c, line)
		}
	}
}

func TestTemplatesAndCustomTemplate(t *testing.T) {
	w := newWorld(t)
	w.login()
	list := w.mustRun("templates")["templates"].([]any)
	if len(list) != 19 {
		t.Fatalf("templates %d", len(list))
	}
	// The start page for web pages comes with its template.
	if def, _ := w.mustRun("templates", "web-page")["definition"].(map[string]any); !strings.Contains(fmt.Sprint(def["guide"]), "<!doctype html>") {
		t.Fatalf("web-page guide: %v", def["guide"])
	}
	if info := w.mustRun("templates", "bug-fix"); info["guide"] == "" {
		t.Fatal("template guide")
	}
	def := `{"name":"db-migration","use_for":"Schema changes","guide":"Say what changes.","slots":[{"name":"summary","block":"text","required":true}],"example":{"summary":"Add index"}}`
	w.writeFile("t.json", []byte(def))
	if out := w.mustRun("add-template", "t.json"); out["version"] != float64(1) {
		t.Fatalf("add-template %v", out)
	}
	// A custom template is usable at once, validated against its definition from the server.
	w.mustRun("post", "--title", "Migration", "--template", "db-migration", "--data", `{"summary":"Add index on t(c)"}`, "--new")
	if _, code := w.run("post", "--title", "x", "--template", "db-migration", "--data", `{"nope":1}`); code != spec.ExitError {
		t.Fatal("custom template validation")
	}
}

// The names used before 0.1.8 keep working for one release and say what
// replaced them on stderr; help lists only the new names.
func TestOldNamesStillWork(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("a.html", []byte("<p>x"))
	cases := []struct {
		args []string
		says string
	}{
		{[]string{"show", "--title", "x", "a.html"}, "show is now post"},
		{[]string{"responses"}, "responses is now inbox"},
		{[]string{"threads"}, "threads is now artifacts"},
		{[]string{"done", "--thread", "latest"}, "--thread is now --artifact"},
		{[]string{"inbox", "--peek"}, "--peek is now --no-ack"},
		{[]string{"ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "--text", "Ship it?"}, "--text is now the question as the first argument"},
	}
	var post string
	for _, c := range cases {
		w.stderr.Reset()
		out := w.mustRun(c.args...)
		if !strings.Contains(w.stderr.String(), c.says) {
			t.Errorf("%v: stderr %q, want %q", c.args, w.stderr.String(), c.says)
		}
		if c.args[0] == "show" {
			post = out["post"].(string)
		}
	}
	w.stderr.Reset()
	w.mustRun("ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "Keep it?", "--post", post)
	if !strings.Contains(w.stderr.String(), "--post is now --about") {
		t.Errorf("--post: stderr %q", w.stderr.String())
	}
	w.stderr.Reset()
	w.writeFile("t.json", []byte(`{"name":"old-name","use_for":"x","guide":"x","slots":[{"name":"summary","block":"text","required":true}],"example":{"summary":"x"}}`))
	w.mustRun("make-template", "t.json")
	if !strings.Contains(w.stderr.String(), "make-template is now add-template") {
		t.Errorf("make-template: stderr %q", w.stderr.String())
	}
	help, _ := w.run("help")
	for _, old := range []string{"cadenza show", "cadenza responses", "cadenza make-template", "--post"} {
		if strings.Contains(help, old) {
			t.Errorf("help still lists %q", old)
		}
	}
}

func TestReplyAndCommentFlow(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("a.html", []byte("<p>x"))
	show := w.mustRun("post", "--title", "x", "a.html")
	rep, err := w.Library.AddReply(context.Background(), w.owner, library.ReplyInput{PostID: show["post"].(string), Kind: spec.ReplyComment,
		Text: "move left", Spot: &library.Spot{X: 0.1, Y: 0.2}})
	if err != nil {
		t.Fatal(err)
	}
	resp := w.mustRun("inbox")
	if !strings.HasPrefix(resp["next_step"].(string), "Read each item") {
		t.Fatalf("next step %v", resp["next_step"])
	}
	w.mustRun("reply", rep.ReplyID, "fixed", "in", "round", "2")
	v, _ := w.Library.ThreadView(context.Background(), w.owner, show["thread"].(string))
	if v.Replies[0].AgentReply != "fixed in round 2" {
		t.Fatalf("agent reply %+v", v.Replies[0])
	}
}

func TestWaitExitCodes(t *testing.T) {
	w := newWorld(t)
	w.login()
	q1 := w.mustRun("ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "First?", "--title", "T")["question"].(string)
	q2 := w.mustRun("ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "Second?", "--replaces", q1)["question"].(string)
	if out, code := w.run("wait", q1); code != spec.ExitReplaced || !strings.Contains(out, q2) {
		t.Fatalf("replaced: %d %s", code, out)
	}
	if err := w.Library.Dismiss(context.Background(), w.owner, q2); err != nil {
		t.Fatal(err)
	}
	if _, code := w.run("wait", q2, "--timeout", "1m"); code != spec.ExitDismissed {
		t.Fatalf("dismissed: %d", code)
	}
	w.writeFile("a.html", []byte("<p>x"))
	first := w.mustRun("post", "--title", "Review", "--review", "a.html")
	thread, q3 := first["thread"].(string), first["question"].(string)
	second := w.mustRun("post", "--title", "Round 2", "--thread", thread, "a.html")
	if out, code := w.run("wait", q3, "--timeout", "1m"); code != spec.ExitReplaced || !strings.Contains(out, second["post"].(string)) {
		t.Fatalf("superseded review: %d %s", code, out)
	}
	if _, code := w.run("wait"); code != spec.ExitError {
		t.Fatal("wait without id")
	}
	if _, code := w.run("wait", q2, "--timeout", "soon"); code != spec.ExitError {
		t.Fatal("bad timeout")
	}
}

func TestSessionKeysAreRenewedAutomatically(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.mustRun("artifacts")
	files, _ := os.ReadDir(filepath.Join(w.dir, "config", "sessions"))
	if len(files) != 1 {
		t.Fatalf("session key files: %d", len(files))
	}
	name := filepath.Join(w.dir, "config", "sessions", files[0].Name())
	key, _ := os.ReadFile(name)
	p, _ := w.Access.Authenticate(context.Background(), strings.TrimSpace(string(key)))
	w.Clock.Advance(accessdomain.SessionKeyIdleTTL)
	w.mustRun("artifacts") // renews the expired key, same session
	renewed, _ := os.ReadFile(name)
	again, err := w.Access.Authenticate(context.Background(), strings.TrimSpace(string(renewed)))
	if err != nil || again.SessionID != p.SessionID || string(renewed) == string(key) {
		t.Fatalf("an expired key is renewed for the same session: %+v %v", again, err)
	}
	// Another agent session gets its own key.
	w.env["CLAUDE_CODE_SESSION_ID"] = "sess-2"
	w.mustRun("artifacts")
	files, _ = os.ReadDir(filepath.Join(w.dir, "config", "sessions"))
	if len(files) != 2 {
		t.Fatalf("want one key per agent session, got %d", len(files))
	}
}

// A session the person revoked stays revoked: its next commands fail and say
// why, and the computer's pairing does not get it a new key. Other sessions
// on the computer carry on.
func TestRevokedSessionFailsAndSaysSo(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.mustRun("artifacts")
	files, _ := os.ReadDir(filepath.Join(w.dir, "config", "sessions"))
	key, _ := os.ReadFile(filepath.Join(w.dir, "config", "sessions", files[0].Name()))
	p, _ := w.Access.Authenticate(context.Background(), strings.TrimSpace(string(key)))
	if err := w.Access.RevokeSession(context.Background(), w.owner, p.SessionID); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"artifacts", "inbox", "list"} {
		w.stderr.Reset()
		out, code := w.run(cmd)
		said := out + w.stderr.String()
		if code != spec.ExitError || !strings.Contains(said, "revoked") ||
			!strings.Contains(said, "start a new agent session") || strings.Contains(said, "cadenza login") {
			t.Fatalf("%s after a revoke: exit %d\n%s", cmd, code, said)
		}
	}
	if list, _ := w.Access.Sessions(context.Background(), w.owner); len(list.Sessions) != 0 {
		t.Fatalf("the revoked session came back: %+v", list.Sessions)
	}
	w.env["CLAUDE_CODE_SESSION_ID"] = "sess-2"
	w.mustRun("artifacts")
}

func TestNoSessionIDExplainsFix(t *testing.T) {
	w := newWorld(t)
	w.login()
	delete(w.env, "CLAUDE_CODE_SESSION_ID")
	if _, code := w.run("artifacts"); code != spec.ExitError || !strings.Contains(w.stderr.String(), "--session") {
		t.Fatal("missing session must explain --session")
	}
	w.mustRun("artifacts", "--session", "hermes-123", "--agent-name", "hermes")
	w.env["CADENZA_SESSION"] = "env-session"
	w.mustRun("artifacts")
}

func TestServerDownExitsFive(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.srv.Close()
	if _, code := w.run("ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "x?"); code != spec.ExitUnreachable {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(w.stderr.String(), "unreachable") {
		t.Fatal("must say unreachable")
	}
}

func TestHelpAndVersion(t *testing.T) {
	w := newWorld(t)
	out, code := w.run("help")
	if code != 0 || !strings.Contains(out, "cadenza post") || !strings.Contains(out, "cadenza wait") {
		t.Fatalf("help: %s", out)
	}
	if _, code := w.run("frobnicate"); code != spec.ExitError {
		t.Fatal("unknown command")
	}
	if v := w.mustRun("version"); v["cadenza"] != "0.1.0" {
		t.Fatal("version")
	}
}

// `mcp --remote` prints the server's /api/mcp address and a working session key
// for clients that can't run commands.
func TestMCPRemotePrintsTheKey(t *testing.T) {
	w := newWorld(t)
	w.login()
	m := w.mustRun("mcp", "--remote")
	headers, _ := m["headers"].(map[string]any)
	auth, _ := headers["Authorization"].(string)
	if m["url"] != w.srv.URL+"/api/mcp" || !strings.HasPrefix(auth, "Bearer ") {
		t.Fatalf("mcp --remote: %v", m)
	}
	if p, err := w.Access.Authenticate(context.Background(), strings.TrimPrefix(auth, "Bearer ")); err != nil || p.SessionID == "" {
		t.Fatalf("the printed key: %+v %v", p, err)
	}
	// Like every --json answer it is one line, for a program that reads lines.
	if out, _ := w.run("mcp", "--remote", "--json"); strings.Count(out, "\n") != 1 || !strings.HasSuffix(out, "}\n") {
		t.Fatalf("mcp --remote --json is not one line: %q", out)
	}
}
