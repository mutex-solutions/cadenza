package media

import (
	"encoding/json"
	"math/rand/v2"
	"strings"
	"testing"
)

func TestFirstSecret(t *testing.T) {
	val := "hunter2" + "hunter2"
	key := "AKIA" + "IOSFODNN7EXAMPLQ"
	for text, want := range map[string]string{
		"nothing here":       "",
		"password=" + val:    "assignment",
		"key " + key:         "aws-access-key",
		Redact("key " + key): "",
		// What the CLI hid still reads "password=…", and is no secret.
		Redact("password=" + val):                 "",
		Redact("password="+val) + "\npwd: " + val: "assignment",
	} {
		if got := FirstSecret(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

func TestFirstSecretInJSON(t *testing.T) {
	val := "hunter2" + "hunter2"
	// Escaped, so the bytes of the document don't match a rule as they are.
	escaped := strings.Replace("AKIA"+"IOSFODNN7EXAMPLQ", "A", `\u0041`, 1)
	for doc, want := range map[string]string{
		`{"text":"clean","n":1}`:                    "",
		`{"password":"` + val + `"}`:                "assignment",
		`{"rows":[["a","` + escaped + `"]]}`:        "aws-access-key",
		`{"password":"[redacted assignment]"}`:      "",
		`{"a":"password=` + val + `"} and not JSON`: "assignment",
	} {
		if got := FirstSecretInJSON(json.RawMessage(doc)); got != want {
			t.Errorf("%s: %q, want %q", doc, got, want)
		}
	}
}

// The quick look never hides what a rule finds: texts put together from
// pieces of secrets give the same with it as without.
func TestTheQuickLookMissesNothing(t *testing.T) {
	pieces := []string{"-----BEGIN ", "RSA ", "PRIVATE KEY-----", "-----END ", "AKIA", "ASIA", "IOSFODNN7EXAMPLQ", "ghp_", "gho_", "ghu_", "ghs_", "ghr_",
		"github_pat_", strings.Repeat("Ab1", 12), "xoxb-", "xoxp-", "1234567890-abc", "sk-", "ant-", "proj-", "cz_mk_", "cz_sk_", "eyJ", "eyJabcdefgh1.eyJabcdefgh1.", "abcdefgh1", ".", "ab2de-fg3ij-kl4no-pq5st-", "uv6xy7",
		"Password", "PASSWD", "pwd", "Secret", "toKen", "to\u212aen", "\u017fecret", "api_key", "api-key", "access key", "accesskey", "client_secret", "Auth-Token", "monkey",
		":", "=", " ", "\t", "\n", "\r", "\f", "\v", "\u00a0", "\"", "'", "''", ";", ",", "é", "x", "short"}
	rnd := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // the same texts every time
	hits := map[string]int{}
	for range 40_000 {
		var b strings.Builder
		for range 2 + rnd.IntN(7) {
			b.WriteString(pieces[rnd.IntN(len(pieces))])
		}
		text := b.String()
		for _, r := range secretRules {
			if r.re.MatchString(text) {
				hits[r.name]++
				if !r.may(text) {
					t.Fatalf("%s: the quick look misses %q", r.name, text)
				}
			}
		}
	}
	for _, r := range secretRules {
		if hits[r.name] < 20 {
			t.Errorf("%s matched %d of the texts, which proves little", r.name, hits[r.name])
		}
	}
}
