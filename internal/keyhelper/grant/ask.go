package grant

import (
	"context"
	"crypto/hpke"
	"crypto/rand"
	"errors"
	"net/url"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

const (
	lifetime   = 600 // seconds from the ask to the deadline
	maxReports = 8
	leafBefore = time.Minute // the program's clock may be a little behind
	passPrefix = "cdzpass_"
	passSize   = 32
)

func (m *Manager) ask(ctx context.Context, c keywire.Control) keywire.Reply {
	if !m.d.ID.Paired() {
		return keywire.Reply{Why: whyNotPaired}
	}
	if !m.reserve() {
		return keywire.Reply{Why: whyBusy}
	}
	r, sig, why := m.request(ctx, c)
	m.mu.Lock()
	m.asking = false
	m.run = r
	m.mu.Unlock()
	if r == nil {
		return keywire.Reply{Why: why}
	}
	go m.follow(ctx, r)
	return keywire.Reply{OK: true, ID: r.grant.ID, Request: string(r.body), Sig: keywire.Base64(sig)}
}

// reserve takes the place before the slow part, so two asks never both get it.
func (m *Manager) reserve() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.asking || m.run != nil || m.reports >= maxReports {
		return false
	}
	m.asking = true
	return true
}

// request writes and signs what the program asks for.
func (m *Manager) request(ctx context.Context, c keywire.Control) (r *running, sig []byte, why string) {
	profiles := keywire.Profiles()
	i := slices.IndexFunc(profiles, func(p keywire.Profile) bool { return p.Name == c.Profile })
	if i < 0 {
		return nil, nil, whyFailed
	}
	profile := profiles[i]
	admin, ok := m.remember(ctx)
	if !ok {
		return nil, nil, keywire.EndAdmin
	}
	priv, err := hpke.MLKEM768X25519().GenerateKey()
	if err != nil {
		return nil, nil, whyFailed
	}
	now, awake := m.d.Clock.Now(), m.d.Clock.Awake()
	if awake == unreadable {
		return nil, nil, keywire.EndClock
	}
	g := &keyhelper.Grant{ID: kernel.NewID("kr"), Profile: profile, Asked: now, Deadline: time.Unix(now.Unix()+lifetime, 0),
		AskedAwake: awake, Admin: admin, Use: NewUse()}
	home := m.d.ID.Context()
	body, err := keywire.EncodeRequest(keywire.Request{V: 1, Kind: keywire.KindKey, ID: g.ID, Server: home.Server, Account: home.Account,
		Machine: home.Machine, Helper: m.d.ID.ID(), Profile: profile.Name, Address: profile.Address, Methods: profile.Methods,
		Fields: profile.Fields(), Asked: now.Unix(), Deadline: g.Deadline.Unix(), Admin: admin, Suite: keywire.Suite,
		Key: priv.PublicKey().Bytes(), SaysAgent: c.SaysAgent, SaysTask: c.SaysTask, SaysWhy: c.SaysWhy})
	if err != nil {
		return nil, nil, whyFailed
	}
	r = &running{grant: g, asker: ctx, priv: priv, body: body, over: make(chan struct{})}
	r.ctx, r.stop = context.WithCancel(ctx)
	return r, m.d.ID.Sign(keywire.PrefixRequest, body), ""
}

// remember checks the administrator rights and keeps what it found. A check
// that was cut off found nothing out: nothing is kept, and the next one checks
// again. Not ok: cut off, or it can't be kept.
func (m *Manager) remember(ctx context.Context) (kept keywire.Admin, ok bool) {
	fresh := m.facts(ctx)
	if ctx.Err() != nil {
		return "", false
	}
	kept, err := m.d.ID.RememberAdmin(fresh)
	return keywire.Strongest(kept, fresh), err == nil
}

// wait answers once the key is here or the request is over.
func (m *Manager) wait(ctx context.Context, id string) keywire.Reply {
	m.mu.Lock()
	r := m.run
	if r == nil || r.grant.ID != id || r.asker != ctx || r.waited || r.closing {
		m.mu.Unlock()
		return keywire.Reply{Why: whyClosed}
	}
	r.waited = true
	r.users.Add(1)
	m.mu.Unlock()
	if reply, err := m.receive(ctx, r); err == nil {
		return reply
	} else if reason := (endWith{}); errors.As(err, &reason) {
		m.end(ctx, r, keyhelper.Ending{Reason: reason.why})
	}
	<-r.over
	return keywire.Reply{Why: r.why}
}

// endWith is an error that ends the request, with the reason the server hears.
type endWith struct{ why string }

func (e endWith) Error() string { return e.why }

// errOver: somebody else ended the request.
var errOver = errors.New("over")

// receive waits for the sealed answer.
func (m *Manager) receive(ctx context.Context, r *running) (keywire.Reply, error) {
	defer r.users.Done()
	permit := m.d.Watch(r.ctx, r.grant) //nolint:contextcheck // it ends with the request, not only with the connection
	r.grant.Permit = permit
	go m.followPermit(ctx, r, permit)
	sealed := permit.Sealed()
	for {
		select {
		case <-r.ctx.Done():
			return keywire.Reply{}, errOver
		case answer, ok := <-sealed:
			if ok {
				return m.unlock(r, answer)
			}
			sealed = nil // how it ended comes on the other channel
		}
	}
}

// unlock opens the answer and gives the program its pass. What it put into the
// grant is wiped at the end, also when a later step fails.
func (m *Manager) unlock(r *running, answer []byte) (keywire.Reply, error) {
	g, priv := r.grant, r.priv
	r.priv = nil
	admin, ok := m.remember(r.ctx)
	if r.ctx.Err() != nil {
		return keywire.Reply{}, errOver
	}
	if !ok || admin != g.Admin { // it only grows, so another one is a stronger one
		return keywire.Reply{}, endWith{keywire.EndAdmin}
	}
	if why := timeUp(m.d.Clock, g); why != "" {
		return keywire.Reply{}, endWith{why}
	}
	values, err := keywire.Open(priv, r.body, answer)
	if err != nil {
		return keywire.Reply{}, endWith{keywire.EndLost}
	}
	if g.Key, err = moved(values[0], m.d.Secret); err != nil {
		return keywire.Reply{}, endWith{keywire.EndLost}
	}
	address, err := url.Parse(g.Profile.Address)
	if err != nil {
		return keywire.Reply{}, endWith{keywire.EndLost}
	}
	leaf, issuer, err := m.d.Issue(address.Hostname(), g.Asked.Add(-leafBefore), g.Deadline)
	if err != nil {
		return keywire.Reply{}, endWith{keywire.EndLost}
	}
	pass := make([]byte, passSize)
	if _, err := rand.Read(pass); err != nil {
		return keywire.Reply{}, endWith{keywire.EndLost}
	}
	g.Leaf, g.Pass = leaf, passPrefix+keywire.Base64(pass)
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.closing {
		return keywire.Reply{}, errOver
	}
	r.live = true
	return keywire.Reply{OK: true, Pass: g.Pass, Issuer: string(issuer), Deadline: g.Deadline.Unix(), Admin: g.Admin}, nil
}

// moved is the value in memory that can be wiped. Where it was, nothing is left.
func moved(value []byte, secret func(n int) (keyhelper.Secret, error)) (keyhelper.Secret, error) {
	defer clear(value)
	s, err := secret(len(value))
	if err != nil {
		return nil, err
	}
	if len(s.Bytes()) != len(value) {
		s.Wipe()
		return nil, errors.New("another size than asked for")
	}
	copy(s.Bytes(), value)
	return s, nil
}
