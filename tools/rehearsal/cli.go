package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// computer is one with the real CLI, paired by cadenza login.
type computer struct {
	name, home string
}

// output is a program's output that can be read while it runs.
type output struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}

func (c *computer) command(ctx context.Context, bin, session string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = c.home
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + c.home, "CADENZA_CONFIG_DIR=" + filepath.Join(c.home, "config"), "CADENZA_NO_GUIDE_REFRESH=1",
		"CADENZA_OUTPUT=json"}
	if session != "" {
		cmd.Env = append(cmd.Env, "CADENZA_SESSION="+session, "CADENZA_AGENT=claude-code")
	}
	return cmd
}

// run runs one command and returns its JSON, its exit code and what it said on stderr.
func (c *computer) run(ctx context.Context, bin, session string, args ...string) (obj, int, string) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := c.command(ctx, bin, session, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var out obj
	_ = json.Unmarshal(stdout.Bytes(), &out)
	if err != nil && cmd.ProcessState == nil {
		return out, -1, err.Error()
	}
	return out, cmd.ProcessState.ExitCode(), stderr.String()
}

// must is run for a command that has to work.
func (r *run) must(ctx context.Context, c *computer, bin, session string, args ...string) obj {
	out, code, stderr := c.run(ctx, bin, session, args...)
	if code != 0 {
		r.report.problem("%s: cadenza %s ended with %d: %s", filepath.Base(filepath.Dir(bin)), clip(strings.Join(args, " "), 60), code, clip(stderr, 300))
	}
	return out
}

var pairingCode = regexp.MustCompile(`Pairing code: (\S+)`)

// login pairs a computer with a release's CLI while its owner types the code into the app.
func (r *run) login(ctx context.Context, bin, name string, who *person) (*computer, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	c := &computer{name: name, home: filepath.Join(r.site.dir, "computers", name)}
	if err := os.MkdirAll(c.home, 0o700); err != nil {
		return nil, err
	}
	cmd := c.command(ctx, bin, "", "login", r.host.url(), "--name", name, "--no-browser")
	var said output
	cmd.Stdout, cmd.Stderr = &said, &said
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	approved := false
	for {
		select {
		case err := <-done:
			if err != nil {
				return nil, fmt.Errorf("cadenza login: %w: %s", err, clip(said.String(), 400))
			}
			return c, nil
		case <-time.After(poll):
		}
		if code := pairingCode.FindStringSubmatch(said.String()); code != nil && !approved {
			approved = true
			r.do(ctx, who.token, "POST", "/pair/approve", obj{"code": code[1], "name": name})
		}
	}
}

const cliSession = "rehearsal-cli"

// fillByCLI posts and asks with the released CLI.
func (r *run) fillByCLI(ctx context.Context) {
	var err error
	if r.cli, err = r.login(ctx, r.oldCLI, "laptop-cli", r.people[0]); r.report.failed(err, "pair the old CLI") {
		return
	}
	for i := range 10 {
		file := filepath.Join(r.cli.home, fmt.Sprintf("kế-hoạch-%d.md", i))
		if r.report.failed(os.WriteFile(file, []byte(text(i)), 0o600), "write a file") {
			return
		}
		post := r.must(ctx, r.cli, r.oldCLI, cliSession, "post", "--title", "Từ dòng lệnh: "+title(i), "--new", file)
		if i%2 == 0 {
			r.must(ctx, r.cli, r.oldCLI, cliSession, "ask", "Tiếp tục chứ?", "--about", post.str("post"), "--choice", "Có", "--choice", "Không")
		}
	}
}

// waitingCLI is a cadenza wait that runs while the server is replaced.
type waitingCLI struct {
	question question
	said     *output
	done     chan error
}

// waitingAgents is how many agents wait for an answer while the server is replaced.
const waitingAgents = 3

func (r *run) startWaiting(ctx context.Context) ([]*waitingCLI, error) {
	var out []*waitingCLI
	for i := range waitingAgents {
		w, err := r.startWait(ctx, fmt.Sprintf("%s-waits-%d", cliSession, i))
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, nil
}

func (r *run) startWait(ctx context.Context, session string) (*waitingCLI, error) {
	post := r.must(ctx, r.cli, r.oldCLI, session, "post", "--title", "Chờ qua lúc nâng cấp", "--new", "--template", "progress", "--data", `{"summary":"đang làm"}`)
	asked := r.must(ctx, r.cli, r.oldCLI, session, "ask", "Đăng luôn?", "--about", post.str("post"), "--choice", "Có", "--choice", "Không")
	w := &waitingCLI{question: question{who: r.people[0], id: asked.str("question"), choice: "Có", thread: post.str("thread")}, said: &output{}, done: make(chan error, 1)}
	cmd := r.cli.command(ctx, r.oldCLI, session, "wait", w.question.id, "--timeout", "10m")
	cmd.Stdout, cmd.Stderr = w.said, w.said
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() { w.done <- cmd.Wait() }()
	return w, nil
}

// finish answers the question and checks that the program that waited prints the answer.
func (w *waitingCLI) finish(ctx context.Context, r *run) {
	select {
	case err := <-w.done:
		r.report.problem("cadenza wait of the old CLI gave up while the server was replaced (%v): %s", err, clip(w.said.String(), 300))
		return
	default:
	}
	r.answer(ctx, w.question)
	select {
	case err := <-w.done:
		r.report.check(err == nil && strings.Contains(w.said.String(), w.question.choice),
			"an old cadenza wait that ran while the server was replaced prints the answer")
	case <-time.After(time.Minute):
		r.report.problem("an old cadenza wait never got its answer: %s", clip(w.said.String(), 300))
	}
}

func (r *run) answer(ctx context.Context, q question) {
	r.do(ctx, q.who.token, "POST", "/questions/"+q.id+"/answer", obj{"choice": q.choice})
}
