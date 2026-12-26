// A slow account should not make another miss the quiet-hours summary tick.
package notify_test

import (
	"context"
	"encoding/json"
	"strconv"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/notifydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/notify"
)

type summarySender struct {
	tarpit
	arrival chan time.Time
}

func (s *summarySender) Send(ctx context.Context, token json.RawMessage, msg notify.Message) (notify.Result, error) {
	if string(token) == `"fast"` {
		s.arrival <- time.Now()
	}
	return s.tarpit.Send(ctx, token, msg)
}

func TestSummaryReachesAnotherAccountWithinOneTick(t *testing.T) {
	e := testkit.New(t)
	a, _ := e.Public(t)
	b, _ := e.Member(t, "other@example.org", account.RoleMember)
	base := e.Store.Notify()
	for _, owner := range []kernel.OwnerID{a, b} {
		if err := base.CreateNotification(ctx, &notifydomain.Entry{ID: kernel.NewID("n"), Owner: owner,
			Kind: notifydomain.KindQuestion, Status: notifydomain.StatusHeld, CreatedAt: e.Clock.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	owners, err := base.HeldOwners(ctx)
	if err != nil || len(owners) != 2 {
		t.Fatalf("held owners: %v, %v", owners, err)
	}
	sender := &summarySender{arrival: make(chan time.Time, 1)}
	svc := quietService(base, sender, e.Clock)
	add := func(owner kernel.OwnerID, token string) {
		if _, err := svc.Register(ctx, owner, "", notify.DeviceInput{Provider: sender.Provider(), Token: json.RawMessage(token)}); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 7 {
		add(owners[0], `"tarpit`+strconv.Itoa(i)+`"`)
	}
	add(owners[1], `"fast"`)
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		if err := svc.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
		select {
		case at := <-sender.arrival:
			if elapsed := at.Sub(start); elapsed >= notify.TickEvery {
				t.Errorf("healthy account waited %v behind another account", elapsed)
			}
		default:
			t.Fatal("no summary for healthy account")
		}
	})
}
