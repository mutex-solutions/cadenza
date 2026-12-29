package account_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
)

const (
	day  = 24 * time.Hour
	poll = 10 * time.Minute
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

// process is a server process on e's database: a new one is a restart.
type process struct {
	*account.Service
	e      *testkit.Env
	ran    time.Duration
	paused []time.Duration
}

func start(e *testkit.Env, mode string, u account.Updates, change ...func(*account.Deps)) *process {
	d := account.Deps{Store: e.Store.Account(), Settings: e.Store.Settings(), Clock: e.Clock, Updates: u,
		Config: account.Config{UpdateCheck: mode}}
	for _, c := range change {
		c(&d)
	}
	p := &process{Service: account.NewService(d), e: e}
	account.UpdateTimes(p.Service, func() time.Duration { return p.ran }, func(_ context.Context, t time.Duration) error {
		p.paused = append(p.paused, t)
		p.ran += t
		return nil
	})
	return p
}

func asksFirst(d *account.Deps) { d.Config.UpdateCheckAsks = true }

// look is what the background job does once after a start, then every poll.
func (p *process) look() { account.LookForUpdate(p.Service, ctx, quiet) }

// prepare is what every start does before the server listens.
func (p *process) prepare(t *testing.T) {
	t.Helper()
	must(t, p.PrepareUpdateCheck(ctx))
}

// live lets the process run for t, looking at every poll.
func (p *process) live(t time.Duration) {
	for ; t > 0; t -= poll {
		p.ran += poll
		p.e.Clock.Advance(poll)
		p.look()
	}
}

func (p *process) check(t *testing.T) account.UpdateCheck {
	t.Helper()
	st, err := p.UpdateCheck(ctx)
	must(t, err)
	return st
}

func (p *process) turn(t *testing.T, owner kernel.OwnerID, on bool) account.UpdateCheck {
	t.Helper()
	st, err := p.SetUpdateCheck(ctx, owner, on)
	must(t, err)
	return st
}

func stored(t *testing.T, e *testkit.Env, key string) bool {
	t.Helper()
	_, err := e.Store.Settings().GetSetting(ctx, key)
	if err != nil && !kernel.Is(err, kernel.KindNotFound) {
		t.Fatal(err)
	}
	return err == nil
}

// sent fails unless n requests left so far.
func (f *fakeUpdates) sent(t *testing.T, n int, when string) {
	t.Helper()
	if len(f.ids) != n {
		t.Fatalf("%s: %d requests, want %d", when, len(f.ids), n)
	}
}

// Nothing leaves before the server ran for a day, at none of its looks. Admin
// and the log name the time. Off within that day means nothing ever left.
func TestUpdateCheckWaitsADayForItsFirstRequest(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	u := &fakeUpdates{result: "ok"}
	var said strings.Builder
	first := e.Clock.Now().Add(day)
	p := start(e, account.UpdateCheckOn, u)
	for range 3 {
		account.LookForUpdate(p.Service, ctx, slog.New(slog.NewTextHandler(&said, nil)))
	}
	if n := strings.Count(said.String(), "first_request="+first.UTC().Format("2006-01-02T15:04")); n != 1 || strings.Count(said.String(), "\n") != 1 {
		t.Errorf("the log names the first request %d times:\n%s", n, said.String())
	}
	if st := p.check(t); st.State != account.UpdateCheckOn || st.FirstAt != first.UnixMilli() || st.LastAt != 0 || len(st.Request) == 0 {
		t.Errorf("status before the first request: %+v", st)
	}
	p.live(day - poll)
	u.sent(t, 0, "within the first day")
	if st := p.turn(t, owner, false); st.FirstAt != 0 {
		t.Errorf("off, but it names a first request: %+v", st)
	}
	p.live(3 * day)
	u.sent(t, 0, "off")
	p.turn(t, owner, true)
	p.live(day - poll)
	u.sent(t, 0, "within the day after on")
	p.live(poll)
	u.sent(t, 1, "a day after on")
	if st := p.check(t); st.FirstAt != 0 || st.LastAt != e.Clock.Now().UnixMilli() {
		t.Errorf("status after the first request: %+v", st)
	}
}

// Time the server was not running is not part of the first day, and restarts
// don't lose what was.
func TestUpdateCheckCountsRunningTime(t *testing.T) {
	e := testkit.New(t)
	u := &fakeUpdates{result: "ok"}
	for range 3 { // starts that fail soon after: days pass, but hardly any with a switch
		p := start(e, account.UpdateCheckOn, u)
		p.look()
		p.live(poll)
		e.Clock.Advance(2 * day)
	}
	p := start(e, account.UpdateCheckOn, u)
	p.look()
	u.sent(t, 0, "six days after the first start")
	if st := p.check(t); st.FirstAt != e.Clock.Now().Add(day-3*poll).UnixMilli() {
		t.Errorf("first request at %v", time.UnixMilli(st.FirstAt).UTC())
	}
	p.live(day - 4*poll)
	u.sent(t, 0, "a poll before the day is over")
	p.live(poll)
	u.sent(t, 1, "after a day of running")
}

// A clock that is set right shortens neither the first day nor a later one.
func TestUpdateCheckAndAClockThatIsSet(t *testing.T) {
	for name, set := range map[string][]time.Duration{
		"forward":         {25 * time.Hour},
		"back":            {-1000 * time.Hour},
		"back and return": {-1000 * time.Hour, 1000 * time.Hour},
		"forward, back":   {1000 * time.Hour, -1000 * time.Hour},
	} {
		e := testkit.New(t)
		u := &fakeUpdates{result: "ok"}
		p := start(e, account.UpdateCheckOn, u)
		p.look()
		p.live(poll)
		for _, by := range set {
			e.Clock.Advance(by)
			p.live(poll)
		}
		u.sent(t, 0, name)
		p.live(day - time.Duration(len(set)+2)*poll)
		u.sent(t, 0, name+", still within the day")
		p.live(3 * poll) // back: the clock's day began a poll or two later
		u.sent(t, 1, name+", a day later")
	}
	e := testkit.New(t)
	u := &fakeUpdates{result: "ok"}
	p := start(e, account.UpdateCheckOn, u)
	p.look()
	p.live(day)
	u.sent(t, 1, "the first")
	e.Clock.Advance(-1000 * time.Hour)
	p.look()
	p.live(day - poll)
	u.sent(t, 1, "a clock that went back")
	p.live(poll)
	u.sent(t, 2, "a day after the clock went back")

	// 24 hours of running are not enough when the clock says less passed.
	e = testkit.New(t)
	u = &fakeUpdates{result: "ok"}
	p = start(e, account.UpdateCheckOn, u)
	p.look()
	p.live(day - time.Hour)
	e.Clock.Advance(-1000 * time.Hour)
	p.live(day - time.Hour)
	u.sent(t, 0, "46 hours of running, 23 by the clock")
	p.live(time.Hour + poll)
	u.sent(t, 1, "a day by the clock, too")
}

// In another database, or in a copy of this one, the day starts again, also
// with a request that is long due. The id stays.
func TestUpdateCheckWaitsADayInACopy(t *testing.T) {
	e := testkit.New(t)
	u := &fakeUpdates{result: "ok"}
	place, broken := "a", error(nil)
	in := func(d *account.Deps) { d.Place = func(context.Context) (string, error) { return place, broken } }
	p := start(e, account.UpdateCheckOn, u, in)
	p.look()
	p.live(day)
	u.sent(t, 1, "the original")
	e.Clock.Advance(9 * day)

	place = "b"
	p = start(e, account.UpdateCheckOn, u, in)
	p.look()
	if st := p.check(t); st.FirstAt != e.Clock.Now().Add(day).UnixMilli() || st.LastAt == 0 {
		t.Errorf("status of the copy: %+v", st)
	}
	p.live(day - poll)
	u.sent(t, 1, "the copy's first day")
	p.live(poll)
	u.sent(t, 2, "a day later")
	if u.ids[0] != u.ids[1] {
		t.Errorf("the copy got another id: %q", u.ids)
	}

	broken = errors.New("no such file")
	e.Clock.Advance(9 * day)
	var said strings.Builder
	account.LookForUpdate(p.Service, ctx, slog.New(slog.NewTextHandler(&said, nil)))
	u.sent(t, 2, "a database that can't be named")
	if !strings.Contains(said.String(), "no such file") {
		t.Errorf("log %q", said.String())
	}
}

// Off by default: no request and no id until an admin says yes. The first
// request waits its day after that, and a no is kept.
func TestUpdateCheckAsksAnAdminFirst(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	u := &fakeUpdates{result: "ok"}
	p := start(e, account.UpdateCheckOn, u, asksFirst)
	p.look()
	p.live(2 * day)
	if st := p.check(t); st.State != account.UpdateCheckAsk || st.FirstAt != 0 || len(st.Request) != 0 {
		t.Fatalf("nobody answered: %+v", st)
	}
	if stored(t, e, "update_check") {
		t.Fatal("an id before anybody said yes")
	}
	p.turn(t, owner, false)
	p.live(2 * day)
	if st := p.check(t); st.State != account.UpdateCheckOff || st.FirstAt != 0 {
		t.Fatalf("no: %+v", st)
	}
	u.sent(t, 0, "no")
	st := p.turn(t, owner, true)
	if st.State != account.UpdateCheckOn || st.FirstAt != e.Clock.Now().Add(day).UnixMilli() || len(st.Request) == 0 {
		t.Fatalf("the answer to yes: %+v", st)
	}
	p.live(day - poll)
	u.sent(t, 0, "the first day after yes")
	p.live(poll)
	u.sent(t, 1, "a day after yes")
}

// The preview shows the request at every log level that shows warnings, and
// neither makes an id nor starts the first day.
func TestUpdateCheckPreview(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	u := &fakeUpdates{result: "ok"}
	var said strings.Builder
	preview := start(e, account.UpdateCheckLog, u)
	preview.prepare(t)
	log := slog.New(slog.NewTextHandler(&said, &slog.HandlerOptions{Level: slog.LevelWarn}))
	if account.LookForUpdate(preview.Service, ctx, log) {
		t.Error("the preview looks again")
	}
	if !strings.Contains(said.String(), "id: 00000000-0000-0000-0000-000000000000") {
		t.Errorf("the preview: %q", said.String())
	}
	if st := preview.check(t); st.State != account.UpdateCheckLog || st.FirstAt != 0 || len(st.Request) != 0 {
		t.Errorf("status %+v", st)
	}
	if stored(t, e, "update_check") || stored(t, e, "update_check_wait") {
		t.Error("the preview stored something")
	}
	e.Clock.Advance(9 * day)
	p := start(e, account.UpdateCheckOn, u, asksFirst)
	p.look()
	p.turn(t, owner, true)
	p.live(day - poll)
	u.sent(t, 0, "yes after a preview")
	p.live(poll)
	u.sent(t, 1, "a day later")
}

// Every start that is off by the environment, in log mode or without a key
// ends the schedule: the next start with the check on waits a day.
func TestUpdateCheckStartsAnewAfterOff(t *testing.T) {
	for _, mode := range []string{account.UpdateCheckOff, account.UpdateCheckLog, "no key"} {
		e := testkit.New(t)
		u := &fakeUpdates{result: "ok"}
		p := start(e, account.UpdateCheckOn, u)
		p.look()
		p.live(day)
		off := start(e, mode, u)
		if mode == "no key" {
			off = start(e, account.UpdateCheckOn, nil)
		}
		off.prepare(t)
		off.look()
		e.Clock.Advance(9 * day)
		p = start(e, account.UpdateCheckOn, u)
		p.look()
		p.live(day - poll)
		u.sent(t, 1, "on after "+mode)
		p.live(poll)
		u.sent(t, 2, "a day after "+mode)
	}
}

// A start with the check off that can't end the schedule fails, so it is
// tried again: a later start with the check on would send at once.
func TestUpdateCheckOffMustBeStoredAtTheStart(t *testing.T) {
	for _, mode := range []string{account.UpdateCheckOff, account.UpdateCheckLog} {
		e := testkit.New(t)
		db, in := broken(e)
		u := &fakeUpdates{result: "ok"}
		p := start(e, account.UpdateCheckOn, u)
		p.look()
		p.live(day)
		e.Clock.Advance(9 * day)
		db.commit = errors.New("disk full")
		if err := start(e, mode, u, in).PrepareUpdateCheck(ctx); err == nil {
			t.Fatalf("%s: the start says that the schedule ended", mode)
		}
		db.commit = nil
		start(e, mode, u, in).prepare(t)
		p = start(e, account.UpdateCheckOn, u)
		p.prepare(t)
		p.look()
		p.live(day - poll)
		u.sent(t, 1, "on after "+mode)
	}
	// On needs nothing stored, so a full disk is no reason not to start.
	e := testkit.New(t)
	db, in := broken(e)
	db.commit = errors.New("disk full")
	start(e, account.UpdateCheckOn, &fakeUpdates{}, in).prepare(t)
}

// brokenStore fails in one of its places.
type brokenStore struct {
	account.Store
	begin, commit, action error
	before                func() // runs before each transaction
}

func (b *brokenStore) InTx(ctx context.Context, fn func(account.Repo) error) error {
	if b.before != nil {
		b.before()
	}
	if b.begin != nil {
		return b.begin
	}
	return b.Store.InTx(ctx, func(r account.Repo) error {
		return errors.Join(fn(brokenRepo{r, b}), b.commit) // an error rolls back
	})
}

func (b *brokenStore) GetSetting(ctx context.Context, key string) (string, error) {
	if b.begin != nil {
		return "", b.begin
	}
	return b.Store.GetSetting(ctx, key)
}

type brokenRepo struct {
	account.Repo
	b *brokenStore
}

func (r brokenRepo) AddAction(ctx context.Context, a *account.Action) error {
	if r.b.action != nil {
		return r.b.action
	}
	return r.Repo.AddAction(ctx, a)
}

func broken(e *testkit.Env) (*brokenStore, func(*account.Deps)) {
	b := &brokenStore{Store: e.Store.Account()}
	return b, func(d *account.Deps) { d.Store = b }
}

// lockedStore fails the test when a transaction changes the update check
// without the lock, or read it before it had the lock.
type lockedStore struct {
	account.Store
	t      *testing.T
	writes int
}

func (l *lockedStore) InTx(ctx context.Context, fn func(account.Repo) error) error {
	return l.Store.InTx(ctx, func(r account.Repo) error { return fn(&lockedRepo{Repo: r, l: l}) })
}

type lockedRepo struct {
	account.Repo
	l             *lockedStore
	locked, early bool
}

func (r *lockedRepo) LockOwner(ctx context.Context, owner kernel.OwnerID) error {
	r.locked = r.locked || owner == "update-check"
	return r.Repo.LockOwner(ctx, owner)
}

func (r *lockedRepo) GetSetting(ctx context.Context, key string) (string, error) {
	r.early = r.early || !r.locked
	return r.Repo.GetSetting(ctx, key)
}

func (r *lockedRepo) SetSetting(ctx context.Context, key, value string) error {
	r.l.t.Helper()
	if r.l.writes++; !r.locked || r.early {
		r.l.t.Errorf("%s = %s: locked %v, read before the lock %v", key, value, r.locked, r.early)
	}
	return r.Repo.SetSetting(ctx, key, value)
}

// Two servers on one Postgres database change the check one after the other:
// the arming, the claim, the answer, the switch and the end of the schedule.
func TestUpdateCheckChangesUnderItsLock(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	l := &lockedStore{Store: e.Store.Account(), t: t}
	in := func(d *account.Deps) { d.Store = l }
	u := &fakeUpdates{result: "ok"}
	p := start(e, account.UpdateCheckOn, u, in)
	p.look()
	p.live(day)
	u.sent(t, 1, "the first")
	p.turn(t, owner, false)
	p.turn(t, owner, true)
	before := l.writes
	start(e, "off", u, in).prepare(t)
	if l.writes != before+1 {
		t.Errorf("a start with the check off ended the schedule in %d writes, want 1", l.writes-before)
	}
}

// A database that stays away is one line in the log, not one every 10
// minutes, also in log mode, which then tries again.
func TestUpdateCheckWarnsOnceAboutTheDatabase(t *testing.T) {
	for _, mode := range []string{account.UpdateCheckOn, account.UpdateCheckLog} {
		e := testkit.New(t)
		db, in := broken(e)
		p := start(e, mode, &fakeUpdates{}, in)
		var said strings.Builder
		log := slog.New(slog.NewTextHandler(&said, nil))
		for i, down := range []bool{true, true, true, false, true, true} {
			db.begin = nil
			if down {
				db.begin = errors.New("no database")
			}
			again := account.LookForUpdate(p.Service, ctx, log)
			want := 1
			if i > 3 {
				want = 2
			}
			if n := strings.Count(said.String(), "did not answer"); n != want || (down && !again) {
				t.Fatalf("%s, look %d: %d warnings, want %d; looks again: %v", mode, i, n, want, again)
			}
		}
	}
}

// A request leaves only after its claim is stored: not when the commit fails,
// which is how a server learns that it lost its database. Time without a
// database doesn't count for the first day, either.
func TestUpdateCheckNeedsItsClaim(t *testing.T) {
	e := testkit.New(t)
	db, in := broken(e)
	u := &fakeUpdates{result: "ok"}
	p := start(e, account.UpdateCheckOn, u, in)
	p.look()
	p.live(day - poll)
	db.commit = errors.New("lost the writer lock")
	p.live(day)
	u.sent(t, 0, "no claim could be stored")
	db.commit = nil
	p.live(poll) // this look only sees that the database is back
	u.sent(t, 0, "the time without a database counted")
	p.live(poll)
	u.sent(t, 1, "the day is over")
}

// After its first day a server asks once a day, whatever restarts, and always
// with the same id. A failure waits for the next day too.
func TestUpdateCheckAsksOnceADay(t *testing.T) {
	e := testkit.New(t)
	u := &fakeUpdates{result: "unreachable"}
	p := start(e, account.UpdateCheckOn, u)
	p.look()
	p.live(day)
	for range 3 {
		start(e, account.UpdateCheckOn, u).look()
	}
	u.sent(t, 1, "after three starts")
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(u.ids[0]) {
		t.Fatalf("id %q", u.ids[0])
	}
	e.Clock.Advance(day - time.Second)
	start(e, account.UpdateCheckOn, u).look()
	u.sent(t, 1, "within the day")
	u.result, u.latest = "ok", "0.4.1"
	e.Clock.Advance(31 * time.Minute)
	p = start(e, account.UpdateCheckOn, u)
	p.look()
	u.sent(t, 2, "the next day")
	if u.ids[0] != u.ids[1] {
		t.Fatalf("another id: %q", u.ids)
	}
	if st := p.check(t); st.State != account.UpdateCheckOn || st.LastResult != "ok" || st.Latest != "0.4.1" ||
		st.LastAt != e.Clock.Now().UnixMilli() || !slices.Contains(st.Request, "id: "+u.ids[0]) {
		t.Fatalf("status %+v", st)
	}
}

// A good answer without a version takes the last one back; no answer doesn't.
func TestUpdateCheckForgetsAVersionTakenBack(t *testing.T) {
	e := testkit.New(t)
	u := &fakeUpdates{}
	p := start(e, account.UpdateCheckOn, u)
	p.look()
	for i, c := range []struct{ result, latest, want string }{
		{"ok", "1.2.3", "1.2.3"}, {"unreachable", "", "1.2.3"}, {"ok", "", ""},
	} {
		u.result, u.latest = c.result, c.latest
		p.live(day + 40*time.Minute)
		u.sent(t, i+1, "day")
		if st := p.check(t); st.Latest != c.want || st.LastResult != c.result {
			t.Errorf("after %+v: %+v", c, st)
		}
	}
}

// Whatever came back that is no version is called that, also in the log: the
// receiver may well have answered.
func TestUpdateCheckLogsWhatCameBack(t *testing.T) {
	e := testkit.New(t)
	p := start(e, account.UpdateCheckOn, &fakeUpdates{result: "http_500"})
	p.look()
	p.live(day - poll)
	p.ran += poll
	e.Clock.Advance(poll)
	var said strings.Builder
	account.LookForUpdate(p.Service, ctx, slog.New(slog.NewTextHandler(&said, nil)))
	if s := said.String(); !strings.Contains(s, "no version") || !strings.Contains(s, "result=http_500") || strings.Contains(s, "no answer") {
		t.Errorf("log %q", s)
	}
}

// A server that dies during a request has used up its day.
func TestUpdateCheckIsClaimedBeforeItLeaves(t *testing.T) {
	e := testkit.New(t)
	other := &fakeUpdates{result: "ok"}
	u := &fakeUpdates{result: "ok", asked: func() { start(e, account.UpdateCheckOn, other).look() }}
	p := start(e, account.UpdateCheckOn, u)
	p.look()
	p.live(day)
	u.sent(t, 1, "the first server")
	other.sent(t, 0, "the second")
}

// Off by the environment or without a key, nothing is sent or stored.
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
		p := start(e, c.mode, nil)
		if c.key {
			p = start(e, c.mode, u)
		}
		p.prepare(t)
		p.look()
		p.live(2 * day)
		if st := p.check(t); st.FirstAt != 0 || st.State != c.state || len(st.Request) > 0 {
			t.Errorf("%+v: %+v", c, st)
		}
		u.sent(t, 0, c.state)
		if stored(t, e, "update_check") || stored(t, e, "update_check_wait") {
			t.Errorf("%+v stored something", c)
		}
		_, err := p.SetUpdateCheck(ctx, owner, true)
		wantKind(t, err, kernel.KindConflict, "switching a fixed check")
	}
}

// switches is what the admins' log says of the switch, sorted.
func switches(t *testing.T, p *process) string {
	t.Helper()
	log, err := p.AdminLog(ctx, accessdomain.SingletonOwnerID)
	must(t, err)
	var said []string
	for _, a := range log.Items {
		if a.Action == "update-check" {
			said = append(said, a.Detail)
		}
	}
	slices.Sort(said)
	return strings.Join(said, " ")
}

// Off in the web app holds across restarts and keeps the id; the admins' log
// says who switched it, once. On again waits a day, whatever was due.
func TestUpdateCheckSwitch(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	u := &fakeUpdates{result: "ok"}
	p := start(e, account.UpdateCheckOn, u)
	p.look()
	p.live(day)
	for range 2 {
		if st := p.turn(t, owner, false); st.State != account.UpdateCheckOff {
			t.Fatalf("state %q", st.State)
		}
	}
	e.Clock.Advance(2 * day)
	p = start(e, account.UpdateCheckOn, u)
	p.look()
	u.sent(t, 1, "off")
	if st := p.turn(t, owner, true); st.State != account.UpdateCheckOn || st.FirstAt != e.Clock.Now().Add(day).UnixMilli() {
		t.Fatalf("on again: %+v", st)
	}
	p.live(day - poll)
	u.sent(t, 1, "the day after on")
	p.live(poll)
	u.sent(t, 2, "a day after on")
	if u.ids[0] != u.ids[1] {
		t.Fatalf("another id: %q", u.ids)
	}
	if said := switches(t, p); said != "off on" {
		t.Fatalf("log %q", said)
	}
}

// The switch, its schedule and the log entry are stored together or not at
// all, and a second try does all of it.
func TestUpdateCheckSwitchIsAllOrNothing(t *testing.T) {
	for _, on := range []bool{true, false} {
		for name, fail := range map[string]func(*brokenStore, error){
			"action": func(b *brokenStore, err error) { b.action = err },
			"commit": func(b *brokenStore, err error) { b.commit = err },
		} {
			e := testkit.New(t)
			owner, _ := e.Owner(t)
			db, in := broken(e)
			u := &fakeUpdates{result: "ok"}
			p := start(e, account.UpdateCheckOn, u, in)
			p.look()
			if on {
				p.turn(t, owner, false)
			}
			before, said := p.check(t), switches(t, p)
			fail(db, errors.New("disk full"))
			if _, err := p.SetUpdateCheck(ctx, owner, on); err == nil {
				t.Fatalf("%s, %v: no error", name, on)
			}
			fail(db, nil)
			if st := p.check(t); st.State != before.State || st.FirstAt != before.FirstAt || switches(t, p) != said {
				t.Errorf("%s, %v: half stored: %+v, log %q", name, on, st, switches(t, p))
			}
			want := map[bool]string{true: "off on", false: "off"}[on]
			if st := p.turn(t, owner, on); (st.State == account.UpdateCheckOn) != on || (st.FirstAt > 0) != on || switches(t, p) != want {
				t.Errorf("%s, %v: the second try: %+v, log %q", name, on, st, switches(t, p))
			}
		}
	}
}

// signalLock tells when somebody has to wait for it.
type signalLock struct {
	sync.Mutex
	waits chan struct{}
}

func (l *signalLock) Lock() {
	if !l.TryLock() {
		l.waits <- struct{}{}
		l.Mutex.Lock()
	}
}

// The switch waits for a request on its way, so that none leaves once it
// says off, and the answer that comes back doesn't switch it on again.
func TestUpdateCheckSwitchWaitsForTheRequest(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	leaving, answer, switched := make(chan struct{}), make(chan struct{}), make(chan account.UpdateCheck, 1)
	u := &fakeUpdates{result: "ok", latest: "0.4.1", asked: func() { close(leaving); <-answer }}
	p := start(e, account.UpdateCheckOn, u)
	lock := &signalLock{waits: make(chan struct{})}
	account.UpdateLock(p.Service, lock)
	p.look()
	p.live(day - poll)
	go p.live(poll)
	<-leaving
	go func() {
		st, _ := p.SetUpdateCheck(ctx, owner, false)
		switched <- st
	}()
	select {
	case <-lock.waits:
	case st := <-switched:
		t.Fatalf("the switch did not wait: %+v", st)
	}
	close(answer)
	if st := <-switched; st.State != account.UpdateCheckOff || st.LastResult != "ok" || st.Latest != "0.4.1" {
		t.Errorf("%+v", st)
	}
	if len(p.paused) != 0 {
		t.Errorf("it waited for another server, too: %v", p.paused)
	}
}

// Two servers on one database, while Postgres moves from one to the other:
// an off in the new one is seen by the old one's claim.
func TestUpdateCheckOffBeforeTheOldServersClaim(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	db, in := broken(e)
	u := &fakeUpdates{result: "ok"}
	old, next := start(e, account.UpdateCheckOn, u, in), start(e, account.UpdateCheckOn, u)
	old.look()
	old.live(day - poll)
	db.before = func() { // the old server is about to claim
		db.before = nil
		if st := next.turn(t, owner, false); st.State != account.UpdateCheckOff {
			t.Errorf("%+v", st)
		}
	}
	old.live(poll)
	u.sent(t, 0, "off before the claim")
}

// An off while the old server's request is on its way waits until it must be
// over, also when it is asked again, and the late answer changes neither the
// switch nor the schedule.
func TestUpdateCheckOffDuringTheOldServersRequest(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	u := &fakeUpdates{result: "ok"}
	old, next := start(e, account.UpdateCheckOn, u), start(e, account.UpdateCheckOn, u)
	u.asked = func() {
		next.ran = 4 * time.Second
		account.UpdateTimes(next.Service, func() time.Duration { return next.ran }, func(_ context.Context, d time.Duration) error {
			next.paused = append(next.paused, d)
			if len(next.paused) < 3 {
				return context.Canceled // the admin's browser went away
			}
			next.ran += d
			return nil
		})
		// Neither server says off, whatever else is asked for in between.
		underWay := func(when string) {
			t.Helper()
			if _, err := next.SetUpdateCheck(ctx, owner, false); err == nil {
				t.Errorf("%s: off was confirmed while the request is on its way", when)
			}
			for name, p := range map[string]*process{"new": next, "old": old} {
				if st := p.check(t); st.State != account.UpdateCheckOn {
					t.Errorf("%s: the %s server says %q while the request is on its way", when, name, st.State)
				}
			}
		}
		underWay("off")
		next.turn(t, owner, true)
		start(e, account.UpdateCheckOff, u).prepare(t)
		underWay("off, on, a start that is off, off")
		if st := next.turn(t, owner, false); st.State != account.UpdateCheckOff {
			t.Errorf("%+v", st)
		}
	}
	old.look()
	old.live(day)
	u.sent(t, 1, "before off")
	if want := []time.Duration{7 * time.Second, 7 * time.Second, 7 * time.Second}; !slices.Equal(next.paused, want) {
		t.Errorf("off waited %v, want %v", next.paused, want)
	}
	if st := next.check(t); st.State != account.UpdateCheckOff || st.FirstAt != 0 || st.LastResult != "ok" {
		t.Errorf("after the late answer: %+v", st)
	}
	old.live(2 * day)
	u.sent(t, 1, "after off")

	// Another request leaves only once the one before is over.
	u.asked = nil
	must(t, e.Store.Settings().SetSetting(ctx, "update_check_off", ""))
	must(t, e.Store.Settings().SetSetting(ctx, "update_check_wait", `{"armed_at":1,"next_at":2,"sender":"the server before"}`))
	soon := start(e, account.UpdateCheckOn, u)
	soon.look()
	u.sent(t, 1, "beside the old server's request")
	soon.ran = 11 * time.Second
	soon.look()
	u.sent(t, 2, "once it is over")

	// A server that started long after the request knows that it is over.
	late := start(e, account.UpdateCheckOn, u)
	must(t, e.Store.Settings().SetSetting(ctx, "update_check_off", ""))
	must(t, e.Store.Settings().SetSetting(ctx, "update_check_wait", `{"armed_at":1,"next_at":2,"sender":"a server that died"}`))
	late.ran = time.Minute
	late.turn(t, owner, false)
	if len(late.paused) != 0 {
		t.Errorf("waited %v for a request that is over", late.paused)
	}
}
