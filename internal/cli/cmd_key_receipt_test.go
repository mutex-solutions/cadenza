//go:build linux || darwin

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/mutex-solutions/cadenza/internal/cli/keyfill"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal"
	"github.com/mutex-solutions/cadenza/internal/cli/keylocal/sleepclock"
	w "github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func testKeySocket(t *testing.T) (*net.UnixConn, *net.UnixConn) {
	t.Helper()
	fds, e := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	must(t, e)
	wrap := func(n int) *net.UnixConn {
		c := keyFileConn(os.NewFile(uintptr(n), "pair"))
		if c == nil {
			t.Fatal("socket")
		}
		t.Cleanup(func() { _ = c.Close() })
		must(t, c.SetDeadline(time.Now().Add(5*time.Second)))
		return c
	}
	return wrap(fds[0]), wrap(fds[1])
}

func testKeeper(t *testing.T) (*keeper, *keyFixture) {
	t.Helper()
	f := &keyFixture{t: t, plan: w.Request{ID: "kr_local", Method: w.Fill, Name: "shop", Site: "https://example.test", Fields: []w.Field{{Kind: w.Username, Label: "User"}}}}
	srv := httptest.NewTLSServer(f)
	t.Cleanup(srv.Close)
	a, _, _, _ := newHelpApp(t)
	a.HTTP = srv.Client()
	must(t, a.saveConfig(&Config{Server: srv.URL, MachineID: "computer"}, "machine-key"))
	c := w.Context{Server: srv.URL, Machine: "computer", Account: "account"}
	k, e := a.localIdentity(c, "machine-key")
	must(t, e)
	_, e = k.identity.Pair(c)
	must(t, e)
	f.pub = k.identity.Public()
	h := &keeper{keyAgent: k, plan: f.plan, once: true, automatic: k.clock.Awake() + time.Minute, values: [][]byte{[]byte(invented)}}
	return h, f
}

func TestKeyFillReceipts(t *testing.T) {
	h, f := testKeeper(t)
	sender, caller := testKeySocket(t)
	for i, result := range []keyfill.Result{{Filled: true, Submitted: true, Wrote: 1}, {Filled: true, Wrote: 1}, {Reason: w.FillFailed, Wrote: 1}, {Reason: w.WrongSite}, {Reason: w.FieldAmbiguous, Fits: 3}, {Unknown: true}} {
		h.fillResult(t.Context(), sender, result, int64(i+1))
		var reply keyReply
		if !keyRead(caller, &reply) || reply.Fits != result.Fits {
			t.Fatal("bad local receipt")
		}
	}
	f.Lock()
	defer f.Unlock()
	if !slices.Equal(f.reports, []string{w.Worked, w.Worked, w.Failed, w.DidNotRun, w.DidNotRun}) || !f.receipts[0].Submitted || f.receipts[1].Submitted || f.receipts[2].Status != 1 || f.receipts[3].Reason != w.WrongSite {
		t.Errorf("fill outcomes %q", f.reports)
	}
}

func TestKeyCallerLostAfterAuthorization(t *testing.T) {
	h, f := testKeeper(t)
	sender, caller := testKeySocket(t)
	s := w.Statement{ID: h.plan.ID, Op: w.OpStart, Kind: w.Automatic, Method: w.Env, Attempt: 1, Argv: []string{"demo"}, Program: "/bin/demo", Folder: "/"}
	ready := func() bool { _ = caller.Close(); return keyPeer(sender) }
	failed := false
	h.authorize(t.Context(), sender, keyStart{plan: h.plan, statement: s, limit: h.automatic}, ready, func(reason string) bool { failed = true; return true })
	f.Lock()
	defer f.Unlock()
	if !failed || len(f.starts) != 1 || !slices.Equal(f.reports, []string{w.DidNotRun}) {
		t.Fatal("lost caller was given the answer")
	}
}

// A key for once whose caller is gone before its use is asked for is over at
// once, and one that was used sends no end.
func TestKeyForOnceEndsWithItsCaller(t *testing.T) {
	h, f := testKeeper(t)
	h.page = movedTab{}
	sender, _ := testKeySocket(t)
	h.only(t.Context(), sender)
	h.attempt = 0
	sender, caller := testKeySocket(t)
	must(t, caller.Close())
	h.only(t.Context(), sender)
	f.Lock()
	defer f.Unlock()
	if len(f.starts) != 1 || !slices.Equal(f.ends, []string{w.EndLost}) {
		t.Errorf("%d uses, ends %q", len(f.starts), f.ends)
	}
}

type movedTab struct{}

func (movedTab) Prepare(bool) keyfill.Result {
	return keyfill.Result{Reason: w.WrongSite}
}

func (movedTab) Fill([][]byte, func() bool) keyfill.Result {
	return keyfill.Result{Reason: w.WrongSite}
}

func TestKeyTabChangedDuringApproval(t *testing.T) {
	h, f := testKeeper(t)
	h.page = movedTab{}
	sender, _ := testKeySocket(t)
	h.start(t.Context(), sender, h.plan, true)
	f.Lock()
	defer f.Unlock()
	if !slices.Equal(f.reports, []string{w.DidNotRun}) || f.receipts[0].Reason != w.WrongSite {
		t.Error("missing wrong-site receipt")
	}
}

type keySleep struct{ since time.Duration }

func (k *keySleep) Awake() time.Duration { return k.since }
func (k *keySleep) Now() time.Time       { return time.Unix(100, 0) }
func TestKeyExpiredBeforeUse(t *testing.T) {
	h, f := testKeeper(t)
	clock := &keySleep{since: time.Hour}
	h.clock = clock
	h.automatic = clock.since
	sender, caller := testKeySocket(t)
	if !h.start(t.Context(), sender, h.plan, true) {
		t.Fatal("expired Once retained")
	}
	var reply keyReply
	if !keyRead(caller, &reply) || reply.Error != w.Expired {
		t.Error("expired before delivery")
	}
	f.Lock()
	defer f.Unlock()
	if len(f.starts) != 0 {
		t.Error("started after sleep")
	}
}

// What would fail after the person answered is looked at first: a clock that a
// sandbox hides, and the socket that later commands come to.
func TestKeyHelperIsReadyBeforeAnybodyIsAsked(t *testing.T) {
	plan := w.Request{Name: "TOKEN", Why: "read", Method: w.Env, Fields: []w.Field{{Name: "TOKEN", Kind: w.Token, Label: "TOKEN"}}, Program: emptyProgram, Argv: []string{"true"}, Folder: "/"}
	for name, c := range map[string]struct {
		op    string
		clock keylocal.Clock
		path  string // in the helper's folder
		want  string
	}{
		"no clock":              {"use", &keySleep{since: sleepclock.Unreadable}, "job", keyNoClock},
		"no clock, for a time":  {"ask", &keySleep{since: sleepclock.Unreadable}, "job", keyNoClock},
		"no socket, for a time": {"ask", &keySleep{since: time.Hour}, "missing/job", keyNoSocket},
	} {
		t.Run(name, func(t *testing.T) {
			asAnAgent()
			h, f := testKeeper(t)
			h.a.HTTP = &http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) {
				t.Error("the server was asked")
				return nil, errors.New("not here")
			})}
			h.c = &client{a: h.a, server: h.server, sess: agentSession{Agent: "agent", ID: "thread"}}
			h.clock, h.path = c.clock, filepath.Join(h.dir, c.path)
			sender, caller := testKeySocket(t)
			h.keep(t.Context(), keyArgs{Op: c.op, Plan: plan}, sender)
			var reply keyReply
			for keyRead(caller, &reply) && len(reply.Notes) > 0 {
				reply = keyReply{}
			}
			if status, _ := os.ReadFile("/proc/self/status"); reply.Error == keyNoTree && strings.Contains(string(status), "NoNewPrivs:\t1") {
				t.Skip("restricted, and no agent above this test: that is refused before anything else")
			}
			if reply.Error != c.want || f.reached {
				t.Errorf("%+v, want %s", reply, c.want)
			}
			a, _, errs, _ := newHelpApp(t)
			_ = (&keyAgent{a: a}).refuse(reply.Error)
			if got := errs.String(); !strings.Contains(got, "Your human was not asked") {
				t.Errorf("the agent hears %q", got)
			}
		})
	}
}

func TestKeyCancelWithdrawsWaitingRequest(t *testing.T) {
	h, f := testKeeper(t)
	sender, caller := testKeySocket(t)
	must(t, caller.Close())
	if got := h.poll(t.Context(), sender, h.clock.Awake(), nil, nil); got != w.Stopped {
		t.Error("not stopped")
	}
	f.Lock()
	defer f.Unlock()
	if !slices.Equal(f.ends, []string{w.EndCancel}) || len(f.starts) > 0 {
		t.Error("no signed cancellation")
	}
}

// For a passkey nothing is opened or filled: the agent hears that the person
// says they signed in, and no launch is asked for.
func TestKeyPasskeySignedInByThePerson(t *testing.T) {
	h, f := testKeeper(t)
	f.plan.Fields = []w.Field{{Kind: w.Passkey, Label: "Passkey"}}
	h.plan = f.plan
	h.plan.Deadline = 600
	f.mode = "done"
	sender, _ := testKeySocket(t)
	if got := h.poll(t.Context(), sender, h.clock.Awake()-time.Second, nil, nil); got != w.Done {
		t.Fatalf("poll: %q", got)
	}
	a, _, errs, _ := newHelpApp(t)
	h.a = a
	must(t, h.deliver(t.Context(), nil, keyArgs{Plan: h.plan}, keyReply{ID: h.plan.ID, SignedIn: true}))
	if !strings.Contains(errs.String(), "Look at the page again") || len(f.starts) != 0 {
		t.Errorf("said %q, starts %d", errs, len(f.starts))
	}
}

func TestKeySaysWhetherTheFormWasSubmitted(t *testing.T) {
	h, _ := testKeeper(t)
	for said, reply := range map[string]keyReply{
		"filled and submitted\n":           {Pressed: true, Submitted: true},
		"filled, not known if submitted.":  {Pressed: true},
		"filled. No button was pressed.\n": {},
	} {
		a, _, errs, _ := newHelpApp(t)
		h.a, reply.ID, reply.Filled = a, h.plan.ID, true
		must(t, h.deliver(t.Context(), nil, keyArgs{Plan: h.plan}, reply))
		if !strings.Contains(errs.String(), said) {
			t.Errorf("said %q, want %q", errs, said)
		}
	}
}

type fillTab struct{ result keyfill.Result }

func (fillTab) Prepare(bool) keyfill.Result                 { return keyfill.Result{Checked: true} }
func (f fillTab) Fill([][]byte, func() bool) keyfill.Result { return f.result }

// A key for a time is put away before its time when its page is gone. The
// server hears of it, or its name would stay taken and the key seem in use.
func TestKeyForATimeEndsWithItsPage(t *testing.T) {
	for want, result := range map[string]keyfill.Result{
		w.EndCancel: {Reason: w.PageChanged}, w.EndLost: {Unknown: true}, "": {Filled: true, Wrote: 1}} {
		h, f := testKeeper(t)
		h.once, h.page = false, fillTab{result}
		sender, _ := testKeySocket(t)
		h.first(t.Context(), sender)
		f.Lock()
		if got := strings.Join(f.ends, ","); got != want {
			t.Errorf("%+v: ended %q, want %q", result, got, want)
		}
		f.Unlock()
	}
}

func TestKeySocketOffersOnlyExecution(t *testing.T) {
	h, _ := testKeeper(t)
	h.once = false
	h.slots = make(chan struct{}, 1)
	h.deadline = h.automatic
	h.plan.Method = w.Env
	h.plan.Fields = []w.Field{{Name: "TOKEN", Kind: w.Token}}
	sender, caller := testKeySocket(t)
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.start(t.Context(), sender, w.Request{Name: h.plan.Name, Program: "/bin/true", Argv: []string{"true"}, Folder: "/"}, false)
	}()
	var header map[string]any
	if !keyRead(caller, &header) || header["Error"] != "" || header["Sizes"] != nil || header["Execute"] != true {
		t.Error("expected only an invitation to run")
	}
	must(t, caller.CloseWrite())
	<-done
	must(t, sender.Close())
	h.jobs.Wait()
	if b, err := io.ReadAll(caller); err != nil || len(b) != 0 {
		t.Error("unexpected data after invitation")
	}

}

func TestKeyWaitCounts(t *testing.T) {
	const start = 10 * time.Minute
	clock := &keySleep{since: start + 5*time.Minute}
	h := keeper{keyAgent: &keyAgent{clock: clock}, plan: w.Request{Asked: 100, Deadline: 700, Duration: w.QuarterHour, Fields: []w.Field{{Kind: w.Token}}}}
	state := w.State{Duration: w.Hour, Remaining: 3600}
	if h.setLimit(state, start, clock.since, 400) {
		t.Error("accepted more than requested")
	}
	h.plan.Duration, state.Duration = w.Hour, w.QuarterHour
	if !h.setLimit(state, start, clock.since, 400) || h.deadline != start+15*time.Minute {
		t.Errorf("timed deadline %s", h.deadline)
	}
	sent := clock.since
	clock.since = start + 10*time.Minute
	if h.setLimit(state, start, sent, 400) {
		t.Error("still live after sleep")
	}
	h.plan.Fields[0].Kind = w.OTP
	h.plan.Duration = w.Once
	state = w.State{Remaining: 10, Until: 1015}
	sent = start + 20*time.Second
	clock.since = sent + 2*time.Second
	for _, phone := range []int64{880, 1000, 1120} {
		if !h.setLimit(state, start, sent, phone) || h.deadline != sent+10*time.Second {
			t.Errorf("phone %d: code deadline %s", phone, h.deadline)
		}
	}
	if h.setLimit(state, start, sent, 879) || h.setLimit(state, start, sent, 1121) {
		t.Error("accepted a phone clock more than two minutes off")
	}
	for _, until := range []int64{0, -1} {
		if h.setLimit(w.State{Remaining: 10, Until: until}, start, sent, 0) {
			t.Errorf("accepted end %d", until)
		}
	}
	state.Remaining = 600
	if !h.setLimit(state, start, sent, 1000) || h.deadline != sent+w.OTPUseSeconds*time.Second {
		t.Error("code outlasts its limit")
	}
	clock.since = sent + w.OTPUseSeconds*time.Second
	if h.setLimit(state, start, sent, 1000) {
		t.Error("code still live after sleep")
	}
}

func TestKeyTimeCountsFromAsking(t *testing.T) {
	const asked = 1_800_000_000
	type example struct {
		name          string
		kind          string
		duration      w.Duration
		after         int64 // seconds from asking to answering, by the person's device
		held          time.Duration
		serverSeconds int64
		lasts         time.Duration
	}
	examples := []example{
		{"the server says less", w.Token, w.QuarterHour, 599, 599 * time.Second, 30, 30 * time.Second},
		{"one use the server says less for", w.Token, w.Once, 60, 60 * time.Second, 5, 5 * time.Second},
		{"a code the server says less for", w.OTP, w.Once, 60, 60 * time.Second, 5, 5 * time.Second},
	}
	for clock, off := range map[string]int64{"right": 0, "10 minutes ahead": 600, "an hour ahead": 3600, "10 minutes behind": -600} {
		for _, held := range []time.Duration{0, time.Minute, 9 * time.Minute} {
			for _, thought := range []int64{0, int64(held / time.Second)} { // the rest of it the server held it back
				name := fmt.Sprintf("a clock that is %s, %d s to think, delivered after %s", clock, thought, held)
				examples = append(examples, example{name, w.Token, w.QuarterHour, thought + off, held, 900, 15*time.Minute - held},
					example{name + ", once", w.Token, w.Once, thought + off, held, 60, time.Minute})
			}
		}
	}
	for _, c := range examples {
		t.Run(c.name, func(t *testing.T) {
			h, f := testKeeper(t)
			h.clock = &keySleep{since: c.held}
			key := newOpening()
			pub, e := key.public()
			must(t, e)
			h.plan = w.Request{V: 2, Kind: w.KindKey, Suite: w.Suite, ID: "kr_1", Server: "https://example.test", Account: "a", Machine: "m", Session: "s", Agent: "x",
				Helper: h.identity.ID(), Asked: asked, Deadline: asked + 600, Name: "N", Method: w.Env, Fields: []w.Field{{Name: "N", Kind: c.kind, Label: "N"}},
				Duration: c.duration, Why: "work", Argv: []string{"true"}, Program: "/bin/true", Folder: "/", Key: pub}
			if c.kind == w.OTP {
				h.plan.Deadline = asked + w.OTPAnswerSeconds
			}
			f.plan = h.plan
			body, e := w.EncodeRequest(h.plan)
			must(t, e)
			sealed, e := w.Seal(body, [][]byte{[]byte(invented)}, c.duration, asked+c.after)
			must(t, e)
			defer h.buffers.wipe()
			h.buffers.allocate(1)
			state := w.State{Sealed: w.Base64(sealed), Duration: c.duration, Remaining: c.serverSeconds, Until: asked + 99999}
			if c.kind == w.OTP {
				state.Until = asked + c.after + w.OTPUseSeconds
			}
			got := h.open(t.Context(), key, body, state, 0, c.held)
			if key.seeds != nil {
				t.Error("the key that opens is still there after its use")
			}
			if got != "" || h.deadline != c.held+c.lasts {
				t.Errorf("%q, ends at %s, want %s", got, h.deadline, c.held+c.lasts)
			}
			if c.duration != w.Once && h.until != 100+int64(c.lasts/time.Second) {
				t.Errorf("says until %d", h.until)
			}
		})
	}
}

// runsHere lets the helper run a shell script for a caller in this process, and
// returns the exit code the caller hears. A start by hand, not the first one.
func runsHere(t *testing.T, h *keeper, script string) int {
	t.Helper()
	sender, caller := testKeySocket(t)
	out, e := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	must(t, e)
	defer out.Close()
	h.start(t.Context(), sender, w.Request{Name: h.plan.Name, Program: "/bin/sh", Argv: []string{"sh", "-c", script}, Folder: "/"}, false)
	must(t, sender.Close())
	var invited keyReply
	if !keyRead(caller, &invited) || !invited.Execute {
		t.Fatalf("not invited to run: %+v", invited)
	}
	a, _, _, _ := newHelpApp(t)
	a.Stdin, a.Stdout, a.Stderr = out, out, out
	if !a.sendJob(caller) {
		t.Fatal("no streams sent")
	}
	code := -1
	if !keyRead(caller, &code) {
		t.Fatal("no result")
	}
	h.jobs.Wait()
	return code
}

func timedKeeper(t *testing.T) (*keeper, *keyFixture) {
	t.Helper()
	h, f := testKeeper(t)
	h.once, h.slots, h.deadline = false, make(chan struct{}, 1), h.automatic
	h.plan.Method, h.plan.Fields = w.Env, []w.Field{{Name: "TOKEN", Kind: w.Token}}
	return h, f
}

func (f *keyFixture) runningReports(attempt int64) (n int) {
	f.Lock()
	defer f.Unlock()
	for _, r := range f.receipts {
		if r.Attempt == attempt && r.Result == w.Running {
			n++
		}
	}
	return n
}

// Attempt numbers have gaps: those of starts the server didn't allow. What
// counts for the hundred listed starts is how many it allowed.
func TestKeyEveryStartIsConfirmedOnce(t *testing.T) {
	h, f := timedKeeper(t)
	for _, c := range []struct {
		started int
		attempt int64
	}{{0, 1}, {99, 130}, {100, 131}, {900, 2000}} {
		h.started, h.attempt = c.started, c.attempt-1
		if code := runsHere(t, h, "exit 0"); code != 0 {
			t.Fatalf("exit %d", code)
		}
		if h.started != c.started+1 {
			t.Errorf("%d starts counted, want %d", h.started, c.started+1)
		}
		if n := f.runningReports(c.attempt); n != 1 {
			t.Errorf("start %d, attempt %d: said to run %d times, want once", c.started+1, c.attempt, n)
		}
	}
	// One the server doesn't allow leaves a gap and isn't counted.
	h.started, h.attempt = 5, 9
	f.mode = "no"
	sender, _ := testKeySocket(t)
	h.start(t.Context(), sender, w.Request{Name: h.plan.Name, Program: "/bin/true", Argv: []string{"true"}, Folder: "/"}, false)
	if h.started != 5 || h.attempt != 10 {
		t.Errorf("after a refused start: %d started, attempt %d", h.started, h.attempt)
	}
}

func TestKeyOnlyListedStartsAreReportedAgain(t *testing.T) {
	for _, c := range []struct {
		name    string
		started int
		attempt int64
		lost    int // reports that don't arrive at first
		reports int // of five
	}{{"the last listed, after gaps", 100, 130, 0, 5}, {"not listed", 101, 131, 0, 1}, {"not listed, and the first two got lost", 101, 131, 2, 3}} {
		h, f := timedKeeper(t)
		says := h.running(t.Context(), w.Statement{ID: h.plan.ID, Attempt: c.attempt}, c.started)
		f.mode = "report lost"
		for i := range 5 {
			if i == c.lost {
				f.Lock()
				f.mode = ""
				f.Unlock()
			}
			says()
		}
		if n := f.runningReports(c.attempt); n != c.reports {
			t.Errorf("%s: %d reports, want %d", c.name, n, c.reports)
		}
	}
}

// lateClock is over the key's time once the server heard that the command runs.
type lateClock struct {
	f     *keyFixture
	start time.Duration
}

func (c lateClock) Now() time.Time { return time.Now() }
func (c lateClock) Awake() time.Duration {
	if c.f.runningReports(1) > 0 {
		return c.start + time.Hour
	}
	return c.start
}

func TestKeyTimeEndsARunningProgramButNotOneGivenOnce(t *testing.T) {
	for once, want := range map[bool]int{false: 137, true: 7} {
		h, f := timedKeeper(t)
		h.clock = lateClock{f, h.clock.Awake()}
		h.once, h.plan.Input = once, true
		sender, caller := testKeySocket(t)
		in, input, e := os.Pipe()
		must(t, e)
		out, e := os.OpenFile(os.DevNull, os.O_RDWR, 0)
		must(t, e)
		a, _, _, _ := newHelpApp(t)
		a.Stdin, a.Stdout, a.Stderr = in, out, out
		if !a.sendJob(caller) {
			t.Fatal("no streams sent")
		}
		if once { // nothing ends it but itself
			_, e = input.WriteString("go\n")
			must(t, e)
		}
		giveUp := time.AfterFunc(10*time.Second, func() { _ = input.Close() })
		s := w.Statement{ID: h.plan.ID, Attempt: 1, Program: "/bin/sh", Argv: []string{"sh", "-c", "read line; exit 7"}, Folder: "/"}
		h.execute(t.Context(), sender, keyStart{statement: s, limit: h.deadline})
		h.jobs.Wait()
		giveUp.Stop()
		var invited keyReply
		code := -1
		if !keyRead(caller, &invited) || !keyRead(caller, &code) || code != want {
			t.Errorf("once %t: exit %d, want %d", once, code, want)
		}
		for _, file := range []*os.File{in, input, out} {
			_ = file.Close()
		}
	}
}

// A report that waits for the server doesn't hold up the end of the command.
func TestKeyReportEndsWithItsCommand(t *testing.T) {
	h, f := timedKeeper(t)
	ctx, cancel := context.WithCancel(t.Context())
	f.Lock() // the server doesn't answer
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.running(ctx, w.Statement{ID: h.plan.ID, Attempt: 1}, 1)()
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("the report still waits")
	}
	f.Unlock()
}

// The question says whether the browser keeps what is filled in, as the helper
// found it: a folder that can go counts only if this browser runs with it.
func TestKeyQuestionSaysWhetherTheBrowserKeepsWhatIsFilled(t *testing.T) {
	browser := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(out, `{"webSocketDebuggerUrl":"ws://`+r.Host+`/devtools/browser/this"}`) //nolint:gosec // to this test only
	}))
	defer browser.Close()
	_, port, _ := net.SplitHostPort(browser.Listener.Addr().String())
	write := func(dir, name string) string {
		must(t, os.WriteFile(filepath.Join(dir, "DevToolsActivePort"), []byte(port+"\n/devtools/browser/"+name), 0o600))
		return dir
	}
	for _, c := range []struct {
		name, kind  string
		fill        func(own string) string
		keeps, goes bool
	}{
		{"a port", w.Password, func(string) string { return port }, true, false},
		{"a folder of cadenza's", w.Password, func(own string) string { return write(own, "this") }, false, true},
		{"the same with a slash", w.Password, func(own string) string { return write(own, "this") + "/" }, false, true},
		{"the same, but of another browser", w.Password, func(own string) string { return write(own, "another") }, true, false},
		{"a folder the agent made", w.Password, func(string) string { return write(t.TempDir(), "this") }, true, false},
		{"a passkey, where nothing is filled", w.Passkey, func(string) string { return port }, false, false},
	} {
		h, _ := testKeeper(t)
		waits := make(chan struct{})
		h.a.Sleep = func(context.Context, time.Duration) error { <-waits; return context.Canceled }
		state, e := h.a.keyState()
		must(t, e)
		own, e := keyfill.NewProfile(state)
		must(t, e)
		h.plan.Fields = []w.Field{{Kind: c.kind, Label: "x"}}
		got, tidy := h.browser(t.Context(), c.fill(own))
		if got != port || h.plan.Keeps != c.keeps || (tidy != nil) != c.goes {
			t.Errorf("%s: port %q, keeps %t, goes %t", c.name, got, h.plan.Keeps, tidy != nil)
		}
		close(waits)
		if tidy != nil {
			<-tidy
		}
	}
}
