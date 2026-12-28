package keywire_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hpke"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/keywire"
)

type verdict struct{ Case, Body, Want string }

// examples are the values both sides test against. None of them is a real key.
type examples struct {
	HelperID     string    `json:"helper_id"`
	HelperPublic string    `json:"helper_public"`
	HelperSeed   string    `json:"helper_seed_hex"`
	Recipient    string    `json:"recipient_seed_hex"`
	Request      string    `json:"request"`
	Sig          string    `json:"sig"`
	Sealed       string    `json:"sealed_by_go"`
	SealedAgain  string    `json:"sealed_again_by_go"`
	Value        string    `json:"value"`
	Statement    string    `json:"statement"`
	StatementSig string    `json:"statement_sig"`
	Pair         string    `json:"pair"`
	PairSig      string    `json:"pair_sig"`
	Words        []string  `json:"words"`
	Refused      []verdict `json:"refused"`
	RefusedByTS  []verdict `json:"refused_by_ts"`
	RefusedPairs []verdict `json:"refused_pairs"`
	Ranges       [][2]rune `json:"refused_text_ranges_hex"`
}

func readJSON(t *testing.T, name string, into any) {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatal(err)
	}
}

func load(t *testing.T) (v examples) {
	t.Helper()
	readJSON(t, "vectors.json", &v)
	return v
}

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func un64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := keywire.FromBase64(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func said(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, keywire.ErrUpdate):
		return "update"
	case errors.Is(err, keywire.ErrMalformed):
		return "malformed"
	}
	return err.Error()
}

// Every refused request is refused for the reason both sides agreed on and
// gives none of its fields; the one that is fine is still read.
func TestRequestVerdicts(t *testing.T) {
	v := load(t)
	cases := slices.Concat(v.Refused, v.RefusedByTS, []verdict{{"the example", v.Request, "ok"}})
	count := map[string]int{}
	for _, c := range cases {
		count[c.Want]++
		r, err := keywire.ParseRequest([]byte(c.Body))
		if said(err) != c.Want {
			t.Errorf("%s: %s, want %s", c.Case, said(err), c.Want)
		}
		if (err == nil) == reflect.ValueOf(r).IsZero() {
			t.Errorf("%s: %v, and the request %+v", c.Case, err, r)
		}
	}
	if count["malformed"] != 22 || count["update"] != 4 || count["ok"] != 2 {
		t.Errorf("the examples changed: %v", count)
	}
}

// What the examples leave out: the limits, and text at the edge of what is allowed.
func TestRequestLimits(t *testing.T) {
	v := load(t)
	var edges struct {
		Cases []struct{ Case, Old, New, Want string } `json:"cases"`
	}
	readJSON(t, "limits.json", &edges)
	if len(edges.Cases) < 30 {
		t.Fatalf("%d cases", len(edges.Cases))
	}
	for _, c := range edges.Cases {
		if strings.Count(v.Request, c.Old) != 1 {
			t.Errorf("%s: %q is not in the example once", c.Case, c.Old)
			continue
		}
		if _, err := keywire.ParseRequest([]byte(strings.Replace(v.Request, c.Old, c.New, 1))); said(err) != c.Want {
			t.Errorf("%s: %s, want %s", c.Case, said(err), c.Want)
		}
	}
}

// The first and last letter of every refused range, and their neighbours.
func TestRefusedText(t *testing.T) {
	v := load(t)
	r, err := keywire.ParseRequest([]byte(v.Request))
	if err != nil {
		t.Fatal(err)
	}
	refused := func(c rune) bool {
		return slices.ContainsFunc(v.Ranges, func(in [2]rune) bool { return c >= in[0] && c <= in[1] })
	}
	for _, in := range v.Ranges {
		for _, c := range []rune{in[0] - 1, in[0], in[1], in[1] + 1} {
			if c < 0 || c > 0x10ffff || c >= 0xd800 && c <= 0xdfff {
				continue
			}
			r.SaysWhy = "a" + string(c)
			if _, err := keywire.EncodeRequest(r); (err != nil) != refused(c) {
				t.Errorf("U+%04X: %v, want it refused: %t", c, err, refused(c))
			}
		}
	}
	for _, bad := range []string{"\xff", "\xed\xa0\x80"} {
		r.SaysWhy = bad
		if _, err := keywire.EncodeRequest(r); err == nil {
			t.Errorf("%q is no text and passes", bad)
		}
	}
}

func TestRequestComesBackTheSame(t *testing.T) {
	v := load(t)
	r, err := keywire.ParseRequest([]byte(v.Request))
	if err != nil {
		t.Fatal(err)
	}
	if r.Helper != v.HelperID || r.Asked != 1798387200 || r.Admin != keywire.AdminNo || len(r.Key) != 1216 || !strings.HasPrefix(r.SaysTask, "Phát") {
		t.Errorf("%+v", r)
	}
	if body, err := keywire.EncodeRequest(r); err != nil || string(body) != v.Request {
		t.Errorf("%v\n%s\nwant\n%s", err, body, v.Request)
	}
	for name, change := range map[string]func(*keywire.Request){
		"another version": func(r *keywire.Request) { r.V = 2 }, "another kind": func(r *keywire.Request) { r.Kind = "sign-in" },
		"another suite": func(r *keywire.Request) { r.Suite = "x" }, "no field": func(r *keywire.Request) { r.Fields = nil },
		"long words": func(r *keywire.Request) { r.SaysAgent = strings.Repeat("a", 201) }, "too long": func(r *keywire.Request) { r.Deadline = r.Asked + 601 },
	} {
		changed := r
		change(&changed)
		if body, err := keywire.EncodeRequest(changed); err == nil || body != nil {
			t.Errorf("%s is written: %v", name, err)
		}
	}
}

func TestSignatures(t *testing.T) {
	v := load(t)
	key := ed25519.NewKeyFromSeed(unhex(t, v.HelperSeed))
	pub := key.Public().(ed25519.PublicKey)
	if keywire.Base64(pub) != v.HelperPublic || keywire.HelperID(pub) != v.HelperID {
		t.Fatalf("%s, %s", keywire.Base64(pub), keywire.HelperID(pub))
	}
	for name, m := range map[string]struct{ prefix, body, sig string }{
		"request": {keywire.PrefixRequest, v.Request, v.Sig}, "statement": {keywire.PrefixStatement, v.Statement, v.StatementSig}, "pair": {keywire.PrefixPair, v.Pair, v.PairSig},
	} {
		s := keywire.Signed{Body: []byte(m.body), Sig: un64(t, m.sig)}
		if got := keywire.Base64(ed25519.Sign(key, []byte(m.prefix+m.body))); got != m.sig {
			t.Errorf("%s: signed as %s", name, got)
		}
		if err := keywire.Verify(pub, m.prefix, s); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		other := map[string]error{
			"another prefix":     keywire.Verify(pub, "cadenza key other v1\n", s),
			"another body":       keywire.Verify(pub, m.prefix, keywire.Signed{Body: append([]byte(m.body), ' '), Sig: s.Sig}),
			"no signature":       keywire.Verify(pub, m.prefix, keywire.Signed{Body: s.Body}),
			"half a key":         keywire.Verify(pub[:16], m.prefix, s),
			"no key":             keywire.Verify(nil, m.prefix, s),
			"another helper key": keywire.Verify(ed25519.NewKeyFromSeed(make([]byte, 32)).Public().(ed25519.PublicKey), m.prefix, s),
		}
		for what, err := range other {
			if !errors.Is(err, keywire.ErrSignature) {
				t.Errorf("%s with %s: %v", name, what, err)
			}
		}
	}
}

func TestStatements(t *testing.T) {
	v := load(t)
	s, err := keywire.ParseStatement([]byte(v.Statement))
	if err != nil || s != (keywire.Statement{Op: keywire.OpCheck, ID: s.ID, Helper: v.HelperID, At: 1798387260, Uses: 3, Status: 200}) {
		t.Fatalf("%v, %+v", err, s)
	}
	if got := string(keywire.EncodeStatement(s)); got != v.Statement {
		t.Errorf("%s", got)
	}
	for _, reason := range []string{keywire.EndExit, keywire.EndDeadline, keywire.EndStop, keywire.EndClock, keywire.EndAdmin, keywire.EndEcho, keywire.EndLost} {
		end := keywire.Statement{Op: keywire.OpEnd, ID: s.ID, Helper: s.Helper, At: s.At, Reason: reason}
		if got, err := keywire.ParseStatement(keywire.EncodeStatement(end)); err != nil || got != end {
			t.Errorf("%s: %+v, %v", reason, got, err)
		}
	}
	for _, c := range []struct{ name, old, new, want string }{
		{"another version", `"v":1`, `"v":2`, "update"},
		{"version as text", `"v":1`, `"v":"1"`, "update"},
		{"another op", `"check"`, `"pair"`, "update"},
		{"a space", `,"id"`, `, "id"`, "malformed"},
		{"a key twice", `"v":1`, `"v":1,"v":1`, "malformed"},
		{"a key too many", `"reason":""`, `"reason":"","x":1`, "malformed"},
		{"a check with a reason", `"reason":""`, `"reason":"stop"`, "malformed"},
		{"an end without one", `"check"`, `"end"`, "malformed"},
		{"fewer than no uses", `"uses":3`, `"uses":-3`, "malformed"},
		{"a status that is none", `"status":200`, `"status":1000`, "malformed"},
		{"a number as text", `"uses":3`, `"uses":"3"`, "malformed"},
		{"a letter in the helper", `"helper":"65b6`, `"helper":"é5b6`, "malformed"},
	} {
		if strings.Count(v.Statement, c.old) != 1 {
			t.Fatalf("%s: %q", c.name, c.old)
		}
		if got, err := keywire.ParseStatement([]byte(strings.Replace(v.Statement, c.old, c.new, 1))); said(err) != c.want || got != (keywire.Statement{}) {
			t.Errorf("%s: %s, want %s", c.name, said(err), c.want)
		}
	}
	for _, body := range []string{"", "null", "[1]", `"check"`, v.Statement + "\n", v.Statement + v.Statement} {
		if _, err := keywire.ParseStatement([]byte(body)); said(err) != "malformed" {
			t.Errorf("%.20q: %s", body, said(err))
		}
	}
}

func TestPairs(t *testing.T) {
	v := load(t)
	if len(v.RefusedPairs) != 9 {
		t.Fatalf("%d refused pairs", len(v.RefusedPairs))
	}
	for _, c := range v.RefusedPairs {
		if p, err := keywire.ParsePair([]byte(c.Body)); said(err) != c.Want || p.Helper != "" || p.Public != nil {
			t.Errorf("%s: %s, want %s; %+v", c.Case, said(err), c.Want, p)
		}
	}
	p, err := keywire.ParsePair([]byte(v.Pair))
	if err != nil {
		t.Fatal(err)
	}
	if p.User != "dana" || p.OS != "linux" || p.Helper != v.HelperID || p.Server != "https://cadenza.example" || p.At != 1798387000 {
		t.Errorf("%+v", p)
	}
	if got := string(keywire.EncodePair(p)); got != v.Pair {
		t.Errorf("%s", got)
	}
	if got := keywire.Words(p); !slices.Equal(got[:], v.Words) {
		t.Errorf("%v, want %v", got, v.Words)
	}
	p.User = "dan"
	if got := keywire.Words(p); slices.Equal(got[:], v.Words) {
		t.Error("another user has the same words")
	}
}

func TestEverySealedExampleOpensForItsRequestOnly(t *testing.T) {
	v := load(t)
	body := []byte(v.Request)
	key, err := hpke.MLKEM768X25519().NewPrivateKey(unhex(t, v.Recipient))
	if err != nil {
		t.Fatal(err)
	}
	other := []byte(strings.Replace(v.Request, "kr_abc", "kr_abd", 1))
	for name, sealed := range map[string]string{"the example": v.Sealed, "the same sealed again": v.SealedAgain} {
		if got, err := keywire.Open(key, body, un64(t, sealed)); err != nil || len(got) != 1 || string(got[0]) != v.Value {
			t.Errorf("%s: %q, %v", name, got, err)
		}
		if got, err := keywire.Open(key, other, un64(t, sealed)); err == nil || got != nil {
			t.Errorf("%s opens for another request: %q", name, got)
		}
	}
	if v.Sealed == v.SealedAgain {
		t.Error("sealed twice into the same bytes")
	}
}

func TestSealedAnswer(t *testing.T) {
	v := load(t)
	body := []byte(v.Request)
	key, err := hpke.MLKEM768X25519().NewPrivateKey(unhex(t, v.Recipient))
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"a", v.Value, strings.Repeat("k", 512), "clé"} {
		sealed, err := keywire.Seal(body, [][]byte{[]byte(value)})
		if err != nil || len(sealed) != 2160 {
			t.Fatalf("%d bytes, %v", len(sealed), err)
		}
		if got, err := keywire.Open(key, body, sealed); err != nil || len(got) != 1 || string(got[0]) != value {
			t.Errorf("%q, %v", got, err)
		}
		sealed[2159] ^= 1
		if got, err := keywire.Open(key, body, sealed); err == nil || got != nil {
			t.Errorf("a changed answer opens: %q", got)
		}
	}
}

func TestSealTakesOneValueForAGoodRequest(t *testing.T) {
	v := load(t)
	body := []byte(v.Request)
	for name, values := range map[string][][]byte{
		"none": nil, "empty": {{}}, "two": {[]byte("a"), []byte("b")}, "long": {bytes.Repeat([]byte("k"), 513)}, "a line break": {[]byte("a\nb")},
	} {
		if sealed, err := keywire.Seal(body, values); !errors.Is(err, keywire.ErrMalformed) || sealed != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := keywire.Seal([]byte(v.Refused[0].Body), [][]byte{[]byte("a")}); err == nil {
		t.Error("sealed for a request that is refused")
	}
}

// What was sealed by something else than the app: it opens, and is refused.
func TestOpenChecksWhatWasSealed(t *testing.T) {
	v := load(t)
	body := []byte(v.Request)
	key, err := hpke.MLKEM768X25519().NewPrivateKey(unhex(t, v.Recipient))
	if err != nil {
		t.Fatal(err)
	}
	full := func(size int, start ...byte) []byte { return append(start, make([]byte, size-len(start))...) }
	for name, plain := range map[string][]byte{
		"no value": full(1024), "longer than it may be": full(1024, 2, 1, 'a'), "longer than the message": full(1024, 255, 255, 'a'),
		"a line break": full(1024, 0, 2, 'a', '\n'), "more behind it": full(1024, 0, 1, 'a', 'b'), "short": full(1023, 0, 1, 'a'), "nothing": nil,
	} {
		sealed, err := hpke.Seal(key.PublicKey(), hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), keywire.AnswerInfo(body), plain)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := keywire.Open(key, body, sealed); !errors.Is(err, keywire.ErrMalformed) || got != nil {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

func TestBase64HasOneSpelling(t *testing.T) {
	if b, err := keywire.FromBase64("_-8"); err != nil || !bytes.Equal(b, []byte{0xff, 0xef}) || keywire.Base64(b) != "_-8" {
		t.Errorf("%x, %v", b, err)
	}
	for _, s := range []string{"_-9", "_-8=", "/+8", "_-\n8", "_-8\n", "_"} {
		if b, err := keywire.FromBase64(s); !errors.Is(err, keywire.ErrMalformed) || b != nil {
			t.Errorf("%q passes: %x, %v", s, b, err)
		}
	}
}

func TestTheOneProfile(t *testing.T) {
	want := keywire.Profile{Name: "npm", Label: "npm token", Address: "https://registry.npmjs.org:443", Methods: []string{"GET", "HEAD"},
		PassEnv: []string{"NPM_TOKEN", "npm_config_//registry.npmjs.org/:_authToken"},
		SetEnv: map[string]string{"npm_config_ignore_scripts": "true", "npm_config_maxsockets": "4", "npm_config_https_proxy": keywire.EnvAdapter,
			"npm_config_noproxy": "none.invalid"}}
	got := keywire.Profiles()
	if !reflect.DeepEqual(got, []keywire.Profile{want}) {
		t.Fatalf("%+v", got)
	}
	r, err := keywire.ParseRequest([]byte(load(t).Request))
	if err != nil || !slices.Equal(r.Fields, got[0].Fields()) || r.Address != got[0].Address || !slices.Equal(r.Methods, got[0].Methods) {
		t.Errorf("the example asks for something else: %+v, %v", r.Fields, err)
	}
	got[0].Methods[0], got[0].SetEnv["x"] = "POST", "y"
	if !reflect.DeepEqual(keywire.Profiles(), []keywire.Profile{want}) {
		t.Error("a caller can change the profile for everybody")
	}
}

func TestSocketPaths(t *testing.T) {
	for system, want := range map[string]string{
		"linux": "/run/cadenza-keyhelper/control.sock", "darwin": "/var/db/cadenza-keyhelper-run/control.sock", "windows": "",
	} {
		if got := keywire.SocketPath(system); got != want {
			t.Errorf("%s: %q, want %q", system, got, want)
		}
	}
}

// The apps' copy of the limits is the same file.
func TestBothSidesReadTheSameLimits(t *testing.T) {
	ours, err := os.ReadFile("testdata/limits.json")
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := os.ReadFile("../../../client/packages/key-card/src/testdata/limits.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ours, theirs) {
		t.Error("client/packages/key-card/src/testdata/limits.json differs from testdata/limits.json")
	}
}
