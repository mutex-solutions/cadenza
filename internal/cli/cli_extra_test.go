package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

// The same question asked again after it was answered is a new question, and
// waiting on it does not show the old answer at once.
func TestAskSameQuestionAfterAnswerIsNew(t *testing.T) {
	w := newWorld(t)
	w.login()
	first := w.mustRun("ask", "Ship it?")
	q1 := first["question"].(string)
	if again := w.mustRun("ask", "Ship it?"); again["question"] != q1 {
		t.Fatalf("a retry while open must return the same question: %v", again)
	}
	if _, err := w.Library.Answer(context.Background(), w.owner, q1, library.AnswerInput{Text: "yes"}); err != nil {
		t.Fatal(err)
	}
	second := w.mustRun("ask", "Ship it?")
	q2 := second["question"].(string)
	if q2 == q1 {
		t.Fatal("re-asking after an answer must create a new question")
	}
	if out, code := w.run("wait", q2, "--timeout", "0"); code != spec.ExitStillOpen ||
		!strings.Contains(out, `"status":"open"`) || strings.Contains(out, "yes") {
		t.Fatalf("the new question must still be open: exit %d %s", code, out)
	}
	if retry := w.mustRun("ask", "Ship it?"); retry["question"] != q2 {
		t.Fatalf("a retry of the re-ask must return the same question: %v", retry)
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
	if _, code := w.run("done", "t_does_not_exist"); code != spec.ExitError || !strings.Contains(w.stderr.String(), "not found") {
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

// An answer with a file that cannot be saved still prints its text, warns,
// and is acknowledged so the inbox is not blocked.
func TestWaitAndInboxWithoutWritableCwd(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("a.html", []byte("<p>x"))
	post := w.mustRun("post", "--title", "One", "a.html")
	w.mustRun("threads") // saves this session's key
	blocked := filepath.Join(w.dir, "not-a-directory")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	ask := w.mustRun("ask", "Show me?", "--about", post["post"].(string))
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

	ask2 := w.mustRun("ask", "Show the second?")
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
