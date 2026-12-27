package keyuse_test

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/keydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// What the calls do with real storage is tested on both databases, in
// sqlstore/storetest. Here storage fails, or takes anything.

var (
	start = time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)
	agent = keyuse.Agent{Owner: "o_1", MachineID: "m_1", SessionID: "s_1"}
)

const server = "https://cadenza.test"

// memory is storage for one computer. The call named failing doesn't work.
type memory struct {
	keyuse.Store
	helper  *keydomain.Helper
	request *keydomain.Request
	failing string
}

var errDisk = errors.New("the disk is full")

func (m *memory) fails(call string) error {
	if m.failing == call {
		return kernel.Internal(errDisk, "%s", call)
	}
	return nil
}

// InTx puts everything back when fn fails, as a database does.
func (m *memory) InTx(_ context.Context, fn func(keyuse.Repo) error) error {
	work := *m
	if err := fn(&work); err != nil {
		return err
	}
	if err := m.fails("commit"); err != nil {
		return err
	}
	*m = work
	return nil
}

func (m *memory) LockRequests(context.Context, kernel.OwnerID, string) error { return m.fails("lock") }

func (m *memory) SessionLiveSince(context.Context, kernel.OwnerID, string, time.Time) (bool, error) {
	return true, m.fails("session")
}

func (m *memory) KeyHelper(context.Context, kernel.OwnerID, string) (*keydomain.Helper, error) {
	if m.helper == nil {
		return nil, errors.Join(m.fails("helper"), kernel.NotFound("no helper"))
	}
	h := *m.helper
	return &h, m.fails("helper")
}

func (m *memory) SaveKeyHelper(_ context.Context, h *keydomain.Helper) error {
	if h == nil {
		return kernel.Internal(nil, "save no helper")
	}
	m.helper = h
	return m.fails("save helper")
}

func (m *memory) KeyRequestOfHelper(context.Context, string) (*keydomain.Request, error) {
	if m.request == nil {
		return nil, kernel.NotFound("no request")
	}
	q := *m.request
	return &q, m.fails("request")
}

func (m *memory) KeyRequest(ctx context.Context, _ kernel.OwnerID, id string) (*keydomain.Request, error) {
	return m.KeyRequestOfHelper(ctx, id)
}

func (m *memory) OpenKeyRequests(context.Context, kernel.OwnerID, string) ([]*keydomain.Request, error) {
	if m.request == nil || !m.request.Open() {
		return nil, m.fails("open requests")
	}
	q := *m.request
	return []*keydomain.Request{&q}, m.fails("open requests")
}

func (m *memory) AddKeyRequest(_ context.Context, q *keydomain.Request) error {
	m.request = q
	return m.fails("add")
}

func (m *memory) SaveKeyRequest(_ context.Context, q *keydomain.Request) error {
	m.request = q
	return m.fails("save request")
}

type pushes struct{ ids []string }

func (p *pushes) KeyRequested(_ context.Context, _ kernel.OwnerID, id string, _ []string) {
	p.ids = append(p.ids, id)
}

type world struct {
	mem    *memory
	push   *pushes
	svc    *keyuse.Service
	helper *keytest.Identity
	v      keytest.Values
}

// messages are what the helper sends in every world. Making them is slow.
var messages = sync.OnceValue(func() keytest.Values {
	at := keywire.Context{Server: server, Account: string(agent.Owner), Machine: agent.MachineID}
	v, _ := keytest.Example(keytest.NewIdentity(7), at, start, keytest.StoryNamed("stopped during use"))
	return v
})

func newWorld() *world {
	w := &world{mem: &memory{}, push: &pushes{}, helper: keytest.NewIdentity(7), v: messages()}
	w.svc = keyuse.NewService(keyuse.Deps{Store: w.mem, Clock: kernel.NewFakeClock(start), Push: w.push, Server: server})
	return w
}

func (w *world) text(name string) string { return w.v[name].(string) }

// to brings the world to where a step begins, over working storage.
func (w *world) to(t *testing.T, step string) *world {
	t.Helper()
	ctx, person := t.Context(), keyuse.Person{Owner: "o_1", SignIn: "d_1"}
	for _, s := range []struct {
		name string
		do   func() error
	}{
		{"pair", func() error {
			_, err := w.svc.PairHelper(ctx, agent, w.text("pair"), w.text("pair_sig"))
			return err
		}},
		{"approve", func() error {
			_, err := w.svc.Approve(ctx, person, "m_1", keyuse.Approval{Helper: w.helper.ID(), Round: 1, Warn: "no"})
			return err
		}},
		{"ask", func() error {
			_, err := w.svc.Ask(ctx, agent, w.text("request"), w.text("request_sig"))
			return err
		}},
		{"answer", func() error {
			_, err := w.svc.Answer(ctx, person, w.text("id"), keyuse.Answer{Sealed: w.text("sealed"), SeenWarn: "no"})
			return err
		}},
	} {
		if s.name == step {
			return w
		}
		if err := s.do(); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// When storage fails nothing is handed out: no sealed key, no state, no push.
func TestFailingStorageGivesNothingOut(t *testing.T) {
	for _, failing := range []string{"lock", "session", "helper", "request", "open requests", "save request", "save helper", "commit"} {
		w := newWorld().to(t, "")
		w.mem.failing = failing
		got, err := w.svc.Check(t.Context(), w.text("id"), w.text("check_sent"), w.text("check_sent_sig"))
		if !kernel.Is(err, kernel.KindInternal) || got != (keywire.State{}) {
			t.Errorf("check while %q fails: %s with %d sealed letters, %v", failing, got.State, len(got.Sealed), err)
		}
		w.mem.failing = ""
		if got, err := w.svc.Check(t.Context(), w.text("id"), w.text("check_sent"), w.text("check_sent_sig")); err != nil || got.Sealed == "" {
			t.Errorf("the check after %q failed: %s without the key, %v", failing, got.State, err)
		}
	}
	for _, failing := range []string{"lock", "session", "helper", "open requests", "save helper", "add", "commit"} {
		w := newWorld().to(t, "ask")
		w.mem.failing = failing
		got, err := w.svc.Ask(t.Context(), agent, w.text("request"), w.text("request_sig"))
		if !kernel.Is(err, kernel.KindInternal) || got != (keyuse.Warned{}) || len(w.push.ids) != 0 {
			t.Errorf("ask while %q fails: %+v, %v, %d pushes", failing, got, err, len(w.push.ids))
		}
	}
}

// A request without its computer's helper is a broken database, not a reason to go on.
func TestRequestWithoutAHelper(t *testing.T) {
	w := newWorld().to(t, "")
	w.mem.helper = nil
	if got, err := w.svc.Check(t.Context(), w.text("id"), w.text("check_sent"), w.text("check_sent_sig")); !kernel.Is(err, kernel.KindInternal) || got.Sealed != "" {
		t.Errorf("check: %s, %v", got.State, err)
	}
}

// Errors go to agents, people and logs. None has the sealed key, a signature or
// what an agent wrote.
func TestErrorsSayNothingOfTheMessage(t *testing.T) {
	w := newWorld().to(t, "")
	ctx, person := t.Context(), keyuse.Person{Owner: "o_1"}
	var errs []error
	keep := func(_ any, err error) { errs = append(errs, err) }
	keep(w.svc.Answer(ctx, person, w.text("id"), keyuse.Answer{Sealed: w.text("sealed"), SeenWarn: "no"}))
	keep(w.svc.Answer(ctx, person, w.text("id"), keyuse.Answer{Sealed: w.text("sealed") + "A", SeenWarn: "no"}))
	keep(w.svc.Ask(ctx, agent, w.text("request"), w.text("request_2_sig")))
	keep(w.svc.Ask(ctx, agent, w.text("request_broken"), w.text("request_broken_sig")))
	keep(w.svc.Check(ctx, w.text("id"), w.text("check_broken"), w.text("check_broken_sig")))
	keep(w.svc.PairHelper(ctx, agent, w.text("other_pair"), w.text("other_pair_sig")))
	w.mem.failing = "save request"
	keep(w.svc.Check(ctx, w.text("id"), w.text("check_sent"), w.text("check_sent_sig")))
	for i, err := range errs {
		if err == nil {
			t.Fatalf("call %d was not refused", i)
		}
		for name, value := range w.v {
			if s, ok := value.(string); ok && len(s) > 20 && name != "server" && strings.Contains(err.Error(), s[:20]) {
				t.Errorf("an error has the start of %s: %v", name, err)
			}
		}
	}
}

// A request that is over can be read, and a late helper answered, when its
// computer's helper is gone.
func TestClosedRequestWithoutAHelper(t *testing.T) {
	m := &memory{request: &keydomain.Request{ID: "kr_1", Owner: "o_1", MachineID: "m_1", State: keydomain.RequestClosed, Result: keydomain.ResultExpired}}
	svc := keyuse.NewService(keyuse.Deps{Store: m, Clock: kernel.NewFakeClock(time.Unix(1798387200, 0))})
	got, err := svc.Request(t.Context(), keyuse.Person{Owner: "o_1"}, "kr_1")
	if err != nil || got.State != "closed" || got.Result != keydomain.ResultExpired {
		t.Errorf("%+v, %v", got, err)
	}
	if _, err := svc.Stop(t.Context(), "o_1", "kr_1"); !kernel.HasReason(err, kernel.ReasonClosed) {
		t.Errorf("stop: %v, want it closed", err)
	}
}

type refusedMessages []struct{ Case, Body, Want string }

// sharedMessages are the examples the helper, the server and the apps share.
type sharedMessages struct {
	Seed    string          `json:"helper_seed_hex"`
	Pair    string          `json:"pair"`
	PairSig string          `json:"pair_sig"`
	Request string          `json:"request"`
	Sig     string          `json:"sig"`
	Pairs   refusedMessages `json:"refused_pairs"`
	Go      refusedMessages `json:"refused"`
	TS      refusedMessages `json:"refused_by_ts"`
}

// refusedAsAgreed counts the messages that call refuses as they say, though
// their helper signed them.
func refusedAsAgreed(t *testing.T, seed []byte, prefix string, all refusedMessages, call func(body, sig string) error) (n int) {
	t.Helper()
	for _, c := range all {
		if c.Want == "ok" {
			continue // only the apps refuse it
		}
		err := call(c.Body, keywire.Base64(ed25519.Sign(ed25519.NewKeyFromSeed(seed), []byte(prefix+c.Body))))
		want := kernel.Is(err, kernel.KindInvalid) && strings.Contains(err.Error(), "broken")
		if c.Want == "update" {
			want = kernel.HasReason(err, kernel.ReasonNeedsUpdate)
		}
		if !want {
			t.Errorf("%s: %v, want it refused as %s", c.Case, err, c.Want)
			continue
		}
		n++
	}
	return n
}

// What everybody agreed to refuse is refused here too. The two valid examples
// pass, with the signatures they came with.
func TestSharedRefusals(t *testing.T) {
	raw, err := os.ReadFile("../../pkg/keywire/testdata/vectors.json")
	must(t, err)
	var v sharedMessages
	must(t, json.Unmarshal(raw, &v))
	seed, err := hex.DecodeString(v.Seed)
	must(t, err)
	pair, err := keywire.ParsePair([]byte(v.Pair))
	must(t, err)

	a := keyuse.Agent{Owner: kernel.OwnerID(pair.Account), MachineID: pair.Machine, SessionID: "s_1"}
	clock := kernel.NewFakeClock(time.Unix(pair.At, 0))
	svc := keyuse.NewService(keyuse.Deps{Store: &memory{}, Clock: clock, Server: pair.Server})
	pairHelper := func(body, sig string) error { _, err := svc.PairHelper(t.Context(), a, body, sig); return err }
	ask := func(body, sig string) error { _, err := svc.Ask(t.Context(), a, body, sig); return err }

	if n := refusedAsAgreed(t, seed, keywire.PrefixPair, v.Pairs, pairHelper); n != 9 {
		t.Errorf("%d refused pairs, want 9", n)
	}
	must(t, pairHelper(v.Pair, v.PairSig))
	_, err = svc.Approve(t.Context(), keyuse.Person{Owner: a.Owner}, a.MachineID, keyuse.Approval{Helper: pair.Helper, Round: 1, Warn: "no"})
	must(t, err)
	clock.Advance(200 * time.Second) // the examples were asked then
	if n := refusedAsAgreed(t, seed, keywire.PrefixRequest, append(v.Go, v.TS...), ask); n != 26 {
		t.Errorf("%d refused requests, want 26", n)
	}
	must(t, ask(v.Request, v.Sig))
}

// The fuzzer writes the message and the helper signs whatever it is. What is
// taken is one the shared reader takes, about this computer and of this moment.
func FuzzSignedMessages(f *testing.F) {
	w := newWorld()
	for _, name := range []string{"pair", "pair_newer", "pair_broken", "request", "request_newer", "request_broken", "check", "end"} {
		f.Add([]byte(w.text(name)))
	}
	f.Add([]byte(strings.Replace(w.text("pair"), `"m_1"`, `"m_2"`, 1)))
	f.Fuzz(func(t *testing.T, body []byte) {
		w := newWorld()
		sign := func(prefix string) string { return keywire.Base64(w.helper.Sign(prefix, body)) }
		_, err := w.svc.PairHelper(t.Context(), agent, string(body), sign(keywire.PrefixPair))
		p, bad := keywire.ParsePair(body)
		fits := bad == nil && p.Context == w.svc.Context(agent) && slices.Equal(p.Public, w.helper.Public()) && time.Unix(p.At, 0).Sub(start).Abs() <= 2*time.Minute
		if (err == nil) != (fits && len(body) <= 4096) || kernel.Is(err, kernel.KindInternal) {
			t.Errorf("pair %q: %v", body, err)
		}
		w = newWorld().to(t, "ask")
		_, err = w.svc.Ask(t.Context(), agent, string(body), sign(keywire.PrefixRequest))
		r, bad := keywire.ParseRequest(body)
		fits = bad == nil && (keywire.Context{Server: r.Server, Account: r.Account, Machine: r.Machine}) == w.svc.Context(agent) && r.Helper == w.helper.ID() &&
			kernel.HasPrefix(r.ID, "kr") && time.Unix(r.Asked, 0).Sub(start).Abs() <= 2*time.Minute && r.Deadline > start.Unix()
		if (err == nil) != fits || kernel.Is(err, kernel.KindInternal) {
			t.Errorf("ask %q: %v", body, err)
		}
	})
}

// What the helper did not sign is refused, whatever it says.
func FuzzSignatures(f *testing.F) {
	w := newWorld()
	f.Add(w.text("check_sent"), w.text("check_stopping_sig"))
	f.Add(w.text("check_sent"), w.text("request_sig"))
	f.Add(w.text("end"), "")
	f.Fuzz(func(t *testing.T, body, sig string) {
		w := newWorld().to(t, "")
		raw, err := keywire.FromBase64(sig)
		if err == nil && ed25519.Verify(w.helper.Public(), []byte(keywire.PrefixStatement+body), raw) {
			t.Skip("one the helper signed")
		}
		for _, call := range []func(context.Context, string, string, string) (keywire.State, error){w.svc.Check, w.svc.End} {
			if got, err := call(t.Context(), w.text("id"), body, sig); err == nil || kernel.Is(err, kernel.KindInternal) || got != (keywire.State{}) {
				t.Errorf("%q signed %q: %+v, %v", body, sig, got, err)
			}
		}
	})
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
