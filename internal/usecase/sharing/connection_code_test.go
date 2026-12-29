package sharing

import (
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func TestConnectionCodesStayDistinct(t *testing.T) {
	s := NewService(Deps{Clock: kernel.NewFakeClock(time.Unix(1, 0))})
	ask := func() ConnectionRequestOutput {
		cryptotest.SetGlobalRandom(t, 1)
		out, err := s.RequestConnection(t.Context(), "Home", "", false)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	first := ask()
	// Replaying the same draw repeats the id too. Keep the first request under a different id.
	c := s.conns()
	c.requests["first"] = c.requests[first.ID]
	delete(c.requests, first.ID)
	if ask().Code == first.Code {
		t.Fatal("two requests got the same code")
	}
}
