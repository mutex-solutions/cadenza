package media

import (
	"encoding/json"
	"strings"
	"testing"
)

// The CLI hides secrets and the server does it again: what is hidden already
// stays as it is, and what only looks hidden is hidden as before.
func TestHidingTwiceChangesNothing(t *testing.T) {
	github, aws := "ghp_"+strings.Repeat("a1B2", 10), "wJalrXUtnFEMI/K7MDENG"
	for _, text := range []string{
		"AWS_SECRET_ACCESS_KEY=" + aws + " done",
		"GITHUB_TOKEN=" + github + " end",
		`password: "` + aws + `"`,
		"token = " + github + "\nsecret=" + aws,
	} {
		once := Redact(text)
		if strings.Contains(once, aws) || strings.Contains(once, github) || once == text {
			t.Fatalf("not hidden: %s", once)
		}
		if twice := Redact(once); twice != once {
			t.Errorf("hidden twice: %s\nonce: %s", twice, once)
		}
	}
	raw, _ := json.Marshal(map[string]string{"password": aws, "body": "API_KEY=" + aws + " done"})
	once := RedactJSON(raw)
	if twice := RedactJSON(once); string(twice) != string(once) || strings.Contains(string(once), aws) {
		t.Errorf("JSON: %s\nonce: %s", twice, once)
	}
	for _, text := range []string{"password=[redacted-hunter2-hunter2", "password=[redacted]hunter2", "password=[redacted hunter2hunter2]"} {
		if got := Redact(text); !strings.HasPrefix(got, "password=[redacted assignment]") {
			t.Errorf("%s: %s", text, got)
		}
	}
}

func TestAssignmentMarkerWords(t *testing.T) {
	const text = "password=[redacted examplevalue]"
	if FirstSecret(text) != "assignment" || FirstSecretInJSON([]byte(`{"password":"[redacted examplevalue]"}`)) != "assignment" {
		t.Error("missing assignment warning")
	}
	if got := Redact(text); got != "password=[redacted assignment]" {
		t.Errorf("unexpected replacement: %s", got)
	}
}

func TestQuotedAssignmentWords(t *testing.T) {
	for _, q := range []string{"'", `"`} {
		for _, words := range []string{"two short words", "longerword another"} {
			text := "password=" + q + words + q + " next"
			want := "password=" + q + "[redacted assignment]" + q + " next"
			if got := Redact(text); got != want || Redact(got) != want {
				t.Errorf("got %s, want %s", got, want)
			}
		}
	}
}

// What stands right behind a hidden secret belongs to it; the end of a
// sentence doesn't.
func TestSignsBehindAMarkerAreHidden(t *testing.T) {
	val := "hunter2" + "hunter2"
	for _, text := range []string{"password=[redacted assignment]" + val, `token: "[redacted api-key]` + val + `"`, "secret=[redacted assignment]-x1"} {
		got := Redact(text)
		if strings.Contains(got, val) || strings.Contains(got, "x1") || Redact(got) != got || FirstSecret(text) != "assignment" || FirstSecret(got) != "" {
			t.Errorf("%s became %s", text, got)
		}
	}
	for _, text := range []string{"(password=[redacted assignment]).", "secret: [redacted private-key].", "**token: [redacted api-key]**"} {
		if got := Redact(text); got != text || FirstSecret(text) != "" {
			t.Errorf("%s became %s", text, got)
		}
	}
}

// A password can be a phrase: under its name in JSON the whole first line is hidden.
func TestPasswordPhraseInJSON(t *testing.T) {
	const phrase = "correct horse battery staple"
	for _, c := range [][2]string{
		{`{"password":"` + phrase + `"}`, `{"password":"[redacted assignment]"}`},
		{`{"db_password": "longerword another"}`, `{"db_password": "[redacted assignment]"}`},
		{`{"Password ":" \n ` + phrase + ` \r\nAsk Mai."}`, `{"Password ":" \n [redacted assignment] \r\nAsk Mai."}`},
		{`{"pwd":"[redacted assignment] horse battery"}`, `{"pwd":"[redacted assignment]"}`},
		{`{"password":"mật khẩu"}`, `{"password":"[redacted assignment]"}`},
		{`{"password":"a phrase"}`, `{"password":"[redacted assignment]"}`},
		{`{"password":"[redacted api-key]"}`, `{"password":"[redacted api-key]"}`},
		{`{"password":"at work"}`, `{"password":"at work"}`},
		{`{"title":"` + phrase + `","password policy":"Long phrases"}`, `{"title":"` + phrase + `","password policy":"Long phrases"}`},
		// Only a password is a phrase: under the other names a sentence is one to read.
		{`{"token":"It is shown once, in Settings"}`, `{"token":"It is shown once, in Settings"}`},
	} {
		in, want := c[0], c[1]
		got := string(RedactJSON(json.RawMessage(in)))
		if got != want || string(RedactJSON(json.RawMessage(got))) != want {
			t.Errorf("RedactJSON(%s)\n got %s\nwant %s", in, got, want)
		}
		if warned := FirstSecretInJSON(json.RawMessage(in)) != ""; warned != (in != want) {
			t.Errorf("%s: warned %t", in, warned)
		}
	}
}

func TestSentencesAfterTokenStay(t *testing.T) {
	for _, text := range []string{
		`The token: "You see it once, in Settings"`,
		`secret: 'Ask Mai for the one of this week'`,
		`"api_key": "Set it in the environment, never in a file"`,
		"token: it is shown once",
	} {
		if got := Redact(text); got != text {
			t.Errorf("%s became %s", text, got)
		}
	}
	val := "hunt,er2;" + "hunter2"
	for _, text := range []string{`token="` + val + `"`, `secret: '` + val + `'`} {
		if got := Redact(text); strings.Contains(got, "hunt") || strings.Contains(got, "er2") {
			t.Errorf("%s became %s", text, got)
		}
	}
}
