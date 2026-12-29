package cli

// A wait that hears its artifact was deleted: the owner may undo that.

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// What the server says to one poll.
const (
	pollDeleted    = "deleted"
	pollDeletedOld = "deleted, without the reason"
	pollOpen       = "open"
	pollAnswered   = "answered"
	pollDown       = "down"
)

// pollsOf makes f answer the polls of route one after the other.
func (f *fakeAPI) pollsOf(t *testing.T, route string, polls []string, whenOpen, whenAnswered any) {
	f.handle(route, func(w http.ResponseWriter, _ *http.Request) {
		n := f.called(route)
		if n > len(polls) {
			t.Errorf("poll %d", n)
			n = len(polls)
		}
		body := spec.ErrorBody{Kind: string(kernel.KindNotFound), Message: "the owner deleted the artifact"}
		switch polls[n-1] {
		case pollOpen:
			_ = json.NewEncoder(w).Encode(whenOpen)
			return
		case pollAnswered:
			_ = json.NewEncoder(w).Encode(whenAnswered)
			return
		case pollDown:
			http.Error(w, "proxy", http.StatusBadGateway)
			return
		case pollDeleted:
			body.Reason = kernel.ReasonDeleted
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(spec.Error{Error: body})
	})
}

func TestAWaitAsksOnceMoreAfterADelete(t *testing.T) {
	for _, wait := range []struct {
		id, route    string
		open, answer any
	}{
		{"q_1", "GET /api/v1/questions/q_1/wait", spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionOpen},
			spec.WaitOutput{QuestionID: "q_1", Status: spec.QuestionAnswered, Answer: &spec.Response{ID: "r_1", Text: "yes"}}},
		{"p_1", postAnswersCall, stillOpen(), allClosed(answered("1"))},
	} {
		for _, c := range []struct {
			name   string
			polls  []string
			code   int
			pauses []time.Duration
		}{
			{"undone", []string{pollDeleted, pollAnswered}, spec.ExitAnswered, []time.Duration{undoOffered}},
			{"really deleted", []string{pollDeleted, pollDeleted}, spec.ExitNotFound, []time.Duration{undoOffered}},
			{"deleted and undone twice", []string{pollDeleted, pollOpen, pollDeleted, pollAnswered}, spec.ExitAnswered, []time.Duration{undoOffered, undoOffered}},
			{"server away meanwhile", []string{pollDeleted, pollDown, pollDeleted}, spec.ExitNotFound, []time.Duration{undoOffered, waitRetryInitial}},
			{"old server", []string{pollDeletedOld}, spec.ExitNotFound, nil},
		} {
			for _, over := range []string{"cli", "mcp"} {
				t.Run(wait.id+"/"+c.name+"/"+over, func(t *testing.T) {
					h, f := newCLIHarness(t), newFakeAPI(t)
					h.pair(f.srv.URL)
					f.answer("GET /api/v1/version", spec.Version{Features: []string{spec.FeatureQuestions}})
					f.answer(ackCall, map[string]bool{"ok": true})
					f.pollsOf(t, wait.route, c.polls, wait.open, wait.answer)
					if over == "cli" {
						_, errOut, code := h.run("wait", wait.id, "--timeout", "10m")
						if code != c.code || code == spec.ExitNotFound && !strings.Contains(errOut, "the owner deleted the artifact") {
							t.Errorf("exit %d, want %d: %s", code, c.code, errOut)
						}
					} else if _, err := h.mcpBackend().Wait(t.Context(), wait.id, 10*time.Minute, nil); (err == nil) != (c.code == spec.ExitAnswered) || err != nil && !kernel.Is(err, kernel.KindNotFound) {
						t.Errorf("over MCP: %v", err)
					}
					if n := f.called(wait.route); n != len(c.polls) || !slices.Equal(h.sleeps, c.pauses) {
						t.Errorf("%d polls with pauses %v, want %d with %v", n, h.sleeps, len(c.polls), c.pauses)
					}
				})
			}
		}
	}
}

// When a wait asks again after a delete, and how long the server may hold that
// call: at its timeout if that comes first, and not at all, since the server
// waited for an undo itself. A wait with no time left doesn't say it retries.
func TestWhenAWaitAsksAgainAfterADelete(t *testing.T) {
	const gone, open, dismissed = `{"error":{"kind":"not_found","message":"deleted","reason":"deleted"}}`,
		`{"status":"open"}`, `{"status":"dismissed"}`
	closed, stillOpen := `{"status":"closed"}`, `{"status":"open","open":1}`
	for _, id := range []string{"q_1", "p_1"} {
		for _, c := range []struct {
			timeout string
			said    []string // what the server says, call by call
			calls   []string // when each came, and how long it may be held
			ends    bool     // with the state; else as deleted
			retries bool
		}{
			{"10m", []string{gone, open, dismissed}, []string{"0s 25", "10s 0", "10s 25"}, true, true},
			{"5s", []string{gone, dismissed}, []string{"0s 5", "5s 0"}, true, true},
			{"0", []string{gone}, []string{"0s 0"}, false, false},
		} {
			t.Run(id+" "+c.timeout, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					a, _, errOut := fakeApp(t)
					a.Sleep = nil // the clock of the test bubble moves instead
					began := time.Now()
					var calls []string
					a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
						calls = append(calls, time.Since(began).String()+" "+r.URL.Query().Get("timeout"))
						said := c.said[min(len(calls), len(c.said))-1]
						if id == "p_1" {
							said = map[string]string{open: stillOpen, dismissed: closed, gone: gone}[said]
						}
						code := http.StatusOK
						if said == gone {
							code = http.StatusNotFound
						}
						return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(said))}, nil
					})}
					limit, forever, err := parseTimeout(c.timeout)
					must(t, err)
					cl := &client{a: a, server: "http://cadenza.test", sessionKey: "k"}
					if id == "p_1" {
						_, err = cl.waitAnswers(t.Context(), id, limit, forever)
					} else {
						_, err = cl.waitAnswer(t.Context(), id, limit, forever)
					}
					if (err == nil) != c.ends || !slices.Equal(calls, c.calls) {
						t.Errorf("calls %q, want %q: %v", calls, c.calls, err)
					}
					if strings.Contains(errOut.String(), "retrying") != c.retries {
						t.Errorf("it says %q", errOut.String())
					}
				})
			})
		}
	}
}

func TestShortWaitSeesDeletionAtDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newCLIHarness(t)
		h.pair("https://example.test")
		var stderr strings.Builder
		a := h.app(io.Discard, &stderr)
		a.Sleep = nil
		a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.URL.Query().Get("timeout") != "0" {
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
			return &http.Response{StatusCode: http.StatusNotFound, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"error":{"kind":"not_found","reason":"deleted","message":"the owner deleted the artifact"}}`))}, nil
		})}
		start := time.Now()
		code := a.Run([]string{"wait", "q_1", "--timeout", "2s"})
		if code != spec.ExitNotFound || !strings.Contains(stderr.String(), "the owner deleted the artifact") || time.Since(start) > 2*time.Second {
			t.Fatalf("after %v: exit %d, error %v", time.Since(start), code, stderr.String())
		}
	})
}
