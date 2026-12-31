package keyuse_test

import (
	"context"
	"crypto/ed25519"
	"errors"
	"slices"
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

// What the calls do with real storage is tested on both databases, in
// sqlstore/storetest. Here storage fails, or takes anything.

var (
	start = time.Date(2026, 11, 11, 9, 0, 0, 0, time.UTC)
	agent = keyuse.Agent{Computer: keyuse.Computer{Owner: "o_1", MachineID: "m_1"}, SessionID: "s_1", External: "own-1", Name: "test-agent"}
)

const server = "https://cadenza.test"

// memory is storage for one computer. The call named failing doesn't work.
type memory struct {
	keyuse.Store
	helper  *keydomain.Helper
	request *keydomain.Request
	runs    int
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

func (m *memory) LockOwner(context.Context, kernel.OwnerID) error { return m.fails("lock account") }

func (m *memory) CheckSignIn(context.Context, string, time.Time) error { return m.fails("sign-in") }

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

func (m *memory) GetMachine(context.Context, kernel.OwnerID, string) (*accessdomain.Machine, error) {
	return &accessdomain.Machine{ID: "m_1", Name: "vm"}, m.fails("machine")
}

func (m *memory) KeyHelperBarred(context.Context, kernel.OwnerID, string) (bool, error) {
	return false, m.fails("barred")
}

func (m *memory) SessionKeyRequests(context.Context, kernel.OwnerID, string) ([]keydomain.Past, error) {
	return nil, m.fails("past")
}

func (m *memory) KeyRequestsSince(context.Context, kernel.OwnerID, string, time.Time) ([]keydomain.Past, error) {
	return nil, m.fails("past here")
}

func (m *memory) KeyStarts(context.Context, kernel.OwnerID, string) (keydomain.Starts, error) {
	return keydomain.Starts{}, m.fails("starts")
}

func (m *memory) AddKeyRun(context.Context, keydomain.Run) error {
	m.runs++
	return m.fails("add run")
}

func (m *memory) KeyRunCounts(context.Context, kernel.OwnerID, []string) (map[string]keyuse.RunCounts, error) {
	return nil, m.fails("counts")
}

func (m *memory) KeyRuns(context.Context, kernel.OwnerID, []string, bool) (map[string][]keydomain.Run, error) {
	return nil, m.fails("runs")
}

func (m *memory) KeyRequestOfHelper(context.Context, string) (*keydomain.Request, error) {
	if m.request == nil {
		return nil, errors.Join(m.fails("request"), kernel.NotFound("no request"))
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
	helper testIdentity
	v      map[string]any
}

// messages are what the helper sends in every world. Making them is slow.
type testIdentity struct{ key ed25519.PrivateKey }

func (i testIdentity) Public() ed25519.PublicKey { return i.key.Public().(ed25519.PublicKey) }
func (i testIdentity) ID() string                { return keywire.HelperID(i.Public()) }
func (i testIdentity) Sign(prefix string, body []byte) []byte {
	return ed25519.Sign(i.key, append([]byte(prefix), body...))
}

var messages = sync.OnceValue(func() map[string]any {
	i := testIdentity{ed25519.NewKeyFromSeed(make([]byte, 32))}
	now := start.Unix()
	id := kernel.NewID("kr")
	v := map[string]any{"id": id, "sealed": keywire.Base64(make([]byte, keywire.SealedSize))}
	put := func(name, prefix string, b []byte) {
		v[name] = string(b)
		v[name+"_sig"] = keywire.Base64(i.Sign(prefix, b))
	}
	p := keywire.Pair{Context: keywire.Context{Server: server, Account: "o_1", Machine: "m_1"}, User: "local", Helper: i.ID(), Public: i.Public(), OS: "linux", At: now}
	put("pair", keywire.PrefixPair, keywire.EncodePair(p))
	p.Machine = "m_2"
	put("other_pair", keywire.PrefixPair, keywire.EncodePair(p))
	r := keywire.Request{V: keywire.Version, Kind: "key", ID: id, Server: server, Account: "o_1", Machine: "m_1", Agent: "test-agent", Session: "s_1", Helper: i.ID(), Asked: now, Deadline: now + 600, Name: "TEST_NAME", Fields: []keywire.Field{{Name: "TEST_NAME", Kind: keywire.Token, Label: "TEST_NAME"}}, Method: "env", Why: "test reason", Argv: []string{"tool"}, Program: "/test/tool", Folder: "/work", Suite: keywire.Suite, Key: make([]byte, 1216)}
	body, _ := keywire.EncodeRequest(r)
	put("request", keywire.PrefixRequest, body)
	st := keywire.Statement{Op: "check", ID: id, Helper: i.ID(), At: now}
	put("check_sent", keywire.PrefixStatement, keywire.EncodeStatement(st))
	start := st
	start.Op, start.Kind, start.Attempt, start.Method, start.Argv, start.Program, start.Folder = "start", keywire.Automatic, 1, "env", r.Argv, r.Program, r.Folder
	put("start", keywire.PrefixStatement, keywire.EncodeStatement(start))
	st.Op = "end"
	st.Reason = "lost"
	put("end", keywire.PrefixStatement, keywire.EncodeStatement(st))
	for _, n := range []string{"pair_newer", "pair_broken", "request_newer", "request_broken", "check_broken", "check", "check_stopping", "request_2"} {
		put(n, keywire.PrefixRequest, []byte(n))
	}
	return v
})

func newWorld() *world {
	w := &world{mem: &memory{}, push: &pushes{}, helper: testIdentity{ed25519.NewKeyFromSeed(make([]byte, 32))}, v: messages()}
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
			_, err := w.svc.PairHelper(ctx, agent.Computer, w.text("pair"), w.text("pair_sig"))
			return err
		}},
		{"approve", func() error {
			_, err := w.svc.Approve(ctx, person, "m_1", keyuse.Approval{Helper: w.helper.ID(), Round: 1})
			return err
		}},
		{"ask", func() error {
			_, err := w.svc.Ask(ctx, agent, w.text("request"), w.text("request_sig"))
			return err
		}},
		{"answer", func() error {
			_, err := w.svc.Answer(ctx, person, w.text("id"), keyuse.Answer{Sealed: w.text("sealed")})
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
	for _, failing := range []string{"lock", "session", "helper", "request", "open requests", "save request", "commit"} {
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
	for _, failing := range []string{"lock", "session", "helper", "request", "open requests", "past", "add", "commit"} {
		w := newWorld().to(t, "ask")
		w.mem.failing = failing
		got, err := w.svc.Ask(t.Context(), agent, w.text("request"), w.text("request_sig"))
		if !kernel.Is(err, kernel.KindInternal) || got != (keyuse.KeyState{}) || len(w.push.ids) != 0 {
			t.Errorf("ask while %q fails: %+v, %v, %d pushes", failing, got, err, len(w.push.ids))
		}
	}
}

// Nobody hears yes to a start that isn't stored, and it isn't used up.
func TestFailingStorageAllowsNoStart(t *testing.T) {
	w := newWorld().to(t, "")
	if _, err := w.svc.Check(t.Context(), w.text("id"), w.text("check_sent"), w.text("check_sent_sig")); err != nil {
		t.Fatal(err)
	}
	for _, failing := range []string{"lock", "session", "helper", "request", "open requests", "starts", "add run", "save request", "commit"} {
		w.mem.failing = failing
		got, err := w.svc.Start(t.Context(), w.text("id"), w.text("start"), w.text("start_sig"))
		if !kernel.Is(err, kernel.KindInternal) || got != (keywire.State{}) || w.mem.runs != 0 {
			t.Errorf("start while %q fails: %+v, %v, %d stored", failing, got, err, w.mem.runs)
		}
	}
	w.mem.failing = ""
	if got, err := w.svc.Start(t.Context(), w.text("id"), w.text("start"), w.text("start_sig")); err != nil || !got.Authorized || got.Result != keywire.Consumed || w.mem.runs != 1 {
		t.Errorf("the start after them: %+v, %v", got, err)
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
	keep(w.svc.Answer(ctx, person, w.text("id"), keyuse.Answer{Sealed: w.text("sealed")}))
	keep(w.svc.Answer(ctx, person, w.text("id"), keyuse.Answer{Sealed: w.text("sealed") + "A"}))
	keep(w.svc.Ask(ctx, agent, w.text("request"), w.text("request_2_sig")))
	keep(w.svc.Ask(ctx, agent, w.text("request_broken"), w.text("request_broken_sig")))
	keep(w.svc.Check(ctx, w.text("id"), w.text("check_broken"), w.text("check_broken_sig")))
	keep(w.svc.PairHelper(ctx, agent.Computer, w.text("other_pair"), w.text("other_pair_sig")))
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
	m := &memory{request: &keydomain.Request{ID: "kr_1", Owner: "o_1", MachineID: "m_1", State: keydomain.RequestClosed, Result: keywire.Expired}}
	svc := keyuse.NewService(keyuse.Deps{Store: m, Clock: kernel.NewFakeClock(time.Unix(1798387200, 0))})
	got, err := svc.Request(t.Context(), keyuse.Person{Owner: "o_1"}, "kr_1")
	if err != nil || got.State != "closed" || !got.Removed || got.Result != keywire.Expired {
		t.Errorf("%+v, %v", got, err)
	}
	if _, err := svc.Stop(t.Context(), "o_1", "kr_1"); !kernel.HasReason(err, kernel.ReasonClosed) {
		t.Errorf("stop: %v, want it closed", err)
	}
}

// mayBeAsked: body is a request of this computer's session and of this moment.
func (w *world) mayBeAsked(body []byte) bool {
	r, err := keywire.ParseRequest(body)
	return err == nil && (keywire.Context{Server: r.Server, Account: r.Account, Machine: r.Machine}) == w.svc.Context(agent.Computer) && r.Helper == w.helper.ID() &&
		(r.Session == agent.SessionID || r.Session == agent.External) && strings.EqualFold(r.Agent, agent.Name) &&
		kernel.HasPrefix(r.ID, "kr") && time.Unix(r.Asked, 0).Sub(start).Abs() <= 2*time.Minute && r.Deadline > start.Unix()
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
		_, err := w.svc.PairHelper(t.Context(), agent.Computer, string(body), sign(keywire.PrefixPair))
		p, bad := keywire.ParsePair(body)
		fits := bad == nil && p.Context == w.svc.Context(agent.Computer) && slices.Equal(p.Public, w.helper.Public()) && time.Unix(p.At, 0).Sub(start).Abs() <= 2*time.Minute
		if (err == nil) != (fits && len(body) <= 4096) || kernel.Is(err, kernel.KindInternal) {
			t.Errorf("pair %q: %v", body, err)
		}
		w = newWorld().to(t, "ask")
		_, err = w.svc.Ask(t.Context(), agent, string(body), sign(keywire.PrefixRequest))
		if (err == nil) != w.mayBeAsked(body) || kernel.Is(err, kernel.KindInternal) {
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
		for _, call := range []func(context.Context, string, string, string) (keywire.State, error){w.svc.Check, w.svc.Start, w.svc.Report, w.svc.End} {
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

// The account was deleted between listing computers and taking their locks.
type deletedAccount struct {
	memory
	entered, committed bool
}

func (*deletedAccount) KeyComputers(context.Context, kernel.OwnerID) ([]string, error) {
	return []string{"m_1"}, nil
}
func (*deletedAccount) KeyRequests(context.Context, kernel.OwnerID, int) ([]*keydomain.Request, error) {
	return nil, nil
}
func (*deletedAccount) RunningKeyRequests(context.Context, kernel.OwnerID, time.Time) ([]string, error) {
	return nil, nil
}
func (m *deletedAccount) InTx(_ context.Context, fn func(keyuse.Repo) error) error {
	m.entered = true
	m.helper, m.request = nil, nil
	err := fn(m)
	m.committed = err == nil
	return err
}
func TestListingAfterAccountDeletion(t *testing.T) {
	m := &deletedAccount{}
	svc := keyuse.NewService(keyuse.Deps{Store: m, Clock: kernel.NewFakeClock(start)})
	rows, err := svc.Requests(t.Context(), keyuse.Person{Owner: "o_1"})
	if err != nil || len(rows) != 0 || m.committed {
		t.Errorf("%d rows, %v, lock committed: %t", len(rows), err, m.committed)
	}
}

func TestGrantsAfterAccountDeletion(t *testing.T) {
	m := &deletedAccount{}
	m.helper = &keydomain.Helper{State: keydomain.HelperApproved}
	m.request = &keydomain.Request{SessionID: agent.SessionID, State: keydomain.RequestWaiting, Deadline: start.Add(-time.Minute)}
	svc := keyuse.NewService(keyuse.Deps{Store: m, Clock: kernel.NewFakeClock(start)})
	grants, err := svc.Grants(t.Context(), agent)
	if err != nil || len(grants) != 0 || !m.entered || m.committed {
		t.Errorf("%d grants, %v, transaction entered: %t, lock committed: %t", len(grants), err, m.entered, m.committed)
	}
}
