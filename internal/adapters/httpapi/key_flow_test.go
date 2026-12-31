package httpapi_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/hpke"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/testkit/migrated"
	"github.com/mutex-solutions/cadenza/internal/usecase/keyuse"
)

// markerKey is a made-up key that is looked for in all a server sends, logs
// and stores.
const markerKey = "marker/key+never&seen?by=the server"

// saysMarker reports whether text has the marker key, whole or in a usual coding.
func saysMarker(text string) bool {
	quoted, _ := json.Marshal(markerKey)
	for _, form := range []string{markerKey, hex.EncodeToString([]byte(markerKey)), base64.StdEncoding.EncodeToString([]byte(markerKey))[:44],
		keywire.Base64([]byte(markerKey))[:44], url.QueryEscape(markerKey), url.PathEscape(markerKey), strings.Trim(string(quoted), `"`)} {
		if strings.Contains(strings.ToLower(text), strings.ToLower(form)) {
			return true
		}
	}
	return false
}

// syncBuffer is a log that several calls write.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type keyTold struct{ said []string }

func (k *keyTold) KeyRequested(_ context.Context, owner kernel.OwnerID, id string, signIns []string) {
	k.said = append(k.said, fmt.Sprint(owner, id, signIns))
}

// keyFlow is a server with the real calls about keys, and everybody who makes
// them: the owner, a computer with its identity, and an agent on it.
type keyFlow struct {
	*testing.T
	h                      *harness
	dir                    string // of the database
	log                    *syncBuffer
	told                   *keyTold
	clock                  *kernel.FakeClock
	owner, machine, agent  string // credentials
	context                keywire.Context
	session, sessionsAgent string
	identity               ed25519.PrivateKey
	heard                  strings.Builder // every answer but the sealed key's
}

func newKeyFlow(t *testing.T) *keyFlow {
	f := &keyFlow{T: t, log: &syncBuffer{}, told: &keyTold{}, identity: ed25519.NewKeyFromSeed(bytes.Repeat([]byte("i"), ed25519.SeedSize))}
	f.dir = t.TempDir()
	file := filepath.Join(f.dir, "cadenza.db")
	migrated.File(t, file)
	st, err := sqlite.Open(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	f.h = harnessFor(t, testkit.NewOn(t, st), func(d *httpapi.Deps) {
		d.Log = slog.New(slog.NewTextHandler(f.log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	})
	f.clock = f.h.Clock // one clock, as in a server: sign-ins and keys are looked at together
	f.h.API.MountKeys(httpapi.NewKeyCalls(keyuse.NewService(keyuse.Deps{Store: f.h.Store.Keys(), Clock: f.clock, Push: f.told, Server: "https://cadenza.test"})))
	_, f.owner = f.h.Owner(t)
	f.machine = f.h.Machine(t, "studio")
	agent, actor := f.h.Session(t, f.machine, "asker")
	f.agent, f.session, f.sessionsAgent = agent, actor.SessionID, actor.Agent
	f.ok("key-context", nil, &f.context)
	return f
}

func (f *keyFlow) signed(prefix string, body []byte) string {
	return keywire.Base64(ed25519.Sign(f.identity, append([]byte(prefix), body...)))
}

func (f *keyFlow) helperID() string { return keywire.HelperID(f.identity.Public().(ed25519.PublicKey)) }

// send makes the call name with body as it is, by whoever may make it.
func (f *keyFlow) send(name, id, body string) (int, string) {
	f.Helper()
	e, ok := spec.LookupKey(name)
	if !ok {
		f.Fatalf("no call %s", name)
	}
	r := httptest.NewRequest(e.Method, strings.NewReplacer("{machine}", f.context.Machine, "{id}", id).Replace(e.Path), strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if token := map[spec.Auth]string{spec.AuthOwner: f.owner, spec.AuthMachine: f.machine, spec.AuthSession: f.agent}[e.Auth]; token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	f.h.API.ServeHTTP(w, r)
	f.heard.WriteString(w.Body.String() + fmt.Sprint(w.Result().Header))
	return w.Code, w.Body.String()
}

// ok makes a call that has to be answered, about request id if it names one.
func (f *keyFlow) ok(name string, in, out any, id ...string) {
	f.Helper()
	body, err := json.Marshal(in)
	if err != nil {
		f.Fatal(err)
	}
	code, got := f.send(name, strings.Join(id, ""), string(body))
	if code != http.StatusOK {
		f.Fatalf("%s: %d %s", name, code, got)
	}
	if err := json.Unmarshal([]byte(got), out); err != nil {
		f.Fatalf("%s: %v: %s", name, err, got)
	}
}

// state is ok for a call that answers a state, which has to be want.
func (f *keyFlow) state(name string, in any, want spec.KeyState, id ...string) {
	f.Helper()
	var got spec.KeyState
	if f.ok(name, in, &got, id...); got != want {
		f.Errorf("%s: %+v, want %+v", name, got, want)
	}
}

func (f *keyFlow) pairing() keywire.Post {
	body := keywire.EncodePair(keywire.Pair{Context: f.context, User: "lan", Helper: f.helperID(), OS: "linux", Public: f.identity.Public().(ed25519.PublicKey), At: f.clock.Now().Unix()})
	return keywire.Post{Statement: string(body), Sig: f.signed(keywire.PrefixPair, body)}
}

// seen is the pairing the owner looks at.
func (f *keyFlow) seen() spec.KeyHelperBlock {
	f.Helper()
	var list spec.KeyHelperList
	f.ok("key-helpers", nil, &list)
	if len(list.Helpers) != 1 {
		f.Fatalf("computers: %+v", list)
	}
	return spec.KeyHelperBlock{Helper: list.Helpers[0].HelperID, Round: list.Helpers[0].Round}
}

func (f *keyFlow) approve() {
	f.Helper()
	at := f.seen()
	f.state("key-helper-approve", spec.Approve{Helper: at.Helper, Round: at.Round}, spec.KeyState{State: "allowed"})
}

// oddArgv are letters that JSON has more than one way to write.
var oddArgv = []string{"tool", "<&>", `\u003c`, `\u2028`, "a\nb", "\t", "雪", "", `"`}

// request is one the computer signed for the key called name.
func (f *keyFlow) request(name string, recipient hpke.PrivateKey) (string, keywire.Post) {
	f.Helper()
	return f.asks(name, recipient, func(*keywire.Request) {})
}

func (f *keyFlow) asks(name string, recipient hpke.PrivateKey, change func(*keywire.Request)) (string, keywire.Post) {
	f.Helper()
	at := f.clock.Now().Unix()
	r := keywire.Request{V: keywire.Version, Kind: keywire.KindKey, ID: kernel.NewID("kr"), Server: f.context.Server, Account: f.context.Account, Machine: f.context.Machine,
		Helper: f.helperID(), Name: name, Fields: []keywire.Field{{Name: name, Kind: keywire.Token, Label: "Token"}}, Method: keywire.Env, Agent: f.sessionsAgent, Session: f.session,
		Argv: oddArgv, Program: "/bin/tool", Folder: "/work", Asked: at, Deadline: at + 600, Duration: keywire.QuarterHour, Suite: keywire.Suite, Key: recipient.PublicKey().Bytes(), Why: "a <test> & more"}
	change(&r)
	body, err := keywire.EncodeRequest(r)
	if err != nil {
		f.Fatal(err)
	}
	return r.ID, keywire.Post{Request: string(body), Sig: f.signed(keywire.PrefixRequest, body)}
}

func (f *keyFlow) say(id string, st keywire.Statement) keywire.Post {
	st.ID, st.Helper, st.At = id, f.helperID(), f.clock.Now().Unix()
	body := keywire.EncodeStatement(st)
	return keywire.Post{Statement: string(body), Sig: f.signed(keywire.PrefixStatement, body)}
}

func newRecipient(t *testing.T) hpke.PrivateKey {
	t.Helper()
	k, err := hpke.MLKEM768X25519().GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// One key from the first pairing to the report, over the real routes: what was
// signed arrives byte for byte, the key opens on the computer that asked, and
// the server never says, logs or stores it.
func TestAKeyFromPairingToItsReport(t *testing.T) {
	f := newKeyFlow(t)
	var status keywire.Status
	if f.ok("key-status", nil, &status); status != (keywire.Status{State: keywire.Unpaired}) {
		t.Errorf("before pairing: %+v", status)
	}
	f.state("key-helper-pair", f.pairing(), spec.KeyState{State: "new"})
	f.approve()
	if f.ok("key-status", nil, &status); status != (keywire.Status{State: keywire.Allowed, HelperID: f.helperID(), Round: 1}) {
		t.Errorf("after the approval: %+v", status)
	}

	recipient := newRecipient(t)
	id, asked := f.request("TOKEN", recipient)
	f.state("key-ask", asked, spec.KeyState{State: "waiting"})
	_, second := f.request("TOKEN", recipient)
	f.state("key-ask", second, spec.KeyState{State: "busy", ID: id})
	var list spec.KeyRequestList
	if f.ok("key-requests", nil, &list); len(list.Requests) != 1 || list.Requests[0].Request != asked.Request || list.Requests[0].Sig != asked.Sig {
		t.Fatalf("the list changed what was signed: %+v", list)
	}

	sealed, err := keywire.Seal([]byte(list.Requests[0].Request), [][]byte{[]byte(markerKey)}, keywire.QuarterHour, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.state("key-answer", spec.Answer{Sealed: keywire.Base64(sealed), Duration: int64(keywire.QuarterHour)}, spec.KeyState{State: "sent"}, id)
	var got keywire.State
	f.ok("key-check", f.say(id, keywire.Statement{Op: keywire.OpCheck}), &got, id)
	opensTheKey(t, recipient, asked.Request, got)
	got = keywire.State{} // what an answer leaves out stays as it was
	if f.ok("key-check", f.say(id, keywire.Statement{Op: keywire.OpCheck}), &got, id); got.Sealed != "" || got.State != keywire.Live || got.Remaining != 900 {
		t.Errorf("the next check: %s, %d s, %d sealed letters", got.State, got.Remaining, len(got.Sealed))
	}

	f.runs(id, asked)
	if len(f.told.said) != 1 || saysMarker(strings.Join(f.told.said, " ")) {
		t.Errorf("told %q", f.told.said)
	}
	if saysMarker(f.heard.String()) || saysMarker(f.log.String()) {
		t.Error("the key is in an answer or in the log")
	}
	f.nothingStored()
}

func opensTheKey(t *testing.T, recipient hpke.PrivateKey, request string, got keywire.State) {
	t.Helper()
	raw, err := keywire.FromBase64(got.Sealed)
	if err != nil {
		t.Fatal("the sealed key can't be read")
	}
	opened, _, err := keywire.Open([][]byte{make([]byte, keywire.MaxValue)}, recipient, []byte(request), raw, got.Duration)
	if err != nil || len(opened) != 1 || string(opened[0]) != markerKey {
		t.Fatal("the computer can't open its key")
	}
}

// runs starts the approved command of request id, says how it ended and is
// done.
func (f *keyFlow) runs(id string, asked keywire.Post) {
	f.Helper()
	var got keywire.State
	start := keywire.Statement{Op: keywire.OpStart, Kind: keywire.Automatic, Attempt: 1, Method: keywire.Env, Argv: oddArgv, Program: "/bin/tool", Folder: "/work"}
	if f.ok("key-start", f.say(id, start), &got, id); !got.Authorized || got.Attempt != 1 {
		f.Errorf("the start: %+v", got)
	}
	f.ok("key-report", f.say(id, keywire.Statement{Op: keywire.OpReport, Attempt: 1, Result: keywire.Failed, Status: 3}), &got, id)
	var row spec.KeyRequestRow
	f.ok("key-request", nil, &row, id)
	if len(row.Runs) != 1 || !slices.Equal(row.Runs[0].Argv, oddArgv) || row.Runs[0].Code != 3 || row.Confirmed != 1 || !row.Mine || row.Request != asked.Request {
		f.Errorf("the request after its report: %+v", row)
	}
	var grants keywire.Grants
	if f.ok("key-grants", nil, &grants); len(grants.Grants) != 1 || grants.Grants[0].ID != id || grants.Grants[0].State != keywire.Live {
		f.Errorf("grants: %+v", grants)
	}
	if f.ok("key-end", f.say(id, keywire.Statement{Op: keywire.OpEnd, Reason: keywire.EndCancel}), &got, id); got.State != keywire.Closed || got.Result != keywire.Ended {
		f.Errorf("the end: %+v", got)
	}
}

// nothingStored looks for the marker key in every file of the server.
func (f *keyFlow) nothingStored() {
	f.Helper()
	names, err := filepath.Glob(filepath.Join(f.dir, "*"))
	if err != nil {
		f.Fatal(err)
	}
	looked := 0
	for _, name := range names {
		raw, err := os.ReadFile(name)
		if err != nil {
			f.Fatal(err)
		}
		if saysMarker(string(raw)) {
			f.Errorf("the key is in %s", filepath.Base(name))
		}
		if bytes.Contains(raw, []byte(f.helperID())) {
			looked++
		}
	}
	if looked == 0 {
		f.Fatalf("nothing about keys in %v", names)
	}
}

// The calls of the owner that end or withhold something, each over its route.
func TestTheOwnersOtherKeyCalls(t *testing.T) {
	f := newKeyFlow(t)
	f.state("key-helper-pair", f.pairing(), spec.KeyState{State: "new"})
	f.state("key-helper-nomatch", f.seen(), spec.KeyState{State: "nomatch"})
	f.approve()
	recipient := newRecipient(t)
	refused, one := f.request("ONE", recipient)
	f.state("key-ask", one, spec.KeyState{State: "waiting"})
	stopped, two := f.request("TWO", recipient)
	f.state("key-ask", two, spec.KeyState{State: "waiting"})
	f.state("key-answer", spec.Answer{Sealed: keywire.Base64(make([]byte, keywire.SealedSize)), Duration: 900}, spec.KeyState{State: "sent"}, stopped)
	f.state("key-refuse", struct{}{}, spec.KeyState{State: "closed"}, refused)
	f.state("key-stop", struct{}{}, spec.KeyState{State: "closed"}, stopped)
	f.state("key-helper-block", f.seen(), spec.KeyState{State: "blocked"})
	f.state("key-helper-remove", nil, spec.KeyState{State: "removed"})
	if code, body := f.send("key-request", "kr_abcdefghijklmnopqrstuvwxyz", ""); code != http.StatusNotFound {
		t.Errorf("a request nobody made: %d %s", code, body)
	}
}

// Only the computer that signed a request hears whether it is there: anybody
// else gets one answer for an unknown request and for a wrong signature.
func TestOnlyTheSignerHearsOfARequest(t *testing.T) {
	f := newKeyFlow(t)
	f.state("key-helper-pair", f.pairing(), spec.KeyState{State: "new"})
	f.approve()
	known, asked := f.request("TOKEN", newRecipient(t))
	f.state("key-ask", asked, spec.KeyState{State: "waiting"})
	says := map[string]keywire.Statement{
		"key-check":  {Op: keywire.OpCheck},
		"key-start":  {Op: keywire.OpStart, Kind: keywire.Automatic, Attempt: 1, Method: keywire.Env, Argv: oddArgv, Program: "/bin/tool", Folder: "/work"},
		"key-report": {Op: keywire.OpReport, Attempt: 1, Result: keywire.Worked},
		"key-end":    {Op: keywire.OpEnd, Reason: keywire.EndCancel},
	}
	f.identity = ed25519.NewKeyFromSeed(bytes.Repeat([]byte("j"), ed25519.SeedSize))
	for name, st := range says {
		var heard []string
		for _, id := range []string{known, "kr_abcdefghijklmnopqrstuvwxyz"} {
			body, _ := json.Marshal(f.say(id, st))
			code, answer := f.send(name, id, string(body))
			heard = append(heard, fmt.Sprint(code, answer))
		}
		if heard[0] != heard[1] || !strings.HasPrefix(heard[0], "403") {
			t.Errorf("%s: a request that is there: %s; one that isn't: %s", name, heard[0], heard[1])
		}
	}
}

// What a page made of its own address, which an older helper still sends, is
// neither stored nor said.
func TestThePagesAddressStaysNowhere(t *testing.T) {
	f := newKeyFlow(t)
	f.state("key-helper-pair", f.pairing(), spec.KeyState{State: "new"})
	f.approve()
	id, asked := f.asks("shop", newRecipient(t), func(r *keywire.Request) {
		r.Method, r.Site, r.Argv, r.Program, r.Folder = keywire.Fill, "https://shop.test", nil, "", ""
		r.Fields = []keywire.Field{{Kind: keywire.Password, Label: "Password"}}
	})
	f.state("key-ask", asked, spec.KeyState{State: "waiting"})
	f.state("key-answer", spec.Answer{Sealed: keywire.Base64(make([]byte, keywire.SealedSize)), Duration: 900}, spec.KeyState{State: "sent"}, id)
	var got keywire.State
	f.ok("key-check", f.say(id, keywire.Statement{Op: keywire.OpCheck}), &got, id)
	f.ok("key-start", f.say(id, keywire.Statement{Op: keywire.OpStart, Kind: keywire.Automatic, Attempt: 1, Method: keywire.Fill}), &got, id)
	page := "https://" + hex.EncodeToString([]byte(markerKey))[:60] + ".test"
	f.ok("key-report", f.say(id, keywire.Statement{Op: keywire.OpReport, Attempt: 1, Method: keywire.Fill, Result: keywire.DidNotRun, Reason: keywire.WrongSite, Page: page}), &got, id)
	var row spec.KeyRequestRow
	f.ok("key-request", nil, &row, id)
	if len(row.Runs) != 1 || row.Runs[0].Reason != keywire.WrongSite || row.Runs[0].Page != "" {
		t.Errorf("the start: %+v", row.Runs)
	}
	names, _ := filepath.Glob(filepath.Join(f.dir, "*"))
	said := f.heard.String() + f.log.String()
	for _, name := range names {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		said += string(raw)
	}
	if strings.Contains(said, page[8:40]) || !strings.Contains(said, keywire.WrongSite) {
		t.Error("the page's address was kept, or its report wasn't")
	}
}

// Somebody's program may put the key where it doesn't belong. The call is
// refused, and neither the refusal nor the log repeats it.
func TestNoRefusalRepeatsTheBody(t *testing.T) {
	f := newKeyFlow(t)
	f.state("key-helper-pair", f.pairing(), spec.KeyState{State: "new"})
	f.approve()
	id, asked := f.request("TOKEN", newRecipient(t))
	f.state("key-ask", asked, spec.KeyState{State: "waiting"})
	quoted, _ := json.Marshal(markerKey)
	bodies := map[string]string{"not JSON": markerKey, "a text": string(quoted), "a name": `{` + string(quoted) + `:1}`, "more behind it": `{} ` + string(quoted),
		"too much": `{"sealed":"` + strings.Repeat("a", 64<<10) + markerKey + `"}`}
	for _, field := range []string{"sealed", "duration", "statement", "request", "sig", "helper", "round", "unblock", "key"} {
		bodies["as "+field] = `{"` + field + `":` + string(quoted) + `}`
	}
	calls := 0
	for _, e := range spec.KeyEndpoints {
		if e.Input == nil {
			continue
		}
		for what, body := range bodies {
			calls++
			if code, got := f.send(e.Name, id, body); code < 400 || code >= 500 {
				t.Errorf("%s with the key %s: %d %s", e.Name, what, code, got)
			}
		}
	}
	// Right in all it needs, with the open key beside it.
	answer, _ := json.Marshal(spec.Answer{Sealed: keywire.Base64(make([]byte, keywire.SealedSize)), Duration: 900})
	if code, got := f.send("key-answer", id, strings.TrimSuffix(string(answer), "}")+`,"key":`+string(quoted)+`}`); code != http.StatusBadRequest {
		t.Errorf("an answer with one field too many: %d %s", code, got)
	}
	if calls == 0 || saysMarker(f.heard.String()) || saysMarker(f.log.String()) {
		t.Errorf("after %d calls the key is in an answer or in the log", calls)
	}
	f.nothingStored()
	var row spec.KeyRequestRow
	if f.ok("key-request", nil, &row, id); row.State != keywire.Waiting {
		t.Errorf("the request is %s after refused calls", row.State)
	}
}

// A program that asks in a loop doesn't ring the owner's phone in a loop, nor
// does it keep the server reading. The owner's Stop still works after it.
func TestAskingAndPairingHaveABudget(t *testing.T) {
	for name, limit := range map[string]int{"key-ask": 60, "key-grants": 60, "key-helper-pair": 30} {
		f := newKeyFlow(t)
		for i := range limit + 1 {
			if code, body := f.send(name, "", "{}"); (code == http.StatusTooManyRequests) != (i == limit) {
				t.Fatalf("%s, call %d in a minute: %d %s", name, i+1, code, body)
			}
		}
		for _, name := range []string{"key-stop", "key-refuse", "key-answer"} {
			if code, body := f.send(name, "kr_none", "{}"); code == http.StatusTooManyRequests {
				t.Errorf("%s after it: %d %s", name, code, body)
			}
		}
	}
}
