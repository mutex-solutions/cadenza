//go:build unix

package keys

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

func TestARefusalStartsNoProgram(t *testing.T) {
	onDatabases(t, func(t *testing.T, w *world) {
		d := w.device("browser", w.owner)
		c := w.allowed("studio", d)
		u := c.use("touch", "it-ran")
		if s := d.do("card", does{"id": u.id}); s.Step != "open" {
			t.Fatalf("the card: %s", s.all())
		}
		if s := d.do("refuse", nil); s.Stop != "over" || s.Error != "" {
			t.Errorf("refusing: %s", s.all())
		}
		u.ends(3, "no key: refused")
		if _, err := os.Stat(c.in("work/it-ran")); err == nil { //nolint:gosec // the test's own folder
			t.Error("the program ran without a key")
		}
		if r := w.closed(u.id, "refused"); r.LastReportMissing || r.Uses != 0 {
			t.Errorf("what the server knows: %+v", r)
		}
		// It asks again at once: no second request reaches the person.
		again := c.start(c.command("key", "use", "npm", "--", "touch", "it-ran"), "again")
		if code := again.over(t); code == 0 || code == 3 && strings.Contains(again.text(), "no key") {
			t.Errorf("asking again at once: exit %d, %s", code, again.text())
		}
		if n := w.count("key_requests"); n != 1 {
			t.Errorf("%d requests, want the first alone", n)
		}
		w.nothingOpen()
	})
}

// late puts the clocks of the computer's helper past every deadline, and back.
func (c *computer) late(by time.Duration) {
	c.Helper()
	c.write(c.name+"/later", fmt.Sprint(int(by.Seconds())))
}

func TestTheDeadlineEndsAWaitAndAUse(t *testing.T) {
	onDatabases(t, func(t *testing.T, w *world) {
		d := w.device("browser", w.owner)
		c := w.allowed("studio", d)
		u := c.work(d)
		u.reads()
		// A reply is on its way when the time is over.
		begun := make(chan struct{})
		w.registry.does(half(begun))
		got := make(chan gets, 1)
		go func() { got <- u.get() }()
		<-begun
		c.late(601 * time.Second)
		if g := <-got; g.Whole {
			t.Error("the reply went on after the deadline")
		}
		w.registry.does(nil)
		if g := u.get(); g.Status == http.StatusOK {
			t.Errorf("the pass works after the deadline: %+v", g)
		}
		w.eventually("the helper ends the request", func() bool { return w.front.calls("key-end") > 0 })
		c.late(0)
		u.exit()
		if code := u.over(t); code != 0 || !strings.Contains(u.text(), "key used 2 times") {
			t.Errorf("the command: exit %d, %s", code, u.text())
		}
		if r := w.closed(u.id, "deadline"); r.Uses != 2 {
			t.Errorf("what the server knows: %+v", r)
		}
		u = c.use("touch", "it-ran")
		c.late(601 * time.Second)
		u.ends(3, "no key: expired")
		c.late(0)
		w.closed(u.id, "deadline")
		w.nothingOpen()
	})
}

// The server ends a request by its own clock too, whatever the helper says.
func TestTheServerEndsARequestAtItsDeadline(t *testing.T) {
	onDatabases(t, func(t *testing.T, w *world) {
		d := w.device("browser", w.owner)
		c := w.allowed("studio", d)
		u := c.use("touch", "it-ran")
		w.exec(`UPDATE key_requests SET deadline_at = 1`)
		u.ends(3, "no key: expired")
		w.closed(u.id, "expired")
		w.exec(`UPDATE key_helpers SET unanswered = 0, retry_at = 0`)
		u = c.work(d)
		u.reads()
		w.exec(`UPDATE key_requests SET deadline_at = ` + fmt.Sprint(time.Now().UnixMilli()-1000) + ` WHERE state = 'live'`)
		w.eventually("the pass is dead", func() bool { return u.get().Status != http.StatusOK })
		u.exit()
		// The end may cut the last reply: "missing" then, otherwise 200.
		if code := u.over(t); code != 0 || !strings.Contains(u.text(), "key used") {
			t.Errorf("the command: exit %d, %s", code, u.text())
		}
		if r := w.row(u.id); r.State != "closed" || r.Result == "exit" {
			t.Errorf("what the server knows: %+v", r)
		}
		w.nothingOpen()
	})
}

// half begins a reply and leaves it there until the helper goes.
func half(begun chan<- struct{}) func(w io.Writer, q *http.Request, gone <-chan struct{}) bool {
	return func(w io.Writer, _ *http.Request, gone <-chan struct{}) bool {
		_, _ = fmt.Fprintf(w, "HTTP/1.1 200 OK\r\nContent-Length: 1000000\r\n\r\n%s", strings.Repeat("a", 100_000))
		begun <- struct{}{}
		<-gone
		return true
	}
}

// A key that is more than two seconds on its way isn't used, and the next one
// is.
func TestAKeyThatComesTooLate(t *testing.T) {
	w := onSQLite(t)
	d := w.device("browser", w.owner)
	c := w.allowed("studio", d)
	var once sync.Once
	w.front.lies(nil, func(x *exchange) {
		if x.step == "key-check" && strings.Contains(string(x.answer), `"sealed"`) {
			once.Do(func() { time.Sleep(2500 * time.Millisecond) })
		}
	})
	first := c.asks()
	u := c.answered(d, first)
	first.ends(3, "no key: lost, ask again")
	w.closed(first.id, "lost")
	if u.id == first.id {
		t.Fatal("the late key was used")
	}
	u.reads()
	u.exit()
	u.ends(0, "key used 1 time, last reply 200")
	w.nothingOpen()
}

// While the server is silent the key works for two seconds more. Then what runs
// is cut and nothing new passes, until the server is heard again.
func TestASilentServerPausesTheKey(t *testing.T) {
	w := onSQLite(t)
	d := w.device("browser", w.owner)
	c := w.allowed("studio", d)
	u := c.work(d)
	u.reads()
	begun := make(chan struct{})
	w.registry.does(half(begun))
	got := make(chan gets, 1)
	go func() { got <- u.get() }()
	<-begun
	heard := w.front.calls("key-check")
	w.front.hold("key-check")
	w.eventually("a check that gets no answer", func() bool { return w.front.calls("key-check") > heard })
	began := time.Now()
	if g := <-got; g.Whole || time.Since(began) > 4*time.Second {
		t.Errorf("without the server the reply: whole %v, cut after %v", g.Whole, time.Since(began))
	}
	w.registry.does(nil)
	asked := len(w.registry.requests())
	if g := u.get(); g.Status != http.StatusServiceUnavailable {
		t.Errorf("while the server is silent: %+v", g)
	}
	if n := len(w.registry.requests()); n != asked {
		t.Errorf("the service was asked %d times without the server", n-asked)
	}
	w.front.release("key-check")
	w.eventually("the key works again", func() bool { return u.get().Status == http.StatusOK })
	u.exit()
	u.ends(0, "last reply 200")
	w.nothingOpen()
}

func TestStopCutsWhatRuns(t *testing.T) {
	onDatabases(t, func(t *testing.T, w *world) {
		d := w.device("browser", w.owner)
		c := w.allowed("studio", d)
		u := c.work(d)
		u.reads()
		begun := make(chan struct{})
		w.registry.does(half(begun))
		got := make(chan gets, 1)
		go func() { got <- u.get() }()
		<-begun
		if s := d.do("stop", does{"id": u.id}); s.Error != "" || s.Failed != "" {
			t.Errorf("Stop: %s", s.all())
		}
		began := time.Now()
		if g := <-got; g.Whole || time.Since(began) > 4*time.Second {
			t.Errorf("the reply: whole %v, cut after %v", g.Whole, time.Since(began))
		}
		w.registry.does(nil)
		if g := u.get(); g.Status == http.StatusOK {
			t.Error("the pass works after Stop")
		}
		u.exit()
		if code := u.over(t); code != 0 || !strings.Contains(u.text(), "key used 2 times") {
			t.Errorf("the command: exit %d, %s", code, u.text())
		}
		if r := w.closed(u.id, "stop"); r.Uses != 2 || r.LastReportMissing {
			t.Errorf("what the server knows: %+v", r)
		}
		if r := d.do("receipt", does{"id": u.id}); r.Title != "Stopped" || !strings.HasPrefix(r.line("Use"), "Used 2 times") {
			t.Errorf("the receipt: %s", r.all())
		}
		w.nothingOpen()
	})
}

// Removing one computer ends what it does, and leaves the other alone. Two
// agents use a key at once.
func TestOneComputerIsRevoked(t *testing.T) {
	onDatabases(t, func(t *testing.T, w *world) {
		d := w.device("browser", w.owner)
		one, two := w.allowed("studio", d), w.allowed("laptop", d)
		a, b := one.asks(), two.asks()
		d.send(a.id)
		d.send(b.id)
		a.runs()
		b.runs()
		a.reads()
		b.reads()
		if a.pass() == b.pass() {
			t.Error("two agents have the same pass")
		}
		if g := a.tell(asks{Method: http.MethodGet, URL: registryURL + "/" + packageName, Pass: b.pass()}); g.Status != http.StatusProxyAuthRequired {
			t.Errorf("the other computer's pass: %+v", g)
		}
		d.do("computers", nil)
		if s := d.do("press", does{"button": "remove", "machine": one.machine}); s.Error != "" || s.Failed != "" {
			t.Fatalf("removing: %s", s.all())
		}
		w.eventually("the removed computer's pass is dead", func() bool { return a.get().Status != http.StatusOK })
		b.reads()
		a.exit()
		b.exit()
		if code := a.over(t); code != 0 {
			t.Errorf("the removed computer's command: exit %d, %s", code, a.text())
		}
		b.ends(0, "key used 2 times, last reply 200")
		w.closed(b.id, "exit")
		w.eventually("the removed computer's request is over", func() bool { return w.row(a.id).State == "closed" })
		if code, said := one.run("key", "use", "npm", "--", "true"); code == 0 || !strings.Contains(said, "error") {
			t.Errorf("a removed computer asks: exit %d, %s", code, said)
		}
		w.nothingOpen()
	})
}

// Two agents on one computer: the second hears that the helper is busy, and
// gets its turn after the first.
func TestTwoAgentsOnOneComputer(t *testing.T) {
	w := onSQLite(t)
	d := w.device("browser", w.owner)
	c := w.allowed("studio", d)
	u := c.work(d)
	second := func(args ...string) (int, string) {
		cmd := c.command(args...)
		cmd.Env = append(cmd.Env, "CLAUDE_CODE_SESSION_ID=second")
		p := c.start(cmd, "second")
		return p.over(t), p.text()
	}
	if code, said := second("key", "use", "npm", "--", "true"); code == 0 || !strings.Contains(said, "busy") {
		t.Errorf("the second agent: exit %d, %s", code, said)
	}
	u.reads()
	u.exit()
	u.ends(0, "key used 1 time, last reply 200")
	next := c.work(d)
	next.reads()
	next.exit()
	next.ends(0, "key used 1 time, last reply 200")
	w.nothingOpen()
}

// The switch goes off while a request waits, is answered, or is in use: it is
// over, the command is unknown, and nothing comes back with the switch.
func TestTheSwitchGoesOffInTheMiddle(t *testing.T) {
	for _, state := range []string{"waiting", "sent", "live"} {
		t.Run(state, func(t *testing.T) {
			onDatabases(t, func(t *testing.T, w *world) {
				d := w.device("browser", w.owner)
				c := w.allowed("studio", d)
				u := c.until(d, state)
				w.restart("off")
				if n := w.count(`key_requests WHERE state <> 'closed' OR sealed IS NOT NULL`); n != 0 {
					t.Errorf("%d requests are open with the switch off", n)
				}
				if s := d.do("offered", nil); s.Offered == nil || *s.Offered {
					t.Errorf("the browser is told: %s", s.all())
				}
				if code, body := w.call(http.MethodGet, "/api/v1/key-requests", w.owner, nil); code != http.StatusNotFound {
					t.Errorf("a call about keys: %d %s", code, body)
				}
				if code, said := c.run("key", "status"); code == 0 || strings.Contains(said, "paired") {
					t.Errorf("the command: exit %d, %s", code, said)
				}
				c.front.release("key-check")
				if state == "live" {
					w.eventually("the pass is dead", func() bool { return u.get().Status != http.StatusOK })
					u.exit()
					if code := u.over(t); code != 0 {
						t.Errorf("exit %d, %s", code, u.text())
					}
				} else {
					u.ends(3, "no key: lost, ask again")
				}
				w.restart("on")
				d.do("offered", nil)
				if r := w.closed(u.id, "off"); r.LastReportMissing != (state == "live") {
					t.Errorf("what the server knows: %+v", r)
				}
				if r := d.do("receipt", does{"id": u.id}); state == "live" && !strings.Contains(r.line("Use"), "ast use not reported") {
					t.Errorf("the receipt: %s", r.all())
				}
				c.again(d)
			})
		})
	}
}

// until brings a request as far as state. In "sent" the helper hears of the
// answer only when the call key-check is let through.
func (c *computer) until(d *device, state string) *use {
	c.Helper()
	u := c.asks()
	if state == "waiting" {
		return u
	}
	if state == "sent" {
		c.front.hold("key-check")
	}
	if state == "live" {
		u = c.answered(d, u)
		u.reads()
	} else {
		d.send(u.id)
	}
	if got := c.row(u.id).State; got != state {
		c.Fatalf("the request is %s, want %s", got, state)
	}
	return u
}

// again is the proof that all works after whatever happened: the computer gets
// a key once more, and nothing stays open. It may have to wait its minutes
// after a request nobody answered; those are taken away here.
func (c *computer) again(d *device) {
	c.Helper()
	for end := time.Now().Add(patience); ; time.Sleep(200 * time.Millisecond) {
		c.exec(`UPDATE key_helpers SET unanswered = 0, retry_at = 0`)
		u := c.asksWithout()
		if !u.reaches() {
			if time.Now().After(end) {
				c.Fatalf("the computer gets no key any more: %s", u.text())
			}
			continue
		}
		u = c.answered(d, u)
		u.reads()
		u.exit()
		u.ends(0, "key used 1 time, last reply 200")
		c.closed(u.id, "exit")
		c.nothingOpen()
		return
	}
}

// A backup is taken while requests are open and restored before they are over:
// they are closed, the computers stay, and the next key works.
func TestARestoreInTheMiddle(t *testing.T) {
	for _, state := range []string{"waiting", "sent", "live"} {
		t.Run(state, func(t *testing.T) {
			onDatabases(t, func(t *testing.T, w *world) {
				d := w.device("browser", w.owner)
				c := w.allowed("studio", d)
				u := c.until(d, state)
				w.console("backup", w.at("backup.tar.gz"))
				w.front.to("")
				w.server.kill()
				w.console("restore", w.at("backup.tar.gz"), "--force")
				w.forgetDatabase()
				if n := w.count(`key_requests WHERE state <> 'closed' OR sealed IS NOT NULL`); n != 0 {
					t.Errorf("%d requests of the restored copy are open before any server used it", n)
				}
				w.serve("on")
				w.front.release("key-check")
				if state == "live" {
					w.eventually("the pass is dead", func() bool { return u.get().Status != http.StatusOK })
					u.exit()
					if code := u.over(t); code != 0 {
						t.Errorf("exit %d, %s", code, u.text())
					}
				} else {
					u.ends(3, "no key: lost, ask again")
				}
				if r := w.closed(u.id, "restored"); r.LastReportMissing != (state == "live") {
					t.Errorf("what the server knows: %+v", r)
				}
				c.again(d)
			})
		})
	}
}

// The warning is on the command, the card and the receipt, and a later "no"
// takes it from none of them.
func TestTheWarningStays(t *testing.T) {
	w := onSQLite(t)
	d := w.device("browser", w.owner)
	c := w.allowed("studio", d)
	c.write("studio/admin", string(keywire.AdminYes))
	const says = "An agent on studio can take this key."
	for _, admin := range []keywire.Admin{keywire.AdminYes, keywire.AdminNo} {
		c.write("studio/admin", string(admin))
		u := c.asks()
		if s := d.do("card", does{"id": u.id}); s.Warning != says || s.Step != "open" {
			t.Errorf("%s: the card: %s", admin, s.all())
		}
		w.signedAsAdmin(u.id)
		if s := d.do("send", does{"key": theKey}); s.Error != "" || s.Failed != "" {
			t.Fatalf("sending: %s", s.all())
		}
		u.runs()
		u.reads()
		u.exit()
		u.ends(0, "last reply 200")
		if !strings.Contains(u.text(), "warning: agents on this computer run as an administrator and can take the key") {
			t.Errorf("%s: the command said %s", admin, u.text())
		}
		if r := d.do("receipt", does{"id": u.id}); !strings.Contains(r.Warning, "An agent there could take the key") {
			t.Errorf("%s: the receipt: %s", admin, r.all())
		}
	}
	// An agent that only turns out to be an administrator at the pickup: the key is not opened.
	c2 := w.allowed("laptop", d)
	u := c2.asks()
	c2.write("laptop/admin", string(keywire.AdminYes))
	d.send(u.id)
	u.ends(3, "ask again")
	w.closed(u.id, "admin")
	if r := d.do("receipt", does{"id": u.id}); r.Warning+r.Next != "The agent can ask again." {
		t.Errorf("a key that was never opened: %s", r.all())
	}
	if n := len(w.registry.requests()); n != 2 {
		t.Errorf("the registry was asked %d times, want 2", n)
	}
	// A device that was absent compares first, and sees the warning at once.
	other := w.device("other", w.signIn())
	next := c2.asks()
	if s := other.do("card", does{"id": next.id}); s.Step != "stopped" || s.Stop != "not-paired" || s.Face != nil {
		t.Errorf("a device that never compared: %s", s.all())
	}
	other.compare(c2)
	if s := other.do("card", does{"id": next.id}); s.Step != "open" || s.Warning == "" {
		t.Errorf("after comparing: %s", s.all())
	}
	other.do("refuse", nil)
	next.ends(3, "no key: refused")
	w.nothingOpen()
}

func (w *world) signedAsAdmin(id string) {
	w.Helper()
	if q, err := keywire.ParseRequest([]byte(w.row(id).Request)); err != nil || q.Admin != keywire.AdminYes {
		w.Errorf("the helper signed admin %q, %v", q.Admin, err)
	}
}
