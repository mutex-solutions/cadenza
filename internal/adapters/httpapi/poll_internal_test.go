package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

func TestImmediatePollReadsOnceWithoutSubscribing(t *testing.T) {
	bus := eventlog.NewBus(0)
	a := &API{d: Deps{Bus: bus}, streamBase: t.Context()}
	r := httptest.NewRequest(http.MethodGet, "/?timeout=0", nil)
	w := httptest.NewRecorder()
	reads := 0
	err := a.holdUntilDecided(w, r, "owner", held{}, func(context.Context) (any, bool, error) {
		reads++
		if n := bus.Len(); n != 0 {
			t.Errorf("immediate poll opened %d subscriptions", n)
		}
		return "open", true, nil
	})
	if err != nil || reads != 1 || w.Body.String() != "\"open\"\n" {
		t.Fatalf("poll: %d reads, body %q, error %v", reads, w.Body, err)
	}
}
