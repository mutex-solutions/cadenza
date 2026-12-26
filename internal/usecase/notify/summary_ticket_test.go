// A lost ticket is not grounds to resend a summary on the next tick either.
package notify_test

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"testing/iotest"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/expopush"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

type lostSummaryTicket struct{ posts int }

func (s *lostSummaryTicket) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	s.posts++
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))}, nil
}

func TestLostTicketDoesNotRequeueSummary(t *testing.T) {
	e, owner, _ := quietWithHeld(t, false)
	post := &lostSummaryTicket{}
	sender := expopush.New(expopush.Config{HTTPClient: &http.Client{Transport: post}, MaxRetries: -1})
	svc := quietService(e.Store.Notify(), sender, e.Clock)
	if _, err := svc.Register(ctx, owner, "", notify.DeviceInput{Provider: sender.Provider(), Token: json.RawMessage(`"ExpoPushToken[phone]"`)}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := svc.Tick(ctx); err != nil {
			t.Fatal(err)
		}
		e.Clock.Advance(notify.TickEvery)
	}
	if post.posts != 1 {
		t.Fatalf("accepted %d copies of the summary", post.posts)
	}
}
