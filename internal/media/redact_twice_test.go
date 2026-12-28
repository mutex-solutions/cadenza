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
