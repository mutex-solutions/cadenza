// The last fraction of a wait should not turn into a loop of immediate requests.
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

func TestWaitFractionDoesNotSpin(t *testing.T) {
	for _, id := range []string{"q_1", "p_1", "pr_1"} {
		t.Run(id, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a, _, _ := fakeApp(t)
				a.Sleep = nil
				calls := 0
				a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
					calls++
					hold, err := strconv.Atoi(r.URL.Query().Get("timeout"))
					must(t, err)
					// On the virtual clock the server holds as requested and the trip takes 10 ms.
					<-time.After(time.Duration(hold)*time.Second + 10*time.Millisecond)
					body := `{"status":"open","open":1}`
					if id == "pr_1" {
						body = `{"status":"waiting"}`
					}
					return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
				})}
				c := &client{a: a, server: "http://cadenza.test", sessionKey: "k"}
				limit, forever, err := parseTimeout("25.4s")
				must(t, err)
				switch id {
				case "q_1":
					_, err = c.waitAnswer(t.Context(), id, limit, forever)
				case "p_1":
					_, err = c.waitAnswers(t.Context(), id, limit, forever)
				case "pr_1":
					_, err = c.waitShare(t.Context(), id, limit, forever)
				}
				must(t, err)
				if calls > 2 {
					t.Errorf("%d polls for 25.4s; want one hold and at most one final check", calls)
				}
			})
		})
	}
}
