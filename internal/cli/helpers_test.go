package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli/prepare"
	"github.com/mutex-solutions/cadenza/internal/mcptools"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Every agent endpoint has a CLI command (template is `templates <name>`,
// responses-ack happens inside `responses`, and list and open call the
// endpoints mcptools.Calls names), so the CLI and the contract agree.
func TestEveryAgentEndpointHasACommand(t *testing.T) {
	cmds := commands()
	covered := map[string]bool{"template": true, "responses-ack": true}
	for name, endpoints := range mcptools.Calls {
		if _, ok := cmds[name]; !ok {
			t.Errorf("no command %s", name)
		}
		for _, e := range endpoints {
			covered[e] = true
		}
	}
	for _, e := range spec.Endpoints {
		if !e.Agent || covered[e.Name] {
			continue
		}
		if _, ok := cmds[e.Name]; !ok {
			t.Errorf("no command for agent endpoint %s", e.Name)
		}
	}
}

func TestParseFlags(t *testing.T) {
	f, err := parseFlags("post", []string{"a.png", "--title", "T", "--choice=x", "--choice", "y", "--new", "b.png", "--", "--c"}, []string{"title", "choice"}, []string{"new"})
	if err != nil {
		t.Fatal(err)
	}
	if f.str("title") != "T" || len(f.all("choice")) != 2 || !f.bool("new") || len(f.pos) != 3 || f.pos[2] != "--c" {
		t.Fatalf("%+v", f)
	}
	if _, err := parseFlags("post", []string{"--title"}, []string{"title"}, nil); err == nil {
		t.Fatal("missing value accepted")
	}
	if _, err := parseFlags("post", []string{"--nope"}, nil, nil); err == nil {
		t.Fatal("unknown flag accepted")
	}
	f, _ = parseFlags("post", []string{"--new=false", "-"}, nil, []string{"new"})
	if f.bool("new") || f.pos[0] != "-" {
		t.Fatal("bool=false and - positional")
	}
}

func TestParseTimeout(t *testing.T) {
	for in, want := range map[string]time.Duration{"30": 30 * time.Second, "10m": 10 * time.Minute, "0": 0} {
		d, forever, err := parseTimeout(in)
		if err != nil || forever || d != want {
			t.Errorf("%q: %v %v %v", in, d, forever, err)
		}
	}
	for _, in := range []string{"", "none", "never"} {
		if _, forever, _ := parseTimeout(in); !forever {
			t.Errorf("%q should wait forever", in)
		}
	}
	if _, _, err := parseTimeout("-5m"); err == nil {
		t.Fatal("negative timeout")
	}
}

func TestGitRemote(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "config"), []byte("[core]\n\tbare = false\n[remote \"origin\"]\n\turl = https://user:tok@github.com/acme/app.git\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := gitRemote(sub); got != "https://github.com/acme/app.git" {
		t.Fatalf("gitRemote = %q", got)
	}
	if gitRemote(t.TempDir()) != "" {
		t.Fatal("no repo")
	}
	if stripCredentials("git@github.com:a/b.git") != "git@github.com:a/b.git" {
		t.Fatal("ssh remotes are kept")
	}
}

func TestSessionKeyPathIsSafe(t *testing.T) {
	a := &App{JSON: true, ConfigDir: "/cfg", Getenv: func(string) string { return "" }}
	p, err := a.sessionKeyPath("https://cadenza.test", "claude-code", "../../etc/passwd")
	if err != nil || filepath.Dir(p) != filepath.FromSlash("/cfg/sessions") || strings.ContainsAny(filepath.Base(p), `/\:`) {
		t.Fatalf("path escaped: %s %v", p, err)
	}
	long, err := a.sessionKeyPath("https://cadenza.test", "x", string(make([]byte, 400)))
	if err != nil || len(filepath.Base(long)) > 200 {
		t.Fatalf("long ids must be shortened: %d %v", len(filepath.Base(long)), err)
	}
}

func TestRedactJSONKeepsJSONValid(t *testing.T) {
	data := []byte(`{"summary":"key ` + "AKIA" + "IOSFODNN7EXAMPLE" + ` leaked"}`)
	out := redactJSON(data)
	if string(out) == string(data) {
		t.Fatal("secret not redacted")
	}
	var m map[string]string
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal("redacted data must stay valid JSON")
	}
}

// inJSON is s as it stands between the quotes of a JSON string.
func inJSON(s string) string {
	b, _ := json.Marshal(s)
	return string(b[1 : len(b)-1])
}

// inCommand is the path of a test's file as commands shown on this system have
// it.
func inCommand(t *testing.T, path string) string {
	t.Helper()
	word, ok := prepare.QuotePath(runtime.GOOS, path)
	if !ok {
		t.Fatalf("no command can have the test's own folder: %s", path)
	}
	return word
}
