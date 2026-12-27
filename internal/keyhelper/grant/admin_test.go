package grant_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func signedAdmin(t *testing.T, r keywire.Reply) keywire.Admin {
	t.Helper()
	q, err := keywire.ParseRequest([]byte(r.Request))
	if err != nil {
		t.Fatal(err)
	}
	return q.Admin
}

// The rights grew between the ask and the answer: the answer stays closed, and
// every later request says so, also after a restart and when the rights are
// gone again. The first end is still on its way meanwhile.
func TestAStrongerWarningWhenTheKeyArrives(t *testing.T) {
	const no, unknown, yes = keywire.AdminNo, keywire.AdminUnknown, keywire.AdminYes
	each(t, map[string][2]keywire.Admin{"no, then unknown": {no, unknown}, "no, then yes": {no, yes}, "unknown, then yes": {unknown, yes}},
		func(t *testing.T, w *world, x [2]keywire.Admin) {
			w.server = func(context.Context, int) error { return errDown }
			w.secret = func(int) (keyhelper.Secret, error) { t.Error("the answer is opened"); return nil, errDown }
			w.admin(x[0])
			c := w.connect()
			asked := c.mustAsk()
			if got := signedAdmin(t, asked); got != x[0] {
				t.Errorf("signed %s, want %s", got, x[0])
			}
			reply := c.waiting(asked.ID)
			w.admin(x[1])
			w.permit.sealed <- seal(t, asked.Request)
			wantWhy(t, "wait", <-reply, false, "admin")
			w.wantEnds("admin")

			w.admin(no)
			for range 2 {
				next := w.connect()
				again := next.mustAsk()
				if got := signedAdmin(t, again); got != x[1] {
					t.Errorf("the next request says %s, want %s", got, x[1])
				}
				next.do("end", again.ID)
				w.restart()
			}
		})
}

// A weaker fact changes nothing: the program is told what was signed.
func TestAWeakerFactWhenTheKeyArrives(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		w.admin(keywire.AdminYes)
		c := w.connect()
		asked := c.mustAsk()
		reply := c.waiting(asked.ID)
		w.admin(keywire.AdminNo)
		w.permit.sealed <- seal(t, asked.Request)
		if r := <-reply; !r.OK || r.Admin != keywire.AdminYes {
			t.Errorf("%+v", r)
		}
	})
}

func TestHelloLooksAfresh(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		for _, a := range []keywire.Admin{keywire.AdminYes, keywire.AdminNo} {
			w.admin(a)
			r := w.connect().do("hello", "")
			if !r.OK || !r.Paired || r.Helper != w.id.ID() || r.Admin != a {
				t.Errorf("%+v", r)
			}
		}
	})
}

// No record, no request and no key, whatever the helper knew before.
func TestAWarningThatCannotBeKept(t *testing.T) {
	each(t, map[string]keywire.Admin{"no": keywire.AdminNo, "unknown": keywire.AdminUnknown, "yes": keywire.AdminYes},
		func(t *testing.T, w *world, before keywire.Admin) {
			w.admin(before)
			full := errors.New("no space left")
			w.id.SaveErr = full
			wantWhy(t, "ask", w.connect().ask(), false, "admin")
			w.id.SaveErr = nil
			c := w.connect()
			asked := c.mustAsk()
			reply := c.waiting(asked.ID)
			w.id.SaveErr = full
			w.permit.sealed <- seal(t, asked.Request)
			wantWhy(t, "wait", <-reply, false, "admin")
			if len(w.secrets) > 0 {
				t.Error("the answer is opened")
			}
			w.wantEnds("admin")
		})
}

// givesUp is a check that finds nothing out once nobody waits for it.
func givesUp(ctx context.Context) keywire.Admin {
	<-ctx.Done()
	return keywire.AdminUnknown
}

// The program goes away during the check. That is no result: nothing is kept,
// and the next request checks again.
func TestACheckThatWasCutOffIsNoResult(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		c, out := w.connect(), make(chan keywire.Reply, 1)
		w.setFacts(givesUp)
		go func() { out <- c.ask() }()
		synctest.Wait()
		wantWhy(t, "meanwhile", w.connect().ask(), false, "busy")
		c.close()
		if r := <-out; r.OK {
			t.Errorf("%+v", r)
		}
		w.wantFreshCheck()
	})
}

// The same while the answer is checked. The server hears that the program is
// gone, never a warning nobody found; again and again, for two are at work.
func TestAnAnswerWhoseCheckWasCutOff(t *testing.T) {
	for range 20 {
		alone(t, func(t *testing.T, w *world) {
			c := w.connect()
			asked := c.mustAsk()
			reply := c.waiting(asked.ID)
			w.setFacts(givesUp)
			w.permit.sealed <- seal(t, asked.Request)
			synctest.Wait()
			c.close()
			wantWhy(t, "wait", <-reply, false, "exit")
			w.wantEnds("exit")
			w.wantFreshCheck()
		})
	}
}

func (w *world) wantFreshCheck() {
	w.t.Helper()
	w.admin(keywire.AdminNo)
	before := w.checks
	if got := signedAdmin(w.t, w.connect().mustAsk()); got != keywire.AdminNo || w.checks != before+1 {
		w.t.Errorf("the next request says %s after %d checks", got, w.checks-before)
	}
}

// A request stopped during the check of its answer never opens it.
func TestStoppedWhileTheAnswerIsChecked(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		c := w.connect()
		asked := c.mustAsk()
		reply := c.waiting(asked.ID)
		w.setFacts(givesUp)
		w.permit.sealed <- seal(t, asked.Request)
		synctest.Wait()
		w.permit.Finish(keyhelper.Ending{Reason: "stop"})
		wantWhy(t, "wait", <-reply, false, "stop")
		if len(w.secrets) > 0 {
			t.Error("the answer is opened")
		}
		w.admin(keywire.AdminNo)
		if got := signedAdmin(t, w.connect().mustAsk()); got != keywire.AdminNo {
			t.Errorf("a check nobody finished is kept: %s", got)
		}
	})
}

// The time runs out during the check of the answer.
func TestTooLateWhileTheAnswerIsChecked(t *testing.T) {
	alone(t, func(t *testing.T, w *world) {
		c := w.connect()
		asked := c.mustAsk()
		reply := c.waiting(asked.ID)
		w.setFacts(func(context.Context) keywire.Admin {
			w.clock.add(time.Hour, time.Hour)
			return keywire.AdminNo
		})
		w.permit.sealed <- seal(t, asked.Request)
		wantWhy(t, "wait", <-reply, false, "deadline")
		if len(w.secrets) > 0 {
			t.Error("the answer is opened")
		}
	})
}

// A check that hangs is over after some seconds and found nothing out. What it
// says then can only be a stronger warning.
func TestACheckThatHangs(t *testing.T) {
	each(t, map[string][2]keywire.Admin{"no": {keywire.AdminNo, keywire.AdminUnknown}, "yes": {keywire.AdminYes, keywire.AdminYes}},
		func(t *testing.T, w *world, x [2]keywire.Admin) {
			w.setFacts(func(ctx context.Context) keywire.Admin { <-ctx.Done(); return x[0] })
			start := time.Now()
			got := signedAdmin(t, w.connect().mustAsk())
			if took := time.Since(start); got != x[1] || took > 5*time.Second {
				t.Errorf("%s after %v", got, took)
			}
		})
}
