package account_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"regexp"
	"runtime"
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

// aDayOn makes the id and lets the first request's day pass.
func aDayOn(e *testkit.Env, s *account.Service) {
	startOnce(s)
	e.Clock.Advance(24 * time.Hour)
}

// Nothing leaves in the first day, whatever restarts, and Admin and the log
// name the time. Off within that day means that nothing ever left.
func TestUpdateCheckWaitsADayForItsFirstRequest(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	u := &fakeUpdates{result: "ok"}
	var said strings.Builder
	first := e.Clock.Now().Add(24 * time.Hour)
	for range 3 {
		account.LookForUpdate(updateServer(e, account.UpdateCheckOn, u), ctx, slog.New(slog.NewTextHandler(&said, nil)))
	}
	if n := strings.Count(said.String(), "first_request="+first.UTC().Format("2006-01-02T15:04")); n != 1 || strings.Count(said.String(), "\n") != 1 {
		t.Errorf("the log names the first request %d times:\n%s", n, said.String())
	}
	s := updateServer(e, account.UpdateCheckOn, u)
	st, err := s.UpdateCheck(ctx)
	must(t, err)
	if st.State != account.UpdateCheckOn || st.FirstAt != first.UnixMilli() || st.LastAt != 0 || len(st.Request) == 0 {
		t.Errorf("status before the first request: %+v", st)
	}
	e.Clock.Advance(24*time.Hour - time.Second)
	startOnce(s)
	if len(u.ids) != 0 {
		t.Fatal("a request left within the first day")
	}
	st, err = s.SetUpdateCheck(ctx, owner, false)
	must(t, err)
	if st.FirstAt != 0 {
		t.Errorf("off, but it names a first request: %+v", st)
	}
	e.Clock.Advance(72 * time.Hour)
	startOnce(s)
	if len(u.ids) != 0 {
		t.Fatal("a request left after the switch was off")
	}
}

// A clock that was years ahead when the id was made doesn't bring the first
// request forward once it is right.
func TestUpdateCheckWaitsADayAfterTheClockWentBack(t *testing.T) {
	e := testkit.New(t)
	u := &fakeUpdates{result: "ok"}
	s := updateServer(e, account.UpdateCheckOn, u)
	startOnce(s)
	e.Clock.Advance(-1000 * time.Hour)
	aDayOn(e, s)
	if len(u.ids) != 0 {
		t.Fatal("a request left when the clock went back")
	}
	startOnce(s)
	if len(u.ids) != 1 {
		t.Fatalf("%d requests a day later, want 1", len(u.ids))
	}
}

// Off by default: no request and no id until an admin says yes. The first
// request waits its day after that, and a no is kept.
func TestUpdateCheckAsksAnAdminFirst(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	u := &fakeUpdates{result: "ok"}
	s := account.NewService(account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Clock: e.Clock, Updates: u,
		Config: account.Config{UpdateCheck: account.UpdateCheckOn, UpdateCheckAsks: true}})
	is := func(state string, first int64, asked int) {
		t.Helper()
		startOnce(s)
		st, err := s.UpdateCheck(ctx)
		must(t, err)
		if st.State != state || st.FirstAt != first || len(u.ids) != asked {
			t.Fatalf("%+v and %d requests, want %s, %d and %d", st, len(u.ids), state, first, asked)
		}
	}
	aDayOn(e, s)
	is(account.UpdateCheckAsk, 0, 0)
	if _, err := e.Store.Settings().GetSetting(ctx, "update_check"); !kernel.Is(err, kernel.KindNotFound) {
		t.Fatalf("an id before anybody said yes: %v", err)
	}
	_, err := s.SetUpdateCheck(ctx, owner, false)
	must(t, err)
	aDayOn(e, s)
	is(account.UpdateCheckOff, 0, 0)
	first := e.Clock.Now().Add(24 * time.Hour).UnixMilli()
	st, err := s.SetUpdateCheck(ctx, owner, true)
	must(t, err)
	if st.State != account.UpdateCheckOn || st.FirstAt != first || len(st.Request) == 0 {
		t.Fatalf("the answer to yes: %+v", st)
	}
	is(account.UpdateCheckOn, first, 0)
	e.Clock.Advance(24 * time.Hour)
	is(account.UpdateCheckOn, 0, 1)
}

// noDatabase fails while down.
type noDatabase struct {
	account.Settings
	down bool
}

func (d *noDatabase) GetSetting(ctx context.Context, key string) (string, error) {
	if d.down {
		return "", errors.New("no database")
	}
	return d.Settings.GetSetting(ctx, key)
}

// A database that stays away is one line in the log, not one every 10 minutes.
func TestUpdateCheckWarnsOnceAboutTheDatabase(t *testing.T) {
	e := testkit.New(t)
	db := &noDatabase{Settings: e.Store.Settings()}
	s := account.NewService(account.Deps{Store: e.Store.Account(), Settings: db, Clock: e.Clock, Updates: &fakeUpdates{},
		Config: account.Config{UpdateCheck: account.UpdateCheckOn}})
	var said strings.Builder
	log := slog.New(slog.NewTextHandler(&said, nil))
	for i, down := range []bool{true, true, true, false, true, true} {
		db.down = down
		account.LookForUpdate(s, ctx, log)
		want := 1
		if i > 3 {
			want = 2
		}
		if n := strings.Count(said.String(), "did not answer"); n != want {
			t.Fatalf("look %d: %d warnings, want %d", i, n, want)
		}
	}
}

// After its first day a server asks once a day, whatever restarts, and always
// with the same id. A failure waits for the next day too.
func TestUpdateCheckAsksOnceADay(t *testing.T) {
	e := testkit.New(t)
	u := &fakeUpdates{result: "unreachable"}
	aDayOn(e, updateServer(e, account.UpdateCheckOn, u))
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
	aDayOn(e, updateServer(e, account.UpdateCheckOn, u))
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
		aDayOn(e, s)
		startOnce(s)
		st, err := s.UpdateCheck(ctx)
		must(t, err)
		if len(u.ids) != 0 || st.FirstAt != 0 || st.State != c.state || (len(st.Request) > 0) != (c.state == account.UpdateCheckLog) {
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
	aDayOn(e, s)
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

// waitsInSwitch reports whether a goroutine waits for the lock in
// switchUpdateCheck. Only then has the switch come as far as it can.
func waitsInSwitch() bool {
	stacks := make([]byte, 1<<20)
	for _, g := range strings.Split(string(stacks[:runtime.Stack(stacks, true)]), "\n\n") {
		if strings.Contains(g, "[sync.Mutex.Lock") && strings.Contains(g, ".switchUpdateCheck(") {
			return true
		}
	}
	return false
}

// The switch waits for a request on its way, so that none leaves once it
// says off, and the answer that comes back doesn't switch it on again.
func TestUpdateCheckSwitchWaitsForTheRequest(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	leaving, answer, switched := make(chan struct{}), make(chan struct{}), make(chan account.UpdateCheck, 1)
	u := &fakeUpdates{result: "ok", latest: "0.4.1", asked: func() { close(leaving); <-answer }}
	s := updateServer(e, account.UpdateCheckOn, u)
	aDayOn(e, s)
	go startOnce(s)
	<-leaving
	go func() {
		st, _ := s.SetUpdateCheck(ctx, owner, false)
		switched <- st
	}()
	for !waitsInSwitch() {
		if len(switched) > 0 {
			t.Fatal("the switch did not wait")
		}
		runtime.Gosched()
	}
	close(answer)
	if st := <-switched; st.State != account.UpdateCheckOff || st.LastResult != "ok" || st.Latest != "0.4.1" {
		t.Errorf("%+v", st)
	}
}
