// The card and keeper must see the same plan before they handle an answer.

package keywire

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hpke"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestPlanRequiredEvenForOneToken(t *testing.T) {
	v := readExamples(t)
	const plan = `,"site":"","fields":[{"name":"TOKEN","kind":"token","label":"TOKEN"}],"submit":""`
	old := strings.Replace(v.Request, plan, "", 1)
	if _, err := ParseRequest([]byte(old)); err == nil {
		t.Error("accepted the old single-value body")
	}
	body := strings.Replace(old, `,"duration":`, plan+`,"duration":`, 1)
	if _, err := ParseRequest([]byte(body)); err != nil {
		t.Error("refused the signed token plan")
	}
}

type examples struct {
	Request string
	Pair    string

	Valid   []string
	Changed map[string]string
	Bad     map[string]string `json:"bad_answers"`
	Fill    struct {
		Seed                     string `json:"recipient_seed_hex"`
		Body, Sig, Start, Report string
		Submitted                string
		StartSig                 string `json:"start_sig"`
		ReportSig                string `json:"report_sig"`
		SubmittedSig             string `json:"submitted_sig"`
		Go                       string `json:"sealed_by_go"`
		Card                     string `json:"sealed_by_card"`
		Values                   []string
	}
	OTP struct {
		Seed      string `json:"recipient_seed_hex"`
		Body, Sig string
		Values    []string
	}
	Passkey struct{ Body, Sig string }
	Text    struct {
		Blank, Hidden, Shown []string
		Command              []string `json:"only_in_a_command"`
	} `json:"agent_text"`
}

func readExamples(t *testing.T) examples {
	t.Helper()
	data, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v examples
	if err = json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestExactFillPlan(t *testing.T) {
	v := readExamples(t)
	f := v.Fill
	pair, err := ParsePair([]byte(v.Pair))
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ prefix, body, sig string }{{PrefixRequest, f.Body, f.Sig}, {PrefixRequest, v.OTP.Body, v.OTP.Sig}, {PrefixStatement, f.Start, f.StartSig}, {PrefixStatement, f.Report, f.ReportSig}, {PrefixStatement, f.Submitted, f.SubmittedSig}, {PrefixRequest, v.Passkey.Body, v.Passkey.Sig}} {
		sig, err := FromBase64(m.sig)
		if err != nil || Verify(pair.Public, m.prefix, Signed{[]byte(m.body), sig}) != nil {
			t.Fatal("signature")
		}
	}
	for _, body := range append(v.Valid, f.Body, v.OTP.Body, v.Passkey.Body) {
		r, err := ParseRequest([]byte(body))
		if err != nil {
			t.Fatal("valid plan rejected", err)
		}
		got, err := EncodeRequest(r)
		if err != nil || string(got) != body {
			t.Fatal("plan changed")
		}
	}
	sig, _ := FromBase64(f.Sig)
	for name, body := range v.Changed {
		if _, err := ParseRequest([]byte(body)); err != nil || Verify(pair.Public, PrefixRequest, Signed{[]byte(body), sig}) == nil {
			t.Error(name, "must be valid but unsigned")
		}
	}
	for _, body := range []string{f.Start, f.Report} {
		if s, err := ParseStatement([]byte(body)); err != nil || s.Method != Fill {
			t.Fatal("fill statement", err)
		}
	}
}

func TestFillRequestRefusesASwappedIdentityOrRecipient(t *testing.T) {
	v := readExamples(t)
	pair, err := ParsePair([]byte(v.Pair))
	if err != nil {
		t.Fatal(err)
	}
	sig, err := FromBase64(v.Fill.Sig)
	if err != nil {
		t.Fatal(err)
	}
	signed := Signed{Body: []byte(v.Fill.Body), Sig: sig}
	other := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{42}, ed25519.SeedSize)).Public().(ed25519.PublicKey)
	if Verify(other, PrefixRequest, signed) == nil {
		t.Fatal("accepted another identity")
	}
	r, err := ParseRequest(signed.Body)
	if err != nil {
		t.Fatal(err)
	}
	r.Key[0] ^= 1
	signed.Body, err = EncodeRequest(r)
	if err != nil {
		t.Fatal(err)
	}
	if Verify(pair.Public, PrefixRequest, signed) == nil {
		t.Fatal("accepted another recipient")
	}
}

func recipient(t *testing.T, encoded string) hpke.PrivateKey {
	t.Helper()
	seed, _ := hex.DecodeString(encoded)
	k, err := hpke.MLKEM768X25519().NewPrivateKey(seed)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestFillAnswersFromBothSenders(t *testing.T) {
	v := readExamples(t)
	k := recipient(t, v.Fill.Seed)
	f := v.Fill
	body := []byte(f.Body)
	dst := [][]byte{make([]byte, MaxValue), make([]byte, MaxValue)}
	for _, encoded := range []string{f.Go, f.Card} {
		sealed, _ := FromBase64(encoded)
		got, _, err := Open(dst, k, body, sealed, QuarterHour)
		if err != nil || len(got) != 2 || string(got[0]) != f.Values[0] || string(got[1]) != f.Values[1] {
			t.Fatal("wrong fill values")
		}
		for name, changed := range v.Changed {
			if _, _, err = Open(dst, k, []byte(changed), sealed, QuarterHour); err == nil {
				t.Error(name, "opened")
			}
		}
	}
}

func TestFillAnswersOpenTogetherOrNotAtAll(t *testing.T) {
	v := readExamples(t)
	k := recipient(t, v.Fill.Seed)
	f := v.Fill
	body := []byte(f.Body)
	dst := [][]byte{make([]byte, MaxValue), make([]byte, MaxValue)}
	for name, encoded := range v.Bad {
		sealed, err := FromBase64(encoded)
		if err != nil || len(sealed) != SealedSize {
			t.Fatal(name, "bad example")
		}
		if _, _, err = Open(dst, k, body, sealed, QuarterHour); err == nil {
			t.Error(name, "accepted")
		}
	}
	sealed, _ := FromBase64(f.Card)
	if _, _, err := Open([][]byte{dst[0], dst[1][:1]}, k, body, sealed, QuarterHour); err == nil {
		t.Error("short destination")
	}
	if len(bytes.Trim(dst[0], "\x00"))+len(bytes.Trim(dst[1], "\x00")) != 0 {
		t.Error("partial answer copied")
	}
	if _, err := Seal(body, [][]byte{[]byte("test")}, Once, 0); err == nil {
		t.Error("missing field")
	}
}

func TestFullAnswerAndCode(t *testing.T) {
	v := readExamples(t)
	k := recipient(t, v.OTP.Seed)
	body := []byte(v.OTP.Body)
	code := []byte(v.OTP.Values[0])
	sealed, err := Seal(body, [][]byte{code}, Once, 0)
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := Open([][]byte{make([]byte, len(code))}, k, body, sealed, Once)
	if err != nil || !bytes.Equal(got[0], code) {
		t.Fatal("leading zero lost")
	}
	r, _ := ParseRequest(body)
	r.Fields = nil
	var values, dst [][]byte
	for i := range MaxFields {
		r.Fields = append(r.Fields, Field{Name: string(rune('a' + i)), Kind: Other, Label: "Secret"})
		values = append(values, bytes.Repeat([]byte{'x'}, MaxValue))
		dst = append(dst, make([]byte, MaxValue))
	}
	body, err = EncodeRequest(r)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err = Seal(body, values, Once, 0)
	if err != nil || len(sealed) != 33929 {
		t.Fatal("maximum answer")
	}
	got, _, err = Open(dst, k, body, sealed, Once)
	if err != nil || !bytes.Equal(got[MaxFields-1], values[MaxFields-1]) {
		t.Fatal("last value")
	}
}

func TestFillStatementsExcludeCommandsAndPageText(t *testing.T) {
	f := readExamples(t).Fill
	start, _ := ParseStatement([]byte(f.Start))
	report, _ := ParseStatement([]byte(f.Report))
	accepts := func(s Statement, want bool) {
		t.Helper()
		_, err := ParseStatement(EncodeStatement(s))
		if (err == nil) != want {
			t.Errorf("%s: want %t", s.Op, want)
		}
	}
	start.Kind = Run
	accepts(start, true)
	start.Argv = []string{"tool"}
	start.Program = "/tool"
	start.Folder = "/"
	accepts(start, false)
	report.Page += "/secret"
	accepts(report, false)
	report.Page = ""
	report.Reason = "page text"
	accepts(report, false)
	report.Reason = FieldAmbiguous
	accepts(report, true)
	report.Result = Worked
	accepts(report, false)
	report.Reason = ""
	accepts(report, true)
	report.Result = Failed
	report.Status = 1
	accepts(report, true)
	report.Status = 2
	accepts(report, false)
}

// Only a page that was filled can have had its button pressed.
func TestSubmittedIsSignedAfterAFillOnly(t *testing.T) {
	f := readExamples(t).Fill
	filled, err := ParseStatement([]byte(f.Submitted))
	if err != nil || !filled.Submitted || filled.Result != Worked {
		t.Fatal("submitted example", err)
	}
	refused := func(what string, s Statement) {
		t.Helper()
		if _, err := ParseStatement(EncodeStatement(s)); err == nil {
			t.Error(what)
		}
	}
	start, _ := ParseStatement([]byte(f.Start))
	start.Submitted = true
	refused("a start was submitted", start)
	program := Statement{Op: OpReport, ID: filled.ID, Helper: filled.Helper, At: 1, Attempt: 1, Result: Worked, Submitted: true}
	refused("a program was submitted", program)
	partly := filled
	partly.Result, partly.Status = Failed, 1
	refused("a page filled in part was submitted", partly)
	if _, err := ParseStatement([]byte(strings.Replace(f.Submitted, `,"submitted":true`, "", 1))); err == nil {
		t.Error("read a report of the older form")
	}
}

// A passkey signs only on its own site: there is nothing to give, so nothing
// can be sealed for it.
// The card refuses a key of fewer than four letters; so does the helper.
func TestAKeyHasFourLetters(t *testing.T) {
	for text, good := range map[string]bool{"abc": false, "éé": false, "ééé": false, "éééé": true, "abcd": true} {
		if goodValue(Field{Kind: Token}, []byte(text)) != good || !goodValue(Field{Kind: Username}, []byte(text)) {
			t.Errorf("%q", text)
		}
	}
}

func TestNothingIsSealedForAPasskey(t *testing.T) {
	v := readExamples(t)
	r, err := ParseRequest([]byte(v.Passkey.Body))
	if err != nil || !r.IsPasskey() {
		t.Fatal("passkey example", err)
	}
	if _, err := Seal([]byte(v.Passkey.Body), [][]byte{[]byte("something")}, Once, 0); err == nil {
		t.Error("sealed an answer for a passkey")
	}
}

// One rule for every text an agent writes: something in it shows, and nothing
// hides. The apps read the same list.
func TestEveryTextOfAnAgentHasTheSameRule(t *testing.T) {
	v := readExamples(t)
	base, err := ParseRequest([]byte(v.Request))
	if err != nil {
		t.Fatal(err)
	}
	places := map[string]func(*Request, string){
		"agent":    func(r *Request, s string) { r.Agent = s },
		"reason":   func(r *Request, s string) { r.Why = s },
		"label":    func(r *Request, s string) { r.Fields = []Field{{Name: "TOKEN", Kind: Token, Label: s}} },
		"argument": func(r *Request, s string) { r.Argv = []string{"tool", s} },
	}
	check := func(list []string, want func(place string) bool) {
		t.Helper()
		for _, s := range list {
			for place, put := range places {
				r := base
				put(&r, s)
				if _, err := EncodeRequest(r); (err == nil) != want(place) {
					t.Errorf("%s %+q: %v", place, s, err)
				}
			}
		}
	}
	text := v.Text
	if len(text.Blank) == 0 || len(text.Hidden) == 0 || len(text.Shown) == 0 || len(text.Command) == 0 {
		t.Fatal("no examples")
	}
	for _, blank := range text.Blank {
		if shows(blank) || !shows(blank+"a") {
			t.Errorf("%q: %t, with a letter %t", blank, shows(blank), shows(blank+"a"))
		}
	}
	check(append(text.Blank, text.Hidden...), func(string) bool { return false })
	check(text.Shown, func(string) bool { return true })
	check(text.Command, func(place string) bool { return place == "argument" })
}

// What may stay on the computer is signed: it can't be left out or changed on
// the way, and is said only where something is given.
func TestWhatMayStayOnTheComputerIsSigned(t *testing.T) {
	v := readExamples(t)
	for _, c := range []struct {
		body        string
		swap, keeps bool
		fits        bool
	}{
		{v.Request, true, false, true}, {v.Request, false, true, false},
		{v.Fill.Body, true, true, true}, {v.OTP.Body, true, true, true},
		{v.Passkey.Body, true, false, false}, {v.Passkey.Body, false, true, false},
	} {
		r, err := ParseRequest([]byte(c.body))
		if err != nil || r.Swap || r.Keeps {
			t.Fatal("example", err)
		}
		r.Swap, r.Keeps = c.swap, c.keeps
		body, err := EncodeRequest(r)
		if (err == nil) != c.fits {
			t.Errorf("%s swap %t, keeps %t: %v", r.ID, c.swap, c.keeps, err)
		}
		if !c.fits {
			continue
		}
		if got, err := ParseRequest(body); err != nil || got.Swap != c.swap || got.Keeps != c.keeps {
			t.Errorf("%s: read as %t, %t, %v", r.ID, got.Swap, got.Keeps, err)
		}
	}
}
