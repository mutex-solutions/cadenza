package cli

import (
	"bytes"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// --session without --agent-name is a session of its own: the first call says
// so, and a wait under a name says where the answer is.
func TestSessionWithoutANameIsSaid(t *testing.T) {
	f := newFakeAPI(t)
	f.answer("POST /api/v1/sessions", spec.SessionKeyOutput{SessionKey: "k"})
	f.answer("POST /api/v1/questions", spec.AskOutput{QuestionID: "q_1", ThreadID: "t_1"})
	f.handle("GET /api/v1/questions/q_1/wait", func(w http.ResponseWriter, _ *http.Request) {
		writeFakeError(w, http.StatusForbidden, "forbidden", "question q_1 was asked by another agent session; only that session gets its answer", "ask your own question with `cadenza ask`")
	})
	dir := t.TempDir()
	run := func(env map[string]string, args ...string) (int, string) {
		var out, errOut bytes.Buffer
		a := &App{JSON: true, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut, Getenv: func(k string) string { return env[k] },
			HTTP: http.DefaultClient, ConfigDir: filepath.Join(dir, "config"), Cwd: dir, Home: dir, Version: "0.1.0"}
		must(t, a.saveConfig(&Config{Server: f.srv.URL, MachineName: "vm-03"}, "machine-key"))
		return a.Run(args), errOut.String()
	}
	ask := []string{"ask", "Go?", "--why", "w", "--if-yes", "y", "--if-no", "n", "--session", "s1"}
	const warning = "--session without --agent-name"
	if code, errs := run(nil, ask...); code != 0 || strings.Count(errs, warning) != 1 {
		t.Errorf("ask without a name: %d %s", code, errs)
	}
	code, errs := run(nil, "wait", "q_1", "--session", "s1", "--agent-name", "aider", "--timeout", "1")
	if code != spec.ExitNotAllowed || !strings.Contains(errs, "run `cadenza wait q_1 --session s1` without --agent-name") {
		t.Errorf("wait under a name: %d %s", code, errs)
	}
	if _, errs := run(nil, "wait", "q_1", "--session", "s2", "--agent-name", "aider", "--timeout", "1"); strings.Contains(errs, "without --agent-name") {
		t.Errorf("s2 never asked without a name: %s", errs)
	}
	for _, env := range []map[string]string{{"CADENZA_AGENT": "aider"}, {"CLAUDE_CODE_SESSION_ID": "x"}} {
		if _, errs := run(env, ask...); strings.Contains(errs, warning) {
			t.Errorf("%v names the agent: %s", env, errs)
		}
	}
	if _, errs := run(nil, append(ask, "--agent-name", "aider")...); strings.Contains(errs, warning) {
		t.Errorf("named: %s", errs)
	}
}
