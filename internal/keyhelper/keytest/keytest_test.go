package keytest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func TestIdentityKeepsTheStrongerWarning(t *testing.T) {
	id := keytest.NewIdentity(1)
	for _, step := range []struct{ fresh, want keywire.Admin }{
		{keywire.AdminNo, keywire.AdminNo}, {keywire.AdminUnknown, keywire.AdminUnknown}, {keywire.AdminNo, keywire.AdminUnknown},
		{keywire.AdminYes, keywire.AdminYes}, {keywire.AdminUnknown, keywire.AdminYes},
	} {
		if got, err := id.RememberAdmin(step.fresh); err != nil || got != step.want {
			t.Errorf("after %s: %s, %v, want %s", step.fresh, got, err, step.want)
		}
	}
	full := errors.New("disk full")
	id.SaveErr = full
	if got, err := id.RememberAdmin(keywire.AdminNo); !errors.Is(err, full) || got != "" {
		t.Errorf("a warning that can't be kept: %q, %v", got, err)
	}
}

func TestIdentityPairsWithOneServerAndOnlyOverHTTPS(t *testing.T) {
	id, home := keytest.NewIdentity(1), keywire.Context{Server: "https://cadenza.example.com", Account: "o_1", Machine: "m_1"}
	id.SaveErr = errors.New("disk full")
	if _, err := id.Pair(home); !errors.Is(err, id.SaveErr) || id.Paired() {
		t.Errorf("a pairing that can't be kept: %v, paired %v", err, id.Paired())
	}
	id.SaveErr = nil
	if _, err := id.Pair(keywire.Context{Server: "http://cadenza.example.com"}); !errors.Is(err, keyhelper.ErrNotHTTPS) {
		t.Errorf("without TLS: %v", err)
	}
	if _, err := id.Pair(home); err != nil || id.Context() != home {
		t.Errorf("%v, %+v", err, id.Context())
	}
	if _, err := id.Pair(home); err != nil {
		t.Errorf("the same server again: %v", err)
	}
	if _, err := id.Pair(keywire.Context{Server: "http://x"}); !errors.Is(err, keyhelper.ErrNotHTTPS) {
		t.Errorf("paired, and without TLS: %v", err)
	}
}

func TestSealedBytesComeOnce(t *testing.T) {
	relay := &keytest.Relay{ID: "kr_1", Reply: keyhelper.CheckReply{State: "live", Sealed: []byte("sealed")}}
	first, err := relay.Check(context.Background(), "kr_1", 0, 0)
	again, err2 := relay.Check(context.Background(), "kr_1", 0, 0)
	if err != nil || err2 != nil || string(first.Sealed) != "sealed" || again.Sealed != nil || again.State != "live" {
		t.Errorf("first %+v %v, again %+v %v", first, err, again, err2)
	}
	if _, err := relay.Check(context.Background(), "kr_2", 0, 0); !errors.Is(err, keyhelper.ErrGone) {
		t.Errorf("an unknown request: %v", err)
	}
	permit := keytest.NewPermit([]byte("sealed"))
	if got := <-permit.Sealed(); string(got) != "sealed" {
		t.Errorf("%q", got)
	}
	if got, ok := <-permit.Sealed(); ok || got != nil {
		t.Errorf("a second time: %q", got)
	}
}

// A lease that ended stays ended, also after a new one.
func TestPermitStartsANewLease(t *testing.T) {
	permit := keytest.NewPermit(nil)
	if permit.Allowed() == nil {
		t.Error("allowed before anybody allowed it")
	}
	permit.Allow()
	old, err := permit.Lease()
	if err != nil {
		t.Fatal(err)
	}
	permit.Pause()
	permit.Allow()
	if fresh, err := permit.Lease(); err != nil || fresh.Err() != nil || old.Err() == nil {
		t.Errorf("fresh %v, old %v", err, old.Err())
	}
	permit.Finish(keyhelper.Ending{Reason: "stop"})
	permit.Finish(keyhelper.Ending{Reason: "exit"})
	if e := <-permit.Ended(); e.Reason != "stop" || permit.Allowed() == nil {
		t.Errorf("%+v", e)
	}
}

func TestUseCountsByTicket(t *testing.T) {
	use, ctx := &keytest.Use{Limit: 2}, context.Background()
	first, _ := use.Start(ctx, ctx)
	second, err := use.Start(ctx, ctx)
	if err != nil {
		t.Fatal(err)
	}
	second(200)
	first(500)
	if uses, last := use.Total(); uses != 2 || last != 200 {
		t.Errorf("%d uses, last %d", uses, last)
	}
	if _, err := use.Start(ctx, ctx); !errors.Is(err, keyhelper.ErrLimit) {
		t.Errorf("over the limit: %v", err)
	}
}
