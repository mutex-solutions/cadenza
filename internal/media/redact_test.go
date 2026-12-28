package media

import (
	"encoding/json"
	"strings"
	"testing"
)

// Synthetic secrets are built by concatenation so secret scanners (gitleaks)
// never see them whole in the source.

func TestScanTextRules(t *testing.T) {
	cases := map[string]string{
		"aws-access-key": "AKIA" + "IOSFODNN7EXAMPLQ",
		"github-token":   "ghp_" + strings.Repeat("Ab1", 12),
		"slack-token":    "xoxb-" + "1234567890-abcdefghij",
		"api-key":        "sk-ant-" + "api03-" + strings.Repeat("x", 30),
		"cadenza-key":    "cz_mk_" + strings.Repeat("Q", 40),
		"jwt":            "eyJ" + "hbGciOiJIUzI1NiJ9" + ".eyJ" + "zdWIiOiIxMjM0NTY3ODkwIn0" + ".dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U",
		"private-key":    "-----BEGIN " + "RSA PRIVATE KEY-----\nMIIabc\n-----END " + "RSA PRIVATE KEY-----",
	}
	for rule, secret := range cases {
		text := "before " + secret + " after"
		got := ScanText(text)
		if len(got) != 1 || got[0].Rule != rule || text[got[0].Start:got[0].End] != secret {
			t.Errorf("%s: got %+v", rule, got)
		}
		if r := Redact(text); r != "before [redacted "+rule+"] after" {
			t.Errorf("%s: redacted to %q", rule, r)
		}
	}
	more := []string{"github_pat_" + strings.Repeat("A", 30), "sk-" + "proj-" + strings.Repeat("z", 24), "ASIA" + "ABCDEFGHIJKLMNOP"}
	for _, s := range more {
		if len(ScanText(s)) != 1 {
			t.Errorf("%q not found", s)
		}
	}
}

// Every key and token that lets somebody in is hidden. Invitations are links
// that people pass on, so they stay.
func TestEveryCadenzaKeyIsHidden(t *testing.T) {
	random := strings.Repeat("aB3-_xY", 6) + "Z"
	for _, kind := range []string{"mk", "sk", "hk", "ws", "at", "rt", "ck", "setup"} {
		if got := Redact("it is cz_" + kind + "_" + random + " here"); got != "it is [redacted cadenza-key] here" {
			t.Errorf("%s: %q", kind, got)
		}
		in := `{"a":"cz_` + kind + "_" + random + `"}`
		if got := string(RedactJSON(json.RawMessage(in))); got != `{"a":"[redacted cadenza-key]"}` {
			t.Errorf("%s in JSON: %q", kind, got)
		}
	}
	for _, text := range []string{"https://c.example/invite/cz_inv_" + random, "https://c.example/i/cz_in_" + random, "#cz_join_" + random, "it starts with cz_setup_"} {
		if got := Redact(text); got != text {
			t.Errorf("%q became %q", text, got)
		}
	}
}

func TestScanTextAssignment(t *testing.T) {
	val := "hunter2" + "hunter2"
	for _, text := range []string{"password=" + val, `"api_key": "` + val + `"`, "DB_PASSWORD: " + val, "client-secret = " + val} {
		got := Redact(text)
		if strings.Contains(got, val) || !strings.Contains(got, "[redacted assignment]") {
			t.Errorf("%q -> %q", text, got)
		}
	}
	if r := Redact("password=" + val); r != "password=[redacted assignment]" {
		t.Fatalf("key name lost: %q", r)
	}
	for _, text := range []string{"password=short", "the token is shown once", "secret: <redacted>"} {
		if f := ScanText(text); len(f) != 0 {
			t.Errorf("%q: false positive %+v", text, f)
		}
	}
}

func TestScanTextOverlapAndOrder(t *testing.T) {
	key := "sk-" + strings.Repeat("k", 30)
	text := "api_key=" + key + " and AKIA" + "ABCDEFGHIJKLMNOP"
	got := ScanText(text)
	if len(got) != 2 || got[0].Start > got[1].Start {
		t.Fatalf("got %+v", got)
	}
	if r := Redact(text); strings.Count(r, "[redacted") != 2 || strings.Contains(r, key) {
		t.Fatalf("redacted %q", r)
	}
	if Redact("nothing here") != "nothing here" {
		t.Fatal("clean text changed")
	}
	pk := "-----BEGIN " + "PRIVATE KEY-----\nMIIunterminated"
	if Redact("x "+pk) != "x [redacted private-key]" {
		t.Fatalf("unterminated key: %q", Redact("x "+pk))
	}
}

func TestRedactAllAndJSON(t *testing.T) {
	secret := "sk-ant-" + "api03-" + strings.Repeat("x", 30)
	all := RedactAll([]string{"a " + secret, "clean"})
	if strings.Contains(all[0], secret) || all[1] != "clean" || len(all) != 2 {
		t.Fatalf("RedactAll: %q", all)
	}
	if RedactAll(nil) != nil {
		t.Fatal("nil slice must stay nil")
	}
	data := json.RawMessage(`{"summary":"key ` + secret + ` leaked"}`)
	out := RedactJSON(data)
	if string(out) == string(data) || !json.Valid(out) {
		t.Fatalf("RedactJSON: %q", out)
	}
	val := "hunter2" + "hunter2"
	for in, want := range map[string]string{
		`{"a": "password: \"` + val + `\""}`:       `{"a": "password: \"[redacted assignment]\""}`,
		`{"a":"password: ` + val + `\nnext line"}`: `{"a":"password: [redacted assignment]\nnext line"}`,
		`{"password" : "` + val + `","b":["x"]}`:   `{"password" : "[redacted assignment]","b":["x"]}`,
		`{"token":"` + secret + `"}`:               `{"token":"[redacted api-key]"}`,
		`{"secret":"password: ` + val + `"}`:       `{"secret":"[redacted assignment] [redacted assignment]"}`,
		`["password","` + val + `"]`:               `["password","` + val + `"]`,
		// What is not secret stays byte for byte.
		`{"z": 12345678901234567890.10, "a": "\u003cb\u003e \\", "t": "` + secret + `"}`: `{"z": 12345678901234567890.10, "a": "\u003cb\u003e \\", "t": "[redacted api-key]"}`,
		` {"z":1e400,"a":"caf\u00e9 \"q\"","a":null} `:                                   ` {"z":1e400,"a":"caf\u00e9 \"q\"","a":null} `,
	} {
		if got := string(RedactJSON(json.RawMessage(in))); got != want {
			t.Errorf("RedactJSON(%s)\n got %s\nwant %s", in, got, want)
		}
	}
	bad := json.RawMessage(`not json ` + secret)
	if string(RedactJSON(bad)) != string(bad) {
		t.Fatal("invalid JSON must be returned unchanged")
	}
}

func TestRedactJSONNameEndings(t *testing.T) {
	for _, name := range []string{"password ", "password   ", "password'", "password'  "} {
		raw := `{"` + name + `":"examplevalue"}`
		if string(RedactJSON([]byte(raw))) != `{"`+name+`":"[redacted assignment]"}` {
			t.Errorf("not hidden for %q", name)
		}
	}
}
