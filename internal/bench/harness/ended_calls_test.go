package harness

import (
	"fmt"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// agentCall makes what one call of an agent needs and gives the call: the
// path after /api/v1/, and the body for one that has one.
type agentCall func(w *endedWorld, a endedAgent) (path string, body any)

// agentCalls has every call an agent's session key reaches, by its name in the
// spec, each in the ways that differ in what they check or store. A new call
// in the spec fails TestAnEndedSessionStoresNothing until it stands here.
var agentCalls = map[string]map[string]agentCall{
	"post": {
		"a new artifact": func(_ *endedWorld, _ endedAgent) (string, any) { return "posts", plainPost("") },
		"a version": func(w *endedWorld, a endedAgent) (string, any) {
			return "posts", plainPost(w.posted(a).ThreadID)
		},
	},
	"ask": {
		"about a version": func(w *endedWorld, a endedAgent) (string, any) {
			return "questions", spec.AskInput{PostID: w.posted(a).PostID, Text: "Which?", RetryID: kernel.NewID("r")}
		},
		"by itself": func(*endedWorld, endedAgent) (string, any) {
			return "questions", spec.AskInput{Text: "Which?", Why: "Both work", Choices: []string{"A", "B"}, Title: "Choice", RetryID: kernel.NewID("r")}
		},
	},
	"withdraw": {"": func(w *endedWorld, a endedAgent) (string, any) {
		return "questions/withdraw", spec.WithdrawInput{IDs: []string{w.asked(a, w.posted(a)).QuestionID}}
	}},
	"responses-ack": {"": func(w *endedWorld, a endedAgent) (string, any) {
		return "responses/ack", spec.AckInput{ReplyIDs: []string{w.commented(w.posted(a))}}
	}},
	"reply": {"": func(w *endedWorld, a endedAgent) (string, any) {
		return "replies/" + w.commented(w.posted(a)) + "/agent-reply", spec.AgentReplyInput{Text: "Fixed"}
	}},
	"done": {
		"by id": func(w *endedWorld, a endedAgent) (string, any) {
			return "threads/" + w.posted(a).ThreadID + "/done", spec.DoneInput{Summary: "Ready"}
		},
		"the latest": func(w *endedWorld, a endedAgent) (string, any) {
			w.posted(a)
			return "threads/" + spec.LatestThread + "/done", spec.DoneInput{Summary: "Ready"}
		},
	},
	"archive": {"": func(w *endedWorld, a endedAgent) (string, any) {
		return "threads/" + w.posted(a).ThreadID + "/archive", nil
	}},
	"add-template": {
		"a template": func(w *endedWorld, _ endedAgent) (string, any) {
			w.n++
			return "templates", spec.MakeTemplateInput{Definition: fmt.Appendf(nil,
				`{"name":"memo-%d","use_for":"Memos","guide":"Say it short.","slots":[{"name":"summary","block":"text","required":true}],"example":{"summary":"Hi"}}`, w.n)}
		},
	},
	"upload": {"": func(w *endedWorld, _ endedAgent) (string, any) {
		w.n++
		return "uploads", spec.UploadRequest{Files: []media.FileRef{{Name: "a.txt", Type: "text/plain", Size: 1, SHA256: fmt.Sprintf("%064x", w.n)}}}
	}},
	"artifact-request": {"": func(w *endedWorld, _ endedAgent) (string, any) {
		return "artifacts/" + w.note(w.owner, "Hers") + "/request", spec.OpenRequestInput{Reason: "To read"}
	}},
	"share": {
		"asks first": func(w *endedWorld, a endedAgent) (string, any) {
			w.agentsPublish(false)
			return "artifacts/" + w.posted(a).ThreadID + "/share", spec.AgentShareInput{To: exchangeURL}
		},
		"publishes": func(w *endedWorld, a endedAgent) (string, any) {
			w.agentsPublish(true)
			return "artifacts/" + w.posted(a).ThreadID + "/share", spec.AgentShareInput{To: exchangeURL}
		},
	},
	"shared-comment": {
		"on shared work": func(w *endedWorld, a endedAgent) (string, any) {
			return "shared-artifacts/" + w.sharedNote(a) + "/comments", spec.SharedCommentInput{Text: "Hi"}
		},
		"on its person's note": func(w *endedWorld, a endedAgent) (string, any) {
			return "shared-artifacts/" + w.ownNote(a) + "/comments", spec.SharedCommentInput{Text: "Hi"}
		},
	},
	"shared-note-save": {
		"on shared work": func(w *endedWorld, a endedAgent) (string, any) {
			return "shared-artifacts/" + w.sharedNote(a) + "/note", spec.SharedNoteInput{BaseVersion: 1, Body: new("New")}
		},
		"on its person's note": func(w *endedWorld, a endedAgent) (string, any) {
			return "shared-artifacts/" + w.ownNote(a) + "/note", spec.SharedNoteInput{BaseVersion: 1, Body: new("New")}
		},
	},
	"draw": {"": func(w *endedWorld, a endedAgent) (string, any) {
		id := copyDrawing(w.t, w.p, w.owner)
		w.letsEdit(a, id)
		return "artifacts/" + id + "/draw", spec.DrawInput{BaseVersion: 1, Set: []map[string]any{{"id": "a", "text": "Other"}}}
	}},
	"session-end": {"": func(*endedWorld, endedAgent) (string, any) { return "session", nil }},

	"wait": {"": func(w *endedWorld, a endedAgent) (string, any) {
		return "questions/" + w.asked(a, w.posted(a)).QuestionID + "/wait?timeout=0", nil
	}},
	"post-answers": {"": func(w *endedWorld, a endedAgent) (string, any) {
		p := w.posted(a)
		w.asked(a, p)
		return "posts/" + p.PostID + "/answers?timeout=0", nil
	}},
	"inbox": {"": func(w *endedWorld, a endedAgent) (string, any) {
		w.commented(w.posted(a))
		return "responses", nil
	}},
	"files": {"": func(w *endedWorld, a endedAgent) (string, any) {
		return "replies/" + w.commented(w.posted(a)) + "/files", nil
	}},
	"threads":   {"": func(*endedWorld, endedAgent) (string, any) { return "threads", nil }},
	"templates": {"": func(*endedWorld, endedAgent) (string, any) { return "templates", nil }},
	"template":  {"": func(*endedWorld, endedAgent) (string, any) { return "templates/plan", nil }},
	"file-url": {"": func(w *endedWorld, a endedAgent) (string, any) {
		id := copyDrawing(w.t, w.p, w.owner)
		w.letsEdit(a, id)
		return "files/" + w.fileOf(id), nil
	}},
	"member-file": {"": func(w *endedWorld, a endedAgent) (string, any) {
		id := copyDrawing(w.t, w.p, w.friend)
		w.letsIn(a, id)
		return "artifacts/" + id + "/files/" + w.fileOf(id), nil
	}},
	"artifacts": {"": func(*endedWorld, endedAgent) (string, any) { return "artifacts?originals=true", nil }},
	"artifact": {
		"its person's": func(w *endedWorld, a endedAgent) (string, any) { return "artifacts/" + w.ownNote(a), nil },
		"shared": func(w *endedWorld, a endedAgent) (string, any) {
			return "artifacts/" + w.sharedNote(a) + "?originals=true", nil
		},
	},
	"access-request-wait": {"": func(w *endedWorld, a endedAgent) (string, any) {
		return "access-requests/" + w.requested(a, w.note(w.owner, "Hers")) + "/wait?timeout=0", nil
	}},
	"pictures":      {"": func(*endedWorld, endedAgent) (string, any) { return "pictures", nil }},
	"session-usage": {"": func(*endedWorld, endedAgent) (string, any) { return "session/usage", nil }},
	"hosts":         {"": func(*endedWorld, endedAgent) (string, any) { return "hosts", nil }},
	"share-wait": {"": func(w *endedWorld, a endedAgent) (string, any) {
		w.agentsPublish(false)
		var out spec.AgentShareOutput
		w.p.post(a.key, "artifacts/"+w.posted(a).ThreadID+"/share", spec.AgentShareInput{To: exchangeURL}, &out)
		return "publish-requests/" + out.RequestID + "/wait?timeout=0", nil
	}},
	"artifact-people": {"": func(w *endedWorld, a endedAgent) (string, any) {
		return "artifacts/" + w.posted(a).ThreadID + "/people", nil
	}},
	"trace": {"": func(w *endedWorld, a endedAgent) (string, any) {
		return "artifacts/" + w.posted(a).ThreadID + "/trace", nil
	}},
}

func plainPost(thread string) spec.ShowInput {
	return spec.ShowInput{ThreadID: thread, NewThread: thread == "", Title: "Plan", RetryID: kernel.NewID("r"),
		Attachments: []spec.Attachment{{Template: "progress", Data: []byte(`{"summary":"Ready"}`)}}}
}

func (w *endedWorld) posted(a endedAgent) (out spec.ShowOutput) {
	w.p.post(a.key, "posts", plainPost(""), &out)
	return out
}

func (w *endedWorld) asked(a endedAgent, on spec.ShowOutput) (out spec.AskOutput) {
	w.p.post(a.key, "questions", spec.AskInput{PostID: on.PostID, Text: "Which?", RetryID: kernel.NewID("r")}, &out)
	return out
}

// commented has the owner comment on a version, and gives the comment's id.
func (w *endedWorld) commented(on spec.ShowOutput) string {
	var out spec.ReplyOutput
	w.p.post(w.owner, "replies", spec.ReplyInput{PostID: on.PostID, Kind: spec.ReplyNote, Text: "Shorter"}, &out)
	return out.ReplyID
}

func (w *endedWorld) note(of, title string) string {
	var d spec.Draft
	w.p.post(of, "drafts", spec.DraftInput{Title: title, Body: "text"}, &d)
	var out spec.PublishOutput
	w.p.post(of, "drafts/"+d.ID+"/publish", struct{}{}, &out)
	return out.ArtifactID
}

func (w *endedWorld) letsEdit(a endedAgent, id string) {
	w.p.post(w.owner, "grants", spec.GrantInput{ArtifactID: id, Scope: spec.ScopeSession, SubjectID: a.session, CanEdit: true}, nil)
}

func (w *endedWorld) ownNote(a endedAgent) string {
	id := w.note(w.owner, "Hers")
	w.letsEdit(a, id)
	return id
}

func (w *endedWorld) requested(a endedAgent, id string) string {
	var out spec.OpenRequestOutput
	w.p.post(a.key, "artifacts/"+id+"/request?originals=true", spec.OpenRequestInput{Reason: "To read"}, &out)
	return out.RequestID
}

// letsIn shares the friend's artifact with the owner, who lets the agent in.
func (w *endedWorld) letsIn(a endedAgent, id string) {
	w.p.post(w.friend, "artifacts/"+id+"/people", spec.ShareGiveInput{To: "@reader0", Role: spec.RoleEdit}, nil)
	w.p.post(w.owner, "shared/"+id+"/decide", spec.DecideInput{Decision: "once"}, nil)
	w.p.post(w.owner, "access-requests/"+w.requested(a, id)+"/decide", spec.DecideInput{Decision: spec.DecisionAllow}, nil)
}

func (w *endedWorld) sharedNote(a endedAgent) string {
	id := w.note(w.friend, "Theirs")
	w.letsIn(a, id)
	return id
}

// Every call an agent can make is one of these, and none is left over.
func TestAgentCallsAreTheSpecs(t *testing.T) {
	left := map[string]bool{}
	for name := range agentCalls {
		left[name] = true
	}
	for _, e := range spec.AgentReachable() {
		if !left[e.Name] {
			t.Errorf("%s %s (%s): say in agentCalls how an agent makes this call", e.Method, e.Path, e.Name)
		}
		delete(left, e.Name)
	}
	for name := range left {
		t.Errorf("agentCalls has %s, which no agent can call", name)
	}
}
