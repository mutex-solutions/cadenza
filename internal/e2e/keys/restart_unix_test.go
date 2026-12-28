//go:build unix

package keys

import (
	"bytes"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// The points of a key's way where something is killed: a call before it
// reaches the server, or after the server did it and before anybody heard.
var points = []struct{ name, step string }{
	{"pairing", "key-helper-pair"}, {"asking", "key-ask"}, {"answering", "key-answer"}, {"the pickup", "key-check"}, {"the end", "key-end"},
}

// Each of the three is killed and started again at every point. Whatever
// happens then, the key stays where it was, no request stays open, and the
// computer gets a key again.
func TestAKillAtEveryPoint(t *testing.T) {
	for _, who := range []string{"server", "helper", "command"} {
		for _, p := range points {
			for _, done := range []bool{false, true} {
				if who == "command" && p.step == "key-end" {
					continue // it is over by then
				}
				name := who + " before " + p.name
				if done {
					name = who + " after " + p.name
				}
				t.Run(name, func(t *testing.T) {
					if who != "server" {
						killAt(onSQLite(t), who, p.step, done) // the database has no part in it
						return
					}
					onDatabases(t, func(_ *testing.T, w *world) { killAt(w, who, p.step, done) })
				})
			}
		}
	}
}

func killAt(w *world, who, step string, done bool) {
	w.Helper()
	d := w.device("browser", w.owner)
	c := w.newComputer("studio")
	var mu sync.Mutex
	var command *proc // the one that is killed
	dies := func(what string) {
		mu.Lock()
		defer mu.Unlock()
		switch what {
		case "server":
			w.restart("on")
		case "helper":
			c.helper.kill()
			c.startHelper()
		case "command":
			if command != nil {
				command.kill()
			}
		}
	}
	var once sync.Once
	at := func(x *exchange) {
		if x.step != step || step == "key-check" && !w.isPickup(x, done) {
			return
		}
		once.Do(func() {
			dies(who)
			x.lost = done && who == "server"
		})
	}
	if done {
		w.front.lies(nil, at)
	} else {
		w.front.lies(at, nil)
	}
	runs := func(p *proc) *proc {
		mu.Lock()
		defer mu.Unlock()
		command = p
		return p
	}
	w.front.hold(step) // until the test knows which program it kills
	pairing := runs(c.start(c.command("key", "pair"), "pair"))
	if step == "key-helper-pair" {
		w.front.release(step)
	}
	pairing.over(w.T)
	c.pair()
	d.compare(c)
	if step == "key-helper-pair" {
		c.again(d)
		return
	}
	u := c.asksWithout()
	runs(u.proc)
	if step == "key-ask" {
		w.front.release(step)
	}
	if u.reaches() {
		w.goesOn(d, u, step)
	}
	u.over(w.T)
	c.again(d)
	if uses := w.count(`key_requests WHERE state <> 'closed'`); uses != 0 {
		w.Errorf("%d requests are open", uses)
	}
}

// isPickup tells the check that brings the key from those of a request that
// only waits.
func (w *world) isPickup(x *exchange, done bool) bool {
	if done {
		return bytes.Contains(x.answer, []byte(`"sealed"`))
	}
	return w.count(`key_requests WHERE state = 'sent'`) != 0
}

// goesOn is what the person and the program do meanwhile, as far as they can.
func (w *world) goesOn(d *device, u *use, step string) {
	w.Helper()
	if step == "key-answer" || step == "key-check" {
		w.front.release(step)
	}
	ended := func() bool {
		select {
		case <-u.done:
			return true
		default:
			return w.state(u.id) == "closed"
		}
	}
	// The person tries again while nobody answers, and sends again what got lost.
	for sent := false; !sent && !ended(); {
		if s := d.do("card", does{"id": u.id}); s.Step == "open" {
			s = d.do("send", does{"key": theKey})
			sent = s.Stop == "over"
		} else if w.state(u.id) != "waiting" {
			break
		}
	}
	ran := false
	w.eventually("the program runs, or there is no key", func() bool {
		select {
		case <-u.done:
			return true
		default:
		}
		ran = u.get().Status == http.StatusOK
		return ran || strings.Contains(u.text(), "no key")
	})
	if ran {
		u.exit()
	}
	if step == "key-end" {
		w.front.release(step)
	}
}
