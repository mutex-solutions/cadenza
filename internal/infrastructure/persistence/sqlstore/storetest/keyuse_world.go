package storetest

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

const keyServer = "https://cadenza.test"

// keyWorld is a service, one computer with a session, and its identity.
type keyWorld struct {
	*testing.T
	ctx     context.Context
	store   KeyStore
	clock   *kernel.FakeClock
	push    *keyPushes
	svc     *keyuse.Service
	agent   keyuse.Agent
	person  keyuse.Person
	helper  ed25519.PrivateKey
	sealed  string
	created int
}

// keyPushes keeps whom the service told of which request.
type keyPushes struct {
	mu   sync.Mutex
	sent []string
}

func (p *keyPushes) KeyRequested(_ context.Context, o kernel.OwnerID, id string, signIns []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sent = append(p.sent, string(o)+" "+id+" "+strings.Join(signIns, ","))
}

func (p *keyPushes) all() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.sent)
}

func newKeyWorld(t *testing.T, s KeyStore) *keyWorld {
	machine, session := kernel.NewID("m"), kernel.NewID("s")
	liveSession(t, s, machine, session)
	w := &keyWorld{T: t, ctx: t.Context(), store: s, clock: kernel.NewFakeClock(t0), push: &keyPushes{},
		agent: keyuse.Agent{Computer: keyuse.Computer{Owner: owner, MachineID: machine}, SessionID: session, External: session, Name: "claude-code"}, person: keyuse.Person{Owner: owner, SignIn: "d_phone"},
		helper: ed25519.NewKeyFromSeed([]byte(strings.Repeat("a", ed25519.SeedSize))), sealed: keywire.Base64(make([]byte, keywire.SealedSize))}
	w.svc = keyuse.NewService(keyuse.Deps{Store: s.Keys(), Clock: w.clock, Push: w.push, Server: keyServer})
	if _, err := s.Access().GetSigninDevice(w.ctx, w.person.SignIn); kernel.Is(err, kernel.KindNotFound) {
		w.signIn(w.person.SignIn, "")
	}
	return w
}

func helperName(k ed25519.PrivateKey) string { return keywire.HelperID(k.Public().(ed25519.PublicKey)) }

func signKey(k ed25519.PrivateKey, prefix string, body []byte) string {
	return keywire.Base64(ed25519.Sign(k, append([]byte(prefix), body...)))
}

// pairing is the statement of identity k for w's computer.
func (w *keyWorld) pairing(k ed25519.PrivateKey, change func(*keywire.Pair)) (statement, sig string) {
	p := keywire.Pair{Context: w.svc.Context(w.agent.Computer), User: "lan", Helper: helperName(k), OS: "linux", Public: k.Public().(ed25519.PublicKey), At: w.clock.Now().Unix()}
	if change != nil {
		change(&p)
	}
	body := keywire.EncodePair(p)
	return string(body), signKey(k, keywire.PrefixPair, body)
}

func (w *keyWorld) pair(k ed25519.PrivateKey) (keyuse.KeyState, error) {
	statement, sig := w.pairing(k, nil)
	return w.svc.PairHelper(w.ctx, w.agent.Computer, statement, sig)
}

func (w *keyWorld) approve(round int, unblock bool) error {
	_, err := w.svc.Approve(w.ctx, w.person, w.agent.MachineID, keyuse.Approval{Helper: helperName(w.helper), Round: round, Unblock: unblock})
	return err
}

func (w *keyWorld) block() (keyuse.KeyState, error) {
	return w.svc.Block(w.ctx, w.agent.Computer, w.looked())
}

// looked is the pairing as the owner sees it now.
func (w *keyWorld) looked() keyuse.Pairing {
	h, err := w.store.Keys().KeyHelper(w.ctx, owner, w.agent.MachineID)
	if err != nil {
		return keyuse.Pairing{}
	}
	return keyuse.Pairing{Helper: h.ID, Round: h.Round}
}

func (w *keyWorld) remove() {
	w.Helper()
	got, err := w.svc.RemoveHelper(w.ctx, w.agent.Computer)
	if err != nil || got.State != "removed" {
		w.Fatalf("remove: %+v, %v", got, err)
	}
}

// fresh gives w's computer another identity, as a new pairing makes one.
func (w *keyWorld) fresh() {
	w.created++
	seed := sha256.Sum256([]byte("identity " + strconv.Itoa(w.created) + w.agent.MachineID))
	w.helper = ed25519.NewKeyFromSeed(seed[:])
}

// allowed pairs w's identity and allows it.
func (w *keyWorld) allowed() *keyWorld {
	w.Helper()
	_, err := w.pair(w.helper)
	must(w.T, err)
	must(w.T, w.approve(w.looked().Round, false))
	return w
}

// aRequest is a request as the computer writes it, by a number of its own: for
// a quarter of an hour, if change doesn't say otherwise.
func (w *keyWorld) aRequest(change func(*keywire.Request)) (id, request, sig string) {
	w.Helper()
	w.created++
	key := sha256.Sum256([]byte(strconv.Itoa(w.created)))
	at := w.clock.Now().Unix()
	c := w.svc.Context(w.agent.Computer)
	r := keywire.Request{V: keywire.Version, Kind: keywire.KindKey, ID: kernel.NewID("kr"), Server: c.Server, Account: c.Account, Machine: c.Machine,
		Helper: helperName(w.helper), Name: "TOKEN", Fields: []keywire.Field{{Name: "TOKEN", Kind: keywire.Token, Label: "TOKEN"}}, Method: "env",
		Agent: w.agent.Name, Session: w.agent.SessionID, Argv: []string{"tool", ""}, Program: "/bin/tool", Folder: "/work", Asked: at, Deadline: at + 600,
		Duration: keywire.QuarterHour, Suite: keywire.Suite, Key: slices.Repeat(key[:], 38), Why: "a test"}
	if change != nil {
		change(&r)
	}
	body, err := keywire.EncodeRequest(r)
	must(w.T, err)
	return r.ID, string(body), signKey(w.helper, keywire.PrefixRequest, body)
}

// These change a request before it is signed.
func once(r *keywire.Request) { r.Duration = keywire.Once }

func named(name string) func(*keywire.Request) { return func(r *keywire.Request) { r.Name = name } }

func aCode(r *keywire.Request) {
	r.Duration, r.Fields[0].Kind, r.Deadline = keywire.Once, keywire.OTP, r.Asked+keywire.OTPAnswerSeconds
}

func aPage(r *keywire.Request) {
	r.Method, r.Site, r.Submit = keywire.Fill, "https://studio.test", "send"
	r.Fields = []keywire.Field{{Name: "name=login", Kind: keywire.Username, Label: "Email"}, {Kind: keywire.Password, Label: "Mot de passe 雪"}}
	r.Argv, r.Program, r.Folder = nil, "", ""
}

// ask makes a new request, which has to be taken.
func (w *keyWorld) ask(change func(*keywire.Request)) (id string) {
	w.Helper()
	id, got, err := w.tryAsk(change)
	must(w.T, err)
	if got.State != "waiting" || got.ID != "" {
		w.Fatalf("asked: %+v", got)
	}
	return id
}

func (w *keyWorld) tryAsk(change func(*keywire.Request)) (id string, got keyuse.KeyState, err error) {
	w.Helper()
	id, request, sig := w.aRequest(change)
	got, err = w.svc.Ask(w.ctx, w.agent, request, sig)
	return id, got, err
}

func (w *keyWorld) answer(id string, d keywire.Duration) (keyuse.KeyState, error) {
	return w.svc.Answer(w.ctx, w.person, id, keyuse.Answer{Sealed: w.sealed, Duration: d})
}

// say signs a statement about request id with what st has besides.
func (w *keyWorld) say(id string, st keywire.Statement) (statement, sig string) {
	st.ID, st.Helper, st.At = id, helperName(w.helper), w.clock.Now().Unix()
	body := keywire.EncodeStatement(st)
	return string(body), signKey(w.helper, keywire.PrefixStatement, body)
}

func (w *keyWorld) check(id string) (keywire.State, error) {
	statement, sig := w.say(id, keywire.Statement{Op: keywire.OpCheck})
	return w.svc.Check(w.ctx, id, statement, sig)
}

func (w *keyWorld) end(id string) (keywire.State, error) {
	statement, sig := w.say(id, keywire.Statement{Op: keywire.OpEnd, Reason: keywire.EndCancel})
	return w.svc.End(w.ctx, id, statement, sig)
}

// aStart is the approved start of aRequest, or any other command.
func aStart(kind string, attempt int64) keywire.Statement {
	st := keywire.Statement{Op: keywire.OpStart, Kind: kind, Attempt: attempt, Method: keywire.Env, Argv: []string{"tool", ""}, Program: "/bin/tool", Folder: "/work"}
	if kind == keywire.Run {
		st.Argv = []string{"other", "a\tb"}
	}
	return st
}

func (w *keyWorld) start(id string, st keywire.Statement) (keywire.State, error) {
	statement, sig := w.say(id, st)
	return w.svc.Start(w.ctx, id, statement, sig)
}

// started makes a start that has to be allowed.
func (w *keyWorld) started(id string, st keywire.Statement) keywire.State {
	w.Helper()
	got, err := w.start(id, st)
	if err != nil || !got.Authorized || got.ID != id || got.Attempt != st.Attempt {
		w.Fatalf("start %d: %+v, %v", st.Attempt, got, err)
	}
	return got
}

func (w *keyWorld) report(id string, attempt int64, result string, code int) error {
	return w.reported(id, keywire.Statement{Attempt: attempt, Result: result, Status: code})
}

func (w *keyWorld) reported(id string, st keywire.Statement) error {
	st.Op = keywire.OpReport
	statement, sig := w.say(id, st)
	_, err := w.svc.Report(w.ctx, id, statement, sig)
	return err
}

// at brings a new request for d to a state.
func (w *keyWorld) at(state keydomain.RequestState, d keywire.Duration) (id string) {
	w.Helper()
	id = w.ask(func(r *keywire.Request) { r.Duration = d })
	if state == keydomain.RequestWaiting {
		return id
	}
	_, err := w.answer(id, d)
	must(w.T, err)
	if state == keydomain.RequestLive {
		got, err := w.check(id)
		if err != nil || got.Sealed == "" {
			w.Fatalf("fetched: %s with %d letters, %v", got.State, len(got.Sealed), err)
		}
	}
	return id
}

// stands checks a request as its owner reads it, and that sealed bytes are
// stored only while it is sent.
func (w *keyWorld) stands(id, state, result string) keyuse.RequestRow {
	w.Helper()
	got, err := w.svc.Request(w.ctx, w.person, id)
	if err != nil || got.State != state || got.Result != result {
		w.Errorf("the request is %s %q, %v; want %s %q", got.State, got.Result, err, state, result)
	}
	w.sealedOnlyInSent(id)
	return got
}

func (w *keyWorld) sealedOnlyInSent(id string) {
	w.Helper()
	q, err := w.store.Keys().KeyRequest(w.ctx, owner, id)
	must(w.T, err)
	if (q.Sealed != "") != (q.State == keydomain.RequestSent) {
		w.Errorf("%s request holds %d sealed letters", q.State, len(q.Sealed))
	}
}

// refused checks the kind and the reason of a refusal.
func (w *keyWorld) refused(what string, err error, kind kernel.Kind, reason string) {
	w.Helper()
	if !kernel.Is(err, kind) || !kernel.HasReason(err, reason) {
		w.Errorf("%s: %v, want %s %q", what, err, kind, reason)
	}
}

func (w *keyWorld) helperRow() keyuse.HelperRow {
	w.Helper()
	rows, err := w.svc.Helpers(w.ctx, owner)
	if err != nil || len(rows) != 1 {
		w.Fatalf("%d computers, %v", len(rows), err)
	}
	return rows[0]
}

// newSession is another session of w's computer.
func (w *keyWorld) newSession() {
	id := kernel.NewID("s")
	must(w.T, w.store.Access().CreateAgentSession(w.ctx, &accessdomain.AgentSession{ID: id, Owner: owner, MachineID: w.agent.MachineID,
		Agent: "claude-code", ExternalID: id, KeyHash: kernel.NewID("k"), CreatedAt: t0, LastUsedAt: t0}))
	w.agent.SessionID, w.agent.External = id, id
}

func (w *keyWorld) pass(d time.Duration) { w.clock.Advance(d) }
