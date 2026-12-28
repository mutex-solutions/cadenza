//go:build unix

package keys

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// changed gives an answer another content.
func changed[T any](w *world, x *exchange, change func(v *T)) {
	w.Helper()
	var v T
	if err := json.Unmarshal(x.answer, &v); err != nil {
		w.Errorf("%s: %v: %s", x.step, err, x.answer)
		return
	}
	change(&v)
	x.answer, _ = json.Marshal(v)
}

// inTheRequest changes the text the helper signed.
func inTheRequest(t *testing.T, from, to string) func(r *spec.KeyRequestRow) {
	return func(r *spec.KeyRequestRow) {
		changed := strings.Replace(r.Request, from, to, 1)
		if changed == r.Request {
			t.Errorf("%q is not in the request", from)
		}
		r.Request = changed
	}
}

// forged makes it the request of a helper the server made up.
func forged(t *testing.T, r *spec.KeyRequestRow) {
	fake := keytest.NewIdentity(9)
	q, err := keywire.ParseRequest([]byte(r.Request))
	if err != nil {
		t.Error(err)
		return
	}
	q.Helper = fake.ID()
	b, err := keywire.EncodeRequest(q)
	if err != nil {
		t.Error(err)
	}
	r.Request, r.Sig = string(b), keywire.Base64(fake.Sign(keywire.PrefixRequest, b))
}

// liesOfTheComputer are the same with what is said of the computer.
func liesOfTheComputer(w *world, d *device, c *computer, id string) {
	w.Helper()
	fake := keytest.NewIdentity(9)
	forgedPair := func(h *spec.KeyHelperRow) {
		p, err := keywire.ParsePair([]byte(h.Statement))
		if err != nil {
			w.Error(err)
			return
		}
		p.Helper, p.Public = fake.ID(), fake.Public()
		b := keywire.EncodePair(p)
		h.Statement, h.Sig = string(b), keywire.Base64(fake.Sign(keywire.PrefixPair, b))
	}
	for name, lie := range map[string]func(h *spec.KeyHelperRow){
		"another helper":            forgedPair,
		"a changed statement":       func(h *spec.KeyHelperRow) { h.Statement = strings.Replace(h.Statement, "dana", "root", 1) },
		"a computer not yet looked": func(h *spec.KeyHelperRow) { h.State = "pending" },
		"a blocked computer":        func(h *spec.KeyHelperRow) { h.State = "blocked" },
	} {
		w.front.lies(nil, func(x *exchange) {
			if x.step == "key-helpers" {
				changed(w, x, func(v *struct {
					Helpers []spec.KeyHelperRow `json:"helpers"`
				}) {
					for i := range v.Helpers {
						if v.Helpers[i].Machine == c.machine {
							lie(&v.Helpers[i])
						}
					}
				})
			}
		})
		if s := d.do("card", does{"id": id}); s.Step == "open" {
			w.Errorf("%s: the card has a field: %s", name, s.all())
		}
	}
}

// A server that lies to the browser about a request or its computer: there is
// no field, and nothing is sent.
func TestABrowserTypesNoKeyForALie(t *testing.T) {
	w := onSQLite(t)
	d := w.device("browser", w.owner)
	c := w.allowed("studio", d)
	stranger := w.allowed("laptop", d)
	old := c.work(d)
	old.exit()
	old.ends(0, "key not used")
	before := w.row(old.id)
	other := stranger.asks()
	theirs := w.row(other.id)
	u := c.asks()
	body := func(from, to string) func(r *spec.KeyRequestRow) { return inTheRequest(t, from, to) }
	for name, lie := range map[string]func(r *spec.KeyRequestRow){
		"another address":           body(registryURL, "https://evil.npmjs.org"),
		"another method":            body(`"HEAD"`, `"POST"`),
		"another label":             body(`"npm token"`, `"any key"`),
		"another task":              body("install the parts", "harmless"),
		"a longer time":             body(`"deadline":1`, `"deadline":2`),
		"no warning":                body(`"admin":"no"`, `"admin":"yes"`),
		"another server":            body(w.front.URL, "https://127.0.0.2:1"),
		"another account":           body(`"account":"o_`, `"account":"o_x`),
		"another computer inside":   body(c.machine, stranger.machine),
		"another key to seal for":   body(`"key":"`, `"key":"A`),
		"a newer version":           body(`{"v":1`, `{"v":2`),
		"another computer's row":    func(r *spec.KeyRequestRow) { r.Machine = stranger.machine },
		"another id":                func(r *spec.KeyRequestRow) { r.ID = before.ID },
		"an old request":            func(r *spec.KeyRequestRow) { r.Request, r.Sig = before.Request, before.Sig },
		"another computer's words":  func(r *spec.KeyRequestRow) { r.Request, r.Sig = theirs.Request, theirs.Sig },
		"another helper's request":  func(r *spec.KeyRequestRow) { forged(t, r) },
		"no signature":              func(r *spec.KeyRequestRow) { r.Sig = "" },
		"another signature":         func(r *spec.KeyRequestRow) { r.Sig = before.Sig },
		"nothing that can be read":  func(r *spec.KeyRequestRow) { r.Request = "[]" },
		"a request that is over":    func(r *spec.KeyRequestRow) { r.State = "closed" },
		"letters that change order": body("install the parts", "install \u202e parts"),
	} {
		w.front.lies(nil, func(x *exchange) {
			if x.step == "key-request" {
				changed(w, x, lie)
			}
		})
		s := d.do("card", does{"id": u.id})
		if s.Step == "open" {
			t.Errorf("%s: the card has a field: %s", name, s.all())
			continue
		}
		if s := d.do("send", does{"key": theKey}); s.Failed == "" {
			t.Errorf("%s: something was sent: %s", name, s.all())
		}
	}
	liesOfTheComputer(w, d, c, u.id)
	w.front.lies(nil, nil)
	if got := w.row(u.id); got.State != "waiting" {
		t.Errorf("after all lies the request is %+v", got)
	}
	// Without a lie the same request gets its key.
	d.send(u.id)
	u.runs()
	u.reads()
	u.exit()
	u.ends(0, "last reply 200")
	if s := d.do("card", does{"id": other.id}); s.Step != "open" {
		t.Errorf("the other request: %s", s.all())
	}
	d.do("refuse", nil)
	other.ends(3, "no key: refused")
}

// A pairing somebody slipped in: the words on the device are not those the
// person reads on the computer, before and after they allowed the real one.
func TestAPairingSlippedIn(t *testing.T) {
	onDatabases(t, func(t *testing.T, w *world) {
		d := w.device("browser", w.owner)
		c := w.newComputer("studio")
		var agent string // the sign-in of the agent's session, which the agent can read
		fake := keytest.NewIdentity(9)
		w.front.lies(func(x *exchange) {
			if x.step == "key-helper-pair" {
				agent = x.token
			}
		}, nil)
		c.pair()
		w.front.lies(nil, nil)
		var home keywire.Context
		w.must(http.MethodGet, "/api/v1/key-context", agent, nil, &home)
		b := keywire.EncodePair(keywire.Pair{Context: home, User: "dana", Helper: fake.ID(), OS: "linux", Public: fake.Public(), At: time.Now().Unix()})
		slip := keywire.Post{Statement: string(b), Sig: keywire.Base64(fake.Sign(keywire.PrefixPair, b))}
		if code, body := w.call(http.MethodPost, "/api/v1/key-helpers", agent, slip); code != http.StatusConflict {
			t.Errorf("another helper beside the paired one: %d %s", code, body)
		}
		// The server itself puts the false one in its place.
		instead := func(x *exchange) {
			if x.step == "key-helpers" {
				changed(w, x, func(v *struct {
					Helpers []spec.KeyHelperRow `json:"helpers"`
				}) {
					v.Helpers[0].Statement, v.Helpers[0].Sig = slip.Statement, slip.Sig
				})
			}
		}
		w.front.lies(nil, instead)
		d.do("computers", nil)
		s := d.do("press", does{"button": "compare", "machine": c.machine})
		if len(s.Words) != 8 || slices.Equal(s.Words, c.words()) {
			t.Errorf("the words of a false helper: %q", s.Words)
		}
		w.front.lies(nil, nil)
		d.compare(c)
		w.front.lies(nil, instead)
		s = d.do("computers", nil)
		if len(s.Computers) != 1 || s.Computers[0].Fits || !slices.Contains(s.Computers[0].Buttons, "compare") {
			t.Errorf("a false helper in the place of the real one: %s", s.all())
		}
		w.front.lies(nil, nil)
		u := c.asks()
		w.front.lies(nil, instead)
		if s := d.do("card", does{"id": u.id}); s.Step == "open" || s.Stop != "changed" {
			t.Errorf("its card: %s", s.all())
		}
		w.front.lies(nil, nil)
		d.send(u.id)
		u.runs()
		u.exit()
		u.over(t)
		w.nothingOpen()
	})
}

// A server that lies to the helper: it plays an old answer again, changes one,
// or says what makes no sense. There is no key then, or it isn't used.
func TestAHelperIsGivenAFalseAnswer(t *testing.T) {
	w := onSQLite(t)
	d := w.device("browser", w.owner)
	c := w.allowed("studio", d)
	var mu sync.Mutex
	var first string // the first sealed answer that passed
	w.front.lies(nil, func(x *exchange) {
		if x.step != "key-check" {
			return
		}
		changed(w, x, func(s *keywire.State) {
			mu.Lock()
			defer mu.Unlock()
			if s.Sealed != "" && first == "" {
				first = s.Sealed
			}
		})
	})
	u := c.work(d)
	u.reads()
	u.exit()
	u.ends(0, "last reply 200")
	asked := len(w.registry.requests())
	for name, lie := range map[string]func(s *keywire.State){
		"an old answer":              func(s *keywire.State) { s.Sealed = first },
		"a changed answer":           func(s *keywire.State) { s.Sealed = "A" + s.Sealed[1:] },
		"half an answer":             func(s *keywire.State) { s.Sealed = s.Sealed[:1000] },
		"an answer that is none":     func(s *keywire.State) { s.Sealed = "no base64!" },
		"live without an answer":     func(s *keywire.State) { s.Sealed = "" },
		"a state nobody ever heard":  func(s *keywire.State) { s.State = "sold" },
		"an answer to a closed one":  func(s *keywire.State) { s.State = "closed" },
		"an answer while it waits":   func(s *keywire.State) { s.State = "waiting" },
		"an answer while it is sent": func(s *keywire.State) { s.State = "sent" },
	} {
		w.front.lies(nil, func(x *exchange) {
			if x.step == "key-check" && strings.Contains(string(x.answer), `"sealed"`) {
				changed(w, x, lie)
			}
		})
		u := c.asks()
		d.send(u.id)
		if code := u.over(t); code != 3 || !strings.Contains(u.text(), "no key: ") {
			t.Errorf("%s: exit %d, %s", name, code, u.text())
		}
		w.front.lies(nil, nil)
		// Told that it is over, the helper reports nothing: the next request closes it.
		if !strings.HasSuffix(name, "a closed one") {
			w.eventually(name+": the request is over", func() bool { return w.row(u.id).State == "closed" })
		}
	}
	if n := len(w.registry.requests()); n != asked {
		t.Errorf("the service was asked %d times more", n-asked)
	}
	c.again(d)
}

// A server that lies to the command: it can't make the helper serve another
// one, nor hide the warning.
func TestACommandIsLiedTo(t *testing.T) {
	w := onSQLite(t)
	d := w.device("browser", w.owner)
	c := w.newComputer("studio")
	home := func(change func(v *keywire.Context)) {
		w.front.lies(nil, func(x *exchange) {
			if x.step == "key-context" {
				changed(w, x, change)
			}
		})
	}
	home(func(v *keywire.Context) { v.Server = strings.Replace(v.Server, "https:", "http:", 1) })
	if code, said := c.run("key", "pair"); code == 0 || !strings.Contains(said, "https") {
		t.Errorf("a server without https: exit %d, %s", code, said)
	}
	home(func(*keywire.Context) {})
	c.pair()
	d.compare(c)
	for name, change := range map[string]func(v *keywire.Context){
		"another server":   func(v *keywire.Context) { v.Server = "https://evil.example" },
		"another account":  func(v *keywire.Context) { v.Account = "o_other" },
		"another computer": func(v *keywire.Context) { v.Machine = "m_other" },
	} {
		home(change)
		if code, said := c.run("key", "pair"); code == 0 || !strings.Contains(said, "paired with another") {
			t.Errorf("%s: exit %d, %s", name, code, said)
		}
	}
	c.write("studio/admin", "yes")
	w.front.lies(nil, func(x *exchange) {
		if x.step == "key-ask" {
			changed(w, x, func(v *spec.KeyStateWarned) { v.Warned = keywire.AdminNo })
		}
	})
	u := c.asks()
	w.eventually("the warning", func() bool {
		return strings.Contains(u.text(), "warning: agents on this computer run as an administrator")
	})
	d.do("card", does{"id": u.id})
	d.do("refuse", nil)
	u.ends(3, "no key: refused")
	w.nothingOpen()
}

// Somebody who heard every call plays them to the server again: no second
// sealed key, no other end, and nothing for a session or another account.
func TestOldCallsPlayedAgain(t *testing.T) {
	onDatabases(t, func(t *testing.T, w *world) {
		d := w.device("browser", w.owner)
		c := w.allowed("studio", d)
		var mu sync.Mutex
		var heard []exchange
		w.front.lies(nil, func(x *exchange) {
			if strings.HasPrefix(x.step, "key-") && len(x.body) > 0 {
				mu.Lock()
				defer mu.Unlock()
				heard = append(heard, *x)
			}
		})
		again := func(why string) {
			t.Helper()
			mu.Lock()
			all := slices.Clone(heard)
			mu.Unlock()
			for _, x := range all {
				code, body := w.call(http.MethodPost, x.path, x.token, json.RawMessage(x.body))
				if strings.Contains(string(body), `"sealed":"`) {
					t.Errorf("%s: %s gave the sealed key again: %d", why, x.step, code)
				}
			}
		}
		u := c.work(d)
		u.reads()
		again("in use")
		if got := w.row(u.id); got.State != "live" && got.State != "closed" {
			t.Errorf("in use: %+v", got)
		}
		u.reads()
		u.exit()
		u.ends(0, "key used 2 times, last reply 200")
		before := w.closed(u.id, "exit")
		again("over")
		if after := w.row(u.id); after != before {
			t.Errorf("a closed request changed from %+v to %+v", before, after)
		}
		if n := w.count("key_requests"); n != 1 {
			t.Errorf("%d requests, want 1", n)
		}
		w.nothingOpen()
	})
}
