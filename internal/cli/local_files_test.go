package cli

import (
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// JSON read from a file is sent like a posted file, so the same names are
// refused, and what looks like a secret in a template is hidden before it goes.
func TestJSONFromASecretsFileIsNotSent(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("credentials.json", []byte(`{"summary":"x"}`))
	for _, args := range [][]string{
		{"add-template", "credentials.json"},
		{"post", "--title", "x", "--template", "progress", "--data", "@credentials.json"},
		{"draw", "t_1", "1", "credentials.json"},
	} {
		before := len(w.stderr.String())
		_, code := w.run(args...)
		if got := w.stderr.String()[before:]; code != spec.ExitError || !strings.Contains(got, "looks like a secrets file") {
			t.Errorf("%s: exit %d, %s", args[0], code, got)
		}
	}
}

func TestATemplateGoesOutWithItsSecretsHidden(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /api/v1/templates", spec.MakeTemplateOutput{Name: "weekly", Version: 1})
	token := "ghp_" + strings.Repeat("Ab1", 12)
	f.run(`{"name":"weekly","example":{"body":"`+token+`"}}`, "add-template", "-")
	if got := string(f.bodies["POST /api/v1/templates"]); strings.Contains(got, token) || !strings.Contains(got, "[redacted github-token]") {
		t.Errorf("sent: %s", got)
	}
}
