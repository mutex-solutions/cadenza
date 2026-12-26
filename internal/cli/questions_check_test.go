package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const (
	postAnswersCall = "GET /api/v1/posts/p_1/answers"
	ackCall         = "POST /api/v1/responses/ack"
)

func (h *cliHarness) mcpBackend() *localBackend {
	return &localBackend{a: h.app(io.Discard, io.Discard), f: &flags{values: map[string][]string{}, bools: map[string]bool{}}}
}

// polls makes f give one state of p_1 after the other, then "deleted".
func (f *fakeAPI) polls(states ...spec.PostAnswers) {
	f.handle(postAnswersCall, func(w http.ResponseWriter, _ *http.Request) {
		n := f.called(postAnswersCall)
		if n > len(states) {
			writeFakeError(w, http.StatusNotFound, "not_found", "the owner deleted the artifact", "")
			return
		}
		_ = json.NewEncoder(w).Encode(states[n-1])
	})
}

func answered(id string, files ...spec.ResponseFile) spec.PostAnswer {
	return spec.PostAnswer{QuestionID: "q_" + id, Status: spec.QuestionAnswered, Answer: &spec.Response{ID: "r_" + id, Text: "yes", Files: files}}
}

func stillOpen(items ...spec.PostAnswer) spec.PostAnswers {
	return spec.PostAnswers{PostID: "p_1", Status: spec.AnswersOpen, Open: 1, Items: append(items, spec.PostAnswer{QuestionID: "q_open", Status: spec.QuestionOpen})}
}

func allClosed(items ...spec.PostAnswer) spec.PostAnswers {
	return spec.PostAnswers{PostID: "p_1", Status: spec.AnswersClosed, Items: items}
}

// The local MCP server asks an old server first, as the CLI does: it would
// drop a proposal or a recommendation without a word.
func TestMCPQuestionsNeedANewServer(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	f.answer("GET /api/v1/version", spec.Version{Server: "0.3.3", API: 1})
	f.answer("POST /api/v1/questions", spec.AskOutput{QuestionID: "q_1"})
	b, ctx := h.mcpBackend(), context.Background()
	_, ask := b.Ask(ctx, spec.AskInput{PostID: "p_1", Text: "Name?", Proposal: "Call it Pay", RetryID: "r1"})
	_, key := b.Ask(ctx, spec.AskInput{PostID: "p_1", Text: "Name?", Key: "d1", RetryID: "r2"})
	_, withdraw := b.Withdraw(ctx, []string{"q_1"})
	_, wait := b.Wait(ctx, "p_1", time.Second, nil)
	page := filepath.Join(t.TempDir(), "plan.html")
	if err := os.WriteFile(page, []byte("<p>plan</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, post := b.Show(ctx, mcptools.ShowArgs{Title: "Plan", Files: []string{page}, Questions: []spec.PostQuestion{{Text: "OK?"}}})
	for name, err := range map[string]error{"ask": ask, "ask with a key": key, "withdraw": withdraw, "wait": wait, "post": post} {
		if err == nil || !strings.Contains(err.Error(), "too old") {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, route := range []string{"POST /api/v1/questions", "POST /api/v1/questions/withdraw", "POST /api/v1/uploads"} {
		if n := f.called(route); n != 0 {
			t.Errorf("%s was called %d times", route, n)
		}
	}
	if _, err := b.Ask(ctx, spec.AskInput{PostID: "p_1", Text: "OK?", RetryID: "r3"}); err != nil {
		t.Errorf("a plain ask: %v", err)
	}
}

// "Nothing was sent" is true for the files too.
func TestPostAskOnAnOldServerUploadsNothing(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{Server: "0.3.3", API: 1})
	page := filepath.Join(t.TempDir(), "plan.html")
	if err := os.WriteFile(page, []byte("<p>plan</p>"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := f.run("", "post", "--title", "Plan", page, "--ask", `[{"text":"OK?"}]`)
	if f.called("POST /api/v1/uploads") != 0 || !strings.Contains(res.errOut.String(), "too old") {
		t.Fatalf("%d uploads, stderr %s", f.called("POST /api/v1/uploads"), res.errOut.String())
	}
}

// Waiting on a post says that the server is too old for it, not that the
// post is missing. On a server that knows the call, "not found" stays.
func TestWaitOnAPostNeedsANewServer(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{Server: "0.3.3", API: 1})
	if res := f.run("", "wait", "p_1", "--timeout", "1"); res.code != spec.ExitError || !strings.Contains(res.errOut.String(), "too old") {
		t.Fatalf("exit %d, stderr %s", res.code, res.errOut.String())
	}
	f.answer("GET /api/v1/version", spec.Version{Server: "0.3.5", API: 1, Features: []string{spec.FeatureQuestions}})
	if res := f.run("", "wait", "p_1", "--timeout", "1"); res.code != spec.ExitNotFound {
		t.Fatalf("a missing post: exit %d, stderr %s", res.code, res.errOut.String())
	}
}

// A wait that ends without printing leaves every answer it saw to the inbox.
func TestWaitOnAPostPicksUpNothingItDoesNotPrint(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/version", spec.Version{Server: "0.3.5", API: 1, Features: []string{spec.FeatureQuestions}})
	f.answer(ackCall, struct{}{})
	f.polls(stillOpen(answered("1")))
	if res := f.run("", "wait", "p_1"); f.called(postAnswersCall) != 2 || f.called(ackCall) != 0 || res.code != spec.ExitNotFound {
		t.Fatalf("%d polls, %d acknowledged, exit %d: %s", f.called(postAnswersCall), f.called(ackCall), res.code, res.out.String())
	}
}

// An answer that was there early is printed with its file's path, and all
// answers are acknowledged at once, but not another session's.
func TestWaitOnAPostHandsOverTheLastState(t *testing.T) {
	f := newFakeAPI(t)
	f.answer(ackCall, struct{}{})
	f.handle("GET /photo", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "photo") })
	photo := func() spec.ResponseFile {
		return spec.ResponseFile{FileRef: media.FileRef{Name: "photo.webp"}, URL: f.srv.URL + "/photo"}
	}
	theirs := answered("3")
	theirs.History = true
	f.polls(stillOpen(answered("1", photo())), allClosed(answered("1", photo()), answered("2"), theirs))
	res := f.run("", "wait", "p_1")
	var out spec.PostAnswers
	if err := json.Unmarshal(res.out.Bytes(), &out); err != nil || res.code != spec.ExitAnswered || len(out.Items) != 3 || out.Items[0].Answer.Files[0].Path == "" {
		t.Fatalf("exit %d %v: %s %s", res.code, err, res.out.String(), res.errOut.String())
	}
	var ack spec.AckInput
	if f.body(ackCall, &ack); f.called(ackCall) != 1 || strings.Join(ack.ReplyIDs, " ") != "r_1 r_2" {
		t.Fatalf("%d calls acknowledged %v", f.called(ackCall), ack.ReplyIDs)
	}
}

// An answer taken back just before it is picked up is not printed: the wait
// goes on with the state as it is then.
func TestWaitOnAPostAfterATakeBack(t *testing.T) {
	f := newFakeAPI(t)
	f.handle(ackCall, func(w http.ResponseWriter, _ *http.Request) {
		if f.called(ackCall) == 1 {
			writeFakeError(w, http.StatusNotFound, "not_found", "reply r_1 was taken back", "")
			return
		}
		_, _ = w.Write([]byte("{}"))
	})
	f.polls(allClosed(answered("1")), stillOpen(), allClosed(answered("2")))
	if res := f.run("", "wait", "p_1"); res.code != spec.ExitAnswered || strings.Contains(res.out.String(), "r_1") || !strings.Contains(res.out.String(), "r_2") {
		t.Fatalf("exit %d: %s %s", res.code, res.out.String(), res.errOut.String())
	}
}

// A server that is full or restarting is asked again, for the state and for
// picking up.
func TestWaitOnAPostOutlastsABusyServer(t *testing.T) {
	h := newCLIHarness(t)
	f := newFakeAPI(t)
	h.pair(f.srv.URL)
	busy := func(route string, then any) {
		f.handle(route, func(w http.ResponseWriter, _ *http.Request) {
			if f.called(route) == 1 {
				w.Header().Set("Retry-After", "10")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			_ = json.NewEncoder(w).Encode(then)
		})
	}
	busy(postAnswersCall, allClosed(answered("1")))
	busy(ackCall, struct{}{})
	_, stderr, code := h.run("wait", "p_1", "--timeout", "10m")
	if code != spec.ExitAnswered || f.called(postAnswersCall) != 3 || f.called(ackCall) != 2 || len(h.sleeps) != 2 || h.sleeps[0] != 10*time.Second {
		t.Fatalf("exit %d, %d polls, %d pick-ups, sleeps %v: %s", code, f.called(postAnswersCall), f.called(ackCall), h.sleeps, stderr)
	}
}

// A post can have more than 200 answers. Its wait acknowledges all of them in
// one call: when it ends half way, none is marked as read. An older server
// takes 200 at once.
func TestWaitOnAPostPicksUpManyAnswersTogether(t *testing.T) {
	const answers = 201
	items := make([]spec.PostAnswer, answers)
	for i := range items {
		items[i] = answered(strconv.Itoa(i))
	}
	for name, tc := range map[string]struct {
		takes int
		want  []int
	}{
		"this version":    {2000, []int{answers}},
		"an older server": {200, []int{answers, 200, 1}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeAPI(t)
			f.polls(allClosed(items...))
			var calls []int
			f.handle(ackCall, func(w http.ResponseWriter, _ *http.Request) {
				var in spec.AckInput
				f.body(ackCall, &in)
				calls = append(calls, len(in.ReplyIDs))
				if len(in.ReplyIDs) > tc.takes {
					writeFakeError(w, http.StatusBadRequest, "invalid", "acknowledge at most 200 replies at once", "")
					return
				}
				_, _ = io.WriteString(w, "{}")
			})
			if res := f.run("", "wait", "p_1"); res.code != spec.ExitAnswered || !slices.Equal(calls, tc.want) {
				t.Fatalf("exit %d, answers in each call %v, want %v: %s", res.code, calls, tc.want, res.errOut.String())
			}
		})
	}
}
