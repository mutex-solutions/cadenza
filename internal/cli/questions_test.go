package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// runAs runs the CLI as release version.
func (w *world) runAs(version string, args ...string) (string, int) {
	w.t.Helper()
	var out bytes.Buffer
	a := w.app(&out)
	a.Version = version
	code := a.Run(args)
	return out.String(), code
}

// questionsFile writes n questions for --ask @file.
func (w *world) questionsFile(n int) string {
	qs := make([]spec.PostQuestion, n)
	for i := range qs {
		qs[i] = spec.PostQuestion{Key: fmt.Sprintf("d%02d", i+1), Text: fmt.Sprintf("Decision %d?", i+1), Choices: []string{"A", "B"}, Recommend: "A", Reason: "Tested"}
	}
	b, _ := json.Marshal(qs)
	return "@" + w.writeFile("questions.json", b)
}

func (w *world) postAsking(n int) (thread, post string, questions []any) {
	w.t.Helper()
	w.writeFile("a.html", []byte("<p>x"))
	out := w.mustRun("post", "--title", "Plan", "a.html", "--ask", w.questionsFile(n))
	if !strings.Contains(out["next"].(string), "cadenza wait "+out["post"].(string)) {
		w.t.Fatalf("next step: %v", out["next"])
	}
	return out["thread"].(string), out["post"].(string), out["questions"].([]any)
}

// answerAll answers the first question with a photo and sends the rest
// together, the last one skipped.
func (w *world) answerAll(t *testing.T, thread string, qs []any) {
	t.Helper()
	photo := w.Upload("photo.webp", "image/webp", []byte("photo-bytes"))
	if _, err := w.Library.Answer(context.Background(), w.owner, qs[0].(string), library.AnswerInput{Text: "see photo", Files: []media.FileRef{photo}}); err != nil {
		t.Fatal(err)
	}
	in := library.SendAnswersInput{SendID: "send-0001"}
	for _, id := range qs[1:] {
		in.Answers = append(in.Answers, library.QueuedAnswer{QuestionID: id.(string), Choice: "A"})
	}
	in.Answers[58] = library.QueuedAnswer{QuestionID: qs[59].(string), Skip: true}
	if _, err := w.Library.SendAnswers(context.Background(), w.owner, thread, in); err != nil {
		t.Fatal(err)
	}
}

// wantAnswersSaved: wait gave each answer with its key, saved the photo and
// marked every answer as picked up.
func (w *world) wantAnswersSaved(t *testing.T, st spec.PostAnswers, thread string) {
	t.Helper()
	first, last := st.Items[0], st.Items[59]
	if first.Key != "d01" || first.Answer == nil || len(first.Answer.Files) != 1 || first.Answer.Files[0].Path == "" ||
		st.Items[1].Answer.Choice != "A" || last.Answer == nil || !last.Answer.Skipped {
		t.Fatalf("items: %+v … %+v", first, last)
	}
	if saved, err := os.ReadFile(filepath.Join(w.dir, "work", first.Answer.Files[0].Path)); err != nil || string(saved) != "photo-bytes" {
		t.Fatalf("the owner's photo was not saved: %v %q", err, saved)
	}
	v, _ := w.Library.ThreadView(context.Background(), w.owner, thread)
	for _, r := range v.Replies {
		if !r.Delivered {
			t.Fatalf("reply %s does not show as delivered", r.ID)
		}
	}
}

// Sixty questions go with one post from a file, the agent waits on the post
// for all answers, gets the owner's files, and the inbox does not repeat them.
func TestPostAskAndWaitForThePost(t *testing.T) {
	w := newWorld(t)
	w.login()
	thread, post, qs := w.postAsking(60)
	if len(qs) != 60 {
		t.Fatalf("%d questions, want 60", len(qs))
	}
	if again := w.mustRun("post", "--title", "Plan", "a.html", "--ask", w.questionsFile(60)); again["post"] != post {
		t.Fatal("the same post again made another")
	}
	if other := w.mustRun("post", "--title", "Plan", "a.html", "--ask", w.questionsFile(59)); other["post"] == post {
		t.Fatal("a post with other questions returned the first: the retry id ignores the questions")
	}
	out, code := w.run("wait", post, "--timeout", "0")
	var st spec.PostAnswers
	if err := json.Unmarshal([]byte(out), &st); err != nil || code != spec.ExitStillOpen || st.Status != spec.AnswersOpen || st.Open != 60 || len(st.Items) != 60 {
		t.Fatalf("wait before answers: exit %d %v %s", code, err, out)
	}
	w.answerAll(t, thread, qs)
	out, code = w.run("wait", post, "--timeout", "10s")
	if err := json.Unmarshal([]byte(out), &st); err != nil || code != spec.ExitAnswered || st.Status != spec.AnswersClosed || st.Open != 0 {
		t.Fatalf("wait after answers: exit %d %v %s %s", code, err, out, w.stderr.String())
	}
	w.wantAnswersSaved(t, st, thread)
	if items := w.mustRun("inbox")["items"].([]any); len(items) != 0 {
		t.Fatalf("inbox repeats %d answers wait already gave", len(items))
	}
}

func TestWithdrawCommand(t *testing.T) {
	w := newWorld(t)
	w.login()
	_, post, qs := w.postAsking(3)
	q1 := qs[0].(string)
	out, code := w.runAs("0.3.5", "withdraw", q1)
	if code != 0 || !strings.Contains(out, `"withdrawn":["`+q1+`"]`) {
		t.Fatalf("withdraw one: %d %s %s", code, out, w.stderr.String())
	}
	if out, code := w.runAs("0.3.5", "wait", q1, "--timeout", "0"); code != spec.ExitDismissed || !strings.Contains(out, `"status":"withdrawn"`) {
		t.Fatalf("wait on a withdrawn question: %d %s", code, out)
	}
	// A CLI from before withdrawing reads it as dismissed and stops waiting.
	if out, code := w.runAs("0.3.3", "wait", q1, "--timeout", "0"); code != spec.ExitDismissed || !strings.Contains(out, `"status":"dismissed"`) {
		t.Fatalf("an older CLI waiting on a withdrawn question: %d %s", code, out)
	}
	out, code = w.run("withdraw", post)
	var got spec.WithdrawOutput
	if err := json.Unmarshal([]byte(out), &got); err != nil || code != 0 || len(got.Withdrawn) != 2 || len(got.Already) != 1 {
		t.Fatalf("withdraw the post: %d %s", code, out)
	}
	if out, code := w.run("wait", post, "--timeout", "0"); code != spec.ExitAnswered || !strings.Contains(out, `"status":"closed"`) {
		t.Fatalf("wait on a post with nothing open: %d %s", code, out)
	}
}

func TestWithdrawNeedsItsOwnQuestion(t *testing.T) {
	w := newWorld(t)
	w.login()
	if _, code := w.run("withdraw"); code != spec.ExitError || !strings.Contains(w.stderr.String(), "withdraw needs a question id or a post id") {
		t.Fatalf("withdraw without ids: %d %s", code, w.stderr.String())
	}
	if _, code := w.run("withdraw", "q_missing"); code != spec.ExitNotFound {
		t.Fatalf("withdraw an unknown question: %d", code)
	}
}

func TestAskWithPlaceAndAdvice(t *testing.T) {
	w := newWorld(t)
	w.login()
	show := w.mustRun("post", "--title", "Note", "--template", "note", "--data", `{"body":"Hello"}`)
	ask := w.mustRun("ask", "Ship it?", "--about", show["post"].(string), "--choice", "Yes", "--choice", "No", "--recommend", "Yes", "--reason", "Tests pass", "--at", "body")
	if ask["warnings"] != nil {
		t.Fatalf("warnings %v", ask["warnings"])
	}
	v, _ := w.Library.ThreadView(context.Background(), w.owner, show["thread"].(string))
	q := v.Questions[0]
	if q.Recommend != "Yes" || q.Reason != "Tests pass" || q.At == nil || q.At.Block != "body" {
		t.Fatalf("question %+v", q)
	}
	prop := w.mustRun("ask", "Rename?", "--about", show["post"].(string), "--proposal", "Call it **Pay**", "--at", "nowhere")
	if ws, _ := prop["warnings"].([]any); len(ws) != 1 || !strings.Contains(ws[0].(string), `no part "nowhere"`) {
		t.Fatalf("warnings %v", prop["warnings"])
	}
	v, _ = w.Library.ThreadView(context.Background(), w.owner, show["thread"].(string))
	for _, got := range v.Questions {
		if got.ID == prop["question"] && (got.ProposalHTML == "" || got.At != nil) {
			t.Fatalf("proposal %+v", got)
		}
	}
}

func TestPostAskRefusesBadInput(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("a.html", []byte("<p>x"))
	many := w.questionsFile(spec.MaxPostQuestions + 1)
	cases := map[string]string{
		`[{"text":"x"`:                   "--ask is not valid JSON",
		`{"text":"x"}`:                   "--ask is not a list of questions",
		`[{"text":"x","choice":["A"]}]`:  `unknown field \"choice\"`,
		`[]`:                             "--ask has no question",
		many:                             "101 questions are more than the 100 one post can ask",
		`[{"text":"x","recommend":"A"}]`: "question 1: recommend needs choices",
	}
	for in, want := range cases {
		w.stderr.Reset()
		if _, code := w.run("post", "--title", "Plan", "a.html", "--ask", in); code != spec.ExitError || !strings.Contains(w.stderr.String(), want) {
			t.Errorf("--ask %.30s: exit %d, stderr %q, want %q", in, code, w.stderr.String(), want)
		}
	}
	if arts := w.mustRun("artifacts")["threads"].([]any); len(arts) != 0 {
		t.Fatalf("a refused post left %d artifacts", len(arts))
	}
	out := w.mustRun("post", "--title", "Plan", "a.html", "--ask", `[{"text":"Keep sk-ant-api03-REDACTME0000000000000000000000000000000000?","proposal":"Use ghp_REDACTME000000000000000000000000000000"}]`)
	v, _ := w.Library.ThreadView(context.Background(), w.owner, out["thread"].(string))
	if q := v.Questions[0]; strings.Contains(q.TextHTML, "REDACTME") {
		t.Fatalf("a secret reached the server: %s", q.TextHTML)
	}
}

// A server from before questions came with posts would drop them without a
// word, so the CLI asks first and sends nothing.
func TestQuestionsNeedANewServer(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{Server: "0.3.3", API: 1})
	f.answer("POST /api/v1/posts", spec.ShowOutput{ThreadID: "t_1", PostID: "p_1"})
	f.answer("POST /api/v1/questions", spec.AskOutput{QuestionID: "q_1"})
	cases := [][]string{
		{"post", "--title", "Plan", "--template", "note", "--data", `{"body":"x"}`, "--ask", `[{"text":"OK?"}]`},
		{"ask", "OK?", "--about", "p_1", "--choice", "A", "--recommend", "A"},
		{"withdraw", "q_1"},
	}
	for _, args := range cases {
		res := f.run("", args...)
		if res.code != spec.ExitError || !strings.Contains(res.errOut.String(), "this server (0.3.3) is too old") || !strings.Contains(res.errOut.String(), "nothing was sent") {
			t.Errorf("%v: exit %d, stderr %s", args, res.code, res.errOut.String())
		}
	}
	for _, route := range []string{"POST /api/v1/posts", "POST /api/v1/questions", "POST /api/v1/questions/withdraw"} {
		if n := f.called(route); n != 0 {
			t.Errorf("%s was called %d times", route, n)
		}
	}
	// Without the new flags nothing changes for an old server.
	if res := f.run("", "ask", "OK?", "--about", "p_1"); res.code != 0 || f.called("GET /api/v1/version") != 3 {
		t.Errorf("a plain ask: exit %d, %d version calls, %s", res.code, f.called("GET /api/v1/version"), res.errOut.String())
	}
}

// A data file can hold its post's questions under "$questions": they are
// taken out before the content is checked, and sent as questions.
func TestQuestionsInTheDataFile(t *testing.T) {
	w := newWorld(t)
	w.login()
	data := "@" + w.writeFile("post.json", []byte(`{"body": "Hello", "$questions": [{"key": "a", "text": "Ship it?", "at": "body"}]}`))
	out := w.mustRun("post", "--title", "Note", "--template", "note", "--data", data)
	qs, _ := out["questions"].([]any)
	if len(qs) != 1 || out["warnings"] != nil {
		t.Fatalf("post: %v", out)
	}
	v, _ := w.Library.ThreadView(context.Background(), w.owner, out["thread"].(string))
	if q := v.Questions[0]; q.Key != "a" || q.At == nil || q.At.Block != "body" || strings.Contains(string(v.Posts[0].Attachments[0].Data), "questions") {
		t.Fatalf("question %+v, content %s", q, v.Posts[0].Attachments[0].Data)
	}
	w.stderr.Reset()
	if _, code := w.run("post", "--title", "Note", "--template", "note", "--data", data, "--ask", `[{"text":"x"}]`); code != spec.ExitError ||
		!strings.Contains(w.stderr.String(), "not both") {
		t.Fatalf("questions given twice: %d %s", code, w.stderr.String())
	}
	w.stderr.Reset()
	if _, code := w.run("post", "--title", "Note", "--template", "note", "--data", `{"body":"x","$questions":{"text":"x"}}`); code != spec.ExitError ||
		!strings.Contains(w.stderr.String(), "$questions is not a list of questions") {
		t.Fatalf("a bad $questions: %d %s", code, w.stderr.String())
	}
}

// askList is a list of questions as a shell line holds it.
var askList = regexp.MustCompile(`\[\{"text".*?\}\]`)

// The example for --ask works as it stands, copied from the help or from the
// message after a wrong one.
func TestPostAskExampleCanBeCopied(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("a.html", []byte("<p>x"))
	help, _ := w.run("post", "--help")
	for from, text := range map[string]string{"--help": help, "the message": askFix} {
		example := askList.FindString(text)
		if example == "" {
			t.Errorf("%s has no example: %s", from, text)
			continue
		}
		if out, code := w.run("post", "--title", "Plan", "a.html", "--ask", example); code != 0 {
			t.Errorf("the example of %s, %s: exit %d %s%s", from, example, code, out, w.stderr.String())
		}
		for _, field := range []string{"recommend", "reason", "proposal", "at", "key", "group"} {
			if !strings.Contains(text, field) {
				t.Errorf("%s doesn't name the optional field %q", from, field)
			}
		}
	}
}
