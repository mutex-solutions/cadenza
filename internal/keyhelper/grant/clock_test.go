package grant_test

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/grant"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// A time that carries Go's own clock is compared by it, and that one stands
// still while the computer sleeps.
func TestTheTimeOfDayIsNothingElse(t *testing.T) {
	if now := grant.NewClock().Now(); now != now.Round(0) || time.Since(now).Abs() > time.Minute {
		t.Errorf("now is %v", now)
	}
}

// Where the helper runs the system says how long, and it goes on.
func TestAwakeCanBeRead(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("the helper doesn't run here")
	}
	c := grant.NewClock()
	first := c.Awake()
	time.Sleep(20 * time.Millisecond)
	if d := c.Awake() - first; first <= 0 || first > 10*365*24*time.Hour || d < 10*time.Millisecond || d > time.Minute {
		t.Errorf("awake for %v, and %v more after 20 ms", first, d)
	}
}

// The system's own file has the time since the start, sleep included.
func TestAwakeCountsFromTheStartOfTheComputer(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux has the file to compare with")
	}
	c := grant.NewClock()
	before := c.Awake()
	raw, err := os.ReadFile("/proc/uptime")
	if err != nil {
		t.Fatal(err)
	}
	after := c.Awake()
	seconds, err := strconv.ParseFloat(strings.Fields(string(raw))[0], 64)
	if err != nil {
		t.Fatal(err)
	}
	up, near := time.Duration(seconds*float64(time.Second)), 20*time.Millisecond // the file rounds
	if up < before-near || up > after+near {
		t.Errorf("%v to %v, and the system says %v", before, after, up)
	}
}

// stuck is a system that doesn't say how long it runs.
type stuck struct{ keyhelper.Clock }

func (stuck) Awake() time.Duration { return 1<<63 - 1 }

func TestNoClockNoRequest(t *testing.T) {
	id := keytest.NewIdentity(1)
	if _, err := id.Pair(home); err != nil {
		t.Fatal(err)
	}
	m := grant.NewManager(grant.Deps{ID: id, Clock: stuck{grant.NewClock()},
		Facts: func(context.Context) keywire.Admin { return keywire.AdminNo }})
	wantWhy(t, "ask", m.Do(t.Context(), keywire.Control{Op: "ask", Profile: "npm"}), false, "clock")
}

// Five seconds between the two clocks is a clock being corrected; more is one
// that was set. A computer that slept moves both.
func TestTheRequestEndsByEitherClock(t *testing.T) {
	const s = time.Second
	for _, at := range []string{"asked", "waiting", "live"} {
		each(t, map[string]struct {
			day, awake time.Duration
			why        string // empty: it goes on
		}{
			"nothing":                      {0, 0, ""},
			"the clock five seconds ahead": {5 * s, 0, ""},
			"the clock five seconds back":  {-5 * s, 0, ""},
			"the clock more ahead":         {5*s + 1, 0, "clock"},
			"the clock more back":          {-5*s - 1, 0, "clock"},
			"the clock an hour back":       {-time.Hour, 0, "clock"},
			"a short sleep":                {590 * s, 590 * s, ""},
			"a long sleep":                 {600 * s, 600 * s, "deadline"},
			"only the day is over":         {600 * s, 596 * s, "deadline"},
			"only the other is over":       {596 * s, 600 * s, "deadline"},
		}, func(t *testing.T, w *world, x struct {
			day, awake time.Duration
			why        string
		}) {
			c := w.connect()
			id := bring(c, at)
			w.clock.add(x.day, x.awake)
			if at == "live" && x.why != "" {
				// At once, before anything looked at the clock again.
				wantWhy(t, "open", w.connect().do("open", id), false, "closed")
				if err := w.m.Open(t.Context(), id, nopConn{}); err == nil {
					t.Error("a connection is let in after the end")
				}
			}
			time.Sleep(time.Second)
			if x.why == "" {
				w.wantEnds()
				wantWhy(t, "end", c.do("end", id), true, "exit")
				return
			}
			w.wantEnds(x.why)
			wantWhy(t, "end", c.do("end", id), true, x.why)
			w.wantFree()
		})
	}
}

// bring takes a request as far as it says.
func bring(c *conn, state string) (id string) {
	if state == "live" {
		asked, _ := c.live()
		return asked.ID
	}
	id = c.mustAsk().ID
	if state == "waiting" {
		c.waiting(id)
	}
	return id
}

func TestTheRequestEndsAtItsDeadlineToTheSecond(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		time.Sleep(300 * time.Millisecond) // the signed times are whole seconds
		c := w.connect()
		asked, waited := c.live()
		r, err := keywire.ParseRequest([]byte(asked.Request))
		if err != nil {
			t.Fatal(err)
		}
		if waited.Deadline != r.Deadline || r.Deadline != r.Asked+600 {
			t.Errorf("deadline %d, signed %d after %d", waited.Deadline, r.Deadline, r.Asked)
		}
		time.Sleep(time.Until(time.Unix(r.Deadline, 0)) - 1)
		wantWhy(t, "just before", w.connect().do("open", asked.ID), true, "")
		w.wantEnds()
		time.Sleep(time.Nanosecond)
		w.wantEnds("deadline")
		w.wantWiped()
	})
}

// napping sleeps for a minute between its two readings, once.
type napping struct {
	*clock
	nap bool
}

func (n *napping) Now() time.Time {
	now := n.clock.Now()
	if n.nap {
		n.nap = false
		n.add(time.Minute, time.Minute)
	}
	return now
}

func TestASleepBetweenTheTwoReadings(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		n := &napping{clock: w.clock}
		m := grant.NewManager(grant.Deps{ID: w.id, Relay: w, Clock: n, Issue: keytest.Issue, Watch: w.watch, Secret: w.secret,
			Facts: func(context.Context) keywire.Admin { return keywire.AdminNo }})
		asked, out := m.Do(t.Context(), keywire.Control{Op: "ask", Profile: "npm"}), make(chan keywire.Reply, 1)
		go func() { out <- m.Do(t.Context(), keywire.Control{Op: "wait", ID: asked.ID}) }()
		synctest.Wait()
		w.permit.sealed <- seal(t, asked.Request)
		wantWhy(t, "wait", <-out, true, "")
		synctest.Wait()
		n.nap = true
		wantWhy(t, "open", m.Do(t.Context(), keywire.Control{Op: "open", ID: asked.ID}), true, "")
		m.Do(t.Context(), keywire.Control{Op: "end", ID: asked.ID})
	})
}
