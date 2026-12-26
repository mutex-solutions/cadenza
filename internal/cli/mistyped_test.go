package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// refusal runs a command that must fail with nothing on stdout, and returns
// its JSON error.
func refusal(t *testing.T, w *world, args ...string) (msg, fix string) {
	t.Helper()
	w.stderr.Reset()
	out, code := w.run(args...)
	var e struct{ Error, Fix string }
	if err := json.Unmarshal([]byte(w.stderr.String()), &e); err != nil || code != spec.ExitError || out != "" {
		t.Fatalf("%q: exit %d, stdout %.80q, stderr %.200q", args, code, out, w.stderr.String())
	}
	return e.Error, e.Fix
}

// A mistyped command is one short error, as JSON when asked for, with the
// likely command; not the whole help.
func TestAMistypedCommandIsAShortError(t *testing.T) {
	w := newWorld(t)
	for typed, meant := range map[string]string{"pots": "post", "wiat": "wait", "template": "templates", "artefacts": "artifacts", "frobnicate": ""} {
		for _, args := range [][]string{{typed, "--json"}, {"help", typed}} {
			msg, fix := refusal(t, w, args...)
			if !strings.Contains(msg, `"`+typed+`"`) || !strings.Contains(fix, "`cadenza help`") ||
				strings.Contains(fix, "did you mean") != (meant != "") || meant != "" && !strings.Contains(fix, "`cadenza "+meant+"`?") {
				t.Errorf("%q: %s (%s)", args, msg, fix)
			}
		}
	}
	a, stdout, stderr, _ := newHelpApp(t)
	if code := a.Run([]string{"pots"}); code != spec.ExitError || stdout.Len() != 0 || strings.Count(stderr.String(), "\n") != 2 {
		t.Errorf("for a person: exit %d, %q, %q", code, stdout, stderr)
	}
	a, stdout, stderr, _ = newHelpApp(t)
	if a.Run([]string{"pots", "--json"}); stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), `{"error"`) {
		t.Errorf("--json: %q, %q", stdout, stderr)
	}
}

// A mistyped flag names the help that lists the command's flags.
func TestAMistypedFlagNamesTheCommandsHelp(t *testing.T) {
	w := newWorld(t)
	_, fix := refusal(t, w, "post", "--titel", "x")
	if !strings.Contains(fix, "did you mean --title?") || !strings.Contains(fix, "`cadenza post --help`") {
		t.Errorf("--titel: %s", fix)
	}
	if _, fix = refusal(t, w, "wait", "q_1", "--forever"); strings.Contains(fix, "did you mean") || !strings.Contains(fix, "`cadenza wait --help`") {
		t.Errorf("--forever: %s", fix)
	}
}

// An artifact's id where a question or a version belongs says what to pass,
// never "not found": the artifact is there.
func TestAnArtifactIDIsNotAQuestion(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("a.html", []byte("<p>x"))
	post := w.mustRun("post", "--title", "Plan", "a.html")
	art := post["thread"].(string)
	for _, args := range [][]string{{"wait", art, "--timeout", "1"}, {"ask", "OK?", "--about", art}} {
		msg, fix := refusal(t, w, args...)
		if !strings.Contains(msg, art+" is an artifact") || strings.Contains(msg, "not found") || !strings.Contains(fix, "`cadenza post`") {
			t.Errorf("%q: %s (%s)", args, msg, fix)
		}
	}
}

// A question written as plain text is named, with the shape it needs.
func TestAPlainTextQuestionSaysItsShape(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.writeFile("a.html", []byte("<p>x"))
	for _, args := range [][]string{
		{"--ask", `[{"text":"Which?"},"Ship on Monday?"]`},
		{"--template", "note", "--data", `{"body":"x","$questions":[{"text":"Which?"},"Ship on Monday?"]}`},
	} {
		msg, fix := refusal(t, w, append([]string{"post", "--title", "Plan", "a.html"}, args...)...)
		if !strings.Contains(msg, "question 2 is plain text") || strings.Contains(msg, "Go value") || !strings.Contains(fix, `{"text": "…"}`) {
			t.Errorf("%q: %s (%s)", args[0], msg, fix)
		}
	}
}

// With --json a web page comes out as it can be copied, also from a server
// that wrote it with escapes, and so does a fix.
func TestJSONOutputHasNoHTMLEscapes(t *testing.T) {
	h, f := newCLIHarness(t), newFakeAPI(t)
	h.pair(f.srv.URL)
	f.handle("GET /api/v1/templates/page", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"name":"page","definition":{"guide":"\u003cb\u003e \u0026 \\u003c"}}`)
	})
	out, _, code := h.run("templates", "page")
	if code != 0 || !strings.Contains(out, `"guide":"<b> & \\u003c"`) {
		t.Errorf("exit %d: %s", code, out)
	}
	f.refuse("GET /api/v1/templates/none", http.StatusBadRequest, "invalid", "no", `add --why "<the reason>"`)
	if _, errOut, _ := h.run("templates", "none"); !strings.Contains(errOut, `--why \"<the reason>\"`) {
		t.Errorf("the fix: %s", errOut)
	}
}

// The likeliest template name doesn't exist: the fix also says how to post
// the file with no template.
func TestAnUnknownTemplateSaysToPostTheFile(t *testing.T) {
	w := newWorld(t)
	w.login()
	w.stderr.Reset()
	_, code := w.run("templates", "report")
	if got := w.stderr.String(); code != spec.ExitNotFound || !strings.Contains(got, "`cadenza templates`") || !strings.Contains(got, "report.md`") {
		t.Errorf("exit %d: %s", code, got)
	}
}
