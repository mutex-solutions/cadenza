// A finite wait should neither spin through its last fraction of a second nor sit on a stalled poll.
package cli

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestWaitDoesNotSpinAtTheDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, _ := fakeApp(t)
		calls := 0
		a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			hold, err := strconv.Atoi(r.URL.Query().Get("timeout"))
			must(t, err)
			select {
			case <-r.Context().Done():
				return nil, r.Context().Err()
			case <-time.After(time.Duration(hold)*time.Second + 10*time.Millisecond):
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"status":"open"}`))}, nil
			}
		})}
		c := &client{a: a, server: "https://one.example"}
		_, _ = c.waitAnswer(t.Context(), "q_1", 1400*time.Millisecond, false)
		if calls > 2 {
			t.Errorf("%d polls for a 1.4s wait, want at most two", calls)
		}
	})
}

func TestWaitBoundsAStalledPoll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, _ := fakeApp(t)
		a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		})}
		c := &client{a: a, server: "https://one.example"}
		start := time.Now()
		out, err := c.waitAnswer(t.Context(), "q_1", time.Second, false)
		if err != nil || out.Status != "open" || out.QuestionID != "q_1" {
			t.Errorf("after timeout: %+v, %v", out, err)
		}
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Errorf("one-second wait took %v on a stalled poll", elapsed)
		}
	})
}

func TestFinitePollBudgets(t *testing.T) {
	for _, kind := range []string{"post", "share", "access"} {
		t.Run(kind, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a, _, _ := fakeApp(t)
				want := []string{"1"}
				if kind == "post" {
					want = append(want, "0") // one unheld read for partial answers
				}
				calls := 0
				a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
					calls++
					if h := r.URL.Query().Get("timeout"); calls > len(want) || h != want[calls-1] {
						t.Errorf("poll %d sent timeout %s, want sequence %v", calls, h, want)
					}
					<-r.Context().Done()
					return nil, r.Context().Err()
				})}
				c := &client{a: a, server: "https://one.example"}
				start := time.Now()
				const budget = 300 * time.Millisecond
				switch kind {
				case "post":
					_, _ = c.waitAnswers(t.Context(), "p_1", budget, false)
				case "share":
					_, _ = c.waitShare(t.Context(), "pr_1", budget, false)
				case "access":
					_, _ = (&cliOpener{c: c}).RequestState(t.Context(), "ar_1", budget)
				}
				if time.Since(start) != budget || calls != len(want) {
					t.Fatalf("%d polls in %v, want %d in %v", calls, time.Since(start), len(want), budget)
				}
			})
		})
	}
}

func TestBackoffDoesNotStartAPollAfterTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, _ := fakeApp(t)
		a.Sleep = nil
		calls := 0
		a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) { calls++; return nil, io.ErrUnexpectedEOF })}
		c := &client{a: a, server: "https://one.example"}
		_, _ = c.waitAnswer(t.Context(), "q_1", time.Second, false)
		if calls != 1 {
			t.Errorf("%d polls despite exhausted budget", calls)
		}
	})
}
