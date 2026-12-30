package storetest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/account"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// signedInPeople are the sign-ins of one round: a browser and the app handed
// from it, another browser, and a Local device with the app handed from it.
type signedInPeople struct {
	browser, app, other, device, session, localApp string
	token                                          string // of the Local device
}

// signIns signs them in, under names of their own.
func (w *keyWorld) signIns() signedInPeople {
	w.Helper()
	w.created++
	n, a, now := fmt.Sprint(w.created), w.store.Access(), w.clock.Now()
	p := signedInPeople{browser: "d_browser" + n, app: "d_app" + n, other: "d_other" + n, device: "dv_" + n, localApp: "d_localapp" + n, token: "cdw_fixture" + n}
	hash := kernel.HashSecret(p.token)
	p.session = accessdomain.ParentWebSession + hash
	w.signIn(p.browser, "")
	w.signIn(p.app, p.browser)
	w.signIn(p.other, "")
	must(w.T, a.CreateTrustedDevice(w.ctx, &access.TrustedDevice{Owner: owner, ID: p.device, CreatedAt: now, LastSeenAt: now}))
	must(w.T, a.CreateWebSession(w.ctx, &accessdomain.WebSession{Owner: owner, DeviceID: p.device, TokenHash: hash, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}))
	w.signIn(p.localApp, p.session)
	return p
}

// withAccount stores the owner with the account that a sign-in needs.
func (w *keyWorld) withAccount() {
	w.Helper()
	must(w.T, w.store.Access().CreateOwner(w.ctx, &accessdomain.Owner{ID: owner, CreatedAt: t0}))
	must(w.T, w.store.Account().CreateAccount(w.ctx, &account.Account{ID: owner, Role: account.RoleMember, CreatedAt: t0}))
}

// tokenOf is the token of a sign-in made by signIn.
func tokenOf(id string) string { return "fixture_" + id }

// signIn stores a sign-in that lasts longer than any test's clock runs.
func (w *keyWorld) signIn(id, parent string) {
	w.Helper()
	d := &accessdomain.Device{ID: id, Account: owner, Kind: accessdomain.DeviceBrowser, TokenHash: kernel.HashSecret(tokenOf(id)), Parent: parent,
		CreatedAt: w.clock.Now(), LastUsedAt: w.clock.Now(), ExpiresAt: w.clock.Now().AddDate(1, 0, 0)}
	if parent != "" {
		d.Kind = accessdomain.DeviceApp
	}
	must(w.T, w.store.Access().CreateSigninDevice(w.ctx, d))
}

// signOut is one way a sign-in ends, and the sign-in that ends with it.
type signOut struct {
	name string
	who  func(signedInPeople) string
	end  func(*keyWorld, signedInPeople) error
}

func signOuts() []signOut {
	browser := func(p signedInPeople) string { return p.browser }
	app := func(p signedInPeople) string { return p.app }
	session := func(p signedInPeople) string { return p.session }
	localApp := func(p signedInPeople) string { return p.localApp }
	as := func(id string) *accessdomain.Principal { return &accessdomain.Principal{Owner: owner, DeviceID: id} }
	self := func(w *keyWorld, p signedInPeople) error {
		return w.signin().EndDevice(w.ctx, as(p.browser), p.browser)
	}
	other := func(w *keyWorld, p signedInPeople) error { return w.signin().EndDevice(w.ctx, as(p.other), p.browser) }
	remove := func(w *keyWorld, p signedInPeople) error {
		return w.access().RemoveDevice(w.ctx, as(p.other), p.device)
	}
	logout := func(w *keyWorld, p signedInPeople) error { return w.signin().Signout(w.ctx, p.token) }
	elsewhere := func(w *keyWorld, p signedInPeople) error { return w.signin().EndOtherDevices(w.ctx, as(p.other)) }
	reset := func(w *keyWorld, _ signedInPeople) error { return w.access().ResetPassword(w.ctx, "a long password") }
	suspend := func(w *keyWorld, _ signedInPeople) error { return w.signin().EndAll(w.ctx, owner) }
	again := func(w *keyWorld, p signedInPeople) error {
		_, err := w.signin().Open(w.ctx, access.Client{OldToken: tokenOf(p.browser)}, owner, access.MethodEmail)
		return err
	}
	return []signOut{
		{"signed out", browser, self},
		{"signed out by another", browser, other},
		{"signed in again in the same browser", browser, again},
		{"removed", session, remove},
		{"everywhere else", browser, elsewhere},
		{"parent signed out", app, self},
		{"parent removed", localApp, remove},
		{"Local session deleted", session, logout},
		{"Local reset", session, reset},
		{"account suspended", browser, suspend},
		{"account suspended, Local", session, suspend},
	}
}

func (w *keyWorld) signin() *access.Signin {
	return access.NewSignin(access.SigninDeps{Store: w.store.Access(), Clock: w.clock, Pub: eventlog.NewBus(0)})
}

func (w *keyWorld) access() *access.Service {
	return access.NewService(w.store.Access(), w.clock, eventlog.NewBus(0))
}

// round is a computer that was allowed and waits for an answer. A reset
// removes the computers, so each round has one of its own.
func (w *keyWorld) round() (keyWorld, string) {
	w.Helper()
	machine, session := kernel.NewID("m"), kernel.NewID("s")
	liveSession(w.T, w.store, machine, session)
	n := *w
	n.agent.MachineID, n.agent.SessionID, n.agent.External = machine, session, session
	n.fresh()
	n.allowed()
	return n, n.ask(nil)
}

// signInAgain signs the person who allows computers in, if they were signed out.
func (w *keyWorld) signInAgain() {
	w.Helper()
	d, err := w.store.Access().GetSigninDevice(w.ctx, w.person.SignIn)
	if err == nil && d.SignedIn(w.clock.Now()) {
		return
	}
	w.created++
	w.person.SignIn = fmt.Sprintf("d_phone%d", w.created)
	w.signIn(w.person.SignIn, "")
}

// Signing out ends the program of a key that was given once, as Stop does.
// When the key was used up stays as it was, and what is over stays used.
func keySignOutStopsUsed(w *keyWorld) {
	w.withAccount()
	for _, way := range signOuts() {
		for _, said := range []string{"", keywire.Running, keywire.Worked} {
			w.signInAgain()
			r, _ := w.round()
			p := w.signIns()
			r.person.SignIn = way.who(p)
			id := r.ask(func(q *keywire.Request) { once(q); q.Name = "ONCE" })
			_, err := r.answer(id, keywire.Once)
			must(w.T, err)
			_, err = r.check(id)
			must(w.T, err)
			r.started(id, aStart(keywire.Automatic, 1))
			if said != "" {
				must(w.T, r.report(id, 1, said, 0))
			}
			used, err := w.store.Keys().KeyRequest(w.ctx, owner, id)
			must(w.T, err)
			w.pass(time.Second)
			must(w.T, way.end(w, p))
			want := keywire.Stopped
			if said == keywire.Worked {
				want = keywire.Consumed
			}
			q, err := w.store.Keys().KeyRequest(w.ctx, owner, id)
			must(w.T, err)
			if q.Result != want || q.Open() || !q.ClosedAt.Equal(used.ClosedAt) {
				w.Errorf("%s while its program said %q: %s %q at %v, want %q at %v", way.name, said, q.State, q.Result, q.ClosedAt, want, used.ClosedAt)
			}
			if way.name == "Local reset" {
				continue // it removed the computer, which hears so
			}
			if got, err := r.check(id); err != nil || got.Result != want {
				w.Errorf("%s: the computer hears %q, %v, want %q", way.name, got.Result, err, want)
			}
		}
	}
}

// StartDuringSignOut starts a key for a time while its sign-in ends: the end
// waits for the start, so none is allowed once somebody is signed out. waits
// returns when a transaction waits for a lock, or when over is closed.
func StartDuringSignOut(t *testing.T, s KeyStore, waits func(over <-chan struct{})) {
	w := newKeyWorld(t, s)
	w.allowed()
	id, p := w.ask(nil), w.signIns()
	w.person.SignIn = p.browser
	_, err := w.answer(id, keywire.QuarterHour)
	must(w.T, err)
	_, err = w.check(id)
	must(w.T, err)
	over := make(chan struct{})
	var ended error
	svc := keyuse.NewService(keyuse.Deps{Store: startingKeys{w.store.Keys(), func() {
		go func() {
			defer close(over)
			ended = w.signin().EndDevice(w.ctx, &accessdomain.Principal{Owner: owner, DeviceID: p.other}, p.browser)
		}()
		waits(over)
		select {
		case <-over:
			w.Error("the sign-in ended while a start was being allowed")
		default:
		}
	}}, Clock: w.clock, Server: keyServer})
	statement, sig := w.say(id, aStart(keywire.Run, 1))
	if got, err := svc.Start(w.ctx, id, statement, sig); err != nil || !got.Authorized {
		w.Errorf("the start before the end: %+v, %v", got, err)
	}
	<-over
	must(w.T, ended)
	if got, err := w.start(id, aStart(keywire.Run, 2)); err != nil || got.Authorized || got.Result != keywire.Stopped {
		w.Errorf("a start after it: %+v, %v", got, err)
	}
}

// startingKeys runs during once a start has looked at its request.
type startingKeys struct {
	keyuse.Store
	during func()
}

type startingRepo struct {
	keyuse.Repo
	during func()
}

func (s startingKeys) InTx(ctx context.Context, fn func(keyuse.Repo) error) error {
	return s.Store.InTx(ctx, func(r keyuse.Repo) error { return fn(startingRepo{r, s.during}) })
}

func (r startingRepo) KeyStarts(ctx context.Context, o kernel.OwnerID, id string) (keydomain.Starts, error) {
	r.during()
	return r.Repo.KeyStarts(ctx, o, id)
}
