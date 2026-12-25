package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// tab is the old release's web app, open in a real browser while the server
// is replaced. A script holds it; the two talk in lines of JSON.
type tab struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	lines  *bufio.Scanner
	asked  question
	canvas string
}

const tabDraft = "Viết trong tab cũ trước lúc nâng cấp."

// openTab opens an artifact with a question, a half-written canvas and the
// library in the old web app. Without a script it does nothing.
func (r *run) openTab(ctx context.Context) (*tab, error) {
	if r.tab == "" {
		r.report.say("not tried: the old web app in an open tab (no browser)")
		return nil, nil
	}
	who := r.people[0]
	a := who.agents[0]
	post := r.do(ctx, a.key, "POST", "/posts", obj{"title": "Tab cũ hỏi", "summary": "Mở sẵn trước lúc nâng cấp", "new_thread": true, "retry_id": "tab",
		"attachments": []obj{{"template": "progress", "data": obj{"summary": "Đang mở"}}}})
	q := r.do(ctx, a.key, "POST", "/questions", obj{"thread_id": post.str("thread"), "post_id": post.str("post"), "text": "Chọn gì?", "choices": []string{"Trái", "Phải"}, "retry_id": "tab-ask"})
	t := &tab{asked: question{who: who, agent: a, id: q.str("question"), choice: "Phải", thread: post.str("thread")}}
	t.canvas = r.write(ctx, who, "", "Canvas trong tab cũ", "Bản một.")
	// An agent that reads a canvas makes a version of what is being typed: the look before the upgrade must not.
	r.do(ctx, who.token, "POST", "/artifacts/"+t.canvas+"/access", obj{"rule": "owner", "hidden": true})
	t.cmd = exec.CommandContext(ctx, "node", r.tab, r.host.url(), t.asked.thread, t.canvas, tabDraft) //nolint:gosec // our own script
	t.cmd.Env = append(os.Environ(), "CADENZA_REHEARSAL_TOKEN="+who.token)
	t.cmd.Stderr = os.Stderr
	var err error
	if t.in, err = t.cmd.StdinPipe(); err != nil {
		return nil, err
	}
	out, err := t.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	t.lines = bufio.NewScanner(out)
	if err := t.cmd.Start(); err != nil {
		return nil, err
	}
	if line, err := t.read(); err != nil || line.str("step") != "open" {
		t.close()
		return nil, fmt.Errorf("open the old web app: %v %w", line, err)
	}
	return t, nil
}

func (t *tab) read() (obj, error) {
	if !t.lines.Scan() {
		return nil, errors.Join(errors.New("the browser script ended"), t.lines.Err())
	}
	var line obj
	return line, json.Unmarshal(t.lines.Bytes(), &line)
}

func (t *tab) close() {
	if t != nil {
		_ = t.in.Close()
		_ = t.cmd.Wait()
	}
}

// goOn lets the script use the tab again and reports each step, then checks
// that what was sent arrived.
func (t *tab) goOn(ctx context.Context, r *run) {
	if t == nil {
		return
	}
	if _, err := io.WriteString(t.in, "go\n"); r.report.failed(err, "go on in the old tab") {
		return
	}
	for {
		line, err := t.read()
		if r.report.failed(err, "the old tab") || line.str("step") == "end" {
			break
		}
		r.report.check(line["ok"] == true, "old tab: %s %s", line.str("step"), line.str("detail"))
	}
	got := r.do(ctx, t.asked.agent.key, "GET", "/questions/"+t.asked.id+"/wait", nil)
	r.report.check(got.sub("answer").str("choice") == t.asked.choice, "an answer sent from the old tab reaches the agent (%s)", got.str("status"))
	posts := r.do(ctx, t.asked.who.token, "GET", "/threads/"+t.canvas, nil).list("posts")
	r.report.check(len(posts) > 0 && strings.HasSuffix(strings.TrimSpace(posts[len(posts)-1].str("summary")), tabDraft+" Và sau đó."), "text typed in the old tab before and after the upgrade is published whole")
}
