package cli

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

const signInPage = "<!DOCTYPE html><html><title>Sign in</title></html>"

// foreignPages are what may answer in the server's place, other than a 5xx.
var foreignPages = map[string]http.HandlerFunc{
	"sign-in page": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(signInPage)) },
	"404 page":     func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "404 page not found", http.StatusNotFound) },
	"401 page":     func(w http.ResponseWriter, _ *http.Request) { http.Error(w, signInPage, http.StatusUnauthorized) },
	"other computer": func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://sign-in.invalid/", http.StatusFound)
	},
}

// waitsFor are the waits, the call each one holds and an answer that ends it.
var waitsFor = []struct {
	args []string
	path string
	then any
	code int
}{
	{[]string{"wait", "q_1"}, "/api/v1/questions/q_1/wait", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionDismissed}, spec.ExitDismissed},
	{[]string{"wait", "p_1"}, "/api/v1/posts/p_1/answers", spec.PostAnswers{PostID: "p_1", Status: spec.AnswersClosed}, spec.ExitAnswered},
	{[]string{"wait", "pr_1"}, "/api/v1/publish-requests/pr_1/wait", spec.AgentShareOutput{RequestID: "pr_1", Status: spec.ShareDenied}, spec.ExitDismissed},
	{[]string{"open", openID, "--wait"}, "/api/v1/access-requests/ar_1/wait", spec.OpenRequestOutput{RequestID: "ar_1", Status: spec.OpenExpired}, spec.ExitNotAllowed},
}

// firstTimes answers route with page n times, then with then.
func (f *fakeAPI) firstTimes(n int, route string, page http.HandlerFunc, then any) {
	f.handle(route, func(w http.ResponseWriter, r *http.Request) {
		if f.called(route) <= n {
			page(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(then)
	})
}

// runLikeInstalled is run with the HTTP client of the installed program, which
// decides what redirects it follows.
func (h *cliHarness) runLikeInstalled(args ...string) (errOut string, code int) {
	h.t.Helper()
	var out, stderr strings.Builder
	a := h.app(&out, &stderr)
	a.HTTP = newHTTPClient()
	code = a.Run(args)
	return stderr.String(), code
}

func total(ds []time.Duration) (sum time.Duration) {
	for _, d := range ds {
		sum += d
	}
	return sum
}

// Something else may answer in the server's place while it restarts. Every
// wait goes on with growing pauses, but a page that stays ends it after a
// minute and says what to look at.
func TestWaitsAskAgainForAMinuteWhenAPageAnswers(t *testing.T) {
	for name, page := range foreignPages {
		for _, w := range waitsFor {
			t.Run(name+"/"+strings.Join(w.args, " "), func(t *testing.T) {
				h, f := newCLIHarness(t), newFakeAPI(t)
				h.pair(f.srv.URL)
				askOnly(f)
				f.firstTimes(4, "GET "+w.path, page, w.then)
				if errOut, code := h.runLikeInstalled(w.args...); code != w.code || !slices.Equal(h.sleeps, []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}) {
					t.Errorf("a page that goes: exit %d after pauses %v: %s", code, h.sleeps, errOut)
				}

				h.sleeps = nil
				f.handle("GET "+w.path, page)
				errOut, code := h.runLikeInstalled(w.args...)
				if paused := total(h.sleeps); code != spec.ExitUnreachable && code != spec.ExitError || paused < time.Minute || paused > 2*time.Minute {
					t.Errorf("a page that stays: exit %d after %v", code, paused)
				}
				if !strings.Contains(errOut, "for more than a minute") || !strings.Contains(errOut, "open "+f.srv.URL+" in a browser") {
					t.Errorf("a page that stays: %s", errOut)
				}
			})
		}
	}
}

// Only a page that is there all the time ends a wait after a minute: after a
// proxy's 502 or an empty answer the minute starts again.
func TestARestartBetweenPagesIsNoPageThatStays(t *testing.T) {
	const route = "GET /api/v1/questions/q_1/wait"
	for name, between := range map[string]http.HandlerFunc{
		"502":   func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "proxy", http.StatusBadGateway) },
		"empty": func(http.ResponseWriter, *http.Request) {},
	} {
		h, f := newCLIHarness(t), newFakeAPI(t)
		h.pair(f.srv.URL)
		f.firstTimes(12, route, func(w http.ResponseWriter, r *http.Request) {
			if f.called(route)%2 == 0 {
				between(w, r)
				return
			}
			foreignPages["sign-in page"](w, r)
		}, spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionDismissed})
		if _, errOut, code := h.run("wait", "q_1"); code != spec.ExitDismissed || len(h.sleeps) != 12 {
			t.Errorf("%s: exit %d after %d retries: %s", name, code, len(h.sleeps), errOut)
		}
	}
}

// A page in place of the first call, or of the call that picks the answer up,
// is waited out too, from the CLI and over MCP.
func TestPagesAroundAWaitAreWaitedOut(t *testing.T) {
	const sessions = "POST /api/v1/sessions"
	for name, page := range foreignPages {
		for _, down := range []string{sessions, ackCall} {
			setUp := func() (*cliHarness, *fakeAPI) {
				h, f := newCLIHarness(t), newFakeAPI(t)
				must(t, h.app(nil, nil).saveConfig(&Config{Server: f.srv.URL, MachineName: "vm-03"}, "machine-key"))
				f.answer(sessions, map[string]string{"session_key": "session-key"})
				f.answer(ackCall, map[string]bool{"ok": true})
				f.answer("GET /api/v1/questions/q_1/wait", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered,
					Answer: &spec.Response{ID: "r_1", Text: "ship it"}})
				f.firstTimes(3, down, page, map[string]string{"session_key": "session-key"})
				return h, f
			}
			h, f := setUp()
			if errOut, code := h.runLikeInstalled("wait", "q_1"); code != spec.ExitAnswered || f.called(down) != 4 {
				t.Errorf("%s, %s: exit %d after %d calls: %s", name, down, code, f.called(down), errOut)
			}
			h, f = setUp()
			b := h.mcpBackend()
			b.a.HTTP = newHTTPClient()
			got, err := b.Wait(t.Context(), "q_1", mcptools.MaxWait, nil)
			if out, ok := got.(spec.WaitOutput); err != nil || !ok || out.Status != spec.QuestionAnswered || f.called(down) != 4 {
				t.Errorf("%s, %s over MCP: %+v %v after %d calls", name, down, got, err, f.called(down))
			}
		}
	}
}
