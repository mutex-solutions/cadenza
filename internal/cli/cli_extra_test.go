package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

func (w *world) runFrom(cwd string, args ...string) (string, int) {
	w.t.Helper()
	var out bytes.Buffer
	a := w.app(&out)
	a.Cwd = cwd
	code := a.Run(args)
	return out.String(), code
}

// The same question asked again after pickup is a new question, and
// waiting on it does not show the old answer at once.
func TestAskSameQuestionAfterPickupIsNew(t *testing.T) {
	w := newWorld(t)
	w.login()
	args := []string{"ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "Ship it?"}
	first := w.mustRun(args...)
	q1 := first["question"].(string)
	if again := w.mustRun(args...); again["question"] != q1 {
		t.Fatalf("a retry while open must return the same question: %v", again)
	}
	if _, err := w.Library.Answer(context.Background(), w.owner, q1, library.AnswerInput{Text: "yes"}); err != nil {
		t.Fatal(err)
	}
	again := w.mustRun(args...)
	if again["question"] != q1 || again["thread"] != first["thread"] {
		t.Fatalf("retry before pickup: %v, want %v", again, first)
	}
	if out, code := w.run("wait", q1, "--timeout", "0"); code != 0 || !strings.Contains(out, `"yes"`) {
		t.Fatalf("pickup: %d %s", code, out)
	}
	if items := w.mustRun("inbox")["items"].([]any); len(items) != 0 {
		t.Fatalf("waited answer returned as news: %v", items)
	}
	second := w.mustRun(args...)
	q2 := second["question"].(string)
	if q2 == q1 {
		t.Fatal("re-asking after pickup must create a new question")
	}
	if out, code := w.run("wait", q2, "--timeout", "0"); code != spec.ExitStillOpen ||
		!strings.Contains(out, `"status":"open"`) || strings.Contains(out, "yes") {
		t.Fatalf("the new question must still be open: exit %d %s", code, out)
	}
	if retry := w.mustRun(args...); retry["question"] != q2 {
		t.Fatalf("a retry of the re-ask must return the same question: %v", retry)
	}
}

// An explicit --retry-id remains idempotent after the question is answered.
func TestCLIExplicitRetryIDAfterAnswerReplays(t *testing.T) {
	w := newWorld(t)
	w.login()
	first := w.mustRun("ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "Ship it?", "--retry-id", "explicit-1")
	q1 := first["question"].(string)
	if _, err := w.Library.Answer(context.Background(), w.owner, q1, library.AnswerInput{Text: "yes"}); err != nil {
		t.Fatal(err)
	}
	again := w.mustRun("ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "Ship it?", "--retry-id", "explicit-1")
	if again["question"] != q1 {
		t.Fatalf("explicit retry id after answer must replay: %v", again)
	}
}

// `cadenza done <thread-id>` finishes that thread, not the latest one, and an
// unknown id is an error.
func TestDoneHonoursPositionalThreadAndRejectsUnknown(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("a.html", []byte("<p>one"))
	w.writeFile("b.html", []byte("<p>two"))
	one := w.mustRun("post", "--title", "One", "a.html")["thread"].(string)
	two := w.mustRun("post", "--title", "Two", "--new", "b.html")["thread"].(string)
	w.mustRun("done", one)
	v1, _ := w.Library.ThreadView(context.Background(), w.owner, one)
	v2, _ := w.Library.ThreadView(context.Background(), w.owner, two)
	if v1.Thread.Status != spec.ThreadReady || v2.Thread.Status != spec.ThreadActive {
		t.Fatalf("done positional finished the wrong thread: one %s, two %s", v1.Thread.Status, v2.Thread.Status)
	}
	w.stderr.Reset()
	if _, code := w.run("done", "t_does_not_exist"); code != spec.ExitNotFound || !strings.Contains(w.stderr.String(), "not found") {
		t.Fatalf("unknown thread id must fail: exit %d %s", code, w.stderr.String())
	}
	v2, _ = w.Library.ThreadView(context.Background(), w.owner, two)
	if v2.Thread.Status != spec.ThreadActive {
		t.Fatal("a failed done must not finish the latest thread")
	}
	if _, code := w.run("done", one, two); code != spec.ExitError {
		t.Fatal("done takes one thread id")
	}
}

func responseFile(sha, name, url string) spec.ResponseFile {
	return spec.ResponseFile{FileRef: media.FileRef{SHA256: sha, Size: 1, Type: media.TypeHTML, Name: name}, URL: url}
}

// A failed download is not acknowledged and does not stop later files from
// being tried; a retry can deliver the answer once storage is back.
func TestWaitLeavesAnswerUnackedOnDownloadFailure(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	failed := strings.Repeat("a", 64)
	ok := shaOf("saved")
	f.handle("GET /api/v1/questions/q_1/wait", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered,
			Answer: &spec.Response{ID: "r_1", Kind: spec.ReplyAnswer, Text: "here", Files: []spec.ResponseFile{
				responseFile(failed, "fail.txt", f.srv.URL+"/blob/fail"),
				responseFile(ok, "ok.txt", f.srv.URL+"/blob/ok"),
			}}})
	})
	f.handle("GET /blob/fail", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "down", http.StatusServiceUnavailable) })
	f.handle("GET /blob/ok", func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "saved") })
	f.answer("POST /api/v1/responses/ack", map[string]bool{"ok": true})
	_, _, code := h.run("wait", "q_1", "--timeout", "0")
	if code != spec.ExitUnreachable {
		t.Fatalf("wait exit %d", code)
	}
	if f.called("POST /api/v1/responses/ack") != 0 {
		t.Fatal("a failed download must not be acknowledged")
	}
	if b, err := os.ReadFile(filepath.Join(h.cwd, ".cadenza", "responses", "r_1", "ok.txt")); err != nil || string(b) != "saved" {
		t.Fatalf("later file was not attempted: %q %v", b, err)
	}
}

func TestInboxLeavesAnswerUnackedOnDownloadFailure(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	sha := shaOf("saved")
	item := spec.Response{ID: "r_2", Kind: spec.ReplyAnswer, Text: "hi there",
		Files: []spec.ResponseFile{responseFile(sha, "note.txt", f.srv.URL+"/blob/note")}}
	f.answer("GET /api/v1/responses", spec.ResponsesOutput{NextStep: "x", Items: []spec.Response{item}, Cursor: 1})
	f.handle("GET /blob/note", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "down", http.StatusServiceUnavailable) })
	f.answer("POST /api/v1/responses/ack", map[string]bool{"ok": true})
	_, _, code := h.run("inbox")
	if code != spec.ExitUnreachable || f.called("POST /api/v1/responses/ack") != 0 {
		t.Fatalf("inbox failure: exit %d acks %d", code, f.called("POST /api/v1/responses/ack"))
	}
	f.handle("GET /blob/note", func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "saved") })
	out, errOut, code := h.run("inbox")
	if code != 0 || !strings.Contains(out, "hi there") || f.called("POST /api/v1/responses/ack") != 1 {
		t.Fatalf("inbox retry: exit %d %s %s", code, out, errOut)
	}
	if b, err := os.ReadFile(filepath.Join(h.cwd, ".cadenza", "responses", "r_2", "note.txt")); err != nil || string(b) != "saved" {
		t.Fatalf("retried file: %q %v", b, err)
	}
}

// CLI commands redact secret-looking text in every free-text field they send.
func TestCLIRedactsSecrets(t *testing.T) {
	f := newFakeAPI(t)
	secret := "sk-ant-" + "api03-" + strings.Repeat("x", 30)
	f.answer("POST /api/v1/questions", spec.AskOutput{QuestionID: "q_1", ThreadID: "t_1"})
	if r := f.run("", "ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "use "+secret, "--title", "title "+secret, "--notify-title", "notify "+secret,
		"--choice", "choice "+secret); r.code != 0 {
		t.Fatalf("ask: exit %d %s", r.code, r.errOut.String())
	}
	var ask spec.AskInput
	f.body("POST /api/v1/questions", &ask)
	if strings.Contains(ask.Text+ask.Title+ask.Notify+strings.Join(ask.Choices, " "), secret) || !strings.Contains(ask.Text, "[redacted api-key]") {
		t.Fatalf("ask body not redacted: %+v", ask)
	}

	f.answer("POST /api/v1/posts", spec.ShowOutput{ThreadID: "t_1", PostID: "p_1"})
	if r := f.run("", "post", "--title", "title "+secret, "--summary", "summary "+secret, "--notify-title", "notify "+secret,
		"--template", "progress", "--data", `{"summary":"slot `+secret+`"}`); r.code != 0 {
		t.Fatalf("post: exit %d %s", r.code, r.errOut.String())
	}
	var show spec.ShowInput
	f.body("POST /api/v1/posts", &show)
	if strings.Contains(show.Title+show.Summary+show.Notify, secret) || len(show.Attachments) != 1 ||
		strings.Contains(string(show.Attachments[0].Data), secret) {
		t.Fatalf("post body not redacted: %+v", show)
	}

	f.answer("POST /api/v1/replies/r_1/agent-reply", map[string]bool{"ok": true})
	if r := f.run("", "reply", "r_1", "fixed "+secret); r.code != 0 {
		t.Fatalf("reply: exit %d %s", r.code, r.errOut.String())
	}
	var reply spec.AgentReplyInput
	f.body("POST /api/v1/replies/r_1/agent-reply", &reply)
	if strings.Contains(reply.Text, secret) || !strings.Contains(reply.Text, "[redacted api-key]") {
		t.Fatalf("reply not redacted: %q", reply.Text)
	}

	f.answer("POST /api/v1/threads/t_1/done", map[string]bool{"ok": true})
	if r := f.run("", "done", "t_1", "--summary", "done "+secret); r.code != 0 {
		t.Fatalf("done: exit %d %s", r.code, r.errOut.String())
	}
	var done spec.DoneInput
	f.body("POST /api/v1/threads/t_1/done", &done)
	if strings.Contains(done.Summary, secret) || !strings.Contains(done.Summary, "[redacted api-key]") {
		t.Fatalf("done not redacted: %q", done.Summary)
	}
}

// A body that ends early is a storage/network failure, not a local write
// failure, so the answer stays unacknowledged.
func TestDownloadBodyFailureIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "short")
	}))
	t.Cleanup(srv.Close)
	cwd := t.TempDir()
	a := &App{JSON: true, HTTP: http.DefaultClient, Cwd: cwd}
	_, err := a.download(context.Background(), srv.URL+"/file", filepath.Join(cwd, "d"), "f.txt", "")
	if !kernel.Is(err, kernel.KindUnavailable) {
		t.Fatalf("truncated body must be unavailable: %v", err)
	}
}

// An answer with a file that cannot be saved still prints its text, warns,
// and is acknowledged so the inbox is not blocked.
func TestWaitAndInboxWithoutWritableCwd(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("a.html", []byte("<p>x"))
	post := w.mustRun("post", "--title", "One", "a.html")
	w.mustRun("artifacts") // saves this session's key
	blocked := filepath.Join(w.dir, "not-a-directory")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	ask := w.mustRun("ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "Show me?", "--about", post["post"].(string))
	qid := ask["question"].(string)
	photo := w.Upload("photo.webp", media.TypeWebP, []byte("photo"))
	if _, err := w.Library.Answer(context.Background(), w.owner, qid, library.AnswerInput{Text: "here you go", Files: []media.FileRef{photo}}); err != nil {
		t.Fatal(err)
	}
	w.stderr.Reset()
	out, code := w.runFrom(blocked, "wait", qid, "--timeout", "0")
	if code != spec.ExitAnswered || !strings.Contains(out, "here you go") {
		t.Fatalf("wait must print the answer: exit %d %s %s", code, out, w.stderr.String())
	}
	if !strings.Contains(w.stderr.String(), "could not save an answer's files") {
		t.Fatalf("wait must warn: %q", w.stderr.String())
	}
	if items := w.mustRun("inbox")["items"].([]any); len(items) != 0 {
		t.Fatalf("an answer wait returned must still be acknowledged: %v", items)
	}

	ask2 := w.mustRun("ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "Show the second?")
	qid2 := ask2["question"].(string)
	photo2 := w.Upload("photo2.webp", media.TypeWebP, []byte("photo2"))
	if _, err := w.Library.Answer(context.Background(), w.owner, qid2, library.AnswerInput{Text: "second answer", Files: []media.FileRef{photo2}}); err != nil {
		t.Fatal(err)
	}
	w.stderr.Reset()
	out, code = w.runFrom(blocked, "inbox")
	if code != 0 || !strings.Contains(out, "second answer") {
		t.Fatalf("inbox must print the answer: exit %d %s %s", code, out, w.stderr.String())
	}
	if !strings.Contains(w.stderr.String(), "could not save an answer's files") {
		t.Fatalf("inbox must warn: %q", w.stderr.String())
	}
	if items := w.mustRun("inbox")["items"].([]any); len(items) != 0 {
		t.Fatalf("inbox must still acknowledge the answer: %v", items)
	}
}

// A download larger than any stored file is refused, whether the server
// says so up front or streams it without a length, and nothing is kept.
func TestDownloadIsCapped(t *testing.T) {
	big := strings.Repeat("x", 64)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/declared" {
			w.Header().Set("Content-Length", "64")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, big)
		if f, ok := w.(http.Flusher); ok && r.URL.Path == "/streamed" {
			f.Flush()
		}
	}))
	t.Cleanup(srv.Close)
	cwd := t.TempDir()
	dir := filepath.Join(cwd, "d")
	a := &App{JSON: true, HTTP: http.DefaultClient, Cwd: cwd}
	for _, p := range []string{"/declared", "/streamed"} {
		if _, err := a.downloadCapped(context.Background(), srv.URL+p, dir, "f.bin", "", 32); !kernel.Is(err, kernel.KindInvalid) {
			t.Fatalf("%s: %v", p, err)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("kept %v", entries)
	}
	if _, err := a.downloadCapped(context.Background(), srv.URL+"/declared", dir, "f.bin", "", 64); err != nil {
		t.Fatalf("at the limit: %v", err)
	}
}
