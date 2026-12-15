package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/library"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// writes are the calls that continue vm0's thread, as the intruder.
func writes(g *guarded) map[string]func(t *testing.T) int {
	return map[string]func(t *testing.T) int{
		"post": func(t *testing.T) int { c, _ := g.call(t, "POST", "/v1/posts", g.intruder, postBody(g), nil); return c },
		"ask": func(t *testing.T) int {
			c, _ := g.call(t, "POST", "/v1/questions", g.intruder, askBody(g), nil)
			return c
		},
		"ask --replaces": func(t *testing.T) int {
			c, _ := g.call(t, "POST", "/v1/questions", g.intruder, spec.AskInput{Text: "x", Replaces: g.question, RetryID: "qr"}, nil)
			return c
		},
		"done": func(t *testing.T) int {
			c, _ := g.call(t, "POST", "/v1/threads/"+g.thread+"/done", g.intruder, spec.DoneInput{}, nil)
			return c
		},
		"reply": func(t *testing.T) int {
			c, _ := g.call(t, "POST", "/v1/replies/"+g.note+"/agent-reply", g.intruder, spec.AgentReplyInput{Text: "mine"}, nil)
			return c
		},
		"wait": func(t *testing.T) int {
			c, _ := g.call(t, "GET", "/v1/questions/"+g.question+"/wait?timeout=0", g.intruder, nil, nil)
			return c
		},
		"ack": func(t *testing.T) int {
			c, _ := g.call(t, "POST", "/v1/responses/ack", g.intruder, ackBody(g), nil)
			return c
		},
	}
}

// Reading never implies writing: a session with a read grant reads vm0's
// thread but can't post, ask, finish, reply, wait or acknowledge in it.
func TestAReadGrantNeverWrites(t *testing.T) {
	g := newGuarded(t)
	g.mustCall(t, "POST", "/v1/grants", g.owner, spec.GrantInput{ArtifactID: g.thread, Scope: spec.ScopeSession, SubjectID: g.intruderID}, nil)
	g.mustCall(t, "GET", "/v1/artifacts/"+g.thread, g.intruder, nil, nil)
	for name, call := range writes(g) {
		if code := call(t); code != http.StatusForbidden && code != http.StatusNotFound {
			t.Errorf("%s with a read grant: %d", name, code)
		}
	}
}

// At level 2 another session on vm0 reads the live session's thread but
// can't write to it; after /clear (the holder idle for AdoptAfterIdle) the
// same agent's new session continues it and takes its undelivered replies.
func TestSameMachineCantTakeOverALiveThread(t *testing.T) {
	g := newGuarded(t)
	neighbourKey, _ := g.Session(t, g.vm0, "neighbour")
	g.mustCall(t, "GET", "/v1/artifacts/"+g.thread, neighbourKey, nil, nil)
	g.intruder = neighbourKey
	for name, call := range writes(g) {
		if code := call(t); code != http.StatusForbidden && code != http.StatusNotFound {
			t.Errorf("%s into a live session's thread: %d", name, code)
		}
	}
	var mine spec.ResponsesOutput
	g.mustCall(t, "GET", "/v1/responses", g.author, nil, &mine)
	if len(mine.Items) != 1 {
		t.Fatalf("the note stays with the live session: %+v", mine.Items)
	}
	g.Clock.Advance(library.AdoptAfterIdle)
	var out spec.ShowOutput
	g.mustCall(t, "POST", "/v1/posts", neighbourKey, postBody(g), &out)
	if out.ThreadID != g.thread {
		t.Fatalf("after /clear the post continues the thread: %+v", out)
	}
	var moved spec.ResponsesOutput
	g.mustCall(t, "GET", "/v1/responses", neighbourKey, nil, &moved)
	if len(moved.Items) != 1 {
		t.Fatalf("the adopting session receives the undelivered note: %+v", moved.Items)
	}
}
