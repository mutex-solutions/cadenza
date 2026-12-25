package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
)

// oldApp is the release's own canvas editor, run without its screen by
// client/e2e/src/rehearsal/old-editor.ts: a line of JSON for each job, and one back.
type oldApp struct {
	cmd   *exec.Cmd
	in    io.WriteCloser
	lines *bufio.Scanner
}

// afterUpgrade is what somebody with the old app does where others have an app of today.
var afterUpgrade = []string{
	"writes in a canvas at rest", "goes on with what today's app is writing", "saves while today's app is writing", "publishes text made from an earlier version",
	"makes a canvas today's app goes on with", "discards what today's app was writing", "publishes a new canvas that is only for its owner",
}

func (r *run) startOldApp(ctx context.Context) (*oldApp, error) {
	//nolint:gosec // our own script
	cmd := exec.CommandContext(ctx, "node", "--no-warnings", "--experimental-transform-types", r.editors, r.host.url(), r.oldEditor)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	a := &oldApp{cmd: cmd, in: in, lines: bufio.NewScanner(out)}
	a.lines.Buffer(nil, 1<<20)
	return a, cmd.Start()
}

func (a *oldApp) close() {
	_ = a.in.Close()
	_ = a.cmd.Wait()
}

func (a *oldApp) run(job obj) (obj, error) {
	line, err := json.Marshal(job)
	if err != nil {
		return nil, err
	}
	if _, err := a.in.Write(append(line, '\n')); err != nil {
		return nil, err
	}
	if !a.lines.Scan() {
		return nil, errors.Join(errors.New("the script ended"), a.lines.Err())
	}
	var out obj
	return out, json.Unmarshal(a.lines.Bytes(), &out)
}

// goOnWithTheOldApp publishes the drafts from before with the old app, and
// uses it beside an app of today on the same canvases.
func (r *run) goOnWithTheOldApp(ctx context.Context, notes []*note) {
	a, err := r.startOldApp(ctx)
	if r.report.failed(err, "start the old app's editor") {
		return
	}
	defer a.close()
	published, wanted := 0, 0
	for _, n := range slices.Clone(notes) {
		for _, d := range []draft{n.unsent, n.other} {
			if d.id == "" {
				continue
			}
			wanted++
			if r.oldAppDoes(a, n.who, obj{"scenario": "goes on with a draft from before", "name": n.name, "artifact": d.artifact, "draft": d.id, "body": d.body, "archived": n.archived}) {
				r.wroteOver(n.who, d.body)
				published++
			}
		}
	}
	r.report.check(wanted > 0 && published == wanted, "the old app: %d of %d drafts from before are opened, written on and published", published, wanted)
	for i, who := range r.people {
		if i%3 != 2 {
			continue
		}
		for _, does := range afterUpgrade {
			if r.oldAppDoes(a, who, obj{"scenario": does, "name": "App cũ, app mới: " + does}) {
				r.report.say("ok: the old app of %s %s", who.key, does)
			}
		}
	}
}

func (r *run) oldAppDoes(a *oldApp, who *person, job obj) bool {
	job["token"], job["agent"] = who.token, who.agents[0].key
	out, err := a.run(job)
	if r.report.failed(err, "the old app's editor") {
		return false
	}
	if out["ok"] != true {
		r.report.problem("the old app %s (%s): %s", job.str("scenario"), job.str("name"), out.str("detail"))
		return false
	}
	wrote, _ := out["wrote"].([]any)
	for _, w := range wrote {
		r.wroteText(who, show(w))
	}
	made, _ := out["artifacts"].([]any)
	for _, id := range made {
		r.notes = append(r.notes, &note{who: who, id: show(id)})
	}
	return true
}
