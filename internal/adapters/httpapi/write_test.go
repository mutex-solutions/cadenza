package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// writes are the calls that continue vm0's thread, as the intruder.
func writes(g *guarded) map[string]func(t *testing.T) int {
	return map[string]func(t *testing.T) int{
		"post": func(t *testing.T) int {
			c, _ := g.call(t, "POST", "/api/v1/posts", g.intruder, postBody(g), nil)
			return c
		},
		"ask": func(t *testing.T) int {
			c, _ := g.call(t, "POST", "/api/v1/questions", g.intruder, askBody(g), nil)
			return c
		},
		"ask --replaces": func(t *testing.T) int {
			c, _ := g.call(t, "POST", "/api/v1/questions", g.intruder, spec.AskInput{Why: "test reason", IfYes: "go on", IfNo: "stop", Text: "x", Replaces: g.question, RetryID: "qr"}, nil)
			return c
		},
		"done": func(t *testing.T) int {
			c, _ := g.call(t, "POST", "/api/v1/threads/"+g.thread+"/done", g.intruder, spec.DoneInput{}, nil)
			return c
		},
		"reply": func(t *testing.T) int {
			c, _ := g.call(t, "POST", "/api/v1/replies/"+g.note+"/agent-reply", g.intruder, spec.AgentReplyInput{Text: "mine"}, nil)
			return c
		},
		"wait": func(t *testing.T) int {
			c, _ := g.call(t, "GET", "/api/v1/questions/"+g.question+"/wait?timeout=0", g.intruder, nil, nil)
			return c
		},
		"ack": func(t *testing.T) int {
			c, _ := g.call(t, "POST", "/api/v1/responses/ack", g.intruder, ackBody(g), nil)
			return c
		},
	}
}

// Reading never implies writing: a session with a read grant reads vm0's
// thread but can't post, ask, finish, reply, wait or acknowledge in it.
func TestAReadGrantNeverWrites(t *testing.T) {
	g := newGuarded(t)
	g.mustCall(t, "POST", "/api/v1/grants", g.owner, spec.GrantInput{ArtifactID: g.thread, Scope: spec.ScopeSession, SubjectID: g.intruderID}, nil)
	g.mustCall(t, "GET", "/api/v1/artifacts/"+g.thread, g.intruder, nil, nil)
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
	g.mustCall(t, "GET", "/api/v1/artifacts/"+g.thread, neighbourKey, nil, nil)
	g.intruder = neighbourKey
	for name, call := range writes(g) {
		if code := call(t); code != http.StatusForbidden && code != http.StatusNotFound {
			t.Errorf("%s into a live session's thread: %d", name, code)
		}
	}
	var mine spec.ResponsesOutput
	g.mustCall(t, "GET", "/api/v1/responses", g.author, nil, &mine)
	if len(mine.Items) != 1 {
		t.Fatalf("the note stays with the live session: %+v", mine.Items)
	}
	g.Clock.Advance(library.AdoptAfterIdle)
	var out spec.ShowOutput
	g.mustCall(t, "POST", "/api/v1/posts", neighbourKey, postBody(g), &out)
	if out.ThreadID != g.thread {
		t.Fatalf("after /clear the post continues the thread: %+v", out)
	}
	var moved spec.ResponsesOutput
	g.mustCall(t, "GET", "/api/v1/responses", neighbourKey, nil, &moved)
	if len(moved.Items) != 1 {
		t.Fatalf("the adopting session receives the undelivered note: %+v", moved.Items)
	}
}

// A session that could take a thread over (the same agent after /clear) may
// not just wait on its question: the answer would go to it while the thread
// stays with the old session. It posts or asks first, which moves the thread.
func TestWaitDoesNotSkipAdoption(t *testing.T) {
	g := newGuarded(t)
	g.Clock.Advance(library.AdoptAfterIdle)
	successor := g.sessionOnVM0(t)
	wait := "/api/v1/questions/" + g.question + "/wait?timeout=0"
	if code, e := g.call(t, "GET", wait, successor, nil, nil); code != http.StatusForbidden {
		t.Fatalf("wait before taking the thread over: %d %+v", code, e)
	}
	g.mustCall(t, "POST", "/api/v1/posts", successor, postBody(g), nil)
	g.mustCall(t, "GET", wait, successor, nil, nil)
	if code, _ := g.call(t, "GET", wait, g.author, nil, nil); code != http.StatusForbidden {
		t.Fatalf("the old session no longer holds the thread: %d", code)
	}
}

// Fable's probe: the owner hides vm0's thread (or sets it to Only you) and
// revokes its session; a new session of the same agent on vm0 can't take
// it over, and doesn't see it listed. The owner has to lift the setting.
func TestAdoptionNeedsThePolicy(t *testing.T) {
	for _, set := range []spec.ArtifactAccessInput{{Hidden: true}, {Rule: spec.RuleOwnerOnly}} {
		g := newGuarded(t)
		g.mustCall(t, "POST", "/api/v1/artifacts/"+g.thread+"/access", g.owner, set, nil)
		g.mustCall(t, "DELETE", "/api/v1/sessions/"+g.authorID, g.owner, nil, nil)
		successor := g.sessionOnVM0(t)
		code, _ := g.call(t, "POST", "/api/v1/posts", successor, postBody(g), nil)
		if want := http.StatusNotFound; set.Hidden && code != want {
			t.Fatalf("hidden: post by a successor %d, want %d", code, want)
		}
		if code < 400 {
			t.Fatalf("%+v: a successor took the thread over (%d)", set, code)
		}
		var list spec.ThreadList
		g.mustCall(t, "GET", "/api/v1/threads", successor, nil, &list)
		if len(list.Threads) != 0 {
			t.Fatalf("%+v: listed to a successor: %+v", set, list.Threads)
		}
		g.mustCall(t, "POST", "/api/v1/artifacts/"+g.thread+"/access", g.owner, spec.ArtifactAccessInput{Rule: spec.RuleFollow}, nil)
		g.mustCall(t, "POST", "/api/v1/posts", successor, postBody(g), nil) // lifted: the successor continues
	}
}
