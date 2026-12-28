package notify_test

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

// pairFor pairs a machine for one account and returns its key.
func pairFor(t *testing.T, e *testkit.Env, who kernel.OwnerID, name string) string {
	t.Helper()
	start, err := e.Access.PairStart(ctx, name, access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	noErr(t, err)
	_, err = e.Access.PairApprove(ctx, who, start.Code, name)
	noErr(t, err)
	poll, err := e.Access.PairPoll(ctx, start.PairID, start.Secret)
	noErr(t, err)
	return poll.MachineKey
}

// An account whose push address never answers has hundreds of questions to
// send again. Another account's question still goes out in the same round, and
// the round ends in time for the next one.
func TestOneAccountsRetriesLeaveRoomForAnothers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := testkit.New(t)
		owner, _ := e.Public(t)
		bob, _ := e.Member(t, "bob@example.com", "member")
		push := &tarpit{}
		svc := notify.NewService(notify.Deps{Repo: e.Store.Notify(), Senders: []notify.Sender{push}, Describe: usecase.Describer(e.Library, e.Sharing),
			Counter: e.Library, Clock: e.Clock, Log: slog.New(slog.DiscardHandler)})
		tickets := func(who kernel.OwnerID, endpoint string, n int) {
			t.Helper()
			d, err := svc.Register(ctx, who, "", notify.DeviceInput{Provider: notify.ProviderWebPush, Token: json.RawMessage(`{"endpoint":"` + endpoint + `"}`)})
			noErr(t, err)
			_, a := e.Session(t, pairFor(t, e, who, endpoint), "s-"+endpoint)
			q, err := e.Library.Ask(ctx, a, library.AskInput{Title: "Plan", Text: "Ship?", Waiting: true, RetryID: "ask"})
			noErr(t, err)
			for i := range n {
				e.Clock.Advance(time.Millisecond)
				noErr(t, e.Store.Notify().CreateNotification(ctx, &notifydomain.Entry{ID: fmt.Sprintf("n_%s%d", who, i), Owner: who, DeviceID: d.DeviceID,
					Provider: notify.ProviderWebPush, Kind: notifydomain.KindQuestion, ThreadID: q.ThreadID, QuestionID: q.QuestionID, Attempt: 1,
					Status: notifydomain.StatusFailed, CreatedAt: e.Clock.Now()}))
			}
		}
		tickets(owner, "https://push.test/tarpit", 300)
		tickets(bob, "https://push.test/bob", 1)
		e.Clock.Advance(time.Minute)
		start := time.Now()
		noErr(t, svc.Tick(ctx))
		if n := push.reached(); n != 1 {
			t.Errorf("the other account's question went out %d times, want once", n)
		}
		if took := time.Since(start); took > notify.TickEvery {
			t.Errorf("one round took %v, longer than the %v between two", took, notify.TickEvery)
		}
	})
}
