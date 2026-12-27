package mcptools

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

type fakeBackend struct {
	calls       []string
	waited      time.Duration
	ask         spec.AskInput
	show        ShowArgs
	open        OpenArgs
	share       ShareArgs
	replyText   string
	doneSummary string
	withdrawn   []string
	// out, when set, is what wait, inbox and files return.
	out any
}

func (f *fakeBackend) Withdraw(_ context.Context, ids []string) (any, error) {
	f.rec("withdraw")
	f.withdrawn = ids
	return spec.WithdrawOutput{Withdrawn: ids}, nil
}

func (f *fakeBackend) rec(name string) { f.calls = append(f.calls, name) }

func (f *fakeBackend) Show(_ context.Context, in ShowArgs) (any, error) {
	f.rec("post")
	f.show = in
	return spec.ShowOutput{ThreadID: "t_1", PostID: "p_1"}, nil
}
func (f *fakeBackend) Ask(_ context.Context, in spec.AskInput) (any, error) {
	f.rec("ask")
	f.ask = in
	return spec.AskOutput{QuestionID: "q_1"}, nil
}
func (f *fakeBackend) Wait(ctx context.Context, id string, d time.Duration, ready Ready) (any, error) {
	f.rec("wait")
	f.waited = d
	if f.out != nil {
		ready(ctx, f.out)
		f.rec("picked up")
		return f.out, nil
	}
	return spec.WaitOutput{QuestionID: id, Status: "open"}, nil
}
func (f *fakeBackend) Responses(ctx context.Context, ready Ready) (any, error) {
	f.rec("inbox")
	if f.out != nil {
		ready(ctx, f.out)
		f.rec("picked up")
		return f.out, nil
	}
	return spec.ResponsesOutput{NextStep: "Reply with `cadenza reply <id> <text>`."}, nil
}
func (f *fakeBackend) Reply(_ context.Context, _ string, text string) (any, error) {
	f.rec("reply")
	f.replyText = text
	return nil, errors.New("reply r_9 not found")
}
func (f *fakeBackend) Files(_ context.Context, id string) (any, error) {
	f.rec("files " + id)
	return f.out, nil
}
func (f *fakeBackend) Picture(_ context.Context, r spec.ResponseFile) ([]byte, string, error) {
	f.rec("picture " + r.Name)
	if r.Name == "broken.webp" {
		return nil, "", errors.New("no picture")
	}
	return []byte(r.Name), "image/jpeg", nil
}
func (f *fakeBackend) Done(_ context.Context, _ string, summary string) (any, error) {
	f.rec("done")
	f.doneSummary = summary
	return map[string]bool{"ok": true}, nil
}
func (f *fakeBackend) Archive(_ context.Context, id string) (any, error) {
	f.rec("archive " + id)
	return map[string]bool{"ok": true}, nil
}
func (f *fakeBackend) Comment(_ context.Context, id string, in spec.SharedCommentInput) (any, error) {
	f.rec("comment " + id + " " + in.Text)
	return spec.SharedCommentOutput{}, nil
}
func (f *fakeBackend) SaveNote(_ context.Context, id string, in spec.SharedNoteInput) (any, error) {
	f.rec("note-save " + id + " " + *in.Body)
	return spec.NoteSaved{}, nil
}
func (f *fakeBackend) Threads(context.Context) (any, error) {
	f.rec("threads")
	return spec.ThreadList{}, nil
}
func (f *fakeBackend) Hosts(context.Context) (any, error) {
	f.rec("hosts")
	return spec.AgentHostList{}, nil
}
func (f *fakeBackend) Share(_ context.Context, in ShareArgs) (any, error) {
	f.rec("share " + in.Artifact + " " + in.To)
	f.share = in
	return spec.AgentShareOutput{Status: spec.ShareWaiting}, nil
}
func (f *fakeBackend) List(context.Context) (any, error) {
	f.rec("list")
	return spec.ArtifactList{}, nil
}
func (f *fakeBackend) Open(_ context.Context, in OpenArgs) (any, error) {
	f.rec("open")
	f.open = in
	return Opened{Status: spec.OpenWaiting, RequestID: "ar_1"}, nil
}
func (f *fakeBackend) Templates(context.Context, string) (any, error) {
	f.rec("templates")
	return spec.TemplateList{}, nil
}
func (f *fakeBackend) MakeTemplate(context.Context, json.RawMessage) (any, error) {
	f.rec("add-template")
	return spec.MakeTemplateOutput{}, nil
}
func (f *fakeBackend) Upload(context.Context, []media.FileRef) (any, error) {
	f.rec("upload")
	return spec.UploadResponse{}, nil
}

func connect(t *testing.T, remote bool) (*mcp.ClientSession, *fakeBackend) {
	t.Helper()
	b := &fakeBackend{}
	s := NewServer("test")
	Register(s, b, remote)
	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := s.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs, b
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return res
}

func text(r *mcp.CallToolResult) string { return r.Content[0].(*mcp.TextContent).Text }

// A local server has no upload tool, so nothing may send an agent to it.
func TestLocalToolsNeverNameTheUploadTool(t *testing.T) {
	cs, _ := connect(t, false)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	schemas, err := json.Marshal(res.Tools)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(schemas), "upload tool") {
		t.Error("a tool points to the upload tool, which a local server doesn't have")
	}
}

func TestToolsListMatchesSpec(t *testing.T) {
	for _, remote := range []bool{false, true} {
		cs, _ := connect(t, remote)
		res, err := cs.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		names := map[string]string{}
		for _, tool := range res.Tools {
			names[tool.Name] = tool.Description
			if len(tool.Description) > 1500 {
				t.Errorf("%s description is %d bytes; Claude Code cuts at about 2 KB", tool.Name, len(tool.Description))
			}
		}
		// Every agent endpoint is reachable as a tool (template is folded into templates,
		// responses-ack into responses, the artifact calls into list and open).
		covered := map[string]bool{"template": true, "responses-ack": true}
		for _, endpoints := range Calls {
			for _, e := range endpoints {
				covered[e] = true
			}
		}
		for _, e := range spec.Endpoints {
			if !e.Agent || covered[e.Name] {
				continue
			}
			if _, ok := names[e.Name]; !ok {
				t.Errorf("remote=%v: no tool for agent endpoint %s", remote, e.Name)
			}
		}
		if _, ok := names["upload"]; ok != remote {
			t.Errorf("upload tool present=%v, want %v", ok, remote)
		}
		want := ToolNames(remote)
		if len(names) != len(want) {
			t.Errorf("remote=%v: %d tools, ToolNames lists %d", remote, len(names), len(want))
		}
		for _, n := range want {
			if _, ok := names[n]; !ok {
				t.Errorf("remote=%v: ToolNames lists %s, which Register does not add", remote, n)
			}
		}
	}
}

func TestToolCalls(t *testing.T) {
	cs, b := connect(t, true)
	if r := call(t, cs, "post", map[string]any{"title": "x", "template": "ui-change", "data": map[string]any{"summary": "s"}}); r.IsError || !strings.Contains(text(r), `"thread":"t_1"`) {
		t.Fatalf("post: %+v", text(r))
	}
	call(t, cs, "ask", map[string]any{"text": "Keep?", "choices": []string{"yes", "no"}})
	if !strings.HasPrefix(b.ask.RetryID, "auto-") {
		t.Fatalf("ask must get an automatic retry id, got %q", b.ask.RetryID)
	}
	first := b.ask.RetryID
	call(t, cs, "ask", map[string]any{"text": "Keep?", "choices": []string{"yes", "no"}})
	if b.ask.RetryID != first {
		t.Fatal("identical asks must share a retry id")
	}
	call(t, cs, "wait", map[string]any{"question_id": "q_1", "seconds": 600})
	if b.waited != MaxWait {
		t.Fatalf("wait must be capped at %v, got %v", MaxWait, b.waited)
	}
	call(t, cs, "wait", map[string]any{"question_id": "q_1", "seconds": 5})
	if b.waited != 5*time.Second {
		t.Fatal("short waits are kept")
	}
	if r := call(t, cs, "reply", map[string]any{"reply_id": "r_9", "text": "x"}); !r.IsError || text(r) != "reply r_9 not found" {
		t.Fatalf("errors must come back as tool errors: %+v", r)
	}
	call(t, cs, "upload", map[string]any{"files": []any{}})
	for _, name := range []string{"inbox", "artifacts", "templates", "done"} {
		if r := call(t, cs, name, map[string]any{}); r.IsError {
			t.Fatalf("%s: %s", name, text(r))
		}
	}
	call(t, cs, "add-template", map[string]any{"definition": map[string]any{"name": "x"}})
	if len(b.calls) != 12 {
		t.Fatalf("calls %v", b.calls)
	}
}

// What the tools say names tools and arguments an agent has.
func TestToolsNameNoCommandsOfTheCLI(t *testing.T) {
	cs, b := connect(t, false)
	if out := text(call(t, cs, "inbox", map[string]any{})); !strings.Contains(out, "Reply with the reply tool.") {
		t.Errorf("inbox: %s", out)
	}
	if r := call(t, cs, "wait", map[string]any{"question_id": " "}); !r.IsError || !strings.Contains(text(r), "question_id is required") || slices.Contains(b.calls, "wait") {
		t.Errorf("wait without an id: %s, calls %v", text(r), b.calls)
	}
	request := "ar_" + strings.Repeat("a", 26)
	if r := call(t, cs, "wait", map[string]any{"question_id": request}); !r.IsError || !strings.Contains(text(r), "call open with the same artifact again, "+WaitWithSeconds) || slices.Contains(b.calls, "wait") {
		t.Errorf("wait for a request to open: %s, calls %v", text(r), b.calls)
	}
	list, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range list.Tools {
		if tool.Name == "post" && (strings.Contains(tool.Description, "retry_id") || !strings.Contains(tool.Description, "the same call twice posts once")) {
			t.Errorf("post names an argument it doesn't have: %s", tool.Description)
		}
		if tool.Name == "post" && !strings.Contains(tool.Description, "named with thread_id") {
			t.Errorf("post must name the argument for a new version: %s", tool.Description)
		}
	}
}

func redactedOK(s, secret string) bool {
	return !strings.Contains(s, secret) && strings.Contains(s, "[redacted api-key]")
}

// MCP ask redacts secret-looking text in every free-text field it sends.
func TestAskRedactsSecrets(t *testing.T) {
	cs, b := connect(t, false)
	secret := "sk-ant-" + "api03-" + strings.Repeat("x", 30)
	call(t, cs, "ask", map[string]any{"text": "use key " + secret, "title": "title " + secret,
		"notify_title": "notify " + secret, "choices": []string{"choice " + secret}})
	for _, field := range []string{b.ask.Text, b.ask.Title, b.ask.Notify} {
		if !redactedOK(field, secret) {
			t.Fatalf("ask field must be redacted, got %q", field)
		}
	}
	if len(b.ask.Choices) != 1 || !redactedOK(b.ask.Choices[0], secret) {
		t.Fatalf("choice must be redacted, got %q", b.ask.Choices)
	}
	in := AskArgs{Text: "token " + secret, Title: secret, NotifyTitle: secret, Choices: []string{secret}}.Input()
	if !redactedOK(in.Text+in.Title+in.Notify+strings.Join(in.Choices, " "), secret) {
		t.Fatalf("AskArgs.Input must redact every field: %+v", in)
	}
}

// Every other MCP tool redacts secret-looking text it forwards.
func TestOtherMCPToolsRedactSecrets(t *testing.T) {
	cs, b := connect(t, false)
	secret := "sk-ant-" + "api03-" + strings.Repeat("x", 30)
	call(t, cs, "post", map[string]any{"title": "title " + secret, "summary": "summary " + secret, "notify_title": "notify " + secret,
		"template": "progress", "data": map[string]any{"summary": "s"}})
	for _, field := range []string{b.show.Title, b.show.Summary, b.show.NotifyTitle} {
		if !redactedOK(field, secret) {
			t.Fatalf("post field must be redacted, got %q", field)
		}
	}
	call(t, cs, "reply", map[string]any{"reply_id": "r_9", "text": "fixed " + secret})
	if !redactedOK(b.replyText, secret) {
		t.Fatalf("reply text must be redacted, got %q", b.replyText)
	}
	call(t, cs, "done", map[string]any{"summary": "done " + secret})
	if !redactedOK(b.doneSummary, secret) {
		t.Fatalf("done summary must be redacted, got %q", b.doneSummary)
	}
	call(t, cs, "open", map[string]any{"artifact": "t_1", "reason": "need " + secret})
	if !redactedOK(b.open.Reason, secret) {
		t.Fatalf("open reason must be redacted, got %q", b.open.Reason)
	}
	call(t, cs, "share", map[string]any{"artifact": "t_1", "to": "Mutex", "reason": "for " + secret})
	if got := b.share.Input().Reason; !redactedOK(got, secret) {
		t.Fatalf("share reason must be redacted, got %q", got)
	}
}

func TestListOpenAndReviewTools(t *testing.T) {
	cs, b := connect(t, false)
	if r := call(t, cs, "list", map[string]any{}); r.IsError {
		t.Fatalf("list: %s", text(r))
	}
	r := call(t, cs, "open", map[string]any{"artifact": "Copy rules", "reason": "need them", "seconds": 600})
	if r.IsError || !strings.Contains(text(r), `"status":"waiting"`) || !strings.Contains(text(r), `"request":"ar_1"`) {
		t.Fatalf("open: %s", text(r))
	}
	if b.open.Artifact != "Copy rules" || b.open.Reason != "need them" || b.open.Wait() != MaxWait {
		t.Fatalf("open args %+v (wait %v): the wait is capped like wait's", b.open, b.open.Wait())
	}
	if (OpenArgs{Seconds: -3}).Wait() != 0 || (OpenArgs{Seconds: 5}).Wait() != 5*time.Second {
		t.Fatal("open waits what it is asked, from 0 to MaxWait")
	}
	call(t, cs, "ask", map[string]any{"text": "Ship it?", "review": true})
	if !b.ask.Review {
		t.Fatal("ask must pass review on")
	}
	plain := AskArgs{Text: "Ship it?"}
	if RetryID(plain) == RetryID(AskArgs{Text: "Ship it?", Review: true}) {
		t.Fatal("a review and a plain question are different calls")
	}
}

func TestResultAndRetryID(t *testing.T) {
	if r := Result(map[string]int{"a": 1}, nil); r.IsError || text(r) != `{"a":1}` {
		t.Fatal("Result value")
	}
	if r := Result(nil, errors.New("boom")); !r.IsError || text(r) != "boom" {
		t.Fatal("Result error")
	}
	if r := Result(make(chan int), nil); !r.IsError {
		t.Fatal("unmarshalable value must be an error")
	}
	first, again, other := RetryID("a"), RetryID("a"), RetryID("b")
	if first != again || first == other {
		t.Fatal("RetryID must be deterministic and distinct")
	}
}

// Bad arguments come back naming the tool's arguments, never the CLI's
// flags or the schema validator's wording.
func TestReadableArgumentErrors(t *testing.T) {
	cs, _ := connect(t, true)
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"post", map[string]any{"summary": "x"}, "missing argument title"},
		{"post", map[string]any{"title": " "}, "title is required"},
		{"post", map[string]any{"title": "x", "data": map[string]any{"a": 1}}, "data needs a template"},
		{"post", map[string]any{"title": "x", "template": "note", "data": map[string]any{"$pages": []any{}}}, `"$pages" can't be used with a template`},
		{"post", map[string]any{"title": "x"}, "nothing to post"},
		{"open", map[string]any{"id": "t_1"}, `unknown argument id`},
		{"open", map[string]any{}, "missing argument artifact"},
		{"open", map[string]any{"artifact": " "}, "artifact is required"},
	} {
		r := call(t, cs, c.tool, c.args)
		if !r.IsError || !strings.Contains(text(r), c.want) || strings.Contains(text(r), "--") || strings.Contains(text(r), "validating") {
			t.Errorf("%s %v: %s", c.tool, c.args, text(r))
		}
	}
}

// Questions go with the post through the tool, with secrets hidden like the
// CLI hides them; ask carries the place, the recommendation and the proposal.
func TestPostAndAskCarryQuestions(t *testing.T) {
	cs, b := connect(t, false)
	res := call(t, cs, "post", map[string]any{"title": "Plan", "template": "note", "data": map[string]any{"body": "x"},
		"questions": []map[string]any{{"key": "d1", "text": "Keep the key sk-ant-REDACTME000000000000000000000000?", "choices": []string{"Yes", "No"},
			"recommend": "Yes", "reason": "It is in use", "at": "body"}}})
	if res.IsError {
		t.Fatal(text(res))
	}
	if len(b.show.Questions) != 1 {
		t.Fatalf("questions = %+v", b.show.Questions)
	}
	q := b.show.Questions[0]
	if q.Key != "d1" || q.Recommend != "Yes" || q.Reason != "It is in use" || q.At != "body" || len(q.Choices) != 2 {
		t.Errorf("question = %+v", q)
	}
	if strings.Contains(q.Text, "REDACTME") {
		t.Errorf("secret left in the question: %q", q.Text)
	}
	res = call(t, cs, "ask", map[string]any{"text": "Rename it?", "post_id": "p_1", "at": "body", "recommend": "A", "reason": "shorter",
		"proposal": "Call it **A**", "key": "k"})
	if res.IsError {
		t.Fatal(text(res))
	}
	if a := b.ask; a.At != "body" || a.Recommend != "A" || a.Reason != "shorter" || a.Proposal != "Call it **A**" || a.Key != "k" {
		t.Errorf("ask = %+v", a)
	}
}

// Two asks that differ only in the proposal are two questions.
func TestAskRetryIDCoversTheNewFields(t *testing.T) {
	a := AskArgs{Text: "OK?", PostID: "p_1", Proposal: "one"}
	b := a
	b.Proposal = "two"
	if a.Input().RetryID == b.Input().RetryID {
		t.Error("the retry id ignores the proposal")
	}
}

func TestWithdrawTool(t *testing.T) {
	cs, b := connect(t, false)
	res := call(t, cs, "withdraw", map[string]any{"ids": []string{"q_1", "p_2"}})
	if res.IsError {
		t.Fatal(text(res))
	}
	if !reflect.DeepEqual(b.withdrawn, []string{"q_1", "p_2"}) || !strings.Contains(text(res), `"withdrawn":["q_1","p_2"]`) {
		t.Errorf("withdrawn = %v, result %s", b.withdrawn, text(res))
	}
}

// Questions written into the data, as a data file has them, are sent as
// questions and leave the content.
func TestPostTakesQuestionsOutOfTheData(t *testing.T) {
	cs, b := connect(t, false)
	res := call(t, cs, "post", map[string]any{"title": "Plan", "template": "note",
		"data": map[string]any{"body": "x", "$questions": []map[string]any{{"text": "Ship it?", "at": "body"}}}})
	if res.IsError {
		t.Fatal(text(res))
	}
	if len(b.show.Questions) != 1 || b.show.Questions[0].At != "body" || b.show.Data["$questions"] != nil {
		t.Fatalf("questions %+v, data %v", b.show.Questions, b.show.Data)
	}
	res = call(t, cs, "post", map[string]any{"title": "Plan", "template": "note", "questions": []map[string]any{{"text": "One?"}},
		"data": map[string]any{"body": "x", "$questions": []map[string]any{{"text": "Two?"}}}})
	if !res.IsError || !strings.Contains(text(res), "not both") {
		t.Fatalf("questions given twice: %s", text(res))
	}
}

func (f *fakeBackend) People(_ context.Context, id string) (any, error) {
	f.rec("people " + id)
	return spec.ArtifactPeople{}, nil
}

func (f *fakeBackend) Trace(_ context.Context, id string, _ int64) (any, error) {
	f.rec("trace " + id)
	return spec.Trace{}, nil
}

func (f *fakeBackend) Draw(_ context.Context, id string, in spec.DrawInput) (any, error) {
	return in, nil
}
func TestDrawingTool(t *testing.T) {
	for _, n := range ToolNames(true) {
		if n == "draw" {
			return
		}
	}
	t.Fatal("draw tool not registered")
}
