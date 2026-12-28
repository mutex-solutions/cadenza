package app

// A server as it really runs, with its loops, on SQLite and, when
// CADENZA_TEST_POSTGRES is set, on PostgreSQL. The owner's devices and the
// helper beside the agent are played; the keys are made up.

import (
	"bytes"
	"context"
	"crypto/hpke"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/storetest"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/testkit/relaytest"
)

const madeUpKey = "npm_EXAMPLE_made_up_for_a_test"

// keysPlace is what outlives a server: its data, and the push relay.
type keysPlace struct {
	*testing.T
	dir, database string
	postgres      bool
	relay         *relaytest.Relay
	relayURL      string
	log           *keysLog

	mu       sync.Mutex
	callers  int
	owner    string // the owner's first device
	password string
}

type keysLog struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *keysLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *keysLog) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// onKeysDatabases runs rule on a new place per database.
func onKeysDatabases(t *testing.T, rule func(t *testing.T, p *keysPlace)) {
	t.Run("sqlite", func(t *testing.T) { rule(t, newKeysPlace(t, "")) })
	if admin := os.Getenv("CADENZA_TEST_POSTGRES"); admin != "" {
		t.Run("postgres", func(t *testing.T) { rule(t, newKeysPlace(t, admin)) })
	}
}

func newKeysPlace(t *testing.T, admin string) *keysPlace {
	t.Helper()
	p := &keysPlace{T: t, dir: t.TempDir(), postgres: admin != "", log: &keysLog{}, password: "correct horse battery"}
	if p.postgres {
		p.database = storetest.PostgresDB(t, admin, "").String()
	} else {
		p.database = "sqlite:" + filepath.Join(p.dir, "cadenza.db")
		migrated.File(t, filepath.Join(p.dir, "cadenza.db"))
	}
	p.relay = relaytest.New(bytes.Repeat([]byte{7}, 32), time.Now)
	ts := httptest.NewServer(p.relay)
	t.Cleanup(ts.Close)
	p.relayURL = ts.URL
	return p
}

// keysRun is one server from its start to its end.
type keysRun struct {
	*keysPlace
	s    *Server
	url  string
	ran  chan struct{}
	err  error
	stop func()
}

// run starts a server on the place's data. The first call waits until it
// serves.
func (p *keysPlace) run(set string, more ...Option) *keysRun {
	p.Helper()
	cfg, err := LoadConfig(env(map[string]string{"CADENZA_DATA_DIR": p.dir, "CADENZA_DATABASE": p.database, "CADENZA_DISCOVERY": "off",
		"CADENZA_PUBLIC_URL": keysOrigin, "CADENZA_UPDATE_CHECK": "off", "CADENZA_PUSH_RELAY": p.relayURL, "CADENZA_TRUSTED_PROXIES": "127.0.0.1",
		agentKeysVar: set}))
	if err != nil {
		p.Fatal(err)
	}
	s, err := New(context.Background(), cfg, "test", slog.New(slog.NewTextHandler(p.log, &slog.HandlerOptions{Level: slog.LevelDebug})), more...)
	if err != nil {
		p.Fatal(err)
	}
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		p.Fatal(err)
	}
	s.serve = func(srv *http.Server, listening func()) error {
		listening()
		return srv.Serve(l)
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &keysRun{keysPlace: p, s: s, url: "http://" + l.Addr().String(), ran: make(chan struct{})}
	go func() { defer close(r.ran); r.err = s.Run(ctx) }()
	r.stop = sync.OnceFunc(func() {
		cancel()
		<-r.ran
		if err := s.Close(); err != nil || r.err != nil {
			p.Errorf("the server ended with %v, %v", r.err, err)
		}
		_ = l.Close() // of a server that never served
	})
	p.Cleanup(r.stop)
	return r
}

// call makes a call and gives back the answer as it is.
func (r *keysRun) call(method, path, token string, in any) (int, []byte) {
	r.Helper()
	code, body, err := r.try(method, path, token, in)
	if err != nil {
		r.Fatalf("%s %s: %v", method, path, err)
	}
	return code, body
}

func (r *keysRun) try(method, path, token string, in any) (int, []byte, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, r.url+path, body) //nolint:gosec // G704: the test's own server
	if err != nil {
		return 0, nil, err
	}
	req.Host = strings.TrimPrefix(keysOrigin, "https://")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", r.address())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := (&http.Client{Timeout: time.Minute}).Do(req) //nolint:gosec // G704: the test's own server
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	got, err := io.ReadAll(res.Body)
	return res.StatusCode, got, err
}

// address is another client's every time, so that no test meets the limits
// that count addresses.
func (p *keysPlace) address() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.callers++
	return fmt.Sprintf("10.%d.%d.%d", p.callers>>16&255, p.callers>>8&255, p.callers&255)
}

// must is call for one that has to work; out may be nil.
func (r *keysRun) must(method, path, token string, in, out any) {
	r.Helper()
	code, body := r.call(method, path, token, in)
	if code >= 300 {
		r.Fatalf("%s %s: %d %s", method, path, code, body)
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			r.Fatalf("%s %s: %v: %s", method, path, err, body)
		}
	}
}

// device signs the owner in on another device; the first call sets the server up.
func (r *keysRun) device() string {
	r.Helper()
	var out spec.LoginOutput
	if r.owner == "" {
		r.must("POST", "/api/v1/auth/setup", "", spec.SetupInput{Password: r.password, SetupToken: r.s.setupToken}, &out)
		r.owner = out.Token
		return out.Token
	}
	r.must("POST", "/api/v1/auth/login", "", spec.LoginInput{Password: r.password}, &out)
	return out.Token
}

// keysComputer is an agent's computer with a played helper.
type keysComputer struct {
	person, agent string
	context       keywire.Context
	helper        *keytest.Identity
}

// computer is a new one of person's, with an agent at work on it.
func (r *keysRun) computer(person, name string, seed byte) *keysComputer {
	r.Helper()
	var start spec.PairStartOutput
	r.must("POST", "/api/v1/pair", "", spec.PairStartInput{Hostname: name}, &start)
	r.must("POST", "/api/v1/pair/approve", person, spec.PairApproveInput{Code: start.Code, Name: name}, nil)
	var poll spec.PairPollOutput
	r.must("POST", "/api/v1/pair/"+start.PairID+"/poll", "", spec.PairPollInput{Secret: start.Secret}, &poll)
	var session spec.SessionKeyOutput
	r.must("POST", "/api/v1/sessions", poll.MachineKey, spec.SessionKeyInput{Agent: "claude-code", AgentSessionID: name}, &session)
	c := &keysComputer{person: person, agent: session.SessionKey, helper: keytest.NewIdentity(seed)}
	r.must("GET", "/api/v1/key-context", c.agent, nil, &c.context)
	if c.context.Server != keysOrigin || !strings.HasPrefix(c.context.Account, "o_") || !strings.HasPrefix(c.context.Machine, "m_") {
		r.Fatalf("a helper would be paired with %+v", c.context)
	}
	return c
}

// allowed is computer with its helper paired and allowed.
func (r *keysRun) allowed(person, name string, seed byte) *keysComputer {
	r.Helper()
	c := r.computer(person, name, seed)
	pair := keywire.EncodePair(keywire.Pair{Context: c.context, User: "studio", Helper: c.helper.ID(), OS: "linux", Public: c.helper.Public(), At: time.Now().Unix()})
	r.must("POST", "/api/v1/key-helpers", c.agent, keywire.Post{Statement: string(pair), Sig: keywire.Base64(c.helper.Sign(keywire.PrefixPair, pair))}, nil)
	r.must("POST", "/api/v1/key-helpers/"+c.context.Machine+"/approve", person, spec.Approve{Helper: c.helper.ID(), Round: 1, Warn: keywire.AdminNo}, nil)
	return c
}

// keysAsk is one request as its helper keeps it.
type keysAsk struct {
	*keysComputer
	id, body, sig string
	key           hpke.PrivateKey
}

func (r *keysRun) newAsk(c *keysComputer) *keysAsk {
	r.Helper()
	key, err := hpke.MLKEM768X25519().GenerateKey()
	if err != nil {
		r.Fatal(err)
	}
	a, now, profile := &keysAsk{keysComputer: c, id: kernel.NewID("kr"), key: key}, time.Now().Unix(), keywire.Profiles()[0]
	body, err := keywire.EncodeRequest(keywire.Request{V: 1, Kind: keywire.KindKey, ID: a.id, Server: c.context.Server, Account: c.context.Account,
		Machine: c.context.Machine, Helper: c.helper.ID(), Profile: profile.Name, Address: profile.Address, Methods: profile.Methods, Fields: profile.Fields(),
		Asked: now, Deadline: now + 600, Admin: keywire.AdminNo, Suite: keywire.Suite, Key: key.PublicKey().Bytes(),
		SaysAgent: "words of the agent", SaysTask: "its secret task", SaysWhy: "its private reason"})
	if err != nil {
		r.Fatal(err)
	}
	a.body, a.sig = string(body), keywire.Base64(c.helper.Sign(keywire.PrefixRequest, body))
	return a
}

func (a *keysAsk) post() keywire.Post { return keywire.Post{Request: a.body, Sig: a.sig} }

// ask has the computer's agent ask for a key.
func (r *keysRun) ask(c *keysComputer) *keysAsk {
	r.Helper()
	a := r.newAsk(c)
	r.must("POST", "/api/v1/key-requests", c.agent, a.post(), nil)
	return a
}

// at is a request that got as far as state.
func (r *keysRun) at(c *keysComputer, state string) *keysAsk {
	r.Helper()
	a := r.ask(c)
	path := "/api/v1/key-requests/" + a.id
	if state != "waiting" {
		r.must("POST", path+"/answer", c.person, r.answer(a), nil)
	}
	if state == "live" || state == "stopping" {
		if got := r.opened(a, r.check(a, 0, 0)); got != madeUpKey {
			r.Fatalf("the helper opened %q", got)
		}
		r.check(a, 2, 200)
	}
	if state == "stopping" {
		r.must("POST", path+"/stop", c.person, nil, nil)
	}
	if got := r.row(a); got.State != state {
		r.Fatalf("the request is %+v, want %s", got, state)
	}
	return a
}

// answer seals the made-up key, as the owner's device does.
func (r *keysRun) answer(a *keysAsk) spec.Answer {
	r.Helper()
	sealed, err := keywire.Seal([]byte(a.body), [][]byte{[]byte(madeUpKey)})
	if err != nil {
		r.Fatal(err)
	}
	return spec.Answer{Sealed: keywire.Base64(sealed), SeenWarn: keywire.AdminNo}
}

// opened is the key in a check's answer, "" when there is none.
func (r *keysRun) opened(a *keysAsk, s keywire.State) string {
	r.Helper()
	if s.Sealed == "" {
		return ""
	}
	raw, err := keywire.FromBase64(s.Sealed)
	if err != nil {
		r.Fatal(err)
	}
	values, err := keywire.Open(a.key, []byte(a.body), raw)
	if err != nil || len(values) != 1 {
		r.Fatalf("the sealed key does not open: %v", err)
	}
	return string(values[0])
}

func (a *keysAsk) says(op string, uses, status int, reason string) keywire.Post {
	st := keywire.EncodeStatement(keywire.Statement{Op: op, ID: a.id, Helper: a.helper.ID(), At: time.Now().Unix(), Uses: uses, Status: status, Reason: reason})
	return keywire.Post{Statement: string(st), Sig: keywire.Base64(a.helper.Sign(keywire.PrefixStatement, st))}
}

func (r *keysRun) check(a *keysAsk, uses, status int) (out keywire.State) {
	r.Helper()
	r.must("POST", "/api/v1/key-requests/"+a.id+"/check", "", a.says(keywire.OpCheck, uses, status, ""), &out)
	return out
}

func (r *keysRun) end(a *keysAsk, uses, status int) (out keywire.State) {
	r.Helper()
	r.must("POST", "/api/v1/key-requests/"+a.id+"/end", "", a.says(keywire.OpEnd, uses, status, keywire.EndExit), &out)
	return out
}

func (r *keysRun) row(a *keysAsk) (out spec.KeyRequestRow) {
	r.Helper()
	r.must("GET", "/api/v1/key-requests/"+a.id, a.person, nil, &out)
	return out
}

// sql is a connection of its own to the server's database.
func (p *keysPlace) sql() *sql.DB {
	p.Helper()
	driver, dsn := "pgx", p.database
	if !p.postgres {
		driver, dsn = "sqlite", "file:"+strings.TrimPrefix(p.database, "sqlite:")+"?_pragma=busy_timeout(10000)"
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		p.Fatal(err)
	}
	p.Cleanup(func() { _ = db.Close() })
	return db
}

func (p *keysPlace) count(db *sql.DB, from string) (n int) {
	p.Helper()
	if err := db.QueryRow(`SELECT COUNT(*) FROM ` + from).Scan(&n); err != nil {
		p.Fatal(err)
	}
	return n
}

func (p *keysPlace) exec(db *sql.DB, statement string) {
	p.Helper()
	if _, err := db.Exec(statement); err != nil {
		p.Fatal(err)
	}
}

// eventually waits for what a loop of the server does in its own time.
func (p *keysPlace) eventually(what string, done func() bool) {
	p.Helper()
	for until := time.Now().Add(20 * time.Second); !done(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(until) {
			p.Fatalf("%s: not in 20 seconds; the log says %s", what, p.log)
		}
	}
}

// Every recorded story of the helper, the CLI and the apps is what the running
// server says, and together they make every call there is.
func TestAgentKeyStoriesOnARunningServer(t *testing.T) {
	onKeysDatabases(t, func(t *testing.T, p *keysPlace) {
		r := p.run("on")
		owner := r.device()
		other := r.device()
		c, db := r.computer(owner, "Studio", 7), p.sql()
		made := map[string]bool{}
		for _, story := range keytest.Stories() {
			p.exec(db, `DELETE FROM key_requests`)
			p.exec(db, `DELETE FROM key_helpers`)
			v, key := keytest.Example(c.helper, c.context, time.Now(), story)
			if story.Allowed {
				r.must("POST", "/api/v1/key-helpers", c.agent, keywire.Post{Statement: v["pair"].(string), Sig: v["pair_sig"].(string)}, nil)
				r.must("POST", "/api/v1/key-helpers/"+c.context.Machine+"/approve", owner, spec.Approve{Helper: c.helper.ID(), Round: 1, Warn: keywire.AdminNo}, nil)
			}
			if err := story.Replay(v, func(call keytest.Call) (int, []byte) {
				made[call.Route] = true
				token := map[string]string{keytest.WhoOwner: owner, keytest.WhoSession: c.agent}[call.Who]
				if call.Who == keytest.WhoOwner && call.From == keytest.FromOther {
					token = other
				}
				var in any
				if call.Send != nil {
					in = call.Send
				}
				code, body := r.call(call.Method, call.Path, token, in)
				var got keywire.State
				if call.Route == "key-check" && json.Unmarshal(body, &got) == nil && got.Sealed != "" {
					a := &keysAsk{keysComputer: c, id: v["id"].(string), body: v["request"].(string), key: key}
					if r.opened(a, got) == "" {
						t.Errorf("%s: the sealed key holds nothing", story.Name)
					}
				}
				return code, body
			}); err != nil {
				t.Error(err)
			}
		}
		for _, e := range spec.KeyEndpoints {
			if !made[e.Name] {
				t.Errorf("no story makes the call %s", e.Name)
			}
		}
	})
}

// With the switch off nobody reaches a call, whoever they are and however well
// they sign, nothing is stored, and no loop runs.
func TestAgentKeysOffOnARunningServer(t *testing.T) {
	onKeysDatabases(t, func(t *testing.T, p *keysPlace) {
		r := p.run("off")
		if len(r.s.keyLoops()) != 0 {
			t.Error("a server with the switch off has loops for keys")
		}
		owner := r.device()
		var start spec.PairStartOutput
		r.must("POST", "/api/v1/pair", "", spec.PairStartInput{Hostname: "Studio"}, &start)
		r.must("POST", "/api/v1/pair/approve", owner, spec.PairApproveInput{Code: start.Code, Name: "Studio"}, nil)
		var poll spec.PairPollOutput
		r.must("POST", "/api/v1/pair/"+start.PairID+"/poll", "", spec.PairPollInput{Secret: start.Secret}, &poll)
		var session spec.SessionKeyOutput
		r.must("POST", "/api/v1/sessions", poll.MachineKey, spec.SessionKeyInput{Agent: "claude-code", AgentSessionID: "s"}, &session)
		for _, e := range spec.KeyEndpoints {
			for who, token := range map[string]string{"nobody": "", "the owner": owner, "an agent": session.SessionKey, "a computer": poll.MachineKey} {
				path := keyCallPath(e)
				other := strings.Replace(path, "/api/v1/key-", "/api/v1/nothing-", 1)
				code, got := r.call(e.Method, path, token, keywire.Post{})
				wantCode, want := r.call(e.Method, other, token, keywire.Post{})
				if code != http.StatusNotFound || code != wantCode || withoutID(t, got) != strings.ReplaceAll(withoutID(t, want), other, path) {
					t.Errorf("%s calls %s: %d %s, want %d %s", who, e.Name, code, got, wantCode, want)
				}
			}
		}
		db := p.sql()
		for _, table := range []string{"key_helpers", "key_requests", "devices WHERE keys"} {
			if n := p.count(db, table); n != 0 {
				t.Errorf("%d rows in %s", n, table)
			}
		}
	})
}

// withoutID is a refusal without the id every answer has of its own.
func withoutID(t *testing.T, body []byte) string {
	t.Helper()
	var e map[string]map[string]any
	if err := json.Unmarshal(body, &e); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	maps.DeleteFunc(e["error"], func(k string, _ any) bool { return k == "request_id" })
	out, _ := json.Marshal(e)
	return string(out)
}
