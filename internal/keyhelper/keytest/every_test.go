package keytest_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/keyhelper/keytest"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// The tests here go through all examples, so that a new one is held to the
// same rules without a test of its own.

// part is one side of one step: what is sent, or what comes back.
type part struct {
	what   string
	fields map[string]any // with the names of the values
	call   keytest.Call   // empty for a step of a talk
	model  any            // the type it has on the wire
	v      keytest.Values
	id     *keytest.Identity
}

func parts(t *testing.T) (all []part) {
	t.Helper()
	add := func(p part) {
		if p.fields != nil {
			all = append(all, p)
		}
	}
	for _, talk := range keytest.Talks() {
		v, id := example(keytest.Story{})
		for i, s := range talk.Steps {
			what := fmt.Sprintf("%s, step %d", talk.Name, i+1)
			add(part{what: what + " sends", fields: s.Send, model: keywire.Control{}, v: v, id: id})
			add(part{what: what + " gets", fields: s.Get, model: keywire.Reply{}, v: v, id: id})
		}
	}
	for _, story := range keytest.Stories() {
		v, id := example(story)
		for i, c := range story.Steps {
			e, ok := spec.LookupKey(c.Route)
			if !ok {
				t.Fatalf("no call is named %s", c.Route)
			}
			what := fmt.Sprintf("%s, step %d (%s)", story.Name, i+1, c.Route)
			add(part{what: what + " sends", fields: c.Send, call: c, model: e.Input, v: v, id: id})
			add(part{what: what + " gets", fields: c.Get, call: c, model: e.Output, v: v, id: id})
		}
	}
	if len(all) < 100 {
		t.Fatalf("%d parts", len(all))
	}
	return all
}

// objects calls see with x and every object in it.
func objects(x any, see func(map[string]any)) {
	switch x := x.(type) {
	case map[string]any:
		see(x)
		for _, inner := range x {
			objects(inner, see)
		}
	case []any:
		for _, inner := range x {
			objects(inner, see)
		}
	}
}

func filled(t *testing.T, v keytest.Values, fields map[string]any) (out map[string]any) {
	t.Helper()
	x, err := keytest.Fill(v, fields)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(x)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func text(x any) string { s, _ := x.(string); return s }

// Each signature is by the helper that is named, for this kind of message
// only, and what stands beside a message is what the message says. Only an
// example of a wrong signature has one.
func TestEverySignedValueVerifies(t *testing.T) {
	prefixes := []string{keywire.PrefixRequest, keywire.PrefixStatement, keywire.PrefixPair}
	count := 0
	for _, p := range parts(t) {
		objects(filled(t, p.v, p.fields), func(o map[string]any) {
			if o["sig"] == nil {
				return
			}
			count++
			body, prefix, key := []byte(text(o["request"])), keywire.PrefixRequest, p.id.Public()
			if o["request"] == nil {
				body, prefix = []byte(text(o["statement"])), keywire.PrefixStatement
				if bytes.Contains(body, []byte(`"op":"pair"`)) {
					prefix = keywire.PrefixPair
					if pair, err := keywire.ParsePair(body); err == nil {
						key = pair.Public
					}
				}
			}
			sig, err := keywire.FromBase64(text(o["sig"]))
			if err != nil {
				t.Errorf("%s: %v", p.what, err)
			}
			for _, x := range prefixes {
				want := x == prefix && p.call.Reason != kernel.ReasonBadSignature
				if got := keywire.Verify(key, x, keywire.Signed{Body: body, Sig: sig}) == nil; got != want {
					t.Errorf("%s: signed as %q: %t, want %t", p.what, x, got, want)
				}
			}
			agrees(t, p, o, body)
		})
	}
	if count < 50 {
		t.Errorf("%d signatures", count)
	}
}

// agrees checks what stands beside a message, or in the path, against it.
func agrees(t *testing.T, p part, beside map[string]any, body []byte) {
	t.Helper()
	var says map[string]any
	if err := json.Unmarshal(body, &says); err != nil {
		t.Errorf("%s: %v", p.what, err)
		return
	}
	for _, k := range []string{"id", "machine", "helper"} {
		if beside[k] != nil && beside[k] != says[k] {
			t.Errorf("%s: %s is %v, and the message says %v", p.what, k, beside[k], says[k])
		}
	}
	if strings.Contains(p.call.Path, "$id") && says["id"] != p.v["id"] {
		t.Errorf("%s: about %v, and the message about %v", p.what, p.v["id"], says["id"])
	}
}

// sealedNames are the names of all sealed values, each for the request in the
// path of its call.
func sealedNames(t *testing.T) []string {
	t.Helper()
	seen := map[string]bool{}
	for _, p := range parts(t) {
		objects(p.fields, func(o map[string]any) {
			name, ok := strings.CutPrefix(text(o["sealed"]), "$")
			if !ok || !strings.Contains(p.call.Path, "/$id/") {
				if o["sealed"] != nil {
					t.Errorf("%s: nobody knows which request %v is for", p.what, o["sealed"])
				}
				return
			}
			seen[name] = true
		})
	}
	return slices.Sorted(maps.Keys(seen))
}

// What a person sends opens for the request in the path, and for no other.
func TestEverySealedValueOpensForItsRequestOnly(t *testing.T) {
	id := keytest.NewIdentity(1)
	v, key := keytest.Example(id, home, noon, keytest.Story{})
	_, stranger := keytest.Example(id, home, noon, keytest.Story{})
	names := sealedNames(t)
	if made := slices.DeleteFunc(slices.Sorted(maps.Keys(v)), func(s string) bool { return !strings.HasPrefix(s, "sealed") }); len(made) < 2 || !slices.Equal(made, names) {
		t.Errorf("sealed values %v, and %v are sent", made, names)
	}
	for _, name := range names {
		sealed, err := keywire.FromBase64(text(v[name]))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got, err := keywire.Open(key, []byte(text(v["request"])), sealed); err != nil || len(got) != 1 {
			t.Errorf("%s doesn't open: %v", name, err)
		}
		if _, err := keywire.Open(stranger, []byte(text(v["request"])), sealed); err == nil {
			t.Errorf("%s opens with the key of another helper", name)
		}
		for _, other := range []string{"request_2", "request_short", "request_newer"} {
			if _, err := keywire.Open(key, []byte(text(v[other])), sealed); err == nil {
				t.Errorf("%s also opens for %s", name, other)
			}
		}
	}
}

// No two names have one value, but for a statement that says the same again.
func TestEveryExampleIsDistinct(t *testing.T) {
	for _, story := range keytest.Stories() {
		v, _ := example(story)
		names := map[any]string{}
		for _, name := range slices.Sorted(maps.Keys(v)) {
			other, twice := names[v[name]]
			a, _ := keywire.ParseStatement([]byte(text(v[strings.TrimSuffix(name, "_sig")])))
			if twice && a.Op == "" {
				t.Errorf("%s: %s is %s", story.Name, name, other)
			}
			names[v[name]] = name
		}
	}
	for seed := range 256 {
		v, _ := keytest.Example(keytest.NewIdentity(byte(seed)), home, noon, keytest.Story{})
		if v["other_pair"] == v["pair"] {
			t.Errorf("the other helper is the same one for the seed %d", seed)
		}
	}
}

// Every field has the type the wire has for it, also in calls that are wrong
// on purpose, and every warning is one of the three.
func TestEveryFieldHasItsType(t *testing.T) {
	for _, p := range parts(t) {
		if err := typed(filled(t, p.v, p.fields), reflect.TypeOf(p.model)); err != nil {
			t.Errorf("%s: %v", p.what, err)
		}
	}
}

func typed(x any, want reflect.Type) error {
	ok := false
	switch want.Kind() {
	case reflect.Struct:
		fields, is := x.(map[string]any)
		if !is {
			return fmt.Errorf("%v is not fields", x)
		}
		return typedFields(fields, want)
	case reflect.Slice:
		list, is := x.([]any)
		ok = is
		for _, inner := range list {
			if err := typed(inner, want.Elem()); err != nil {
				return err
			}
		}
	case reflect.String:
		_, ok = x.(string)
		if want == reflect.TypeFor[keywire.Admin]() {
			ok = slices.Contains([]any{"no", "unknown", "yes"}, x)
		}
	case reflect.Bool:
		_, ok = x.(bool)
	case reflect.Int, reflect.Int64:
		n, is := x.(float64)
		ok = is && n >= 0 && n == math.Trunc(n)
	}
	if !ok {
		return fmt.Errorf("%v is no %s", x, want)
	}
	return nil
}

func typedFields(fields map[string]any, want reflect.Type) error {
	types := map[string]reflect.Type{}
	for i := range want.NumField() {
		name, _, _ := strings.Cut(want.Field(i).Tag.Get("json"), ",")
		types[name] = want.Field(i).Type
	}
	for k, x := range fields {
		if types[k] == nil {
			return fmt.Errorf("%s has no %s", want, k)
		}
		if err := typed(x, types[k]); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
	}
	return nil
}

// change is one way to get x wrong. free: only somebody who knows the value
// can tell, for it still looks like one.
type change struct {
	what string
	x    any
	free bool
}

// changes are x with one thing wrong each time: another kind of value,
// another length, a field missing or too many.
func changes(at string, x any) (out []change) {
	add := func(what string, x any, free bool) { out = append(out, change{at + " " + what, x, free}) }
	free := slices.Contains([]string{".server", ".name", ".deadline"}, at[max(0, strings.LastIndex(at, ".")):])
	for _, other := range []any{nil, []any{}, []any{x}, map[string]any{}, 7.5, "", "x", true} {
		if !reflect.DeepEqual(other, x) {
			add(fmt.Sprintf("as %.20v", other), other, other == "x" && strings.HasSuffix(at, ".name"))
		}
	}
	switch x := x.(type) {
	case string:
		if x != "" {
			add("cut", x[:len(x)-1], free)
		}
		add("longer", x+"x", free)
	case float64:
		add("one more", x+1, free)
		add("as text", fmt.Sprint(x), false)
		add("below nothing", -1.0, false)
	case bool:
		add("the other way", !x, false)
	case []any:
		for i := range x {
			for _, c := range changes(fmt.Sprintf("%s[%d]", at, i), x[i]) {
				list := slices.Clone(x)
				list[i] = c.x
				add(c.what, list, c.free)
			}
			add("twice", append(slices.Clone(x), x[i]), false)
		}
	case map[string]any:
		for k := range x {
			for _, c := range changes(at+"."+k, x[k]) {
				fields := maps.Clone(x)
				fields[k] = c.x
				add(c.what, fields, c.free)
			}
			less := maps.Clone(x)
			delete(less, k)
			add("without "+k, less, false)
		}
		more := maps.Clone(x)
		more["x"] = nil
		add("with a field too many", more, false)
	}
	return out
}

// without is v without the values of the names in fields, but for those a
// player has to know because it says them itself.
func without(v keytest.Values, fields map[string]any, says ...any) keytest.Values {
	raw := func(x any) string { b, _ := json.Marshal(x); return string(b) + "/" }
	out, own := maps.Clone(v), raw(says)
	for name := range v {
		in := func(s string) bool {
			return strings.Contains(s, `"$`+name+`"`) || strings.Contains(s, `/$`+name+`/`) || strings.Contains(s, `/$`+name+`"`)
		}
		if in(raw(fields)) && !in(own) {
			delete(out, name)
		}
	}
	return out
}

// tries gives each change of x to takes twice: to a player that has every
// value, and to one that learns the ones it meets. Neither may take it, and
// both take x as it is.
func tries(t *testing.T, what string, x map[string]any, all, few keytest.Values, takes func(keytest.Values, any) bool) {
	t.Helper()
	for who, v := range map[string]keytest.Values{"who knows all": all, "who learns": few} {
		if v == nil {
			continue
		}
		if !takes(maps.Clone(v), x) {
			t.Errorf("%s: not taken as it is by one %s", what, who)
			continue
		}
		for _, c := range changes("", x) {
			if (who == "who knows all" || !c.free) && takes(maps.Clone(v), c.x) {
				t.Errorf("%s: %s is taken by one %s", what, c.what, who)
			}
		}
	}
}

func TestNoServerTakesAWrongField(t *testing.T) {
	for _, story := range keytest.Stories() {
		v, id := example(story)
		for i, c := range story.Steps {
			if c.Send == nil {
				continue
			}
			one, few := story, without(v, c.Send, c.Path, c.Get)
			one.Steps = story.Steps[i : i+1]
			if c.From == keytest.FromNobody {
				few = nil // wrong on purpose: only who knows the right one can tell
			}
			path := strings.NewReplacer("$id", text(v["id"]), "$machine", text(v["machine"])).Replace(c.Path)
			takes := func(v keytest.Values, body any) bool {
				raw, err := json.Marshal(body)
				if err != nil {
					t.Fatal(err)
				}
				r, err := http.NewRequestWithContext(t.Context(), c.Method, home.Server+path, bytes.NewReader(raw))
				if err != nil {
					t.Fatal(err)
				}
				server := one.Server(v, id.Public())
				res, err := server.RoundTrip(r)
				if err != nil {
					t.Fatal(err)
				}
				return res.StatusCode == c.Status && server.Done() == nil
			}
			what, send := fmt.Sprintf("%s, step %d (%s)", story.Name, i+1, c.Route), filled(t, v, c.Send)
			tries(t, what, send, v, few, takes)
			if c.Route != "key-helper-approve" || send["unblock"] != nil {
				continue
			}
			for _, wrong := range []any{nil, 0.0, "", "false", []any{}, []any{false}, true} {
				send["unblock"] = wrong
				if takes(maps.Clone(v), send) {
					t.Errorf("%s: unblock %v is taken", what, wrong)
				}
			}
		}
	}
}

func TestNoReplayTakesAWrongAnswer(t *testing.T) {
	for _, story := range keytest.Stories() {
		v, _ := example(story)
		for i, c := range story.Steps {
			what, one := fmt.Sprintf("%s, step %d (%s)", story.Name, i+1, c.Route), story
			one.Steps = story.Steps[i : i+1]
			takes := func(v keytest.Values, body any) bool {
				raw, err := json.Marshal(body)
				if err != nil {
					t.Fatal(err)
				}
				return one.Replay(v, func(keytest.Call) (int, []byte) { return c.Status, raw }) == nil
			}
			if c.Kind == "" {
				tries(t, what, filled(t, v, c.Get), v, without(v, c.Get, c.Path, c.Send), takes)
				continue
			}
			refusal := map[string]any{"kind": c.Kind, "message": "for a person"}
			if c.Reason != "" {
				refusal["reason"] = c.Reason
			}
			if !takes(maps.Clone(v), map[string]any{"error": refusal}) {
				t.Errorf("%s: the refusal is not taken", what)
			}
			for _, change := range changes("", refusal) {
				words := slices.Contains([]string{".message as x", ".message cut", ".message longer"}, strings.TrimSpace(change.what))
				if !words && !strings.Contains(change.what, "too many") && takes(maps.Clone(v), map[string]any{"error": change.x}) {
					t.Errorf("%s: %s is taken", what, change.what)
				}
			}
		}
	}
}

// strictly reads x as a line of the socket. False: no such line can be, or it
// says the same as same.
func strictly[T comparable](x any, same *T) (out T, ok bool) {
	raw, err := json.Marshal(x)
	if err != nil {
		return out, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return out, dec.Decode(&out) == nil && (same == nil || out != *same)
}

func TestNoSideOfATalkTakesAWrongLine(t *testing.T) {
	for _, talk := range keytest.Talks() {
		v, _ := example(keytest.Story{})
		for i, s := range talk.Steps {
			what, one := fmt.Sprintf("%s, step %d", talk.Name, i+1), talk
			one.Steps = talk.Steps[i : i+1]
			send, get := filled(t, v, s.Send), filled(t, v, s.Get)
			asked, _ := strictly[keywire.Control](send, nil)
			said, _ := strictly[keywire.Reply](get, nil)
			tries(t, what+", the helper", send, v, without(v, s.Send, s.Get), func(v keytest.Values, x any) bool {
				m, ok := strictly(x, &asked)
				if !ok && !reflect.DeepEqual(x, send) {
					return false
				}
				helper := one.Helper(v)
				helper.Do(t.Context(), m)
				return helper.Done() == nil
			})
			tries(t, what+", the caller", get, v, without(v, s.Get, s.Send), func(v keytest.Values, x any) bool {
				r, ok := strictly(x, &said)
				if !ok && !reflect.DeepEqual(x, get) {
					return false
				}
				return one.Replay(v, func(string, keywire.Control) keywire.Reply { return r }) == nil
			})
		}
	}
}

// Who learns a message checks that the helper signed it.
func TestServerLearnsNoMessageThatIsNotSigned(t *testing.T) {
	count := 0
	for _, story := range keytest.Stories() {
		v, id := example(story)
		for i, c := range story.Steps {
			if c.Send["sig"] == nil || c.From == keytest.FromNobody {
				continue
			}
			count++
			one := story
			one.Steps = story.Steps[i : i+1]
			few, send := without(v, c.Send, c.Path, c.Get), filled(t, v, c.Send)
			send["sig"] = keywire.Base64(make([]byte, 64))
			path := strings.NewReplacer("$id", text(v["id"]), "$machine", text(v["machine"])).Replace(c.Path)
			if status, _ := over(t, one.Server(few, id.Public()))(keytest.Call{Method: c.Method, Path: path, Send: send}); status != http.StatusInternalServerError {
				t.Errorf("%s, step %d (%s): %d without a signature", story.Name, i+1, c.Route, status)
			}
		}
	}
	if count < 20 {
		t.Errorf("%d messages", count)
	}
}

// Two servers and two helpers made from the same values don't hear of each
// other, also when they are used at once.
func TestStandInsKeepTheirValuesApart(t *testing.T) {
	story, talk := keytest.StoryNamed("stopped during use"), keytest.TalkNamed("pairing")
	v, id := example(story)
	delete(v, "server") // a helper learns it from whoever pairs
	before := maps.Clone(v)
	var all sync.WaitGroup
	for n := range 2 {
		server, helper := story.Server(v, id.Public()), talk.Helper(v)
		mine, fresh := maps.Clone(v), keywire.Base64(bytes.Repeat([]byte{byte(n)}, 2160))
		mine["sealed"], mine["server"] = fresh, fmt.Sprintf("https://s%d.example", n)
		all.Go(func() {
			if err := story.Replay(mine, over(t, server)); err != nil {
				t.Errorf("the helper gets the answer of somebody else: %v", err)
			}
		})
		all.Go(func() {
			ctx := context.WithValue(t.Context(), t, n)
			if err := talk.Replay(maps.Clone(mine), func(_ string, m keywire.Control) keywire.Reply { return helper.Do(ctx, m) }); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if !maps.Equal(v, before) {
		t.Error("playing changed the values both began with")
	}
}

// Only the connection that was let in is handed over, for its request, once.
func TestHelperOpensOnlyWhatItLetIn(t *testing.T) {
	talk := keytest.TalkNamed("a key, from asking to the end")
	talk.Steps = talk.Steps[5:6]
	v, _ := example(keytest.Story{})
	kr := text(v["id"])
	in, out := context.WithValue(t.Context(), t, 1), context.WithValue(t.Context(), t, 2)
	for name, c := range map[string]struct {
		opens []context.Context
		id    string
		want  int
	}{
		"as it was let in": {[]context.Context{in}, kr, 1}, "another connection": {[]context.Context{out}, kr, 0},
		"another request": {[]context.Context{in}, "kr_other", 0}, "twice": {[]context.Context{in, in}, kr, 1},
	} {
		helper, got := talk.Helper(v), 0
		helper.OnOpen = func(_ context.Context, _ string, c net.Conn) error { got++; return c.Close() }
		if r := helper.Do(in, keywire.Control{Op: "open", ID: kr}); !r.OK {
			t.Fatalf("%+v", r)
		}
		for _, ctx := range c.opens {
			mine, theirs := net.Pipe()
			_ = helper.Open(ctx, c.id, theirs)
			if _, err := mine.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
				t.Errorf("%s: the connection stays open: %v", name, err)
			}
		}
		if wrong := c.want != len(c.opens); got != c.want || (helper.Done() != nil) != wrong {
			t.Errorf("%s: opened %d times, %v", name, got, helper.Done())
		}
	}
}

// The plain stand-in for the helper says which connection asked.
func TestHandlerRemembersWhoAsked(t *testing.T) {
	h := &keytest.Handler{}
	one, two := context.WithValue(t.Context(), t, 1), context.WithValue(t.Context(), t, 2)
	for _, ctx := range []context.Context{one, two, one} {
		h.Do(ctx, keywire.Control{Op: "hello"})
	}
	if len(h.Asked) != 3 || !slices.Equal(h.On, []context.Context{one, two, one}) {
		t.Errorf("asked %v on %v", h.Asked, h.On)
	}
}

// A line that says more than the socket has, or two things, is no message.
func TestServeTakesNoOtherLine(t *testing.T) {
	for _, line := range []string{`{"op":"hello","x":null}`, `{"op":["hello"]}`, `{"op":1}`, `{"op":"hello"}{}`, `[]`} {
		h := &keytest.Handler{Reply: keywire.Reply{OK: true}}
		mine, theirs := net.Pipe()
		done := make(chan error, 1)
		go func() { done <- keytest.Serve(t.Context(), theirs, h) }()
		go func() { _, _ = io.WriteString(mine, line+"\n") }()
		if _, err := mine.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
			t.Errorf("%s is answered: %v", line, err)
		}
		mine.Close()
		if err := <-done; err == nil || len(h.Asked) != 0 {
			t.Errorf("%s: %v, asked %v", line, err, h.Asked)
		}
	}
}

// Two certificates are two: neither stands for the other.
func TestCertificatesAreDistinct(t *testing.T) {
	one, _, err := keytest.Issue("registry.example", noon, noon.Add(time.Hour))
	two, _, err2 := keytest.Issue("registry.example", noon, noon.Add(time.Hour))
	if err != nil || err2 != nil {
		t.Fatal(err, err2)
	}
	a, err := x509.ParseCertificate(one.Certificate[0])
	b, err2 := x509.ParseCertificate(two.Certificate[0])
	if err != nil || err2 != nil {
		t.Fatal(err, err2)
	}
	if a.SerialNumber.Cmp(b.SerialNumber) == 0 || a.CheckSignatureFrom(b) == nil {
		t.Errorf("numbers %v and %v", a.SerialNumber, b.SerialNumber)
	}
}
