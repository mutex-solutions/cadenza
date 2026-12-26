package notify_test

import (
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// Mai leaves Ana's artifact and comes back by its open link, again and again
// in half a minute. Ana's phone says once that Mai can open it, not every time.
func TestComingBackByALinkAgainAndAgainRingsOnce(t *testing.T) {
	w := setupTeam(t, librarydomain.RoleView)
	w.phone(t, w.ana, "2")
	link, err := w.Sharing.MakeShareLink(ctx, w.ana, w.plan, sharing.ShareLinkInput{Role: librarydomain.RoleView, SendID: "press-0001"})
	noErr(t, err)
	sub := w.Bus.SubscribeTo(w.ana, 100)
	defer sub.Close()
	const times = 10
	comeBack := func() {
		x, err := w.Library.Resolve(ctx, library.Caller{Account: w.mai}, w.plan, librarydomain.RoleView)
		noErr(t, err)
		noErr(t, w.Sharing.Leave(ctx, x))
		w.Clock.Advance(time.Second)
		drain(t, w.Env, sub)
		_, err = w.Sharing.AcceptShareLink(ctx, w.mai, link.Address, "")
		noErr(t, err)
		w.Clock.Advance(time.Second)
		drain(t, w.Env, sub)
	}
	for range times {
		comeBack()
	}
	rang := 0
	for _, m := range w.Push.Messages() {
		if strings.Contains(m.Title, "can now open") {
			rang++
		}
	}
	if rang != 1 {
		t.Errorf("Mai came back %d times in half a minute, and Ana's phone rang %d times", times, rang)
	}
	w.Clock.Advance(24 * time.Hour)
	before := len(w.Push.Messages())
	comeBack()
	if len(w.Push.Messages()) != before+1 {
		t.Error("the first visit the next day did not ring once")
	}
}
