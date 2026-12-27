// A truncated ticket after HTTP success is not a refusal to send the push.
package expopush

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"testing/iotest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

type lostTicket struct{ accepted int }

func (l *lostTicket) RoundTrip(r *http.Request) (*http.Response, error) {
	defer r.Body.Close()
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		return nil, err
	}
	l.accepted++
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF))}, nil
}

func TestLostTicketDoesNotRepeatAnAcceptedPush(t *testing.T) {
	post := &lostTicket{}
	s := New(Config{HTTPClient: &http.Client{Transport: post}, Sleep: func(context.Context, time.Duration) error { return nil }})
	if _, err := s.Send(t.Context(), json.RawMessage(goodToken), notify.Message{Title: "Question"}); err == nil {
		t.Fatal("lost ticket was not reported")
	}
	if post.accepted != 1 {
		t.Fatalf("provider accepted %d posts for one push", post.accepted)
	}
}
