// A wait whose process stood still past its deadline: the answer that came
// meanwhile is still picked up, and one that ends without an answer says so.
package cli

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// pausedCase is what one kind of id is told while it waits and after.
type pausedCase struct{ open, answered string }

var pausedCases = map[string]pausedCase{
	"q_1":  {`{"question":"q_1","status":"open"}`, `{"question":"q_1","status":"answered","answer":{"id":"r_1","kind":"answer","choice":"Blue"}}`},
	"p_1":  {`{"post":"p_1","thread":"t_1","status":"open","open":1,"items":[]}`, `{"post":"p_1","thread":"t_1","status":"closed","open":0,"items":[{"question":"q_1","status":"answered","answer":{"id":"r_1","kind":"answer","choice":"Blue"}}]}`},
	"pr_1": {`{"status":"waiting","request_id":"pr_1"}`, `{"status":"published","link":"https://example.test/p/Blue"}`},
}

// waitPaused runs a wait whose first poll comes back ten minutes late: cut off
// by its deadline, or with the state from before. after answers what follows.
func waitPaused(t *testing.T, id, limit string, cutOff bool, after func(*http.Request) (*http.Response, error)) (code, later int, took time.Duration, printed string) {
	t.Helper()
	h := newCLIHarness(t)
	h.pair("https://example.test")
	var out, stderr bytes.Buffer
	a := h.app(&out, &stderr)
	a.Sleep = nil
	polls := 0
	a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/ack") {
			return agentResponse(`{}`), nil
		}
		if polls++; polls > 1 {
			return after(r)
		}
		time.Sleep(10 * time.Minute) // the process is stopped: no timer of its own runs meanwhile
		if cutOff {
			return nil, r.Context().Err()
		}
		return agentResponse(pausedCases[id].open), nil
	})}
	start := time.Now()
	code = a.Run([]string{"wait", id, "--timeout", limit})
	return code, polls - 1, time.Since(start) - 10*time.Minute, out.String()
}

func TestAWaitThatStoodStillPastItsDeadlineReadsOnceMore(t *testing.T) {
	for id, says := range pausedCases {
		for _, limit := range []string{"20s", "5m", "599.5s"} {
			for how, cutOff := range map[string]bool{"cut off": true, "an old state": false} {
				t.Run(id+" "+limit+" "+how, func(t *testing.T) {
					synctest.Test(t, func(t *testing.T) {
						code, later, _, out := waitPaused(t, id, limit, cutOff, func(r *http.Request) (*http.Response, error) {
							if got := r.URL.Query().Get("timeout"); got != "0" {
								t.Errorf("the last read is held for %s s", got)
							}
							return agentResponse(says.answered), nil
						})
						if code != spec.ExitAnswered || later != 1 || !strings.Contains(out, "Blue") {
							t.Errorf("exit %d after %d more reads: %s", code, later, out)
						}
					})
				})
			}
		}
	}
}

// The last read is one, and bounded: a server that doesn't answer it, or
// still has no answer, ends the wait as before.
func TestTheLastReadAfterAPauseIsBounded(t *testing.T) {
	for id, says := range pausedCases {
		for how, after := range map[string]func(*http.Request) (*http.Response, error){
			"still open": func(*http.Request) (*http.Response, error) { return agentResponse(says.open), nil },
			"no answer": func(r *http.Request) (*http.Response, error) {
				<-r.Context().Done()
				return nil, r.Context().Err()
			},
		} {
			t.Run(id+" "+how, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					code, later, took, out := waitPaused(t, id, "5m", true, after)
					if code != spec.ExitStillOpen || later != 1 || took > 5*time.Second {
						t.Errorf("exit %d after %d more reads and %s: %s", code, later, took, out)
					}
				})
			})
		}
	}
}

// Exit 2 says that the wait stopped, not that nobody answered, and what to run.
func TestAWaitThatStopsSaysWhatToDoNext(t *testing.T) {
	for id, want := range map[string][]string{
		"q_1":  {"stopped waiting", "without collecting an answer", "`cadenza inbox`", "`cadenza wait q_1`"},
		"p_1":  {"stopped waiting", "`cadenza inbox`", "`cadenza wait p_1`"},
		"pr_1": {"stopped waiting", "`cadenza wait pr_1`"},
	} {
		t.Run(id, func(t *testing.T) {
			h := newCLIHarness(t)
			h.pair("https://example.test")
			var out, stderr bytes.Buffer
			a := h.app(&out, &stderr)
			a.HTTP = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) { return agentResponse(pausedCases[id].open), nil })}
			if code := a.Run([]string{"wait", id, "--timeout", "0"}); code != spec.ExitStillOpen {
				t.Fatalf("exit %d: %s", code, &stderr)
			}
			for _, part := range want {
				if !strings.Contains(out.String(), part) {
					t.Errorf("%q is missing in %s", part, &out)
				}
			}
		})
	}
}
