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

// KeyStore is a Store that also keeps what the calls about keys need.
type KeyStore interface {
	Store
	Keys() keyuse.Store
}

// KeyUse runs the service for keys on stores made by open, which are empty.
func KeyUse(t *testing.T, open func(t *testing.T) KeyStore) {
	for name, fn := range map[string]func(*keyWorld){
		"OneKeyFromAskToEnd":           keyFromAskToEnd,
		"CountsNeverGoBack":            keyCounts,
		"EndsWithoutAReport":           keyMissingReports,
		"OverIsOver":                   keyOverIsOver,
		"PairingAgain":                 keyPairingAgain,
		"PairingRefused":               keyPairingRefused,
		"PairingWithoutASession":       keyPairingWithoutSession,
		"LateApprovals":                keyLateApprovals,
		"BlockAndRemoveEndRequests":    keyBlockAndRemove,
		"RemovedHelperEnds":            keyRemovedHelperEnds,
		"WarningsStay":                 keyWarningsStay,
		"WarningOfAnotherHelper":       keyWarningOfAnotherHelper,
		"WarningOfAHelperThatCameBack": keyWarningOfAHelperThatCameBack,
		"WaitsAfterNoAnswer":           keyWaits,
		"OwnSessionEndIsNoWayOut":      keySessionEnded,
		"AskedAgain":                   keyAskedAgain,
		"AskRefused":                   keyAskRefused,
		"Deadlines":                    keyDeadlines,
		"TimeIsReadUnderTheLock":       keyTimeUnderLock,
		"OtherAccounts":                keyOtherAccounts,
		"HelpersStatements":            keyStatements,
		"ManyRequests":                 keyManyRequests,
		"PushOnlyForNewRequests":       keyPush,
		"RaceOfAnswers":                keyRaceOfAnswers,
		"RaceOfEverything":             keyRaceOfEverything,
		"RaceOfAskAndEnd":              keyRaceOfAskAndEnd,
		"RaceOfChecks":                 keyRaceOfChecks,
	} {
		t.Run(name, func(t *testing.T) { fn(newKeyWorld(t, open(t))) })
	}
}

const keyServer = "https://cadenza.test"

// keyWorld is a service, one computer with a session, and its helper.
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
		agent: keyuse.Agent{Owner: owner, MachineID: machine, SessionID: session}, person: keyuse.Person{Owner: owner, SignIn: "d_phone"},
		helper: ed25519.NewKeyFromSeed([]byte(strings.Repeat("a", ed25519.SeedSize))), sealed: keywire.Base64(make([]byte, 2160))}
	w.svc = keyuse.NewService(keyuse.Deps{Store: s.Keys(), Clock: w.clock, Push: w.push, Server: keyServer})
	return w
}

func helperName(k ed25519.PrivateKey) string { return keywire.HelperID(k.Public().(ed25519.PublicKey)) }

func signKey(k ed25519.PrivateKey, prefix string, body []byte) string {
	return keywire.Base64(ed25519.Sign(k, append([]byte(prefix), body...)))
}

// pairing is the statement of helper k for w's computer.
func (w *keyWorld) pairing(k ed25519.PrivateKey, change func(*keywire.Pair)) (statement, sig string) {
	p := keywire.Pair{Context: w.svc.Context(w.agent), User: "lan", Helper: helperName(k), OS: "linux", Public: k.Public().(ed25519.PublicKey), At: w.clock.Now().Unix()}
	if change != nil {
		change(&p)
	}
	body := keywire.EncodePair(p)
	return string(body), signKey(k, keywire.PrefixPair, body)
}

func (w *keyWorld) pair(k ed25519.PrivateKey) (keyuse.Warned, error) {
	statement, sig := w.pairing(k, nil)
	return w.svc.PairHelper(w.ctx, w.agent, statement, sig)
}

func (w *keyWorld) approve(round int, unblock bool) error {
	_, err := w.svc.Approve(w.ctx, w.person, w.agent.MachineID, keyuse.Approval{Helper: helperName(w.helper), Round: round, Warn: keywire.AdminNo, Unblock: unblock})
	return err
}

func (w *keyWorld) block() (string, error) {
	return w.svc.Block(w.ctx, owner, w.agent.MachineID, helperName(w.helper))
}

func (w *keyWorld) remove() {
	w.Helper()
	state, err := w.svc.RemoveHelper(w.ctx, owner, w.agent.MachineID)
	if err != nil || state != "removed" {
		w.Fatalf("remove: %q, %v", state, err)
	}
}

// allowed pairs w's helper and allows it.
func (w *keyWorld) allowed() *keyWorld {
	w.Helper()
	_, err := w.pair(w.helper)
	must(w.T, err)
	must(w.T, w.approve(1, false))
	return w
}

// aRequest is a request as the helper writes it, by a number of its own.
func (w *keyWorld) aRequest(change func(*keywire.Request)) (id, request, sig string) {
	w.Helper()
	w.created++
	key := sha256.Sum256([]byte(strconv.Itoa(w.created)))
	p := keywire.Profiles()[0]
	at := w.clock.Now().Unix()
	c := w.svc.Context(w.agent)
	r := keywire.Request{V: 1, Kind: keywire.KindKey, ID: kernel.NewID("kr"), Server: c.Server, Account: c.Account, Machine: c.Machine,
		Helper: helperName(w.helper), Profile: p.Name, Address: p.Address, Methods: p.Methods, Fields: p.Fields(), Asked: at, Deadline: at + 600,
		Admin: keywire.AdminNo, Suite: keywire.Suite, Key: slices.Repeat(key[:], 38), SaysWhy: "a test"}
	if change != nil {
		change(&r)
	}
	body, err := keywire.EncodeRequest(r)
	must(w.T, err)
	return r.ID, string(body), signKey(w.helper, keywire.PrefixRequest, body)
}

// ask makes a new request, which has to be taken.
func (w *keyWorld) ask() (id string) {
	w.Helper()
	id, err := w.tryAsk()
	must(w.T, err)
	return id
}

func (w *keyWorld) tryAsk() (id string, err error) {
	w.Helper()
	id, request, sig := w.aRequest(nil)
	_, err = w.svc.Ask(w.ctx, w.agent, request, sig)
	return id, err
}

func (w *keyWorld) answer(id string) (string, error) {
	return w.svc.Answer(w.ctx, w.person, id, keyuse.Answer{Sealed: w.sealed, SeenWarn: keywire.AdminNo})
}

func (w *keyWorld) statement(op, id string, uses, status int, reason string) (statement, sig string) {
	body := keywire.EncodeStatement(keywire.Statement{Op: op, ID: id, Helper: helperName(w.helper), At: w.clock.Now().Unix(), Uses: uses, Status: status, Reason: reason})
	return string(body), signKey(w.helper, keywire.PrefixStatement, body)
}

func (w *keyWorld) check(id string, uses, status int) (keywire.State, error) {
	statement, sig := w.statement(keywire.OpCheck, id, uses, status, "")
	return w.svc.Check(w.ctx, id, statement, sig)
}

func (w *keyWorld) end(id string, uses, status int, reason string) (keywire.State, error) {
	statement, sig := w.statement(keywire.OpEnd, id, uses, status, reason)
	return w.svc.End(w.ctx, id, statement, sig)
}

// at brings a new request to a state.
func (w *keyWorld) at(state keydomain.RequestState) (id string) {
	w.Helper()
	id = w.ask()
	if state == keydomain.RequestWaiting {
		return id
	}
	_, err := w.answer(id)
	must(w.T, err)
	if state == keydomain.RequestSent {
		return id
	}
	_, err = w.check(id, 0, 0)
	must(w.T, err)
	if state == keydomain.RequestStopping {
		_, err = w.svc.Stop(w.ctx, owner, id)
		must(w.T, err)
	}
	return id
}

// stands checks a request as its owner reads it, and that sealed bytes are
// stored only while it is sent.
func (w *keyWorld) stands(id, state, result string, missing bool) keyuse.RequestRow {
	w.Helper()
	got, err := w.svc.Request(w.ctx, w.person, id)
	if err != nil || got.State != state || got.Result != result || got.LastReportMissing != missing {
		w.Errorf("the request is %s %q, missing %t, %v; want %s %q, missing %t", got.State, got.Result, got.LastReportMissing, err, state, result, missing)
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
	w.agent.SessionID = id
}

func (w *keyWorld) pass(d time.Duration) { w.clock.Advance(d) }
