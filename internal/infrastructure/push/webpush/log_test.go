package webpush

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

type refusing struct{}

func (refusing) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader("made-up words")), Header: http.Header{}}, nil
}

func TestTheLogHasTheCodeOfARefusedPush(t *testing.T) {
	s := defaultSender(t, Provider, &http.Client{Transport: refusing{}})
	_, err := s.Send(t.Context(), subscription(t, "https://fcm.googleapis.com/fcm/send/abc"), msg)
	if err == nil || !strings.Contains(err.Error(), "made-up words") || kernel.LogText(err) != "web push service answered 403" {
		t.Fatalf("the log has another text than the code: %v", err)
	}
}
