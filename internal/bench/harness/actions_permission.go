package harness

import (
	"context"
	"fmt"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// openableRequests is how many artifacts the probe asks for, round robin:
// the session limit (5 open requests), so later calls merge into open ones.
const openableRequests = 5

// permissionActions are who-can-read-what: agents listing, reading and
// asking for artifacts, the file check, and the owner's access settings.
// Every agent read pays for the permission check, so these keep it cheap.
func permissionActions() []Action {
	return []Action{
		agentAction("artifacts", "artifacts", 0.3, func(_ *World, a agent, _ string, _ int) Call {
			return Call{Method: "GET", Path: "/v1/artifacts", Token: a.key}
		}),
		agentAction("artifact", "artifact", 0.5, func(_ *World, a agent, thread string, _ int) Call {
			return Call{Method: "GET", Path: "/v1/artifacts/" + thread, Token: a.key}
		}),
		{Name: "artifact-request", Endpoint: "artifact-request", Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/v1/artifacts/" + w.thread(i%openableRequests).ID + "/request", Token: w.probe.key,
				Body: spec.OpenRequestInput{Reason: "to match the earlier design"}}
		}},
		{Name: "file-url-agent", Endpoint: "file-url", Setup: openFiles, Call: func(w *World, i int) Call {
			return Call{Method: "GET", Path: "/v1/files/" + w.queue[i%len(w.queue)], Token: w.probe.key}
		}},
		ownerGet("access", "/v1/access", 0.05),
		ownerGet("grants", "/v1/grants", 0.05),
		ownerGet("access-requests", "/v1/access-requests", 0.1),
		ownerGet("mutes", "/v1/mutes", 0),
		{Name: "artifact-access", Endpoint: "artifact-access", Rate: 0.1, Call: func(w *World, i int) Call {
			return Call{Method: "GET", Path: "/v1/artifacts/" + w.thread(i).ID + "/access", Token: w.owner}
		}},
		{Name: "artifact-access-set", Endpoint: "artifact-access-set", Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/v1/artifacts/" + w.fixtureFor(i).id + "/access", Token: w.owner,
				Body: spec.ArtifactAccessInput{Rule: spec.RuleFollow}}
		}},
		{Name: "access-level", Endpoint: "access-level", Call: func(w *World, _ int) Call {
			return Call{Method: "POST", Path: "/v1/access/level", Token: w.owner, Body: spec.AccessLevelInput{Level: spec.LevelSameMachine}}
		}},
		// Grants name live sessions, so each call grants a fresh one.
		{Name: "grant-add", Endpoint: "grant-add", Setup: newSessions, Call: func(w *World, i int) Call {
			return Call{Method: "POST", Path: "/v1/grants", Token: w.owner, Body: spec.GrantInput{ArtifactID: w.thread(i).ID,
				Scope: spec.ScopeSession, SubjectID: w.queue[i%len(w.queue)]}}
		}},
	}
}

// openFiles lets every agent read a sample of library threads that hold
// files (rule: all agents) and queues those files, so the probe's download
// links pass the file check the way an agent's do.
func openFiles(ctx context.Context, w *World, n int) error {
	w.queue = w.queue[:0]
	for i := 0; len(w.queue) < n && i < len(w.m.Threads); i++ {
		id := w.thread(i).ID
		var v spec.ThreadView
		if _, err := w.c.Do(ctx, Call{Method: "GET", Path: "/v1/threads/" + id, Token: w.owner}, &v); err != nil {
			return err
		}
		shas := threadFiles(v)
		if len(shas) == 0 {
			continue
		}
		set := Call{Method: "POST", Path: "/v1/artifacts/" + id + "/access", Token: w.owner, Body: spec.ArtifactAccessInput{Rule: spec.RuleAllAgents}}
		if _, err := w.c.Do(ctx, set, nil); err != nil {
			return err
		}
		w.queue = append(w.queue, shas...)
	}
	if len(w.queue) == 0 {
		return fmt.Errorf("no thread in the sample holds a file")
	}
	return nil
}

// threadFiles are the files attached directly to a thread's posts.
func threadFiles(v spec.ThreadView) []string {
	var out []string
	for _, p := range v.Posts {
		for _, a := range p.Attachments {
			if a.File != nil {
				out = append(out, a.File.SHA256)
			}
		}
	}
	return out
}
