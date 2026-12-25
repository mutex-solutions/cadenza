package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// downTwice makes route answer a proxy's 502 two times, then as before.
func (f *fakeAPI) downTwice(route string) {
	f.mu.Lock()
	then := f.routes[route]
	f.mu.Unlock()
	f.handle(route, func(w http.ResponseWriter, r *http.Request) {
		if f.called(route) <= 2 {
			http.Error(w, "<html>proxy</html>", http.StatusBadGateway)
			return
		}
		then(w, r)
	})
}

// An open that waits goes on through a restart at each of its calls, from the
// CLI and over MCP. Without --wait it says at once that the server is away.
func TestOpenThatWaitsOutlastsARestart(t *testing.T) {
	const sessions, list = "POST /api/v1/sessions", "GET /api/v1/artifacts"
	read, request := "GET "+openPath, "POST "+openPath+"/request"
	setUp := func(t *testing.T, down string) (*cliHarness, *fakeAPI) {
		h, f := newCLIHarness(t), newFakeAPI(t)
		must(t, h.app(io.Discard, io.Discard).saveConfig(&Config{Server: f.srv.URL, MachineName: "vm-03"}, "machine-key"))
		f.answer(sessions, map[string]string{"session_key": "session-key"})
		f.answer(list, spec.ArtifactList{Artifacts: []spec.ArtifactEntry{{ID: openID, Title: "Copy rules"}}})
		askOnly(f)
		f.answer("GET /api/v1/access-requests/ar_1/wait", spec.OpenRequestOutput{Status: spec.OpenExpired, RequestID: "ar_1"})
		f.downTwice(down)
		return h, f
	}
	for _, down := range []string{sessions, list, read, request} {
		t.Run(down, func(t *testing.T) {
			h, _ := setUp(t, down)
			out, errOut, code := h.run("open", "Copy rules", "--wait")
			if code != spec.ExitNotAllowed || !strings.Contains(out, spec.OpenExpired) || len(h.sleeps) != 2 || strings.Count(errOut, "retrying") != 1 {
				t.Errorf("with --wait: exit %d after %d retries: %s %s", code, len(h.sleeps), out, errOut)
			}
			h, _ = setUp(t, down)
			if _, _, code := h.run("open", "Copy rules"); code != spec.ExitUnreachable || len(h.sleeps) != 0 {
				t.Errorf("without --wait: exit %d after %d retries", code, len(h.sleeps))
			}
			h, _ = setUp(t, down)
			got, err := h.mcpBackend().Open(t.Context(), mcptools.OpenArgs{Artifact: "Copy rules", Seconds: 45})
			if res, ok := got.(mcptools.Opened); err != nil || !ok || res.Status != spec.OpenExpired || len(h.sleeps) != 2 {
				t.Errorf("over MCP: %+v %v after %d retries", got, err, len(h.sleeps))
			}
		})
	}
}

// The plan check goes on through a restart, also at its first calls.
func TestPlanCheckOutlastsARestart(t *testing.T) {
	const sessions, post = "POST /api/v1/sessions", "POST /api/v1/posts"
	for _, down := range []string{sessions, post} {
		h, f := newCLIHarness(t), newFakeAPI(t)
		must(t, h.app(io.Discard, io.Discard).saveConfig(&Config{Server: f.srv.URL, MachineName: "vm-03"}, "machine-key"))
		f.answer(sessions, map[string]string{"session_key": "session-key"})
		f.answer(post, spec.ShowOutput{ThreadID: "t_1", PostID: "p_1", QuestionID: "q_1", Version: 1})
		f.answer("GET /api/v1/questions/q_1/wait", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered,
			Answer: &spec.Response{ID: "r_1", Verdict: spec.VerdictApprove}})
		f.answer(ackCall, map[string]bool{"ok": true})
		f.downTwice(down)
		in, _ := json.Marshal(map[string]any{"session_id": "sess-1", "tool_input": map[string]string{"plan": "1. Ship"}})
		var out, errOut strings.Builder
		a := h.app(&out, &errOut)
		a.Stdin = strings.NewReader(string(in))
		if code := a.Run([]string{"plan-check"}); code != spec.ExitOK || !strings.Contains(out.String(), "allow") || len(h.sleeps) != 2 {
			t.Errorf("%s: exit %d after %d retries: %s %s", down, code, len(h.sleeps), out.String(), errOut.String())
		}
	}
}

// What the first calls of an open spend on a server that is away counts
// against its --timeout, to read and to edit.
func TestOpenKeepsItsTimeoutThroughAnOutage(t *testing.T) {
	for _, edit := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			a, _, _ := fakeApp(t)
			a.Sleep = nil // the clock of the test bubble moves instead
			asked := 0
			a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				code, body := http.StatusOK, `{"status":"waiting","request_id":"ar_1","wants":"edit"}`
				switch {
				case r.Method == http.MethodPost:
					if asked++; asked <= 2 {
						code, body = http.StatusBadGateway, "<html>proxy</html>"
					}
				case strings.HasSuffix(r.URL.Path, "/wait"):
					if got := r.URL.Query().Get("timeout"); got != "7" {
						t.Errorf("3 of 10 s were spent on retries, yet it waits %s s more", got)
					}
					body = `{"status":"expired","request_id":"ar_1"}`
				default:
					code, body = http.StatusForbidden, `{"error":{"kind":"forbidden","message":"ask"}}`
				}
				return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
			})}
			const wait = 10 * time.Second
			c := &client{a: a, server: "https://one.example", sessionKey: "s"}
			out, err := mcptools.OpenFor(t.Context(), newOpener(c, wait, ""), mcptools.Ask{Ref: openID, Edit: edit, Wait: wait})
			if err != nil || out.Status != spec.OpenExpired {
				t.Errorf("edit %v: %+v %v", edit, out, err)
			}
		})
	}
}
