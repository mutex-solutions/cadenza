package keytest

import (
	"crypto/ed25519"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

//go:embed testdata/transcripts.json
var transcripts []byte

// Values are what the words after $ in a transcript stand for, by their name
// without it.
type Values map[string]any

// Talk is what goes over the control socket, from a known start.
type Talk struct {
	Name  string `json:"name"`
	Given string `json:"given"`
	Steps []struct {
		On   string         `json:"on"` // which of the connections
		Send map[string]any `json:"send"`
		Get  map[string]any `json:"get"`
	} `json:"steps"`
}

// Story is a run of calls to the server, from a known start.
type Story struct {
	Name  string `json:"name"`
	Given string `json:"given"`
	// Allowed: the helper is paired and allowed before the first step.
	Allowed bool `json:"allowed"`
	// Statements are what the helper signs in it, by the name of the value.
	Statements map[string]struct {
		Op     string `json:"op"`
		Uses   int    `json:"uses"`
		Status int    `json:"status"`
		Reason string `json:"reason"`
	} `json:"statements"`
	Steps []Call `json:"steps"`
}

// Who makes a call.
const (
	WhoSession = "session" // an agent's session on the helper's computer
	WhoOwner   = "owner"
	WhoHelper  = "helper" // by its signature
)

// Who else a call comes from.
const (
	FromOther  = "other"  // another device or helper, meanwhile
	FromNobody = "nobody" // no client sends this; it shows what the server refuses
)

// Call is one call and its answer. Kind and Reason are those of a refusal;
// then Get is empty.
type Call struct {
	Route string `json:"route"`
	Who   string `json:"who"`
	// From is empty for a call the client under test makes itself.
	From   string         `json:"from"`
	Method string         `json:"method"`
	Path   string         `json:"path"`
	Send   map[string]any `json:"send"`
	Status int            `json:"status"`
	Kind   string         `json:"kind"`
	Reason string         `json:"reason"`
	Get    map[string]any `json:"get"`
}

func read() (out struct {
	About   string  `json:"about"`
	Talks   []Talk  `json:"talks"`
	Stories []Story `json:"stories"`
}) {
	if err := json.Unmarshal(transcripts, &out); err != nil {
		panic(err) // the file is part of this package
	}
	return out
}

// Talks are every talk over the control socket.
func Talks() []Talk { return read().Talks }

// Stories are every run of calls to the server.
func Stories() []Story { return read().Stories }

// TalkNamed is one of Talks. It panics when there is none.
func TalkNamed(name string) Talk {
	return named(Talks(), name, func(t Talk) string { return t.Name })
}

// StoryNamed is one of Stories. It panics when there is none.
func StoryNamed(name string) Story {
	return named(Stories(), name, func(s Story) string { return s.Name })
}

func named[T any](all []T, name string, of func(T) string) T {
	i := slices.IndexFunc(all, func(x T) bool { return of(x) == name })
	if i < 0 {
		panic("keytest: nothing is called " + name)
	}
	return all[i]
}

// Client is the story as one client goes through it, for the tests of that
// client: without what comes from others and from nobody.
func (s Story) Client() Story {
	s.Steps = slices.DeleteFunc(slices.Clone(s.Steps), func(c Call) bool { return c.From != "" })
	return s
}

// Replay plays the program's side of the talk against a helper that begins as
// Given says. do sends one message on the connection of that name. A value
// that v lacks is the one the helper gives first; it is kept in v.
func (t Talk) Replay(v Values, do func(on string, m keywire.Control) keywire.Reply) error {
	for i, s := range t.Steps {
		var m keywire.Control
		send, err := v.fill(s.Send)
		if err == nil {
			err = into(send, &m)
		}
		if err != nil {
			return fmt.Errorf("%s, step %d: %w", t.Name, i+1, err)
		}
		if err := v.matchLine(s.Get, do(s.On, m)); err != nil {
			return fmt.Errorf("%s, step %d (%s): %w", t.Name, i+1, m.Op, err)
		}
	}
	return nil
}

// Replay plays the callers' side of the story against a server that begins as
// Given says. call makes the call, with its values in Path and Send, and gives
// back the status and the body of the answer.
func (s Story) Replay(v Values, call func(c Call) (status int, body []byte)) error {
	for i, c := range s.Steps {
		if err := v.plays(c, call); err != nil {
			return fmt.Errorf("%s, step %d (%s): %w", s.Name, i+1, c.Route, err)
		}
	}
	return nil
}

func (v Values) plays(c Call, call func(c Call) (status int, body []byte)) (err error) {
	if c.Path, err = v.path(c.Path); err != nil {
		return err
	}
	if c.Send, err = Fill(v, c.Send); err != nil {
		return err
	}
	status, body := call(c)
	return v.answers(c, status, body)
}

func (v Values) answers(c Call, status int, body []byte) error {
	if status != c.Status {
		return fmt.Errorf("status %d, want %d: %s", status, c.Status, body)
	}
	if c.Kind == "" {
		var got any
		if err := json.Unmarshal(body, &got); err != nil {
			return err
		}
		return v.match(c.Get, got)
	}
	var got refusal
	if err := json.Unmarshal(body, &got); err != nil {
		return err
	}
	if got.Error.Message == "" {
		return fmt.Errorf("refused without a word for a person: %s", body)
	}
	if got.Error.Kind != c.Kind || got.Error.Reason != c.Reason {
		return fmt.Errorf("refused with %q, %q, want %q, %q", got.Error.Kind, got.Error.Reason, c.Kind, c.Reason)
	}
	return nil
}

// refusal is the body of a refused call, as every call of the server has it.
type refusal struct {
	Error struct {
		Kind    string `json:"kind"`
		Message string `json:"message"`
		Reason  string `json:"reason,omitempty"`
	} `json:"error"`
}

// Fill gives the fields of a step with their values.
func Fill(v Values, fields map[string]any) (map[string]any, error) {
	if fields == nil {
		return nil, nil // a call without a body
	}
	out, err := v.fill(fields)
	if err != nil {
		return nil, err
	}
	return out.(map[string]any), nil
}

// fill puts the values in the place of their names. A name without a value is
// an error, so the other side never gets the name itself.
func (v Values) fill(x any) (_ any, err error) {
	switch x := x.(type) {
	case map[string]any:
		out := maps.Clone(x)
		for k := range out {
			if out[k], err = v.fill(out[k]); err != nil {
				return nil, err
			}
		}
		return out, nil
	case []any:
		out := slices.Clone(x)
		for i := range out {
			if out[i], err = v.fill(out[i]); err != nil {
				return nil, err
			}
		}
		return out, nil
	case string:
		if name, ok := strings.CutPrefix(x, "$"); ok {
			value, known := v[name]
			if !known {
				return nil, fmt.Errorf("no value for %s", x)
			}
			return value, nil
		}
	}
	return x, nil
}

func (v Values) path(p string) (string, error) {
	parts := strings.Split(p, "/")
	for i := range parts {
		part, err := v.fill(parts[i])
		if err != nil {
			return "", err
		}
		parts[i] = fmt.Sprint(part)
	}
	return strings.Join(parts, "/"), nil
}

// matchLine is match for a line of the control socket. There a field may stand
// without a value where the transcript leaves it out: both sides write some so.
func (v Values) matchLine(want map[string]any, line any) error {
	got := plainJSON(line).(map[string]any)
	maps.DeleteFunc(got, func(k string, x any) bool {
		_, wanted := want[k]
		return !wanted && (x == "" || x == false || x == 0.0)
	})
	return v.match(want, got)
}

// match compares what came with what the transcript has. A name without a value
// takes the one that is there.
func (v Values) match(want, got any) error {
	switch want := want.(type) {
	case string:
		if name, ok := strings.CutPrefix(want, "$"); ok {
			return v.matchNamed(name, got)
		}
	case map[string]any:
		return v.matchFields(want, got)
	case []any:
		list, ok := got.([]any)
		if !ok || len(list) != len(want) {
			return fmt.Errorf("got %v, want %d of them", got, len(want))
		}
		for i := range want {
			if err := v.match(want[i], list[i]); err != nil {
				return err
			}
		}
		return nil
	}
	if want != got {
		return fmt.Errorf("got %v, want %v", got, want)
	}
	return nil
}

func (v Values) matchNamed(name string, got any) error {
	if got == nil || got == "" {
		return fmt.Errorf("no %s", name)
	}
	known, ok := v[name]
	if !ok {
		if err := shaped(name, got); err != nil {
			return err
		}
		v[name] = got
		return nil
	}
	if plainJSON(known) != got {
		return fmt.Errorf("%s is %v, want %v", name, got, known)
	}
	return nil
}

// sealedSize is how many bytes every sealed answer has.
const sealedSize = 2160

// shapes are what is known of a value before it was seen, by the first word of
// its name.
var shapes = map[string]func(string) bool{
	"server":  keywire.CanonicalHTTPS,
	"account": func(s string) bool { return kernel.HasPrefix(s, "o") },
	"machine": func(s string) bool { return kernel.HasPrefix(s, "m") },
	"id":      func(s string) bool { return kernel.HasPrefix(s, "kr") },
	"helper": func(s string) bool {
		b, err := hex.DecodeString(s)
		return err == nil && len(b) == 8 && s == strings.ToLower(s)
	},
	"request": func(s string) bool { _, err := keywire.ParseRequest([]byte(s)); return err == nil },
	"pair":    func(s string) bool { _, err := keywire.ParsePair([]byte(s)); return err == nil },
	"sealed":  func(s string) bool { return holds(s, sealedSize) },
	"sig":     func(s string) bool { return holds(s, ed25519.SignatureSize) },
	"pass":    func(s string) bool { rest, ok := strings.CutPrefix(s, "cdzpass_"); return ok && holds(rest, 32) },
	"issuer": func(s string) bool {
		block, _ := pem.Decode([]byte(s))
		return block != nil && block.Type == "CERTIFICATE" && string(pem.EncodeToMemory(block)) == s
	},
}

func holds(s string, size int) bool {
	b, err := keywire.FromBase64(s)
	return err == nil && len(b) == size
}

// shaped checks a value nobody has yet against its name. Without it a list or
// half a value would be learned, and be the right one from then on.
func shaped(name string, got any) error {
	if name == "deadline" {
		if n, ok := got.(float64); !ok || n <= 0 || n != math.Trunc(n) {
			return fmt.Errorf("%s is %v, want a time in whole seconds", name, got)
		}
		return nil
	}
	kind, _, _ := strings.Cut(strings.TrimPrefix(name, "other_"), "_")
	if strings.HasSuffix(name, "_sig") {
		kind = "sig"
	}
	s, ok := got.(string)
	if is := shapes[kind]; !ok || is != nil && !is(s) {
		return fmt.Errorf("%s is %v, which is none", name, got)
	}
	return nil
}

func (v Values) matchFields(want map[string]any, got any) error {
	fields, ok := got.(map[string]any)
	if !ok {
		return fmt.Errorf("got %v, want fields", got)
	}
	for _, k := range slices.Sorted(maps.Keys(want)) {
		value, ok := fields[k]
		if !ok {
			return fmt.Errorf("no field %s", k)
		}
		if err := v.match(want[k], value); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(fields)) {
		if _, ok := want[k]; !ok {
			return fmt.Errorf("a field too many: %s is %v", k, fields[k])
		}
	}
	return nil
}

// plainJSON is x as it is after a way through JSON.
func plainJSON(x any) any {
	var out any
	if err := into(x, &out); err != nil {
		panic(err)
	}
	return out
}

// into carries from through JSON into the value at to, which must know every
// field.
func into(from, to any) error {
	raw, err := json.Marshal(from)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	return dec.Decode(to)
}
