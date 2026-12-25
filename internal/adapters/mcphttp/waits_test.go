package mcphttp_test

import (
	"context"
	"io"
	"net/http"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// rawCall posts one MCP message as session key sk, naming host.
func rawCall(ctx context.Context, url, sk, host, body string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	if host != "" {
		req.Host = host
	}
	req.Header.Set("Authorization", "Bearer "+sk)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	return http.DefaultClient.Do(req)
}

// heldWait asks a question and waits for it with raw calls: entered says the
// wait runs, left that it ended.
type heldWait struct {
	e             *testkit.Env
	url, key, qid string
	id            string // what the wait names: the question, or its post
	entered, left chan struct{}
	stopServer    context.CancelFunc
	result        chan string
	replyID       string
}

func newHeldWait(t *testing.T, change ...func(*testkit.Env, *mcphttp.Deps)) *heldWait {
	t.Helper()
	w := &heldWait{entered: make(chan struct{}, 9), left: make(chan struct{}, 9), result: make(chan string, 1)}
	serving, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	w.stopServer = stop
	e, srv, sk := setupDeps(t, func(e *testkit.Env, d *mcphttp.Deps) {
		for _, f := range change {
			f(e, d)
		}
		d.HoldOpen = func(kernel.OwnerID) (func(), error) {
			w.entered <- struct{}{}
			return func() { w.left <- struct{}{} }, nil
		}
		d.StreamContext = func(parent context.Context) (context.Context, func()) {
			ctx, cancel := context.WithCancel(parent)
			context.AfterFunc(serving, cancel)
			return ctx, cancel
		}
	})
	w.e, w.url, w.key = e, srv.URL, sk
	out, _ := call(t, connect(t, srv.URL, sk), "ask", map[string]any{"why": "w", "text": "Which?", "choices": []string{"a", "b"}})
	w.qid = regexp.MustCompile(`q_[a-z2-7]+`).FindString(out)
	w.id = w.qid
	return w
}

// onPost makes the wait name the question's post instead.
func (w *heldWait) onPost(t *testing.T) {
	t.Helper()
	owner, _ := w.e.Owner(t)
	list, err := w.e.Library.Inbox(context.Background(), owner, false)
	if err != nil {
		t.Fatal(err)
	}
	view, err := w.e.Library.ThreadView(context.Background(), owner, list.Threads[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	w.id = view.Posts[0].ID
}

// start waits as request 7 until ctx ends and returns once the wait runs.
func (w *heldWait) start(ctx context.Context) {
	go w.call(ctx, "wait")
	<-w.entered
}

// call runs wait or inbox as request 7 and keeps what it returns.
func (w *heldWait) call(ctx context.Context, tool string) {
	args := `{}`
	if tool == "wait" {
		args = `{"question_id":"` + w.id + `","seconds":20}`
	}
	res, err := rawCall(ctx, w.url, w.key, "", `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"`+tool+`","arguments":`+args+`}}`)
	if err != nil {
		w.result <- err.Error()
		return
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	w.result <- string(b)
}

// cancelCall cancels request 7, as a client does that gives up.
func (w *heldWait) cancelCall(t *testing.T) {
	t.Helper()
	res, err := rawCall(context.Background(), w.url, w.key, "", `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7,"reason":"timeout"}}`)
	if err != nil {
		t.Error(err)
		return
	}
	res.Body.Close()
}

func (w *heldWait) answer(t *testing.T) {
	t.Helper()
	owner, _ := w.e.Owner(t)
	out, err := w.e.Library.Answer(context.Background(), owner, w.qid, library.AnswerInput{Choice: "b"})
	if err != nil {
		t.Fatal(err)
	}
	w.replyID = out.ReplyID
}

// A wait nobody listens to any more ends at once: it gives back its place,
// and an answer given later is still new in the inbox.
func TestAWaitNobodyListensToLeavesTheAnswer(t *testing.T) {
	for name, end := range map[string]func(t *testing.T, w *heldWait, hangUp func()){
		"client hangs up":         func(_ *testing.T, _ *heldWait, hangUp func()) { hangUp() },
		"client cancels the call": func(t *testing.T, w *heldWait, _ func()) { w.cancelCall(t) },
		"server stops":            func(_ *testing.T, w *heldWait, _ func()) { w.stopServer() },
	} {
		t.Run(name, func(t *testing.T) {
			w := newHeldWait(t)
			ctx, hangUp := context.WithCancel(context.Background())
			defer hangUp()
			w.start(ctx)
			end(t, w, hangUp)
			ended := true
			select {
			case <-w.left:
			case <-time.After(3 * time.Second):
				ended = false
				t.Error("the wait still holds its place after 3 s")
			}
			w.answer(t)
			if !ended {
				<-w.left // it takes the answer now
			}
			if out, _ := call(t, connect(t, w.url, w.key), "inbox", map[string]any{}); !strings.Contains(out, `"choice":"b"`) {
				t.Errorf("nobody got the answer, yet the inbox has nothing new: %s", out)
			}
		})
	}
}

// ackClock stops in the moment before an answer is marked as delivered.
type ackClock struct {
	kernel.Clock
	once          sync.Once
	reached, goOn chan struct{}
}

func (c *ackClock) Now() time.Time {
	if strings.Contains(string(debug.Stack()), ".AckReplies(") {
		c.once.Do(func() { c.reached <- struct{}{}; <-c.goOn })
	}
	return c.Clock.Now()
}

// atHandOver runs tool as request 7 with the answer b there already, and
// meanwhile in the moment before the answer is marked as delivered.
func atHandOver(t *testing.T, tool string, meanwhile func(w *heldWait)) (*heldWait, string) {
	t.Helper()
	return atHandOverOf(t, tool, func(*heldWait) {}, meanwhile)
}

// atHandOverOf is atHandOver after prepare.
func atHandOverOf(t *testing.T, tool string, prepare, meanwhile func(w *heldWait)) (*heldWait, string) {
	t.Helper()
	c := &ackClock{reached: make(chan struct{}), goOn: make(chan struct{})}
	w := newHeldWait(t, func(e *testkit.Env, d *mcphttp.Deps) {
		c.Clock = e.Clock
		d.Library = library.NewService(library.Deps{Store: e.Store.Library(), Files: e.Files, Templates: e.Catalog, Renderer: testkit.Markdown{},
			Clock: c, Publisher: e.Bus, Permissions: e.Permission, Sessions: e.Access, Quota: e.Accounts, BaseURL: e.BaseURL})
	})
	prepare(w)
	w.answer(t)
	go w.call(context.Background(), tool)
	<-c.reached
	meanwhile(w)
	close(c.goOn)
	return w, <-w.result
}

// Until the answer is marked as delivered a cancel keeps it new.
func TestACancelAtTheHandOverLeavesTheAnswer(t *testing.T) {
	question := func(*heldWait) {}
	for name, c := range map[string]struct {
		tool    string
		prepare func(w *heldWait)
	}{
		"wait":           {"wait", question},
		"wait on a post": {"wait", func(w *heldWait) { w.onPost(t) }},
		"inbox":          {"inbox", question},
	} {
		t.Run(name, func(t *testing.T) {
			w, _ := atHandOverOf(t, c.tool, c.prepare, func(w *heldWait) { w.cancelCall(t) })
			if out, _ := call(t, connect(t, w.url, w.key), "inbox", map[string]any{}); !strings.Contains(out, `"choice":"b"`) {
				t.Errorf("nobody got the answer, yet the inbox has nothing new: %s", out)
			}
		})
	}
}

// An answer replaced at the hand-over: the same wait gets the new one.
func TestAWaitGetsTheAnswerThatReplacedAnother(t *testing.T) {
	_, got := atHandOver(t, "wait", func(w *heldWait) {
		owner, _ := w.e.Owner(t)
		if err := w.e.Library.TakeBack(context.Background(), owner, w.replyID); err != nil {
			t.Error(err)
		}
		if _, err := w.e.Library.Answer(context.Background(), owner, w.qid, library.AnswerInput{Choice: "a"}); err != nil {
			t.Error(err)
		}
	})
	if !strings.Contains(got, `answered`) || !strings.Contains(got, `choice\":\"a`) {
		t.Fatalf("the wait ended with %s, want the answer a", got)
	}
}

// Cancelling one call leaves the others waiting.
func TestCancellingAnotherCallLeavesTheWait(t *testing.T) {
	w := newHeldWait(t)
	w.start(context.Background())
	res, err := rawCall(context.Background(), w.url, w.key, "", `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":8}}`)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	w.answer(t)
	if got := <-w.result; !strings.Contains(got, `answered`) {
		t.Fatalf("the wait ended with %s, want the answer", got)
	}
}

// A session the person revokes during its wait doesn't get the answer, whether
// it waits on the question or on its post.
func TestARevokedSessionsWaitGetsNoAnswer(t *testing.T) {
	for name, prepare := range map[string]func(t *testing.T, w *heldWait){
		"question": func(*testing.T, *heldWait) {},
		"post":     func(t *testing.T, w *heldWait) { w.onPost(t) },
	} {
		t.Run(name, func(t *testing.T) {
			w := newHeldWait(t)
			prepare(t, w)
			w.start(context.Background())
			p, err := w.e.Access.Authenticate(context.Background(), w.key)
			if err != nil {
				t.Fatal(err)
			}
			if err := w.e.Access.RevokeSession(context.Background(), p.Owner, p.SessionID); err != nil {
				t.Fatal(err)
			}
			// An answer for a session that is gone is refused, and what
			// happens to the question next finds the wait still there.
			owner, _ := w.e.Owner(t)
			if _, err := w.e.Library.Answer(context.Background(), owner, w.qid, library.AnswerInput{Choice: "b"}); !kernel.Is(err, kernel.KindConflict) {
				t.Fatalf("an answer for a revoked session: %v", err)
			}
			if err := w.e.Library.Dismiss(context.Background(), owner, w.qid); err != nil {
				t.Fatal(err)
			}
			if got := <-w.result; !strings.Contains(got, "this agent session was revoked") || strings.Contains(got, "answered") {
				t.Fatalf("the revoked session's wait: %s", got)
			}
		})
	}
}

// A TLS proxy on the server's own computer connects over loopback and
// passes on the public host name.
func TestReachableThroughAProxyOnTheSameComputer(t *testing.T) {
	_, srv, sk := setup(t)
	res, err := rawCall(context.Background(), srv.URL, sk, "cadenza.example.com", `{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("through a proxy: %s", res.Status)
	}
}
