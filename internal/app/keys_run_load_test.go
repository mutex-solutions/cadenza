package app

// Many at once, and what leaves a running server: pushes to phones, and what
// remote agents are offered.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/infrastructure/push/relaypush"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit/relaytest"
)

// computersAtOnce are the computers that ask one server at the same time, as
// many as one address may have keep a key in use.
const computersAtOnce = 50

// Two servers in one program, each with as many computers as it may have.
// Every request is answered by two devices and fetched by two checks at once:
// one answer counts, one check has the key, and the servers share nothing.
func TestAgentKeysOfTwoServersAtOnce(t *testing.T) {
	onKeysDatabases(t, func(t *testing.T, p *keysPlace) {
		servers := []*keysRun{p.run("on"), newKeysPlace(t, "").run("on")}
		var work sync.WaitGroup
		start := make(chan struct{})
		for _, r := range servers {
			one, two := r.device(), r.device()
			for i := range computersAtOnce {
				c := r.allowed(one, fmt.Sprintf("computer %d", i), byte(100+i))
				work.Go(func() {
					<-start
					if err := r.wholeRequest(c, two); err != nil {
						t.Errorf("computer %d: %v", i, err)
					}
				})
			}
		}
		close(start)
		work.Wait()
		for _, r := range servers {
			var list spec.KeyRequestList
			r.must("GET", "/api/v1/key-requests", r.owner, nil, &list)
			if len(list.Requests) != computersAtOnce {
				t.Errorf("%d requests, want %d", len(list.Requests), computersAtOnce)
			}
			for _, q := range list.Requests {
				if q.State != "closed" || q.Result != "exit" || q.Uses != 3 || q.LastReportMissing {
					t.Errorf("a request ended as %+v", q)
				}
			}
		}
		if said := p.log.String(); strings.Contains(said, "level=ERROR") {
			t.Errorf("the log has an error: %s", said)
		}
	})
}

// wholeRequest goes from ask to end. The owner's two devices answer, and the
// helper checks twice, at the same time.
func (r *keysRun) wholeRequest(c *keysComputer, second string) error {
	a := r.newAsk(c)
	path := "/api/v1/key-requests/" + a.id
	if err := r.works("/api/v1/key-requests", c.agent, a.post()); err != nil {
		return err
	}
	won, err := atOnce(func(i int) (bool, error) {
		code, body, err := r.try("POST", path+"/answer", []string{c.person, second}[i], r.answer(a))
		if err == nil && code != http.StatusOK && !strings.Contains(string(body), "just_answered") {
			err = fmt.Errorf("answering: %d %s", code, body)
		}
		return code == http.StatusOK, err
	})
	if err != nil || won != 1 {
		return fmt.Errorf("%d answers counted: %w", won, err)
	}
	keys, err := atOnce(func(int) (bool, error) {
		code, body, err := r.try("POST", path+"/check", "", a.says(keywire.OpCheck, 0, 0, ""))
		var s keywire.State
		if err == nil {
			err = json.Unmarshal(body, &s)
		}
		if err == nil && (code != http.StatusOK || s.State != "live") {
			err = fmt.Errorf("checking: %d %s", code, body)
		}
		return s.Sealed != "" && r.opened(a, s) == madeUpKey, err
	})
	if err != nil || keys != 1 {
		return fmt.Errorf("%d checks got the key: %w", keys, err)
	}
	return r.works(path+"/end", "", a.says(keywire.OpEnd, 3, 200, keywire.EndExit))
}

func (r *keysRun) works(path, token string, in any) error {
	code, body, err := r.try("POST", path, token, in)
	if err == nil && code != http.StatusOK {
		err = fmt.Errorf("%s: %d %s", path, code, body)
	}
	return err
}

// atOnce does something twice at once and says how often it worked.
func atOnce(do func(i int) (bool, error)) (worked int64, err error) {
	var both sync.WaitGroup
	var n atomic.Int64
	errs := make([]error, 2)
	for i := range errs {
		both.Go(func() {
			ok, err := do(i)
			if ok {
				n.Add(1)
			}
			errs[i] = err
		})
	}
	both.Wait()
	for _, e := range errs {
		if e != nil {
			err = e
		}
	}
	return n.Load(), err
}

// phone registers a phone of the device signed in as token.
func (r *keysRun) phone(token, name string, keys bool) {
	r.Helper()
	var push spec.PushConfig
	r.must("GET", "/api/v1/push/config", token, nil, &push)
	body, _ := json.Marshal(map[string]string{"platform": "fcm", "token": name, "server": push.RelayServer})
	res, err := http.Post(r.relayURL+relaypush.PathHandles, "application/json", strings.NewReader(string(body))) //nolint:gosec // G704: the test's own relay
	if err != nil {
		r.Fatal(err)
	}
	defer res.Body.Close()
	var handle json.RawMessage
	if err := json.NewDecoder(res.Body).Decode(&handle); err != nil {
		r.Fatal(err)
	}
	r.must("POST", "/api/v1/devices", token, spec.DeviceInput{Provider: "relay", Token: handle, Name: name, Keys: keys}, nil)
}

// keyPushes are the pushes about requests for keys, and no others.
func (p *keysPlace) keyPushes() []relaytest.Delivery {
	return slices.DeleteFunc(p.relay.Delivered(), func(d relaytest.Delivery) bool { return d.Kind != "key" })
}

// A new request reaches the phone that allowed the computer, once, through the
// server's own loop and over the network. An app that can't show requests and
// a phone that didn't allow the computer hear nothing, also after a restart.
// The push names the request and nothing in it.
func TestAgentKeyPushLeavesTheServer(t *testing.T) {
	onKeysDatabases(t, func(t *testing.T, p *keysPlace) {
		r := p.run("on")
		owner := r.device()
		other := r.device()
		r.phone(owner, "allowed it", true)
		r.phone(other, "did not", true)
		first := r.allowed(owner, "Studio", 90)
		older := r.device()
		r.phone(older, "older app", false)
		r.must("POST", "/api/v1/key-helpers/"+first.context.Machine+"/approve", older, spec.Approve{Helper: first.helper.ID(), Round: 1, Warn: keywire.AdminNo}, nil)
		a := r.ask(first)
		r.must("POST", "/api/v1/key-requests", first.agent, a.post(), nil) // asked again: no other push
		p.eventually("the push", func() bool { return len(p.keyPushes()) > 0 })
		r.must("POST", "/api/v1/key-requests/"+a.id+"/answer", owner, r.answer(a), nil)
		r.stop()
		r = p.run("on")
		b := r.ask(first)
		p.eventually("the push after a restart", func() bool { return len(p.keyPushes()) > 1 })
		r.stop() // waits for every send

		got := p.keyPushes()
		if len(got) != 2 {
			t.Fatalf("%d pushes, want one for each request", len(got))
		}
		for i, want := range []*keysAsk{a, b} {
			d := got[i]
			if d.Token != "allowed it" || d.ID != want.id {
				t.Errorf("push %d: %+v, want request %s on the phone that allowed it", i, d, want.id)
			}
			for _, word := range []string{"npm", "agent's", "secret", "private reason", "words of", "Studio", want.sig, want.context.Machine} {
				if strings.Contains(string(d.Body), word) {
					t.Errorf("the push says %q: %s", word, d.Body)
				}
			}
		}
	})
}

// signedIn makes calls of the MCP client as an agent's session.
type signedIn struct{ token string }

func (s signedIn) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Host = strings.TrimPrefix(keysOrigin, "https://")
	r.Header.Set("Authorization", "Bearer "+s.token)
	return http.DefaultTransport.RoundTrip(r)
}

// Remote agents are offered the same tools with the switch on as with it off.
func TestRemoteAgentsGetNoToolForKeys(t *testing.T) {
	onKeysDatabases(t, func(t *testing.T, p *keysPlace) {
		var agent string
		offered := map[string][]*mcp.Tool{}
		for _, set := range []string{"on", "off"} {
			r := p.run(set)
			if agent == "" {
				agent = r.computer(r.device(), "Studio", 95).agent
			}
			tr := &mcp.StreamableClientTransport{Endpoint: r.url + "/api/mcp", DisableStandaloneSSE: true, HTTPClient: &http.Client{Transport: signedIn{agent}}}
			cs, err := mcp.NewClient(&mcp.Implementation{Name: "claude-code", Version: "1"}, nil).Connect(t.Context(), tr, nil)
			if err != nil {
				t.Fatal(err)
			}
			list, err := cs.ListTools(context.Background(), nil)
			if err != nil {
				t.Fatal(err)
			}
			offered[set] = list.Tools
			_ = cs.Close()
			r.stop()
		}
		if len(offered["off"]) == 0 || !reflect.DeepEqual(offered["on"], offered["off"]) {
			t.Errorf("%d tools with keys on, %d with keys off, or others", len(offered["on"]), len(offered["off"]))
		}
	})
}
