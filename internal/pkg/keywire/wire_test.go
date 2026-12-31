package keywire

import (
	"bytes"
	"crypto/hpke"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestSignedExamples(t *testing.T) {
	data, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	v := map[string]any{}
	if err = json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	textOf := func(n string) string { return v[n].(string) }
	pair, err := ParsePair([]byte(textOf("pair")))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ prefix, name, sig string }{{PrefixPair, "pair", "pair_sig"}, {PrefixRequest, "request", "sig"}, {PrefixStatement, "statement", "statement_sig"}} {
		sig, e := FromBase64(textOf(c.sig))
		if e != nil || Verify(pair.Public, c.prefix, Signed{[]byte(textOf(c.name)), sig}) != nil {
			t.Fatal(c.name)
		}
	}
	b := []byte(textOf("request"))
	r, e := ParseRequest(b)
	if e != nil || r.Argv[1] != "" || r.Argv[2] != "a\tb\n  \"雪\"\\" {
		t.Fatal("arguments")
	}
	if st, e := ParseStatement([]byte(textOf("statement"))); e != nil || st.Attempt != 1 {
		t.Fatal("start")
	}
	checkSealed(t, b, r, textOf)
	for _, x := range v["invalid"].([]any) {
		if _, err := ParseRequest([]byte(x.(string))); err == nil {
			t.Fatal("accepted invalid example")
		}
	}
}

func checkSealed(t *testing.T, b []byte, r Request, textOf func(string) string) {
	t.Helper()
	raw, _ := hex.DecodeString(textOf("recipient_seed_hex"))
	k, e := hpke.MLKEM768X25519().NewPrivateKey(raw)
	if e != nil {
		t.Fatal(e)
	}
	sealed, _ := FromBase64(textOf("sealed_by_go"))
	dst := [][]byte{make([]byte, MaxValue)}
	defer clear(dst[0])
	// The original example answers a quarter-hour request with an hour.
	if _, _, e = Open(dst, k, b, sealed, Hour); e == nil {
		t.Fatal("longer than requested")
	}
	sealed, e = Seal(b, [][]byte{[]byte(textOf("value"))}, QuarterHour, r.Asked+10)
	if e != nil {
		t.Fatal(e)
	}
	values, at, e := Open(dst, k, b, sealed, QuarterHour)
	if e != nil || at != r.Asked+10 || !bytes.Equal(values[0], []byte(textOf("value"))) {
		t.Fatal("open")
	}
	if _, _, e = Open(dst, k, b, sealed, Day); e == nil {
		t.Fatal("changed duration to a day")
	}
	if _, _, e = Open(dst, k, b, sealed, Once); e == nil {
		t.Fatal("changed duration")
	}
	r.Duration = Once
	once, _ := EncodeRequest(r)
	if _, e = Seal(once, [][]byte{[]byte("test")}, Hour, 0); e == nil {
		t.Fatal("timed use")
	}
	if _, _, e = Open(dst, k, once, sealed, Hour); e == nil {
		t.Fatal("timed answer for once")
	}
	r.Duration = Hour
	changed, _ := EncodeRequest(r)
	if _, _, e = Open(dst, k, changed, sealed, QuarterHour); e == nil {
		t.Fatal("changed request")
	}
	checkSizes(t, k, b, dst)
}

func checkSizes(t *testing.T, k hpke.PrivateKey, b []byte, dst [][]byte) {
	t.Helper()
	for _, value := range []string{"abc", "test\x7f", "test\u0085", "test\x00", "test\xff", strings.Repeat("x", 4097)} {
		if _, e := Seal(b, [][]byte{[]byte(value)}, Once, 0); e == nil {
			t.Fatal("invalid key")
		}
	}
	for _, n := range []int{4, 4096} {
		value := bytes.Repeat([]byte{'x'}, n)
		s, e := Seal(b, [][]byte{value}, Once, 0)
		if e != nil || len(s) != SealedSize {
			t.Fatal("size")
		}
		if got, _, e := Open(dst, k, b, s, Once); e != nil || len(got[0]) != n || !bytes.Equal(got[0], value) {
			t.Fatal("round trip")
		}
	}
}

func TestStartAndReportAreDistinct(t *testing.T) {
	start := Statement{Op: OpStart, ID: "kr_1", Helper: "0123456789abcdef", At: 1, Attempt: 1, Kind: Run, Method: Stdin}
	accepts := func(s Statement, want bool) {
		t.Helper()
		_, err := ParseStatement(EncodeStatement(s))
		if (err == nil) != want {
			t.Fatalf("%s: want accepted %t, got %v", s.Op, want, err)
		}
	}
	accepts(start, true)
	start.Kind = Automatic
	accepts(start, false)
	start.Argv = []string{"tool", ""}
	start.Program = "/bin/tool"
	start.Folder = "/work"
	accepts(start, true)
	start.Attempt = 0
	accepts(start, false)
	report := Statement{Op: OpReport, ID: start.ID, Helper: start.Helper, At: 2, Attempt: 1}
	for _, r := range []string{Running, Worked, DidNotRun} {
		report.Result = r
		accepts(report, true)
	}
	report.Result = Failed
	accepts(report, false)
	report.Status = 42
	accepts(report, true)
	for reason, known := range map[string]bool{Stopped: true, Expired: true, Lost: true, "unheard": true, "later": false} {
		report.Reason = reason
		accepts(report, known)
	}
	report.Result, report.Status, report.Reason = Worked, 0, "unheard"
	accepts(report, false)
	report.Result, report.Status, report.Reason = Failed, 42, ""
	report.Argv = start.Argv
	accepts(report, false)
}

func TestRequestByteLimits(t *testing.T) {
	r := Request{V: Version, Kind: KindKey, ID: "kr_1", Server: "https://example.test", Account: "o_1", Machine: "m_1", Helper: "0123456789abcdef",
		Agent: "agent", Session: "s_1", Asked: 1, Deadline: 601, Name: "TOKEN",
		Fields: []Field{{Name: "TOKEN", Kind: Token, Label: "TOKEN"}}, Method: Env, Why: strings.Repeat("é", 100), Argv: []string{strings.Repeat("a", 8191)}, Program: "/tool", Folder: "/", Suite: Suite, Key: make([]byte, keySize)}
	body, err := EncodeRequest(r)
	if err != nil {
		t.Fatal(err)
	}
	checkCardText(t, r)
	for _, why := range []string{"\u3164", " \u034f\ufe0f\u180b\u17b4\u2800\u115f\u1160\uffa0"} {
		empty := r
		empty.Why = why
		if _, err := EncodeRequest(empty); err == nil {
			t.Error("blank reason accepted")
		}
	}
	r.Folder += strings.Repeat("x", MaxRequest-len(body))
	if body, err = EncodeRequest(r); err != nil || len(body) != MaxRequest {
		t.Fatal("exact limit", err)
	}
	if _, err = ParseRequest(body); err != nil {
		t.Fatal(err)
	}
	r.Folder += "x"
	if _, err = EncodeRequest(r); err == nil {
		t.Fatal("oversized body")
	}
	r.Folder = "/"
	r.Name = strings.Repeat("N", 64)
	r.Fields = []Field{{Name: r.Name, Kind: Token, Label: r.Name}} // a key alone is labelled with its name
	if _, err = EncodeRequest(r); err != nil {
		t.Fatal("a name of 64 letters", err)
	}
	r.Name += "N"
	if _, err = EncodeRequest(r); err == nil {
		t.Fatal("a name of 65 letters")
	}
	r.Name = "TOKEN"
	r.Argv[0] += "x"
	if _, err = EncodeRequest(r); err == nil {
		t.Fatal("oversized command")
	}
}

func checkCardText(t *testing.T, r Request) {
	t.Helper()
	for _, mark := range []string{"\u034f", "\u2800", "\ufe00", "\ufe0f", "\U0001bca0"} {
		for _, field := range []string{"program", "folder", "agent", "why", "argument", "variable", "value", "machine"} {
			bad := r
			bad.Argv = []string{"tool"}
			value := "a" + mark + "b"
			switch field {
			case "program":
				bad.Program = "/" + value
			case "folder":
				bad.Folder = "/" + value
			case "agent":
				bad.Agent = value
			case "why":
				bad.Why = value
			case "argument":
				bad.Argv = []string{value}
			case "variable":
				bad.Vars = []string{value + "=test"}
			case "value":
				bad.Vars = []string{"API_KEY=" + value}
			case "machine":
				bad.Machine = value
			}
			if _, err := EncodeRequest(bad); err == nil {
				t.Errorf("%s accepted %q", field, value)
			}
		}
	}
}

func TestAnswerScopeDuration(t *testing.T) {
	r := Request{Duration: QuarterHour, V: Version, Kind: KindKey,
		ID: "kr_1", Server: "https://example.test", Account: "o_1", Machine: "m_1", Helper: "0123456789abcdef",
		Agent: "agent", Session: "s_1", Asked: 1, Deadline: 601, Name: "TOKEN",
		Fields: []Field{{Name: "TOKEN", Kind: Token, Label: "TOKEN"}}, Method: Env, Why: "test",
		Argv: []string{"tool"}, Program: "/tool", Folder: "/", Suite: Suite, Key: make([]byte, keySize)}
	body, err := EncodeRequest(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []Duration{Once, QuarterHour, Hour, Day} {
		if _, err := scope(body, d); (err == nil) != (d <= r.Duration) {
			t.Errorf("duration %d: %v", d, err)
		}
	}
}

func TestEmojiInCommandPaths(t *testing.T) {
	const path = "/❤️"
	argv := []string{"tool", path}
	if !CanonicalCommand(argv, "/tool", "/") || CanonicalCommand(argv, path, "/") || CanonicalCommand(argv, "/tool", path) {
		t.Error("a variation selector belongs in an argument, not a path")
	}
}
