package grant

import (
	"context"
	"crypto/tls"
	"errors"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	lookEvery   = time.Second     // timers stand still while the computer sleeps
	clocksApart = 5 * time.Second // more, and one of them was set
	reportFor   = time.Minute     // after the deadline; then the server closes it by itself
	reportCall  = 10 * time.Second
	reportLater = 30 * time.Second // between two calls, after the first three pauses
	maxWhy      = 32
)

// result is how the last request of a connection ended, kept until the
// connection asks for it or closes.
type result struct {
	id, why    string
	uses, last int
	forget     func() bool
}

// timeUp is why the grant is over by the clock, or empty. Clocks that don't
// agree are read again: the computer may have slept between the two readings.
func timeUp(c keyhelper.Clock, g *keyhelper.Grant) string {
	if why := timeUpNow(c, g); why != keywire.EndClock {
		return why
	}
	return timeUpNow(c, g)
}

// timeUpNow goes by both clocks: one can be set, the other can't.
func timeUpNow(c keyhelper.Clock, g *keyhelper.Grant) string {
	day, awake := c.Now().Sub(g.Asked), c.Awake()-g.AskedAwake
	switch all := g.Deadline.Sub(g.Asked); {
	case (day - awake).Abs() > clocksApart:
		return keywire.EndClock
	case day >= all || awake >= all:
		return keywire.EndDeadline
	}
	return ""
}

// follow ends the request when its time is up or its connection closes.
func (m *Manager) follow(ctx context.Context, r *running) {
	g := r.grant
	for {
		if why := timeUp(m.d.Clock, g); why != "" {
			m.end(ctx, r, keyhelper.Ending{Reason: why})
			return
		}
		left := min(g.Deadline.Sub(m.d.Clock.Now()), g.Deadline.Sub(g.Asked)-(m.d.Clock.Awake()-g.AskedAwake))
		select {
		case <-r.ctx.Done():
			m.end(ctx, r, keyhelper.Ending{Reason: keywire.EndExit}) // nothing, if that is what stopped it
			return
		case <-time.After(min(left, lookEvery)):
		}
	}
}

// followPermit ends the request when the server's leave is over.
func (m *Manager) followPermit(ctx context.Context, r *running, p keyhelper.Permit) {
	select {
	case <-r.ctx.Done():
	case e, ok := <-p.Ended():
		if !ok {
			e = keyhelper.Ending{Reason: keywire.EndLost}
		}
		if r.ctx.Err() == nil { // else it is over because the connection closed
			m.end(ctx, r, e)
		}
	}
}

// end is the one way a request ends; the first call says why. Nothing here
// waits for the server.
func (m *Manager) end(ctx context.Context, r *running, e keyhelper.Ending) {
	m.mu.Lock()
	if r.closing {
		m.mu.Unlock()
		return
	}
	r.closing = true
	m.mu.Unlock()

	r.stop()
	r.users.Wait() // a reply may still be searched for the key
	g := r.grant
	if g.Key != nil {
		g.Key.Wipe()
	}
	g.Pass, g.Leaf = "", tls.Certificate{}
	uses, last := g.Use.Total()

	m.mu.Lock()
	defer m.mu.Unlock()
	r.why = spelled(e.Reason)
	res := result{id: g.ID, why: r.why, uses: uses, last: last}
	m.store(r.asker, res) //nolint:contextcheck // the connection that asked, whoever ends the request
	if !e.Closed {
		m.reports++
		go m.report(context.WithoutCancel(ctx), g, r.waited, res) // whoever asked may be gone
	}
	m.run = nil
	close(r.over)
}

// spelled keeps a server from putting anything but a word on the program's
// screen.
func spelled(why string) string {
	if why == "" || len(why) > maxWhy || strings.Trim(why, "abcdefghijklmnopqrstuvwxyz_") != "" {
		return whyClosed
	}
	return why
}

// store keeps the result for the connection. The caller holds m.mu.
func (m *Manager) store(conn context.Context, res result) {
	if old, ok := m.results[conn]; ok {
		old.forget()
	}
	res.forget = context.AfterFunc(conn, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.results, conn)
	})
	m.results[conn] = res
}

// finish answers end: how request id ended, once, and only to the connection
// that asked. If it still lives, this ends it.
func (m *Manager) finish(ctx context.Context, id string) keywire.Reply {
	m.mu.Lock()
	r := m.run
	m.mu.Unlock()
	if r != nil && r.asker == ctx && r.grant.ID == id {
		m.end(ctx, r, keyhelper.Ending{Reason: keywire.EndExit})
		<-r.over
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	res, ok := m.results[ctx]
	if !ok || res.id != id {
		return keywire.Reply{Why: whyClosed}
	}
	res.forget()
	delete(m.results, ctx)
	return keywire.Reply{OK: true, Why: res.why, Uses: res.uses, Last: res.last}
}

// report tells the server until it has taken it, or closes it by itself. The
// time is that of the clock nobody can set. It gets no running: that would keep
// the private key for as long.
func (m *Manager) report(ctx context.Context, g *keyhelper.Grant, waited bool, res result) {
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.reports--
	}()
	until := g.AskedAwake + g.Deadline.Sub(g.Asked) + reportFor
	for pause := time.Second; !m.told(ctx, waited, res); pause *= 2 {
		if pause > 4*time.Second {
			pause = reportLater
		}
		time.Sleep(min(pause, until-m.d.Clock.Awake()))
		if m.d.Clock.Awake() >= until { // the computer may have slept meanwhile
			return
		}
	}
}

// told is whether the server knows now. Before the program waits, a server
// that doesn't know the request may still get it: the ask is on its way.
func (m *Manager) told(ctx context.Context, waited bool, res result) bool {
	ctx, cancel := context.WithTimeout(ctx, reportCall)
	defer cancel()
	err := m.d.Relay.End(ctx, res.id, res.why, res.uses, res.last)
	return err == nil || waited && errors.Is(err, keyhelper.ErrGone)
}
