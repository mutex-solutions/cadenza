package account_test

import (
	"context"
	"io"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

// fakeUpdates records the requests; asked runs inside each one.
type fakeUpdates struct {
	result, latest string
	ids            []string
	asked          func()
}

func (f *fakeUpdates) Ask(_ context.Context, id, _ string) (string, string) {
	f.ids = append(f.ids, id)
	if f.asked != nil {
		f.asked()
	}
	return f.result, f.latest
}

func (f *fakeUpdates) Request(id, mode string) []string {
	return []string{"GET ?mode=" + mode, "id: " + id}
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// updateServer is a server process on e's database: a new one is a restart.
func updateServer(e *testkit.Env, mode string, u account.Updates) *account.Service {
	return account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Clock: e.Clock, Updates: u,
		Config: account.Config{UpdateCheck: mode}})
}

// startOnce is the background job's first look after a start.
func startOnce(s *account.Service) { account.LookForUpdate(s, ctx, quiet) }

// The first request leaves at the first start, then one a day, whatever
// restarts, and always with the same id. A failure waits for the next day too.
func TestUpdateCheckAsksOnceADay(t *testing.T) {
	e := testkit.New(t)
	u := &fakeUpdates{result: "unreachable"}
	for range 3 {
		startOnce(updateServer(e, account.UpdateCheckOn, u))
	}
	if len(u.ids) != 1 || !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(u.ids[0]) {
		t.Fatalf("after three starts: %q", u.ids)
	}
	e.Clock.Advance(24*time.Hour - time.Second)
	startOnce(updateServer(e, account.UpdateCheckOn, u))
	if len(u.ids) != 1 {
		t.Fatal("asked again within the day")
	}
	u.result, u.latest = "ok", "0.4.1"
	e.Clock.Advance(31 * time.Minute)
	startOnce(updateServer(e, account.UpdateCheckOn, u))
	if len(u.ids) != 2 || u.ids[0] != u.ids[1] {
		t.Fatalf("the next day: %q", u.ids)
	}
	st, err := updateServer(e, account.UpdateCheckOn, u).UpdateCheck(ctx)
	must(t, err)
	if st.State != account.UpdateCheckOn || st.LastResult != "ok" || st.Latest != "0.4.1" || st.LastAt != e.Clock.Now().UnixMilli() ||
		!slices.Contains(st.Request, "id: "+u.ids[0]) {
		t.Fatalf("status %+v", st)
	}
	// A clock that was years ahead at one check doesn't end the checks.
	e.Clock.Advance(-1000 * time.Hour)
	startOnce(updateServer(e, account.UpdateCheckOn, u))
	if len(u.ids) != 3 {
		t.Fatal("no request after the clock went back")
	}
}

// A server that dies during a request has used up its day.
func TestUpdateCheckIsClaimedBeforeItLeaves(t *testing.T) {
	e := testkit.New(t)
	other := &fakeUpdates{result: "ok"}
	u := &fakeUpdates{result: "ok", asked: func() { startOnce(updateServer(e, account.UpdateCheckOn, other)) }}
	startOnce(updateServer(e, account.UpdateCheckOn, u))
	if len(u.ids) != 1 || len(other.ids) != 0 {
		t.Fatalf("%d and %d requests, want 1 and 0", len(u.ids), len(other.ids))
	}
}

// Off by the environment, in log mode or without a key, nothing is sent;
// off or without a key, there is not even an id.
func TestUpdateCheckNeverAsks(t *testing.T) {
	for _, c := range []struct {
		mode, state string
		key         bool
	}{
		{account.UpdateCheckOff, account.UpdateCheckEnvOff, true},
		{"", account.UpdateCheckEnvOff, true},
		{account.UpdateCheckOn, account.UpdateCheckNoKey, false},
		{account.UpdateCheckLog, account.UpdateCheckNoKey, false},
		{account.UpdateCheckLog, account.UpdateCheckLog, true},
	} {
		e := testkit.New(t)
		owner, _ := e.Owner(t)
		u := &fakeUpdates{result: "ok"}
		s := updateServer(e, c.mode, nil)
		if c.key {
			s = updateServer(e, c.mode, u)
		}
		startOnce(s)
		st, err := s.UpdateCheck(ctx)
		must(t, err)
		if len(u.ids) != 0 || st.State != c.state || (len(st.Request) > 0) != (c.state == account.UpdateCheckLog) {
			t.Errorf("%+v: %d requests, %+v", c, len(u.ids), st)
		}
		if _, err := e.Store.Settings().GetSetting(ctx, "update_check"); (err == nil) != (c.state == account.UpdateCheckLog) {
			t.Errorf("%+v: stored state: %v", c, err)
		}
		_, err = s.SetUpdateCheck(ctx, owner, true)
		wantKind(t, err, kernel.KindConflict, "switching a fixed check")
	}
}

// Off in the web app holds across restarts and keeps the id; the admins' log
// says who switched it, once.
func TestUpdateCheckSwitch(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	u := &fakeUpdates{result: "ok"}
	s := updateServer(e, account.UpdateCheckOn, u)
	startOnce(s)
	for range 2 {
		st, err := s.SetUpdateCheck(ctx, owner, false)
		must(t, err)
		if st.State != account.UpdateCheckOff {
			t.Fatalf("state %q", st.State)
		}
	}
	e.Clock.Advance(48 * time.Hour)
	startOnce(updateServer(e, account.UpdateCheckOn, u))
	if len(u.ids) != 1 {
		t.Fatal("asked while off")
	}
	st, err := s.SetUpdateCheck(ctx, owner, true)
	must(t, err)
	if st.State != account.UpdateCheckOn {
		t.Fatalf("state %q", st.State)
	}
	startOnce(updateServer(e, account.UpdateCheckOn, u))
	if len(u.ids) != 2 || u.ids[0] != u.ids[1] {
		t.Fatalf("after on again: %q", u.ids)
	}
	log, err := s.AdminLog(ctx)
	must(t, err)
	var said []string
	for _, a := range log.Items {
		if a.Action == "update-check" {
			said = append(said, a.Detail)
		}
	}
	slices.Sort(said)
	if strings.Join(said, " ") != "off on" {
		t.Fatalf("log %q", said)
	}
}

// The switch waits for a request on its way, so that none leaves once it
// says off, and the answer that comes back doesn't switch it on again.
func TestUpdateCheckSwitchWaitsForTheRequest(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	leaving, answer, switched := make(chan struct{}), make(chan struct{}), make(chan account.UpdateCheck, 1)
	u := &fakeUpdates{result: "ok", latest: "0.4.1", asked: func() { close(leaving); <-answer }}
	s := updateServer(e, account.UpdateCheckOn, u)
	go startOnce(s)
	<-leaving
	go func() {
		st, _ := s.SetUpdateCheck(ctx, owner, false)
		switched <- st
	}()
	select {
	case <-switched:
		t.Error("the switch did not wait")
	default:
	}
	close(answer)
	if st := <-switched; st.State != account.UpdateCheckOff || st.LastResult != "ok" || st.Latest != "0.4.1" {
		t.Errorf("%+v", st)
	}
}
