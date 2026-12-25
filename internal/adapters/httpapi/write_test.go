package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/spec"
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

// At level 2 another session on vm0 reads the first session's thread but
// can't write to it, however long the first one is idle: after /clear the
// same agent's new session is told how to ask, and gets nothing that waited.
func TestANewSessionOnTheMachineCantContinueAThread(t *testing.T) {
	g := newGuarded(t)
	neighbourKey, _ := g.Session(t, g.vm0, "neighbour")
	g.mustCall(t, "GET", "/api/v1/artifacts/"+g.thread, neighbourKey, nil, nil)
	g.intruder = neighbourKey
	for _, idle := range []time.Duration{0, 24 * time.Hour} {
		g.Clock.Advance(idle)
		for name, call := range writes(g) {
			if code := call(t); code != http.StatusForbidden && code != http.StatusNotFound {
				t.Errorf("%s into another session's thread, %s idle: %d", name, idle, code)
			}
		}
		code, e := g.call(t, "POST", "/api/v1/posts", neighbourKey, postBody(g), nil)
		if code != http.StatusForbidden || !strings.Contains(e.Fix, "cadenza open "+g.thread+" --edit") {
			t.Fatalf("a post, %s idle: %d %+v", idle, code, e)
		}
		var mine, theirs spec.ResponsesOutput
		g.mustCall(t, "GET", "/api/v1/responses", neighbourKey, nil, &theirs)
		g.mustCall(t, "GET", "/api/v1/responses", g.author, nil, &mine)
		if len(mine.Items) != 1 || len(theirs.Items) != 0 {
			t.Fatalf("the note stays with the session it was for: %+v, the new session got %+v", mine.Items, theirs.Items)
		}
	}
}

// A new session can't wait on the first session's question either.
func TestANewSessionCantWaitOnAnothersQuestion(t *testing.T) {
	g := newGuarded(t)
	g.Clock.Advance(24 * time.Hour)
	successor := g.sessionOnVM0(t)
	wait := "/api/v1/questions/" + g.question + "/wait?timeout=0"
	if code, e := g.call(t, "GET", wait, successor, nil, nil); code != http.StatusForbidden {
		t.Fatalf("wait on another session's question: %d %+v", code, e)
	}
	g.mustCall(t, "GET", wait, g.author, nil, nil)
	// Allowed to edit, it posts a version; the question stays with the session
	// that asked it.
	var all spec.SessionList
	g.mustCall(t, "GET", "/api/v1/sessions", g.owner, nil, &all)
	var id string
	for _, s := range all.Sessions {
		if s.ID != g.authorID && s.Machine == "vm0" {
			id = s.ID
		}
	}
	g.mustCall(t, "POST", "/api/v1/grants", g.owner, spec.GrantInput{ArtifactID: g.thread, Scope: spec.ScopeSession, SubjectID: id, CanEdit: true}, nil)
	body := postBody(g).(spec.ShowInput)
	body.BaseVersion = 2 // the question the first session asked is a version of its own
	g.mustCall(t, "POST", "/api/v1/posts", successor, body, nil)
	if code, e := g.call(t, "GET", wait, successor, nil, nil); code != http.StatusForbidden || !strings.Contains(e.Fix, "cadenza open "+g.thread) {
		t.Fatalf("an editor's wait on another session's question: %d %+v", code, e)
	}
	g.mustCall(t, "GET", wait, g.author, nil, nil)
}

// The owner hides vm0's thread (or sets it to Only you) and revokes its
// session; a new session of the same agent on vm0 can't post in it and
// doesn't see it listed. With the setting lifted it still can't post: it is
// told to ask.
func TestANewSessionNeverContinuesAThread(t *testing.T) {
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
		code, e := g.call(t, "POST", "/api/v1/posts", successor, postBody(g), nil)
		if code != http.StatusForbidden || !strings.Contains(e.Fix, "--edit") {
			t.Fatalf("%+v lifted: post by a successor %d %+v, want 403 and how to ask", set, code, e)
		}
	}
}
