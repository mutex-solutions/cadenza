package keytest

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/hpke"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

// madeUp stands for a person's key. It opens nothing.
const madeUp = "npm_EXAMPLE_not_a_real_key"

// Example gives every value of the transcripts for a helper that belongs to c,
// all signed by id at one time: also what the statements of s say. The key is
// the one the sealed answers open with.
func Example(id *Identity, c keywire.Context, at time.Time, s Story) (Values, hpke.PrivateKey) {
	e := &examples{v: Values{"server": c.Server, "account": c.Account, "machine": c.Machine, "helper": id.ID(), "name": "Studio",
		"pass": "cdzpass_" + keywire.Base64([]byte("an example of a pass, 32 letters")), "deadline": at.Unix() + 600}, id: id, at: at}
	address := must(url.Parse(keywire.Profiles()[0].Address))
	_, issuer, err := Issue(address.Hostname(), at.Add(-time.Minute), at.Add(10*time.Minute))
	e.v["issuer"] = string(must(issuer, err))

	says := keywire.Request{SaysAgent: "Claude Code", SaysTask: "Release shop-app", SaysWhy: "read private packages"}
	key := e.request(c, "", 2, says)
	e.request(c, "_2", 3, says)
	e.request(c, "_short", 4, keywire.Request{}) // for an ask that says nothing
	for _, name := range []string{"sealed", "sealed_2"} {
		e.v[name] = keywire.Base64(must(keywire.Seal([]byte(e.v["request"].(string)), [][]byte{[]byte(madeUp)})))
	}
	other := NewIdentity(id.Public()[0] ^ 0xff)
	e.signed("pair", id, keywire.PrefixPair, id.statement(c, at))
	e.signed("pair_again", id, keywire.PrefixPair, id.statement(c, at.Add(time.Second)))
	e.signed("other_pair", other, keywire.PrefixPair, other.statement(c, at))
	check := keywire.Statement{Op: keywire.OpCheck, ID: e.v["id"].(string), Helper: id.ID(), At: at.Unix()}
	e.signed("check", id, keywire.PrefixStatement, keywire.EncodeStatement(check))
	for name, says := range s.Statements {
		e.signed(name, id, keywire.PrefixStatement, keywire.EncodeStatement(keywire.Statement{Op: says.Op, ID: check.ID, Helper: id.ID(),
			At: at.Unix(), Uses: says.Uses, Status: says.Status, Reason: says.Reason}))
	}
	for name, prefix := range map[string]string{"request": keywire.PrefixRequest, "pair": keywire.PrefixPair, "check": keywire.PrefixStatement} {
		body := e.v[name].(string)
		e.signed(name+"_newer", id, prefix, []byte(strings.Replace(body, `"v":1`, `"v":2`, 1)))
		e.signed(name+"_broken", id, prefix, []byte(strings.Replace(body, `"v":1`, `"v": 1`, 1)))
	}
	return e.v, key
}

type examples struct {
	v  Values
	id *Identity
	at time.Time
}

func (e *examples) signed(name string, who *Identity, prefix string, body []byte) {
	e.v[name], e.v[name+"_sig"] = string(body), keywire.Base64(who.Sign(prefix, body))
}

// request makes a request with a key of its own, as every ask does.
func (e *examples) request(c keywire.Context, name string, number int, says keywire.Request) hpke.PrivateKey {
	key, profile := must(hpke.MLKEM768X25519().GenerateKey()), keywire.Profiles()[0]
	r := keywire.Request{V: 1, Kind: keywire.KindKey, ID: fmt.Sprintf("kr_abcdefghijklmnopqrstuvwxy%d", number), Server: c.Server, Account: c.Account,
		Machine: c.Machine, Helper: e.id.ID(), Profile: profile.Name, Address: profile.Address, Methods: profile.Methods, Fields: profile.Fields(),
		Asked: e.at.Unix(), Deadline: e.at.Unix() + 600, Admin: keywire.AdminNo, Suite: keywire.Suite, Key: key.PublicKey().Bytes(),
		SaysAgent: says.SaysAgent, SaysTask: says.SaysTask, SaysWhy: says.SaysWhy}
	e.v["id"+name] = r.ID
	e.signed("request"+name, e.id, keywire.PrefixRequest, must(keywire.EncodeRequest(r)))
	return key
}

func must[T any](x T, err error) T {
	if err != nil {
		panic(err)
	}
	return x
}

// Helper plays the helper's side of a talk: a Handler that gives its answers
// in order.
type Helper struct {
	talk Talk
	v    Values

	mu       sync.Mutex
	step     int
	on       map[string]context.Context
	let      map[context.Context]string // which request a connection may open
	problems []error
	// OnOpen gets the connection of an open that was let in; nil closes it.
	OnOpen func(ctx context.Context, id string, c net.Conn) error
}

var _ keyhelper.Handler = (*Helper)(nil)

// Helper plays the helper in the talk. v needs every value the helper gives. It
// is copied: what this helper learns, no other one hears.
func (t Talk) Helper(v Values) *Helper {
	return &Helper{talk: t, v: maps.Clone(v), on: map[string]context.Context{}, let: map[context.Context]string{}}
}

// Do answers with the next step. A message the talk doesn't have there, or on
// another connection than the talk has it, is refused and remembered.
func (h *Helper) Do(ctx context.Context, m keywire.Control) keywire.Reply {
	h.mu.Lock()
	defer h.mu.Unlock()
	wrong := func(err error) keywire.Reply {
		h.problems = append(h.problems, fmt.Errorf("%s, step %d (%s): %w", h.talk.Name, h.step+1, m.Op, err))
		return keywire.Reply{Why: "not in the talk"}
	}
	if h.step == len(h.talk.Steps) {
		return wrong(fmt.Errorf("the talk is over"))
	}
	s := h.talk.Steps[h.step]
	known, bound := h.on[s.On]
	for name, conn := range h.on {
		if name != s.On && conn == ctx {
			return wrong(fmt.Errorf("on the connection %s, want %s", name, s.On))
		}
	}
	if bound && known != ctx {
		return wrong(fmt.Errorf("not on the connection %s", s.On))
	}
	if err := h.v.matchLine(s.Send, m); err != nil {
		return wrong(err)
	}
	get, err := h.v.fill(s.Get)
	if err != nil {
		return wrong(err)
	}
	var reply keywire.Reply
	if err := into(get, &reply); err != nil {
		return wrong(err)
	}
	h.on[s.On] = ctx
	if m.Op == "open" && reply.OK {
		h.let[ctx] = m.ID
	}
	h.step++
	return reply
}

// Open hands the connection to OnOpen, once and for the request it was let in
// for. Any other is closed, and remembered.
func (h *Helper) Open(ctx context.Context, id string, c net.Conn) error {
	if !h.lets(ctx, id) || h.OnOpen == nil {
		return c.Close()
	}
	return h.OnOpen(ctx, id, c)
}

func (h *Helper) lets(ctx context.Context, id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	let, ok := h.let[ctx]
	delete(h.let, ctx)
	if !ok || let != id {
		h.problems = append(h.problems, fmt.Errorf("%s: %s is opened on a connection that was not let in for it", h.talk.Name, id))
		return false
	}
	return true
}

// Done is nil once the whole talk was played without a mistake.
func (h *Helper) Done() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return played(h.talk.Name, h.step, len(h.talk.Steps), h.problems)
}

func played(name string, done, all int, problems []error) error {
	if len(problems) > 0 {
		return problems[0]
	}
	if done < all {
		return fmt.Errorf("%s: %d of %d steps were played", name, done, all)
	}
	return nil
}

// Server plays the server's side of a story, as an http.Handler and, without
// any network, as an http.RoundTripper.
type Server struct {
	story string
	calls []Call
	says  map[string]keywire.Statement
	key   ed25519.PublicKey
	v     Values

	mu       sync.Mutex
	step     int
	problems []error
}

var (
	_ http.Handler      = (*Server)(nil)
	_ http.RoundTripper = (*Server)(nil)
)

// Server plays the server in the story for the callers in who, or for all;
// what the others do in between is left out. v needs every value the server
// gives; it is copied, as for a helper. A statement v lacks is taken as it
// comes, if key signed it and it says what the story has.
func (s Story) Server(v Values, key ed25519.PublicKey, who ...string) *Server {
	out := &Server{story: s.Name, v: maps.Clone(v), key: key, says: map[string]keywire.Statement{}}
	for name, x := range s.Statements {
		out.says["$"+name] = keywire.Statement{Op: x.Op, Uses: x.Uses, Status: x.Status, Reason: x.Reason}
	}
	for _, c := range s.Steps {
		if len(who) == 0 || slices.Contains(who, c.Who) {
			out.calls = append(out.calls, c)
		}
	}
	return out
}

// ServeHTTP answers with the next step, or with 500 when the story has another
// call there.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	status, body := s.answer(r)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body) //nolint:gosec // G705: JSON of an example, in tests
}

// RoundTrip is ServeHTTP for a client.
func (s *Server) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	status, body := s.answer(r)
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Proto: "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1, Request: r,
		Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body))}, nil
}

func (s *Server) answer(r *http.Request) (int, []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	status, body, err := s.next(r)
	if err != nil {
		s.problems = append(s.problems, fmt.Errorf("%s, step %d (%s %s): %w", s.story, s.step+1, r.Method, r.URL.Path, err))
		return http.StatusInternalServerError, refused("internal", "")
	}
	s.step++
	return status, body
}

func (s *Server) next(r *http.Request) (int, []byte, error) {
	if s.step == len(s.calls) {
		return 0, nil, fmt.Errorf("the story is over")
	}
	c := s.calls[s.step]
	path, err := s.v.path(c.Path)
	if err != nil {
		return 0, nil, err
	}
	if r.Method != c.Method || r.URL.Path != path {
		return 0, nil, fmt.Errorf("want %s %s", c.Method, path)
	}
	if err := s.takes(c, r.Body); err != nil {
		return 0, nil, err
	}
	if c.Kind != "" {
		return c.Status, refused(c.Kind, c.Reason), nil
	}
	get, err := s.v.fill(c.Get)
	if err != nil {
		return 0, nil, err
	}
	body, err := json.Marshal(get)
	return c.Status, body, err
}

// takes checks what was sent.
func (s *Server) takes(c Call, body io.Reader) error {
	var raw []byte
	if body != nil {
		var err error
		if raw, err = io.ReadAll(body); err != nil {
			return err
		}
	}
	if c.Send == nil {
		if len(raw) > 0 {
			return fmt.Errorf("a body where there is none: %s", raw)
		}
		return nil
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		return err
	}
	if name, ok := c.Send["statement"].(string); ok && c.Who == WhoHelper && s.v[name[1:]] == nil {
		return s.takesStatement(s.says[name], got)
	}
	if c.Route == "key-helper-approve" && got["unblock"] == false {
		delete(got, "unblock") // the same as leaving it out
	}
	s.keepSealed(c, got)
	if err := s.isSigned(c, got); err != nil {
		return err
	}
	return s.v.match(c.Send, got)
}

// keepSealed takes any sealed answer for the example's: whoever seals makes
// other bytes each time. The helper then gets the ones that were sent. What is
// not sealed is not kept, and match refuses it.
func (s *Server) keepSealed(c Call, got map[string]any) {
	name, ok := c.Send["sealed"].(string)
	if name = strings.TrimPrefix(name, "$"); ok && shaped(name, got["sealed"]) == nil {
		s.v[name] = got["sealed"]
	}
}

// isSigned checks the signature of a request or a pairing v lacks, before it is
// learned. A pairing is signed with the key it names.
func (s *Server) isSigned(c Call, got map[string]any) error {
	field, prefix, key := "request", keywire.PrefixRequest, s.key
	if c.Route == "key-helper-pair" {
		field, prefix = "statement", keywire.PrefixPair
	}
	body, _ := got[field].(string)
	if prefix == keywire.PrefixPair {
		pair, _ := keywire.ParsePair([]byte(body)) // no pairing has no key, and nothing is signed with that
		key = pair.Public
	}
	name, _ := c.Send[field].(string)
	if _, known := s.v[strings.TrimPrefix(name, "$")]; name == "" || known || c.Send["sig"] != name+"_sig" {
		return nil
	}
	written, _ := got["sig"].(string)
	sig, err := keywire.FromBase64(written)
	if err != nil {
		return err
	}
	return keywire.Verify(key, prefix, keywire.Signed{Body: []byte(body), Sig: sig})
}

// takesStatement checks a statement the helper under test wrote and signed.
func (s *Server) takesStatement(want keywire.Statement, sent map[string]any) error {
	body, _ := sent["statement"].(string)
	written, _ := sent["sig"].(string)
	sig, err := keywire.FromBase64(written)
	if err != nil || len(sent) != 2 {
		return fmt.Errorf("not a statement and its signature: %v", sent)
	}
	if err := keywire.Verify(s.key, keywire.PrefixStatement, keywire.Signed{Body: []byte(body), Sig: sig}); err != nil {
		return err
	}
	got, err := keywire.ParseStatement([]byte(body))
	if err != nil {
		return err
	}
	want.ID, _ = s.v["id"].(string)
	want.Helper, want.At = keywire.HelperID(s.key), got.At
	if got != want {
		return fmt.Errorf("the helper says %+v, want %+v", got, want)
	}
	return nil
}

func refused(kind, reason string) []byte {
	var r refusal
	r.Error.Kind, r.Error.Reason, r.Error.Message = kind, reason, "an example of a refusal"
	body, err := json.Marshal(r)
	if err != nil {
		panic(err)
	}
	return body
}

// Done is nil once the whole story was played without a mistake.
func (s *Server) Done() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return played(s.story, s.step, len(s.calls), s.problems)
}

// Serve is the helper's end of one connection of the control socket, for the
// tests of whoever calls it: a line of JSON in, a line out, and after an open
// that was let in the bytes as they come. A line that is no message ends it.
func Serve(ctx context.Context, c net.Conn, h keyhelper.Handler) error {
	defer c.Close()
	ctx, cancel := context.WithCancel(ctx) // one of its own: the helper knows a connection by it
	defer cancel()
	in := bufio.NewReader(c)
	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			return err
		}
		var m keywire.Control
		if err := into(json.RawMessage(line), &m); err != nil {
			return err
		}
		reply := h.Do(ctx, m)
		out, err := json.Marshal(reply) //nolint:gosec // G117: the pass goes to the program that asked, and here it is made up
		if err != nil {
			return err
		}
		if _, err := c.Write(append(out, '\n')); err != nil {
			return err
		}
		if m.Op == "open" && reply.OK {
			return h.Open(ctx, m.ID, &readAhead{Conn: c, in: in})
		}
	}
}

// readAhead is a connection whose first bytes were read with the last line.
type readAhead struct {
	net.Conn
	in *bufio.Reader
}

func (r *readAhead) Read(p []byte) (int, error) { return r.in.Read(p) }
