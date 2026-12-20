package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/cli"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// cliVersion is the version the in-process CLI reports to the server.
const cliVersion = "0.2.0"

// mockFilesDir is where a session's checkout keeps the generated files it posts.
const mockFilesDir = ".mock-files"

// machine is a paired computer: a home folder and the real CLI (the same code
// as the cadenza binary, run in this process) with its own config.
type machine struct {
	name   string
	home   string
	server string
	stderr syncBuffer
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

var pairingCode = regexp.MustCompile(`Pairing code: (\S+)`)

// pairMachine runs `cadenza login` and, while it waits, approves its pairing code
// as the owner, as a person typing the code into the app would.
func pairMachine(ctx context.Context, owner *api, server, root, name string) (*machine, error) {
	m := &machine{name: name, home: filepath.Join(root, "machines", name), server: server}
	approved := false
	approve := func(ctx context.Context, _ time.Duration) error {
		if approved {
			return nil
		}
		code := pairingCode.FindStringSubmatch(m.stderr.String())
		if code == nil {
			return nil
		}
		approved = true
		return owner.do(ctx, request{"POST", "/pair/approve", spec.PairApproveInput{Code: code[1], Name: name}}, nil)
	}
	out, code := m.run(ctx, nil, approve, "login", server, "--name", name, "--no-browser")
	if code != 0 {
		return nil, fmt.Errorf("cadenza login as %s: exit %d: %s %s", name, code, out, m.stderr.String())
	}
	return m, nil
}

// run runs one CLI command as sess (nil: no session) and returns stdout and the exit code.
// The CLI makes its own context, as the cadenza binary does; ctx is for the caller's chain.
func (m *machine) run(_ context.Context, sess *Session, sleep func(context.Context, time.Duration) error, args ...string) (string, int) {
	env := map[string]string{"CADENZA_NO_GUIDE_REFRESH": "1"}
	cwd := m.home
	if sess != nil {
		env["CADENZA_SESSION"] = "mock-" + sess.Key
		env["CADENZA_AGENT"] = sess.Agent
		cwd = m.checkout(*sess)
	}
	if sleep == nil {
		sleep = func(context.Context, time.Duration) error { return nil }
	}
	var out bytes.Buffer
	app := &cli.App{JSON: true, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &m.stderr,
		Getenv: func(k string) string { return env[k] }, HTTP: &http.Client{Timeout: 2 * time.Minute},
		ConfigDir: filepath.Join(m.home, "config"), Cwd: cwd, Home: m.home, Version: cliVersion, Hostname: m.name, Sleep: sleep}
	code := app.Run(args) //nolint:contextcheck // the CLI makes its own context; JSON: true is --json
	return out.String(), code
}

// agent runs a command that must succeed as sess and decodes its JSON output.
func (m *machine) agent(ctx context.Context, sess Session, out any, args ...string) error {
	stdout, code := m.run(ctx, &sess, nil, args...)
	if code != 0 {
		return fmt.Errorf("cadenza %s (as %s on %s): exit %d: %s", strings.Join(args[:min(len(args), 2)], " "), sess.Key, m.name, code, lastLines(m.stderr.String()+stdout, 3))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal([]byte(stdout), out)
}

// checkout is the session's working folder: a git checkout of its repository.
func (m *machine) checkout(s Session) string {
	dir := filepath.Join(m.home, filepath.FromSlash(sessionDir(s)))
	gitDir := filepath.Join(dir, ".git")
	if _, err := os.Stat(gitDir); err != nil {
		_ = os.MkdirAll(gitDir, 0o700)
		_ = os.WriteFile(filepath.Join(gitDir, "config"), []byte("[remote \"origin\"]\n\turl = https://github.com/"+s.Repo+".git\n"), 0o600)
	}
	return dir
}

// writeFiles puts generated files into the session's checkout for the CLI to post.
func (m *machine) writeFiles(s Session, names []string) error {
	dir := filepath.Join(m.checkout(s), mockFilesDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for _, n := range names {
		data, err := makeFile(n, s.Key)
		if err != nil {
			return fmt.Errorf("generate %s: %w", n, err)
		}
		if err := os.WriteFile(filepath.Join(dir, n), data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func sessionDir(s Session) string {
	if s.Dir != "" {
		return s.Dir
	}
	return "code/" + path.Base(s.Repo)
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], " | ")
}

// localFiles rewrites every {"file": "name"} in template data to the
// generated file's path in the checkout and returns the names it needs.
func localFiles(data json.RawMessage) (json.RawMessage, []string, error) {
	if len(data) == 0 {
		return data, nil, nil
	}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, nil, err
	}
	var names []string
	v = walkFiles(v, func(name string) string {
		names = append(names, name)
		return "./" + mockFilesDir + "/" + name
	})
	out, err := json.Marshal(v)
	return out, names, err
}

// walkFiles replaces each file reference ({"file": "x"}, maybe with a
// caption) with fn(x).
func walkFiles(v any, fn func(string) string) any {
	switch t := v.(type) {
	case map[string]any:
		if f, ok := t["file"].(string); ok {
			t["file"] = fn(f)
			return t
		}
		for k, x := range t {
			t[k] = walkFiles(x, fn)
		}
	case []any:
		for i, x := range t {
			t[i] = walkFiles(x, fn)
		}
	}
	return v
}

// postArgs builds `cadenza post` for one round of an artifact: a new thread
// for the first round, the same thread after.
func postArgs(a Artifact, round int, thread, dataJSON string, review bool) []string {
	r := a.Rounds[round]
	args := []string{"post"}
	if a.Template == "" {
		for _, f := range r.Files {
			args = append(args, "./"+mockFilesDir+"/"+f)
		}
	}
	args = append(args, "--title", a.Title)
	if a.Template != "" {
		args = append(args, "--template", a.Template)
		if dataJSON != "" {
			args = append(args, "--data", dataJSON)
		}
	}
	if r.Summary != "" {
		args = append(args, "--summary", r.Summary)
	}
	if thread == "" {
		args = append(args, "--new")
	} else {
		args = append(args, "--thread", thread)
	}
	if review {
		args = append(args, "--review")
	}
	return args
}

// askArgs builds `cadenza ask` about a post.
func askArgs(q Ask, thread, post string) []string {
	args := []string{"ask", q.Text, "--thread", thread, "--about", post}
	for _, c := range q.Choices {
		args = append(args, "--choice", c)
	}
	if q.Waiting {
		args = append(args, "--waiting")
	}
	return args
}
