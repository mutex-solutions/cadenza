package keytest_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/keyhelper"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

var (
	home = keywire.Context{Server: "https://cadenza.example", Account: "o_abcdefghijklmnopqrstuvwx23", Machine: "m_abcdefghijklmnopqrstuvwx45"}
	noon = time.Date(2027, 1, 4, 12, 0, 0, 0, time.UTC)
)

func example(s keytest.Story) (keytest.Values, *keytest.Identity) {
	id := keytest.NewIdentity(1)
	v, _ := keytest.Example(id, home, noon, s)
	return v, id
}

// Every operation of the socket is in a talk.
func TestTalksHaveEveryOperation(t *testing.T) {
	ops := map[string]bool{}
	for _, talk := range keytest.Talks() {
		if talk.Given == "" {
			t.Errorf("%s: nobody knows where it starts", talk.Name)
		}
		for _, s := range talk.Steps {
			ops[s.Send["op"].(string)] = true
		}
	}
	for _, op := range []string{"hello", "pair", "ask", "wait", "open", "end"} {
		if !ops[op] {
			t.Errorf("no talk has %s", op)
		}
	}
}

// Every call of the server is in a story, spelled as the server has it, with
// an answer it can give.
func TestStoriesHaveEveryCall(t *testing.T) {
	answered := map[string]bool{}
	for _, story := range keytest.Stories() {
		v, _ := example(story)
		for i, c := range story.Steps {
			likeTheServers(t, fmt.Sprintf("%s, step %d (%s)", story.Name, i+1, c.Route), v, c)
			answered[c.Route] = answered[c.Route] || c.Kind == "" && c.Status == http.StatusOK
		}
	}
	for _, e := range spec.KeyEndpoints {
		if !answered[e.Name] {
			t.Errorf("no story has an answer of %s", e.Name)
		}
	}
}

func likeTheServers(t *testing.T, what string, v keytest.Values, c keytest.Call) {
	t.Helper()
	e, ok := spec.LookupKey(c.Route)
	path := strings.NewReplacer("{id}", "$id", "{machine}", "$machine").Replace(e.Path)
	if !ok || c.Method != e.Method || c.Path != path {
		t.Errorf("%s: %s %s, want %s %s", what, c.Method, c.Path, e.Method, path)
		return
	}
	who := map[spec.Auth]string{spec.AuthSession: keytest.WhoSession, spec.AuthOwner: keytest.WhoOwner, spec.AuthKeyHelper: keytest.WhoHelper}[e.Auth]
	if c.Who != who {
		t.Errorf("%s: by %s, want %s", what, c.Who, who)
	}
	if c.Kind == string(kernel.KindInvalid) {
		wrongOnPurpose(t, what, v, c, e.Input)
	} else {
		sameShape(t, what+" sends", v, c.Send, e.Input)
	}
	if c.Kind == "" {
		sameShape(t, what+" gets", v, c.Get, e.Output)
		return
	}
	kind := kernel.Kind(c.Kind)
	if status := httpapi.StatusOf(kind); status != c.Status || !slices.Contains(kernel.Kinds, kind) {
		t.Errorf("%s: %s is %d, want %d", what, c.Kind, c.Status, status)
	}
}

// The stories have each reason the server refuses with, and no other.
func TestStoriesHaveEveryReason(t *testing.T) {
	want := []string{"", kernel.ReasonNotPaired, kernel.ReasonPaired, kernel.ReasonBlocked, kernel.ReasonBadSignature, kernel.ReasonClosed,
		kernel.ReasonJustAnswered, kernel.ReasonStale, kernel.ReasonTooMany, kernel.ReasonNeedsUpdate}
	var got []string
	for _, story := range keytest.Stories() {
		for _, c := range story.Steps {
			got = append(got, c.Reason)
		}
	}
	slices.Sort(want)
	slices.Sort(got)
	if got = slices.Compact(got); !slices.Equal(got, want) {
		t.Errorf("refused with %q, want %q", got, want)
	}
}

// wrongOnPurpose checks a call the server takes for invalid: nobody makes it,
// it has only fields the call has, and one is missing or not to be read.
func wrongOnPurpose(t *testing.T, what string, v keytest.Values, c keytest.Call, model any) {
	t.Helper()
	fields := plain(t, model)
	missing := 0
	for k := range fields {
		if _, ok := c.Send[k]; !ok {
			missing++
		}
	}
	for k := range c.Send {
		if _, ok := fields[k]; !ok && k != "request" && k != "statement" {
			t.Errorf("%s: the call has no %s", what, k)
		}
	}
	if verdict := reads(v, c.Send); c.From != keytest.FromNobody || (missing != 1) == (verdict == nil) || verdict != nil && !errors.Is(verdict, keywire.ErrMalformed) {
		t.Errorf("%s: from %q, %d fields missing, reads as %v", what, c.From, missing, verdict)
	}
}

func plain(t *testing.T, model any) (out map[string]any) {
	t.Helper()
	raw, err := json.Marshal(model)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// reads is what the server makes of a signed message, nil when there is none.
func reads(v keytest.Values, send map[string]any) error {
	request, _ := send["request"].(string)
	statement, _ := send["statement"].(string)
	body := func(name string) []byte { s, _ := v[strings.TrimPrefix(name, "$")].(string); return []byte(s) }
	var err error
	switch {
	case request != "":
		_, err = keywire.ParseRequest(body(request))
	case strings.Contains(statement, "pair"):
		_, err = keywire.ParsePair(body(statement))
	case statement != "":
		_, err = keywire.ParseStatement(body(statement))
	}
	return err
}

// A message of a later version is told apart from a broken one, and both are
// signed: whoever wrote them is not in doubt.
func TestStoriesTellNewerMessagesFromBrokenOnes(t *testing.T) {
	prefixes := map[string]string{"request": keywire.PrefixRequest, "pair": keywire.PrefixPair, "check": keywire.PrefixStatement}
	for _, story := range keytest.Stories() {
		v, id := example(story)
		for i, c := range story.Steps {
			err := reads(v, c.Send)
			if newer := c.Reason == kernel.ReasonNeedsUpdate; newer != errors.Is(err, keywire.ErrUpdate) || newer && c.Kind != string(kernel.KindConflict) {
				t.Errorf("%s, step %d: refused with %s %q, and the message reads as %v", story.Name, i+1, c.Kind, c.Reason, err)
			}
		}
		for name, prefix := range prefixes {
			for _, how := range []string{"_newer", "_broken"} {
				body, sig := v[name+how].(string), v[name+how+"_sig"].(string)
				raw, err := keywire.FromBase64(sig)
				if err != nil || keywire.Verify(id.Public(), prefix, keywire.Signed{Body: []byte(body), Sig: raw}) != nil {
					t.Errorf("%s%s is not signed", name, how)
				}
			}
		}
	}
}

// One client plays only what it does itself, and still gets to the end.
func TestStoriesLeaveOutWhatOthersDo(t *testing.T) {
	left := map[string]int{}
	for _, story := range keytest.Stories() {
		mine := story.Client()
		for _, c := range story.Steps {
			left[c.From]++
		}
		for _, c := range mine.Steps {
			if c.From != "" {
				t.Errorf("%s: %s is from %s", story.Name, c.Route, c.From)
			}
		}
		for _, who := range []string{keytest.WhoSession, keytest.WhoOwner, keytest.WhoHelper} {
			v, id := example(story)
			server, part := mine.Server(v, id.Public(), who), mine
			part.Steps = slices.DeleteFunc(slices.Clone(mine.Steps), func(c keytest.Call) bool { return c.Who != who })
			if err := part.Replay(v, over(t, server)); err != nil || server.Done() != nil {
				t.Errorf("%s, %s: %v, %v", story.Name, who, err, server.Done())
			}
		}
	}
	if len(left) != 3 || left[""] == 0 || left[keytest.FromOther] == 0 || left[keytest.FromNobody] == 0 {
		t.Errorf("calls come from %v", left)
	}
}

// Whoever seals makes other bytes each time: any sealed answer is taken, and
// the helper gets the one that was sent. What isn't sealed is refused.
func TestServerTakesAnAnswerSealedAnew(t *testing.T) {
	story := keytest.StoryNamed("stopped during use")
	v, id := example(story)
	fresh := keywire.Base64(bytes.Repeat([]byte{7}, 2160))
	call := over(t, story.Server(v, id.Public()))
	var got []byte
	err := story.Replay(maps.Clone(v), func(c keytest.Call) (int, []byte) {
		if c.Route == "key-answer" {
			c.Send["sealed"] = fresh
		}
		status, body := call(c)
		if bytes.Contains(body, []byte(`"sealed"`)) {
			got = body
			body = bytes.Replace(body, []byte(fresh), []byte(v["sealed_2"].(string)), 1)
		}
		return status, body
	})
	if err == nil || !strings.Contains(string(got), fresh) {
		t.Errorf("the helper gets %.60s", got)
	}
	v, id = example(story)
	server := story.Server(v, id.Public(), keytest.WhoOwner)
	status, _ := over(t, server)(keytest.Call{Method: "POST", Path: "/api/v1/key-requests/" + v["id"].(string) + "/answer",
		Send: map[string]any{"sealed": "npm_typed_as_it_is__", "seen_warn": "no"}})
	if status != http.StatusInternalServerError || server.Done() == nil {
		t.Errorf("an answer that is not sealed: %d, %v", status, server.Done())
	}
}

// Over HTTP nothing may be there that the story doesn't have, without a value
// either. Only allowing with unblock false is the same as without it.
func TestServerTakesNoFieldTooMany(t *testing.T) {
	story := keytest.StoryNamed("a key, from pairing to the end")
	for name, extra := range map[string]map[string]any{
		"an empty field": {"x": ""}, "a false": {"x": false}, "a zero": {"x": 0}, "allowing again": {"unblock": true},
	} {
		v, id := example(story)
		call := over(t, story.Server(v, id.Public()))
		err := story.Replay(v, func(c keytest.Call) (int, []byte) {
			if c.Route == "key-helper-approve" {
				maps.Copy(c.Send, extra)
			}
			return call(c)
		})
		if err == nil {
			t.Errorf("%s is not found", name)
		}
	}
	again := keytest.StoryNamed("blocked, allowed again, removed and paired again")
	v, id := example(again)
	call := over(t, again.Server(v, id.Public()))
	if err := again.Replay(v, func(c keytest.Call) (int, []byte) {
		if c.Send["unblock"] == true {
			c.Send["unblock"] = false
		}
		return call(c)
	}); err == nil {
		t.Error("allowing again is taken for an ordinary approval")
	}
}

// Nobody is ever handed the name of a value in its place.
func TestStandInsGiveNoNameForAValue(t *testing.T) {
	story, talk := keytest.StoryNamed("a key, from pairing to the end"), keytest.TalkNamed("pairing")
	v, id := example(story)
	delete(v, "account")
	server := story.Server(v, id.Public())
	if status, body := over(t, server)(keytest.Call{Method: "GET", Path: "/api/v1/key-context"}); status != 500 || strings.Contains(string(body), "$") || server.Done() == nil {
		t.Errorf("%d %s, %v", status, body, server.Done())
	}
	delete(v, "helper")
	helper := talk.Helper(v)
	if r := helper.Do(t.Context(), keywire.Control{Op: "hello"}); r.OK || helper.Done() == nil {
		t.Errorf("%+v", r)
	}
	if err := talk.Replay(keytest.Values{}, func(_ string, m keywire.Control) keywire.Reply {
		if strings.Contains(fmt.Sprintf("%+v", m), "$") {
			t.Errorf("sent %+v", m)
		}
		return keywire.Reply{OK: m.Op == "hello", Helper: "h", Admin: "no", Why: map[string]string{"ask": "not_paired"}[m.Op]}
	}); err == nil {
		t.Error("a talk without its values goes on")
	}
}

// sameShape checks that fields are those of model, no more and no fewer, by
// writing them through its type.
func sameShape(t *testing.T, what string, v keytest.Values, fields map[string]any, model any) {
	t.Helper()
	if (fields == nil) != (model == nil) {
		t.Errorf("%s: %v, and the server has %T", what, fields, model)
	}
	if fields == nil || model == nil {
		return
	}
	filled, err := keytest.Fill(v, fields)
	if err != nil {
		t.Errorf("%s: %v", what, err)
		return
	}
	raw, err := json.Marshal(filled)
	if err != nil {
		t.Fatal(err)
	}
	typed := reflect.New(reflect.TypeOf(model))
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(typed.Interface()); err != nil {
		t.Errorf("%s: %v", what, err)
		return
	}
	again, err := json.Marshal(typed.Interface())
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	if json.Unmarshal(raw, &want) != nil || json.Unmarshal(again, &got) != nil || !reflect.DeepEqual(want, got) {
		t.Errorf("%s: %s, and the server writes %s", what, raw, again)
	}
}

// Both sides of every talk and story fit together: whoever is built against
// one stand-in works with the other.
func TestBothSidesOfEveryTranscript(t *testing.T) {
	for _, talk := range keytest.Talks() {
		v, _ := example(keytest.Story{})
		helper, on := talk.Helper(v), map[string]context.Context{}
		mine := keytest.Values{"server": home.Server, "account": home.Account, "machine": home.Machine}
		err := talk.Replay(mine, func(conn string, m keywire.Control) keywire.Reply {
			if on[conn] == nil {
				on[conn] = context.WithValue(t.Context(), &on, conn)
			}
			return helper.Do(on[conn], m)
		})
		if err != nil || helper.Done() != nil {
			t.Errorf("%v, %v", err, helper.Done())
		}
	}
	for _, story := range keytest.Stories() {
		v, id := example(story)
		server := story.Server(v, id.Public())
		if err := story.Replay(v, over(t, server)); err != nil || server.Done() != nil {
			t.Errorf("%v, %v", err, server.Done())
		}
	}
}

func over(t *testing.T, h http.Handler) func(keytest.Call) (int, []byte) {
	return func(c keytest.Call) (int, []byte) {
		var body io.Reader
		if c.Send != nil {
			raw, err := json.Marshal(c.Send)
			if err != nil {
				t.Fatal(err)
			}
			body = bytes.NewReader(raw)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), c.Method, c.Path, body))
		return w.Code, w.Body.Bytes()
	}
}

// A replay finds a server that is wrong in one thing.
func TestReplayFindsWhatIsWrong(t *testing.T) {
	story := keytest.StoryNamed("a key, from pairing to the end")
	for name, wrong := range map[string]func(c keytest.Call, status int, body string) (int, string){
		"another status": func(c keytest.Call, status int, body string) (int, string) {
			if c.Route == "key-stop" {
				return 200, body
			}
			return status, body
		},
		"another reason": func(_ keytest.Call, status int, body string) (int, string) {
			return status, strings.Replace(body, "just_answered", "closed", 1)
		},
		"the bytes a second time": func(c keytest.Call, status int, body string) (int, string) {
			if strings.Contains(body, `"state":"live"`) && !strings.Contains(body, "sealed") {
				body = strings.Replace(body, "{", `{"sealed":"AAAA",`, 1)
			}
			return status, body
		},
		"a field left out": func(_ keytest.Call, status int, body string) (int, string) {
			return status, strings.Replace(body, `"last_report_missing":false,`, "", 1)
		},
		"another value": func(_ keytest.Call, status int, body string) (int, string) {
			return status, strings.Replace(body, `"mine":true`, `"mine":false`, 1)
		},
	} {
		v, id := example(story)
		call := over(t, story.Server(v, id.Public()))
		if err := story.Replay(v, func(c keytest.Call) (int, []byte) {
			status, body := call(c)
			status, changed := wrong(c, status, string(body))
			return status, []byte(changed)
		}); err == nil {
			t.Errorf("%s is not found", name)
		}
	}
}

// The helper under test signs for itself: what it says is checked, not
// compared with an example.
func TestServerChecksTheHelpersStatements(t *testing.T) {
	story := keytest.StoryNamed("stopped during use")
	post := func(server *keytest.Server, call string, id *keytest.Identity, s keywire.Statement) int {
		body := keywire.EncodeStatement(s)
		raw, err := json.Marshal(keywire.Post{Statement: string(body), Sig: keywire.Base64(id.Sign(keywire.PrefixStatement, body))})
		if err != nil {
			t.Fatal(err)
		}
		r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, home.Server+call, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		res, err := server.RoundTrip(r)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode
	}
	start := func() (*keytest.Server, *keytest.Identity, string) {
		v, id := example(keytest.Story{}) // without the statements
		return story.Server(v, id.Public(), keytest.WhoHelper), id, v["id"].(string)
	}
	server, id, kr := start()
	check := keywire.Statement{Op: keywire.OpCheck, ID: kr, Helper: id.ID(), At: 7}
	stopping, end := check, check
	stopping.Uses, stopping.Status = 1, 200
	end.Op, end.Uses, end.Status, end.Reason = keywire.OpEnd, 1, 200, keywire.EndStop
	for i, s := range []keywire.Statement{check, stopping, end} {
		path := keywire.CheckPath(kr)
		if s.Op == keywire.OpEnd {
			path = keywire.EndPath(kr)
		}
		if status := post(server, path, id, s); status != 200 {
			t.Fatalf("statement %d: %d, %v", i+1, status, server.Done())
		}
	}
	if err := server.Done(); err != nil {
		t.Error(err)
	}
	wrong := check
	wrong.Uses = 4
	for name, try := range map[string]func(*keytest.Server, *keytest.Identity) int{
		"other counts": func(s *keytest.Server, id *keytest.Identity) int { return post(s, keywire.CheckPath(kr), id, wrong) },
		"another helper": func(s *keytest.Server, _ *keytest.Identity) int {
			return post(s, keywire.CheckPath(kr), keytest.NewIdentity(2), check)
		},
		"another call": func(s *keytest.Server, id *keytest.Identity) int { return post(s, keywire.EndPath(kr), id, end) },
	} {
		server, id, _ := start()
		if status := try(server, id); status != 500 || server.Done() == nil {
			t.Errorf("%s: %d, %v", name, status, server.Done())
		}
	}
}

// The helper's side keeps to its connections, and says what was missing.
func TestHelperKeepsToTheTalk(t *testing.T) {
	talk := keytest.TalkNamed("a key, from asking to the end")
	v, _ := example(keytest.Story{})
	one, two := context.WithValue(t.Context(), t, 1), context.WithValue(t.Context(), t, 2)
	helper := talk.Helper(v)
	if r := helper.Do(one, keywire.Control{Op: "hello"}); !r.OK || !r.Paired {
		t.Fatalf("%+v", r)
	}
	if helper.Done() == nil {
		t.Error("done after one step")
	}
	ask := keywire.Control{Op: "ask", Profile: "npm", SaysAgent: "Claude Code", SaysTask: "Release shop-app", SaysWhy: "read private packages"}
	if r := helper.Do(two, ask); r.OK {
		t.Error("answers on another connection")
	}
	if r := helper.Do(one, keywire.Control{Op: "wait", ID: "kr_1"}); r.OK {
		t.Error("answers what the talk has later")
	}
	if r := helper.Do(one, ask); !r.OK {
		t.Errorf("a mistake ends the talk: %+v", r)
	}
	if helper.Done() == nil {
		t.Error("the mistakes are forgotten")
	}
}

// The example values are what real parts would make of them.
func TestExampleValuesAreRight(t *testing.T) {
	id := keytest.NewIdentity(1)
	v, key := keytest.Example(id, home, noon, keytest.StoryNamed("refused"))
	str := func(name string) string { s, _ := v[name].(string); return s }
	for name, prefix := range map[string]string{"request": keywire.PrefixRequest, "request_2": keywire.PrefixRequest, "pair": keywire.PrefixPair, "check_closed": keywire.PrefixStatement} {
		sig, err := keywire.FromBase64(str(name + "_sig"))
		if err != nil || keywire.Verify(id.Public(), prefix, keywire.Signed{Body: []byte(str(name)), Sig: sig}) != nil {
			t.Errorf("%s is not signed", name)
		}
	}
	r, err := keywire.ParseRequest([]byte(str("request")))
	if err != nil || r.ID != v["id"] || r.Machine != home.Machine {
		t.Errorf("%v, %+v", err, r)
	}
	sealed, err := keywire.FromBase64(str("sealed"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := keywire.Open(key, []byte(str("request")), sealed); err != nil || !strings.Contains(string(got[0]), "not_a_real_key") {
		t.Errorf("%q, %v", got, err)
	}
	s, err := id.Pair(home)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := keywire.ParsePair(s.Body); err != nil || p.Context != home || p.Helper != id.ID() || keywire.Verify(id.Public(), keywire.PrefixPair, s) != nil {
		t.Errorf("%+v, %v", p, err)
	}
}

func TestBothSidesReadTheSameTranscripts(t *testing.T) {
	ours, err := os.ReadFile("testdata/transcripts.json")
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := os.ReadFile("../../../client/packages/key-card/src/testdata/transcripts.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ours, theirs) {
		t.Error("client/packages/key-card/src/testdata/transcripts.json differs from testdata/transcripts.json")
	}
}

// What the program sends right behind an open is not lost, and arrives as it was.
func TestServeHandsTheBytesOn(t *testing.T) {
	mine, theirs := net.Pipe()
	defer mine.Close()
	got := make(chan string, 1)
	helper := keytest.Talk{Steps: keytest.TalkNamed("a key, from asking to the end").Steps[5:6]}.Helper(keytest.Values{"id": "kr_1"})
	helper.OnOpen = func(_ context.Context, id string, c net.Conn) error {
		b := make([]byte, 8)
		_, err := io.ReadFull(c, b)
		got <- id + " " + string(b)
		return err
	}
	done := make(chan error, 1)
	go func() { done <- keytest.Serve(t.Context(), theirs, helper) }()
	go func() { _, _ = io.WriteString(mine, `{"op":"open","id":"kr_1"}`+"\n\x00raw\n{x}") }()
	line, err := bufio.NewReader(mine).ReadString('\n')
	if err != nil || line != `{"ok":true,"uses":0,"last":0}`+"\n" {
		t.Fatalf("%q, %v", line, err)
	}
	if b := <-got; b != "kr_1 \x00raw\n{x}" {
		t.Errorf("%q", b)
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
}

func TestIssuedCertificateServesItsNameOnly(t *testing.T) {
	cert, issuer, err := keytest.Issue("registry.example", noon, noon.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(issuer) {
		t.Fatal("no certificate to trust")
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		at   time.Time
		ok   bool
	}{
		{"registry.example", noon.Add(time.Minute), true},
		{"other.example", noon.Add(time.Minute), false},
		{"registry.example", noon.Add(2 * time.Hour), false},
	} {
		if _, err := leaf.Verify(x509.VerifyOptions{DNSName: c.name, Roots: roots, CurrentTime: c.at}); (err == nil) != c.ok {
			t.Errorf("%s at %s: %v", c.name, c.at, err)
		}
	}
	a, b := net.Pipe()
	defer a.Close()
	go func() {
		defer b.Close()
		_ = tls.Server(b, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13, SessionTicketsDisabled: true}).HandshakeContext(t.Context())
	}()
	at := func() time.Time { return noon.Add(time.Minute) }
	if err := tls.Client(a, &tls.Config{RootCAs: roots, ServerName: "registry.example", MinVersion: tls.VersionTLS13, Time: at}).HandshakeContext(t.Context()); err != nil {
		t.Error(err)
	}
}

func TestUsePlacesAndBusy(t *testing.T) {
	use := &keytest.Use{Places: 1}
	leave, ok := use.Enter()
	if _, second := use.Enter(); !ok || second {
		t.Fatalf("%t, %t", ok, second)
	}
	leave()
	leave()
	if _, ok := use.Enter(); !ok {
		t.Error("a place that was left is taken")
	}
	if _, ok := use.Enter(); ok {
		t.Error("leaving twice makes two places")
	}
	use.Busy = true
	lease, end := context.WithCancel(t.Context())
	got := make(chan error, 1)
	go func() { _, err := use.Start(t.Context(), lease); got <- err }()
	end()
	if err := <-got; err == nil {
		t.Error("started without a place")
	}
	if n, _ := use.Total(); n != 0 {
		t.Errorf("%d counted", n)
	}
}

func TestRelayRemembersTheCounts(t *testing.T) {
	relay := &keytest.Relay{ID: "kr_1", Reply: keyhelper.CheckReply{State: "live"}}
	keeps := func(what string, uses, last int) {
		t.Helper()
		if relay.Uses != uses || relay.Last != last {
			t.Errorf("after %s: %d/%d, want %d/%d", what, relay.Uses, relay.Last, uses, last)
		}
	}
	check := func(uses, last int) {
		t.Helper()
		if _, err := relay.Check(t.Context(), "kr_1", uses, last); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ uses, last, wantUses, wantLast int }{
		{2, 0, 2, 0}, {2, 200, 2, 200}, {2, 0, 2, 200}, {1, 500, 2, 200}, {3, 0, 3, 0},
	} {
		check(c.uses, c.last)
		keeps(fmt.Sprintf("a check of %d/%d", c.uses, c.last), c.wantUses, c.wantLast)
	}
	if err := relay.End(t.Context(), "kr_1", keywire.EndExit, 1, 200); err == nil || relay.Reply.State != "live" {
		t.Errorf("an end with fewer uses: %v, %s", err, relay.Reply.State)
	}
	if err := relay.End(t.Context(), "kr_1", keywire.EndExit, 3, 404); err != nil {
		t.Error(err)
	}
	keeps("the end", 3, 404)
	check(9, 500)
	keeps("a check after the end", 3, 404)
	if n := len(relay.Told); n != 8 || relay.Told[n-1] != (keytest.Count{Uses: 9, Last: 500}) || len(relay.Ended) != 2 {
		t.Errorf("what was said is lost: %v, %v", relay.Told, relay.Ended)
	}
}
