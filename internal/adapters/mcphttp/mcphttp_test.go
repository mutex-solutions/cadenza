package mcphttp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/template"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type bearer struct {
	token string
	base  http.RoundTripper
}

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return b.base.RoundTrip(r)
}

func setup(t *testing.T) (*testkit.Env, *httptest.Server, string) { return setupWith(t, nil) }

// setupWith is setup with holdOpen counting the waits.
func setupWith(t *testing.T, holdOpen func(kernel.OwnerID) (func(), error)) (*testkit.Env, *httptest.Server, string) {
	return setupDeps(t, func(_ *testkit.Env, d *mcphttp.Deps) { d.HoldOpen = holdOpen })
}

func setupDeps(t *testing.T, change func(*testkit.Env, *mcphttp.Deps)) (*testkit.Env, *httptest.Server, string) {
	e := testkit.New(t)
	e.Owner(t)
	mk := e.Machine(t, "cloud-1")
	sk, _ := e.Session(t, mk, "cloud-session")
	d := mcphttp.Deps{Sharing: e.Sharing, Access: e.Access, Library: e.Library, Files: e.Files, Catalog: e.Catalog, Bus: e.Bus, Version: "test"}
	change(e, &d)
	srv := httptest.NewServer(mcphttp.New(d))
	t.Cleanup(srv.Close)
	return e, srv, sk
}

func connect(t *testing.T, url, token string) *mcp.ClientSession {
	t.Helper()
	tr := &mcp.StreamableClientTransport{Endpoint: url, HTTPClient: &http.Client{Transport: bearer{token, http.DefaultTransport}}}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "cloud-agent", Version: "1"}, nil).Connect(context.Background(), tr, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return res.Content[0].(*mcp.TextContent).Text, res.IsError
}

func TestRequiresSessionKey(t *testing.T) {
	e, srv, _ := setup(t)
	res, _ := http.Post(srv.URL, "application/json", strings.NewReader("{}"))
	if res.StatusCode != 401 {
		t.Fatalf("no token: %d", res.StatusCode)
	}
	_, ownerTok := e.Owner(t)
	req, _ := http.NewRequest("POST", srv.URL, strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+ownerTok)
	res, _ = http.DefaultClient.Do(req)
	if res.StatusCode != 401 {
		t.Fatal("owner tokens are not agent sessions")
	}
}

func TestCloudAgentFlow(t *testing.T) {
	e, srv, sk := setup(t)
	cs := connect(t, srv.URL, sk)
	ref := media.FileRef{SHA256: strings.Repeat("d", 64), Size: 4, Type: media.TypeHTML, Name: "report.html"}
	out, isErr := call(t, cs, "upload", map[string]any{"files": []media.FileRef{ref}})
	if isErr || !strings.Contains(out, "blobs.test/put") {
		t.Fatalf("upload: %s", out)
	}
	e.Blobs.Put(ref.SHA256, []byte("<p>x"))
	if out, isErr = call(t, cs, "post", map[string]any{"title": "Report", "files": []string{"./a.html"}}); !isErr || !strings.Contains(out, "file_refs") {
		t.Fatalf("local paths must be refused with a fix: %s", out)
	}
	out, isErr = call(t, cs, "post", map[string]any{"title": "Report", "file_refs": []media.FileRef{ref}})
	if isErr || !strings.Contains(out, `"thread":"t_`) {
		t.Fatalf("post: %s", out)
	}
	again, _ := call(t, cs, "post", map[string]any{"title": "Report", "file_refs": []media.FileRef{ref}})
	if again != out {
		t.Fatal("an identical show must not duplicate")
	}
	out, _ = call(t, cs, "ask", map[string]any{"why": "test reason", "if_yes": "go on", "if_no": "stop", "text": "Ship it?", "choices": []string{"yes", "no"}})
	if !strings.Contains(out, `"question":"q_`) {
		t.Fatalf("ask: %s", out)
	}
	qid := regexp.MustCompile(`q_[a-z2-7]+`).FindString(out)
	start := time.Now()
	out, _ = call(t, cs, "wait", map[string]any{"question_id": qid, "seconds": 1})
	if !strings.Contains(out, `"status":"open"`) || time.Since(start) < 900*time.Millisecond {
		t.Fatalf("wait: %s after %v", out, time.Since(start))
	}
	owner, _ := e.Owner(t)
	if _, err := e.Library.Answer(context.Background(), owner, qid, library.AnswerInput{Choice: "yes"}); err != nil {
		t.Fatal(err)
	}
	out, _ = call(t, cs, "wait", map[string]any{"question_id": qid})
	if !strings.Contains(out, `"status":"answered"`) {
		t.Fatalf("answered wait: %s", out)
	}
	out, _ = call(t, cs, "inbox", map[string]any{})
	if strings.Contains(out, `"kind":"answer"`) {
		t.Fatalf("the answer wait returned must not come back in responses: %s", out)
	}
	owner2, _ := e.Owner(t)
	threads, _ := e.Library.Inbox(context.Background(), owner2, false)
	// A standalone ask is its own decision artifact: find the one answered.
	var v library.ThreadView
	for _, th := range threads.Threads {
		if tv, _ := e.Library.ThreadView(context.Background(), owner2, th.ID); len(tv.Replies) > 0 {
			v = tv
		}
	}
	if len(v.Replies) == 0 || !v.Replies[0].Delivered {
		t.Fatal("the answer must show as delivered after wait returned it")
	}
	if out, isErr = call(t, cs, "done", map[string]any{}); isErr || !strings.Contains(out, `"thread":"t_`) || !strings.Contains(out, `"title":"`) {
		t.Fatalf("done: %s", out)
	}
	if out, isErr = call(t, cs, "templates", map[string]any{"name": "ui-change"}); isErr || strings.Count(out, `"guide":`) != 1 || strings.Count(out, `"example":`) != 1 {
		t.Fatalf("templates: %s", out)
	}
	// The start page for web pages comes over MCP too.
	if out, isErr = call(t, cs, "templates", map[string]any{"name": "web-page"}); isErr || !strings.Contains(out, "var(--cz-bg,") {
		t.Fatalf("templates web-page: %s", out)
	}
	if out, isErr = call(t, cs, "artifacts", map[string]any{}); isErr || !strings.Contains(out, "Report") {
		t.Fatalf("threads: %s", out)
	}
	if out, isErr = call(t, cs, "add-template", map[string]any{"definition": map[string]any{"name": "x"}}); !isErr {
		t.Fatalf("bad template accepted: %s", out)
	}
	if out, isErr = call(t, cs, "reply", map[string]any{"reply_id": "r_nope", "text": "x"}); !isErr {
		t.Fatalf("unknown reply: %s", out)
	}
}

// The cloud MCP backend redacts secret-looking text in post and ask fields
// just as the CLI does.
func TestCloudAgentRedactsText(t *testing.T) {
	e, srv, sk := setup(t)
	cs := connect(t, srv.URL, sk)
	secret := "sk-ant-" + "api03-" + strings.Repeat("x", 30)
	out, isErr := call(t, cs, "post", map[string]any{"title": "Title " + secret, "summary": "Sum " + secret,
		"template": "progress", "data": map[string]any{"summary": "slot " + secret}})
	if isErr {
		t.Fatalf("post: %s", out)
	}
	out, isErr = call(t, cs, "ask", map[string]any{"why": "test reason", "if_yes": "go on", "if_no": "stop", "text": "Ask " + secret, "choices": []string{"choice " + secret},
		"title": "Ask title " + secret, "notify_title": "notify " + secret})
	if isErr || !strings.Contains(out, `"question":"q_`) {
		t.Fatalf("ask: %s", out)
	}
	owner, _ := e.Owner(t)
	threads, err := e.Library.Inbox(context.Background(), owner, false)
	if err != nil || len(threads.Threads) == 0 {
		t.Fatalf("threads: %+v %v", threads, err)
	}
	v, err := e.Library.ThreadView(context.Background(), owner, threads.Threads[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	text := v.Thread.Title + v.Posts[0].Title + v.Posts[0].Summary + string(v.Posts[0].Attachments[0].Data)
	if len(v.Questions) > 0 {
		text += strings.Join(v.Questions[0].Choices, " ")
	}
	if strings.Contains(text, secret) || !strings.Contains(text, "[redacted api-key]") {
		t.Fatalf("cloud MCP stored a secret: %q", text)
	}
}

func TestCloudAgentAskRetryUntilPickup(t *testing.T) {
	e, srv, sk := setup(t)
	cs := connect(t, srv.URL, sk)
	qid := regexp.MustCompile(`q_[a-z2-7]+`)
	args := map[string]any{"why": "test reason", "if_yes": "go on", "if_no": "stop", "text": "Ship it?"}
	out, _ := call(t, cs, "ask", args)
	first := qid.FindString(out)
	if first == "" {
		t.Fatalf("ask: %s", out)
	}
	out, _ = call(t, cs, "ask", args)
	if qid.FindString(out) != first {
		t.Fatalf("a retry while open must return the same question: %s", out)
	}
	owner, _ := e.Owner(t)
	if _, err := e.Library.Answer(context.Background(), owner, first, library.AnswerInput{Text: "yes"}); err != nil {
		t.Fatal(err)
	}
	out, _ = call(t, cs, "ask", args)
	if qid.FindString(out) != first {
		t.Fatalf("retry before pickup: %s", out)
	}
	out, _ = call(t, cs, "wait", map[string]any{"question_id": first})
	if !strings.Contains(out, "yes") {
		t.Fatalf("pickup: %s", out)
	}
	out, _ = call(t, cs, "ask", args)
	second := qid.FindString(out)
	if second == "" || second == first {
		t.Fatalf("re-asking after pickup must create a new question: %s", out)
	}
	out, _ = call(t, cs, "ask", args)
	if qid.FindString(out) != second {
		t.Fatalf("a retry of the new ask must return it: %s", out)
	}
}

// Text with a NUL character is refused before any tool runs.
func TestRefusesNUL(t *testing.T) {
	_, srv, sk := setup(t)
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ask","arguments":{"text":"a\u0000b"}}}`
	req, _ := http.NewRequest("POST", srv.URL, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+sk)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("a NUL in a question: %d", res.StatusCode)
	}
}

// A wait returns as soon as the question is answered, not at its next
// one-second check.
func TestWaitWakesOnTheAnswer(t *testing.T) {
	e, srv, sk := setup(t)
	cs := connect(t, srv.URL, sk)
	out, _ := call(t, cs, "ask", map[string]any{"why": "test reason", "if_yes": "go on", "if_no": "stop", "text": "Ship it?", "choices": []string{"yes", "no"}})
	qid := regexp.MustCompile(`q_[a-z2-7]+`).FindString(out)
	owner, _ := e.Owner(t)
	done := make(chan string, 1)
	start := time.Now()
	go func() {
		o, _ := call(t, cs, "wait", map[string]any{"question_id": qid, "seconds": 10})
		done <- o
	}()
	if _, err := e.Library.Answer(context.Background(), owner, qid, library.AnswerInput{Choice: "yes"}); err != nil {
		t.Fatal(err)
	}
	if got := <-done; !strings.Contains(got, `"status":"answered"`) || time.Since(start) > 900*time.Millisecond {
		t.Fatalf("wait: %s after %v", got, time.Since(start))
	}
}

// A wait counts with the account's open calls: refused when it has too many.
func TestWaitCountsAsAnOpenCall(t *testing.T) {
	_, srv, sk := setupWith(t, func(kernel.OwnerID) (func(), error) { return nil, kernel.RateLimited(10 * time.Second) })
	cs := connect(t, srv.URL, sk)
	out, _ := call(t, cs, "ask", map[string]any{"why": "test reason", "if_yes": "go on", "if_no": "stop", "text": "Ship it?", "choices": []string{"yes", "no"}})
	qid := regexp.MustCompile(`q_[a-z2-7]+`).FindString(out)
	if out, isErr := call(t, cs, "wait", map[string]any{"question_id": qid, "seconds": 10}); !isErr || !strings.Contains(out, "try again in 10 s") {
		t.Fatalf("a wait past the limit: %s", out)
	}
}

// Errors from the services name the MCP tools and arguments, not the CLI.
func TestErrorsNameToolsAndArguments(t *testing.T) {
	_, srv, sk := setup(t)
	cs := connect(t, srv.URL, sk)
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"ask", map[string]any{"text": "Ship it?"}, `pass "why"`},
		{"ask", map[string]any{"text": "Ship it?", "why": "it is ready"}, `pass "if_yes"`},
		{"open", map[string]any{"artifact": "t_" + strings.Repeat("a", 26)}, "call list to see what exists"},
		{"templates", map[string]any{"name": "nope"}, "call templates to list them"},
	} {
		out, isErr := call(t, cs, c.tool, c.args)
		if !isErr || !strings.Contains(out, c.want) || strings.Contains(out, "`cadenza ") || strings.Contains(out, "--") {
			t.Errorf("%s %v: %s", c.tool, c.args, out)
		}
	}
}

// A cloud agent posts pages as data with no template, with the example the
// post tool's description gives.
func TestCloudAgentPostsPages(t *testing.T) {
	e, srv, sk := setup(t)
	cs := connect(t, srv.URL, sk)
	out, isErr := call(t, cs, "post", map[string]any{"title": "Review", "data": pagesExample(t, cs)})
	if isErr || !strings.Contains(out, `"thread":"t_`) {
		t.Fatalf("post: %s", out)
	}
	owner, _ := e.Owner(t)
	list, err := e.Library.Library(context.Background(), owner, library.Query{})
	if err != nil || len(list.Items) != 1 {
		t.Fatalf("library: %+v %v", list.Items, err)
	}
	tv, err := e.Library.ThreadView(context.Background(), owner, list.Items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if att := tv.Posts[0].Attachments; len(att) != 1 || att[0].Template != template.LayoutName || !strings.Contains(string(att[0].Data), `"pages":[{"id":"start"`) {
		t.Fatalf("attachments = %+v", att)
	}
}

func TestCloudAgentPostsBrokenPages(t *testing.T) {
	_, srv, sk := setup(t)
	cs := connect(t, srv.URL, sk)
	out, isErr := call(t, cs, "post", map[string]any{"title": "Broken", "data": map[string]any{"$pages": []any{
		map[string]any{"id": "a", "title": "A", "blocks": []any{map[string]any{"block": "paragraph", "value": "x"}}}}}})
	if !isErr || !strings.Contains(out, "unknown block") {
		t.Fatalf("broken pages: %s", out)
	}
}

// pagesExample is the pages example in the post tool's description.
func pagesExample(t *testing.T, cs *mcp.ClientSession) map[string]any {
	t.Helper()
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var example map[string]any
	for _, tool := range tools.Tools {
		if i := strings.Index(tool.Description, `{"$pages"`); tool.Name == "post" && i >= 0 {
			if err := json.Unmarshal([]byte(tool.Description[i:]), &example); err != nil {
				t.Fatalf("the example in the post tool's description is not JSON: %v", err)
			}
		}
	}
	if example == nil {
		t.Fatal("the post tool's description has no pages example")
	}
	return example
}

func TestAgentArtifactTools(t *testing.T) {
	_, srv, key := setupDeps(t, func(e *testkit.Env, _ *mcphttp.Deps) {
		owner, _ := e.Public(t)
		e.Handle(t, owner, "ana")
	})
	cs := connect(t, srv.URL, key)
	out, bad := call(t, cs, "post", map[string]any{"title": "Plan", "template": "note", "data": map[string]any{"body": "Hello @mai"}})
	var post spec.ShowOutput
	if bad || json.Unmarshal([]byte(out), &post) != nil {
		t.Fatal(out)
	}
	if !strings.Contains(out, "needs_owner") {
		t.Error(out)
	}
	for _, tool := range []string{"people", "trace"} {
		t.Run(tool, func(t *testing.T) {
			out, bad := call(t, cs, tool, map[string]any{"artifact": post.ThreadID})
			if bad || !strings.Contains(out, "ana") {
				t.Error(out)
			}
		})
	}
}
