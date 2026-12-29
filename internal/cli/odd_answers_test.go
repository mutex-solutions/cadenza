package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

func TestTemplateWithANamelessFieldIsShown(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("GET /api/v1/templates/odd", map[string]any{"name": "odd", "definition": map[string]any{"": map[string]any{"": "kept"}, "élan": 1}})
	r := f.runText("templates", "odd")
	if r.code != spec.ExitOK || !strings.Contains(r.out.String(), "kept") || !strings.Contains(r.out.String(), "Élan:") {
		t.Fatalf("exit %d: %q %q", r.code, r.out.String(), r.errOut.String())
	}
}

func TestSentenceStartsWithAnyLetter(t *testing.T) {
	for in, want := range map[string]string{"đã xong": "Đã xong.", "": "", " ": "", "done.": "Done."} {
		if got := sentence(in); got != want {
			t.Errorf("sentence(%q) = %q, want %q", in, got, want)
		}
	}
}

// oddValues are what a field may hold instead of what it should.
var oddValues = []string{`null`, `{}`, `[]`, `""`, `0`, `-1e300`, `1e300`, `true`, `[null]`, `[{}]`, `[[]]`, `{"":null}`, `{"":{"":[{"":""}]}}`, `"é"`, `[{"":1},{"":[1]}]`}

// oddAnswers are answers with an odd value in one field of a well-formed one.
func oddAnswers(t *testing.T, whole any) []string {
	t.Helper()
	out := slices.Clone(oddValues)
	b, err := json.Marshal(whole)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(b, &fields) != nil {
		return out
	}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		for _, odd := range oddValues {
			with := maps.Clone(fields)
			with[name] = json.RawMessage(odd)
			b, err := json.Marshal(with)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, string(b))
		}
	}
	return out
}

// Whatever JSON a server sends, a command ends with an answer or an error.
func TestCommandsTakeAnyJSON(t *testing.T) {
	post := map[string]any{"id": "p_1", "seq": 1, "title": "T", "summary": "S", "attachments": []any{map[string]any{"template": "note", "version": 1, "data": map[string]any{"slots": []any{}}}}}
	reply := map[string]any{"id": "r_1", "text": "x", "files": []any{}, "spot": map[string]any{}, "thread": "t_1"}
	for command, whole := range map[string]map[string]any{
		"list":                  {"artifacts": []any{map[string]any{"id": "t_1", "title": "T"}}},
		"templates":             {"templates": []any{map[string]any{"name": "note"}}, "blocks": []any{}},
		"templates note":        {"name": "note", "version": 1, "definition": map[string]any{}, "example": map[string]any{}},
		"open t_1":              {"artifact": map[string]any{"id": "t_1", "title": "T"}, "version": 1, "posts": []any{post}, "decisions": []any{}, "can_edit": true},
		"inbox":                 {"items": []any{reply}, "cursor": 1, "updates": []any{map[string]any{"artifact_id": "t_1", "version": 2}}},
		"people t_1":            {"people": []any{map[string]any{"handle": "ana"}}, "lines": []any{map[string]any{"person": nil}}},
		"people":                {"people": []any{map[string]any{"handle": "ana"}}},
		"status":                {"server": "0.3.4", "min_cli_version": "0.1.0", "features": []any{"x"}},
		"wait q_1 --timeout 0s": {"status": "answered", "question": "q_1", "answer": reply},
	} {
		t.Run(command, func(t *testing.T) {
			for _, answer := range oddAnswers(t, whole) {
				for _, asJSON := range []bool{false, true} {
					if p := panicOf(t, answer, asJSON, strings.Fields(command)); p != nil {
						t.Errorf("--json %v, the server sent %s: %v", asJSON, answer, p)
					}
				}
			}
		})
	}
}

// panicOf runs the CLI against a server that answers everything alike.
func panicOf(t *testing.T, answer string, asJSON bool, args []string) (p any) {
	t.Helper()
	dir := t.TempDir()
	env := map[string]string{"CLAUDE_CODE_SESSION_ID": "sess-1", noGuideRefreshEnv: "1"}
	a := &App{JSON: asJSON, Stdin: strings.NewReader(""), Stdout: io.Discard, Stderr: io.Discard, Getenv: func(k string) string { return env[k] },
		HTTP: &http.Client{Transport: sameAnswer(answer)}, ConfigDir: dir + "/config", Cwd: dir, Home: dir + "/home", Version: "0.1.0"}
	const server = "https://cadenza.test"
	if err := a.saveConfig(&Config{Server: server, MachineName: "vm-03"}, "machine-key"); err != nil {
		t.Fatal(err)
	}
	if err := a.saveSessionKey(server, "claude-code", "sess-1", "session-key"); err != nil {
		t.Fatal(err)
	}
	defer func() { p = recover() }()
	a.Run(args)
	return nil
}

type sameAnswer string

func (s sameAnswer) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Request: r,
		Body: io.NopCloser(strings.NewReader(string(s)))}, nil
}

func FuzzHumanTakesAnyJSON(f *testing.F) {
	for _, odd := range oddValues {
		f.Add(odd)
		f.Add(fmt.Sprintf(`{"next":%s,"attachments":%s,"updated_at":%s,"installed":%s}`, odd, odd, odd, odd))
		f.Add(fmt.Sprintf(`{"attachments":[{"template":"note","data":%s},{"file":%s}]}`, odd, odd))
	}
	f.Fuzz(func(_ *testing.T, raw string) {
		if !json.Valid([]byte(raw)) {
			return
		}
		var b bytes.Buffer
		_ = human(plainText{&b}, json.RawMessage(raw)) // a number no float64 holds is an error
	})
}
