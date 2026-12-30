// Polling, stalled transfers and pickup retries on the test clock.
package cli

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestShortWaitDoesNotSpin(t *testing.T) {
	for _, id := range []string{"q_1", "p_1", "pr_1"} {
		t.Run(id, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newCLIHarness(t)
				h.pair("https://example.test")
				var stderr bytes.Buffer
				a := h.app(io.Discard, &stderr)
				a.Sleep = nil
				calls := 0
				a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
					calls++
					d, err := time.ParseDuration(r.URL.Query().Get("timeout") + "s")
					must(t, err)
					select {
					case <-r.Context().Done():
						return nil, r.Context().Err()
					case <-time.After(d + 10*time.Millisecond):
					}
					if id == "pr_1" {
						return agentResponse(`{"status":"waiting"}`), nil
					}
					return agentResponse(`{"status":"open","open":1}`), nil
				})}
				for _, limit := range []time.Duration{250 * time.Millisecond, 750 * time.Millisecond, 1250 * time.Millisecond, 0} {
					calls = 0
					start := time.Now()
					code := a.Run([]string{"wait", id, "--timeout", limit.String()})
					elapsed := time.Since(start)
					want, wantCalls := limit, 1
					if limit == 0 {
						want = 10 * time.Millisecond // one immediate check
					} else if id == "p_1" || id == "q_1" {
						// The last quarter is for reading partial answers or a deletion.
						want, wantCalls = limit-limit/4+10*time.Millisecond, 2
					}
					if code != spec.ExitStillOpen || calls != wantCalls || elapsed != want {
						t.Errorf("%d polls in %s for %s, exit %d: %s", calls, elapsed, limit, code, &stderr)
					}
				}
			})
		})
	}
}

func TestPostWaitKeepsFilesAcrossAckRetry(t *testing.T) {
	h := newCLIHarness(t)
	h.pair("https://example.test")
	var out, stderr bytes.Buffer
	a := h.app(&out, &stderr)
	file := responseFile(shaOf("x"), "report.html", "https://example.test/blob")
	state := mustJSON(t, allClosed(answered("1", file)))
	downloads, acks := 0, 0
	a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		switch r.Method + " " + r.URL.Path {
		case postAnswersCall:
			return agentResponse(string(state)), nil
		case "GET /blob":
			downloads++
			return agentResponse("x"), nil
		case ackCall:
			defer r.Body.Close()
			acks++
			if acks == 1 {
				res := agentResponse("unavailable")
				res.StatusCode = http.StatusServiceUnavailable
				return res, nil
			}
			return agentResponse(`{}`), nil
		default:
			t.Fatalf("unexpected request: %s", r.URL.Path)
			return nil, nil
		}
	})}
	code := a.Run([]string{"wait", "p_1"})
	if code != 0 || acks != 2 || downloads != 1 || !strings.Contains(out.String(), "report.html") {
		t.Errorf("exit %d, %d acks, %d downloads: %s", code, acks, downloads, &stderr)
	}
}

func TestStalledDownloadEndsWithoutCallerCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, _ := fakeApp(t)
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
		defer cancel()
		a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			reader, writer := io.Pipe()
			go func() {
				_, _ = writer.Write([]byte("x"))
				<-r.Context().Done()
				_ = writer.CloseWithError(r.Context().Err())
			}()
			return &http.Response{StatusCode: http.StatusOK, Body: reader}, nil
		})}
		_, err := a.download(ctx, "https://example.test/file", a.Cwd, "report.html", "")
		if ctx.Err() != nil || !kernel.Is(err, kernel.KindUnavailable) {
			t.Errorf("after 15 minutes without progress: caller=%v, download=%v", ctx.Err(), err)
		}
	})
}

// A server returns the answers it has when the hold ends. The client's
// deadline can expire first, even with a one-second hold on a one-second wait.
func TestFinitePostWaitReturnsPartialAnswers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, _ := fakeApp(t)
		state := mustJSON(t, stillOpen(answered("1")))
		polls, acks := 0, 0
		a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			switch r.Method + " " + r.URL.Path {
			case postAnswersCall:
				polls++
				d, err := time.ParseDuration(r.URL.Query().Get("timeout") + "s")
				must(t, err)
				select {
				case <-r.Context().Done():
					return nil, r.Context().Err()
				case <-time.After(d + 10*time.Millisecond):
					return agentResponse(string(state)), nil
				}
			case ackCall:
				defer r.Body.Close()
				acks++
				return agentResponse(`{}`), nil
			default:
				t.Fatalf("unexpected request: %s", r.URL.Path)
				return nil, nil
			}
		})}
		c := &client{a: a, server: "https://one.example"}
		start := time.Now()
		out, err := c.waitAnswers(t.Context(), "p_1", time.Second, false)
		must(t, err)
		if len(out.Items) != 2 || out.Items[0].Answer == nil || out.Items[0].Answer.ID != "r_1" || out.Open != 1 || acks != 1 {
			t.Errorf("got %d items, %d open, %d acknowledgements; want 2, 1, 1", len(out.Items), out.Open, acks)
		}
		if polls > 2 || time.Since(start) > time.Second {
			t.Errorf("%d polls in %v", polls, time.Since(start))
		}
	})
}

// An older server can send an empty reply as it shuts down. It must not
// inherit the synthetic open status from the cancelled hold.
func TestFinalPostReadRejectsAnEmptyReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, _, _ := fakeApp(t)
		a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.URL.Query().Get("timeout") == "0" {
				return agentResponse(`{}`), nil
			}
			<-r.Context().Done()
			return nil, r.Context().Err()
		})}
		c := &client{a: a, server: "https://one.example"}
		var out spec.PostAnswers
		_, err := c.pollAnswers(t.Context(), "post-answers", "p_1", pollWindow{deadline: time.Now().Add(time.Second), limited: true}, &out, &out.Status)
		if !kernel.Is(err, kernel.KindUnavailable) {
			t.Fatalf("empty final reply: got %v, want unavailable", err)
		}
	})
}
