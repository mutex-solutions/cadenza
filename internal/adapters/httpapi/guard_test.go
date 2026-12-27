package httpapi_test

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/domain/sharingdomain"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/permission"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// guarded is a library where vm0's agent made a thread with a file, a
// question and an owner's note, and a second thread the owner hid; and an
// agent on macbook, which at the default level may see the first and nothing
// of the hidden one.
type guarded struct {
	*harness
	owner, author, intruder string
	thread, hidden          string
	question, note, file    string
	intruderID, vm0         string
	authorID                string
	asked                   string // a post of the author with a question sent with it
}

func newGuarded(t *testing.T) *guarded {
	h := newHarness(t)
	ctx := context.Background()
	owner, ownerToken := h.Owner(t)
	vm0 := h.Machine(t, "vm0")
	authorKey, a := h.Session(t, vm0, "author")
	intruderKey, intruder := h.Session(t, h.Machine(t, "macbook"), "intruder")
	ref := h.UploadAs(t, a, "shot.webp", media.TypeWebP, []byte("pixels"))
	show, err := h.Library.Show(ctx, a, library.ShowInput{Title: "Checkout", RetryID: "r1", Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	ask, err := h.Library.Ask(ctx, a, library.AskInput{Text: "Keep it?", RetryID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	note, err := h.Library.AddReply(ctx, owner, library.ReplyInput{PostID: show.PostID, Kind: spec.ReplyNote, Text: "nice"})
	if err != nil {
		t.Fatal(err)
	}
	secret, err := h.Library.Show(ctx, a, library.ShowInput{Title: "Secret", NewThread: true, RetryID: "r2", Attachments: []library.AttachmentInput{{File: &ref}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Permission.SetArtifactAccess(ctx, owner, secret.ThreadID, permission.ArtifactAccessInput{Hidden: true}); err != nil {
		t.Fatal(err)
	}
	asking, err := h.Library.Show(ctx, a, library.ShowInput{Title: "Round 2", ThreadID: show.ThreadID, RetryID: "r3",
		Attachments: []library.AttachmentInput{{File: &ref}}, Questions: []library.PostQuestion{{Text: "And this?"}}})
	if err != nil {
		t.Fatal(err)
	}
	g := &guarded{harness: h, owner: ownerToken, author: authorKey, intruder: intruderKey, thread: show.ThreadID,
		hidden: secret.ThreadID, question: ask.QuestionID, note: note.ReplyID, file: ref.SHA256, intruderID: intruder.SessionID, vm0: vm0, authorID: a.SessionID}
	g.asked = asking.PostID
	return g
}

// guardCase calls one endpoint as the intruder and checks it reached nothing.
type guardCase func(t *testing.T, g *guarded)

// denied expects the intruder's call to be refused with one of the statuses.
func denied(method string, path func(*guarded) string, body func(*guarded) any, statuses ...int) guardCase {
	return func(t *testing.T, g *guarded) {
		code, e := g.call(t, method, path(g), g.intruder, body(g), nil)
		for _, s := range statuses {
			if code == s {
				return
			}
		}
		t.Errorf("%s %s: %d %+v, want one of %v", method, path(g), code, e, statuses)
	}
}

// allowed expects the call to succeed: it reaches no artifact content.
func allowed(method, path string, body any) guardCase {
	return func(t *testing.T, g *guarded) { g.mustCall(t, method, path, g.intruder, body, nil) }
}

// agentCases has a case for every endpoint an agent's key can call.
var agentCases = map[string]guardCase{
	"session-usage": allowed("GET", "/api/v1/session/usage", nil),
	"post":          denied("POST", func(g *guarded) string { return "/api/v1/posts" }, postBody, http.StatusForbidden),
	"ask":           denied("POST", func(g *guarded) string { return "/api/v1/questions" }, askBody, http.StatusForbidden),
	"wait":          denied("GET", func(g *guarded) string { return "/api/v1/questions/" + g.question + "/wait?timeout=0" }, noBody, http.StatusForbidden),
	// Another session's questions are not found, as missing ones are.
	"withdraw": func(t *testing.T, g *guarded) {
		for _, id := range []string{g.question, g.asked} {
			denied("POST", func(*guarded) string { return "/api/v1/questions/withdraw" },
				func(*guarded) any { return spec.WithdrawInput{IDs: []string{id}} }, http.StatusNotFound)(t, g)
		}
	},
	"post-answers":  denied("GET", func(g *guarded) string { return "/api/v1/posts/" + g.asked + "/answers?timeout=0" }, noBody, http.StatusNotFound),
	"responses-ack": denied("POST", func(g *guarded) string { return "/api/v1/responses/ack" }, ackBody, http.StatusNotFound),
	"reply": denied("POST", func(g *guarded) string { return "/api/v1/replies/" + g.note + "/agent-reply" },
		func(*guarded) any { return spec.AgentReplyInput{Text: "mine now"} }, http.StatusForbidden),
	// Another session's reply is not found, as a missing one is.
	"files":            denied("GET", func(g *guarded) string { return "/api/v1/replies/" + g.note + "/files" }, noBody, http.StatusNotFound),
	"done":             denied("POST", func(g *guarded) string { return "/api/v1/threads/" + g.thread + "/done" }, func(*guarded) any { return spec.DoneInput{} }, http.StatusForbidden),
	"archive":          denied("POST", func(g *guarded) string { return "/api/v1/threads/" + g.thread + "/archive" }, noBody, http.StatusForbidden),
	"artifact-people":  denied("GET", func(g *guarded) string { return "/api/v1/artifacts/" + g.thread + "/people" }, noBody, http.StatusNotFound),
	"trace":            denied("GET", func(g *guarded) string { return "/api/v1/artifacts/" + g.thread + "/trace" }, noBody, http.StatusNotFound),
	"shared-comment":   denied("POST", func(g *guarded) string { return "/api/v1/shared-artifacts/" + g.thread + "/comments" }, func(*guarded) any { return spec.SharedCommentInput{Text: "hello"} }, http.StatusNotFound),
	"draw":             denied("POST", func(g *guarded) string { return "/api/v1/artifacts/" + g.thread + "/draw" }, func(*guarded) any { return spec.DrawInput{BaseVersion: 1} }, http.StatusForbidden),
	"shared-note-save": denied("POST", func(g *guarded) string { return "/api/v1/shared-artifacts/" + g.thread + "/note" }, func(*guarded) any { return spec.NoteSaveInput{BaseVersion: 1, Body: "hi"} }, http.StatusNotFound),
	"member-file":      denied("GET", func(g *guarded) string { return "/api/v1/artifacts/" + g.thread + "/files/" + g.file }, noBody, http.StatusNotFound),
	"file-url":         denied("GET", func(g *guarded) string { return "/api/v1/files/" + g.file }, noBody, http.StatusNotFound),
	"artifact":         denied("GET", func(g *guarded) string { return "/api/v1/artifacts/" + g.thread }, noBody, http.StatusForbidden),
	"artifact-request": func(t *testing.T, g *guarded) {
		denied("POST", func(g *guarded) string { return "/api/v1/artifacts/" + g.hidden + "/request" }, func(*guarded) any { return spec.OpenRequestInput{} },
			http.StatusNotFound)(t, g)
	},
	"access-request-wait": func(t *testing.T, g *guarded) {
		// Another session's request is not found, as a missing one is.
		_, asker := g.Session(t, g.Machine(t, "laptop"), "asker")
		req, err := g.Library.RequestAccess(context.Background(), asker, g.thread, "", false)
		if err != nil || req.RequestID == "" {
			t.Fatalf("request: %+v %v", req, err)
		}
		denied("GET", func(*guarded) string { return "/api/v1/access-requests/" + req.RequestID + "/wait?timeout=0" }, noBody,
			http.StatusNotFound)(t, g)
	},
	"inbox":     func(t *testing.T, g *guarded) { expectNoItems(t, g) },
	"threads":   func(t *testing.T, g *guarded) { expectNoThreads(t, g) },
	"artifacts": func(t *testing.T, g *guarded) { expectListedOnly(t, g) },
	"hosts":     allowed("GET", "/api/v1/hosts", nil),
	// Sharing what it can't read is refused before any host is looked up:
	// reading never grants publishing, and not reading never lets it ask.
	"share": denied("POST", func(g *guarded) string { return "/api/v1/artifacts/" + g.thread + "/share" },
		func(*guarded) any { return spec.AgentShareInput{To: "Mutex"} }, http.StatusForbidden),
	"share-wait": func(t *testing.T, g *guarded) {
		// Another session's request is not found, as a missing one is.
		_, asker := g.Session(t, g.Machine(t, "laptop"), "sharer")
		ref := g.UploadAs(t, asker, "mine.webp", media.TypeWebP, []byte("mine"))
		own, err := g.Library.Show(context.Background(), asker, library.ShowInput{Title: "Mine", RetryID: "r-share",
			Attachments: []library.AttachmentInput{{File: &ref}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := g.Sharing.AddHost(context.Background(), asker.Owner, sharing.ShareHostInput{URL: "https://team.test", Key: sharingdomain.PrefixHostKey + "k"}); err != nil {
			t.Fatal(err)
		}
		req, err := g.Sharing.AgentShare(context.Background(), asker, own.ThreadID, sharing.AgentShareInput{ToPerson: "@someone"})
		if err != nil || req.RequestID == "" {
			t.Fatalf("share: %+v %v", req, err)
		}
		denied("GET", func(*guarded) string { return "/api/v1/publish-requests/" + req.RequestID + "/wait?timeout=0" }, noBody,
			http.StatusNotFound)(t, g)
	},
	// It ends the caller's own session and no other one.
	"session-end": func(t *testing.T, g *guarded) {
		key, _ := g.Session(t, g.Machine(t, "desk"), "ends")
		g.mustCall(t, "DELETE", "/api/v1/session", key, nil, nil)
		if code, _ := g.call(t, "GET", "/api/v1/threads", key, nil, nil); code != http.StatusUnauthorized {
			t.Errorf("an ended session's key: %d", code)
		}
		g.mustCall(t, "GET", "/api/v1/threads", g.author, nil, nil)
		g.mustCall(t, "GET", "/api/v1/threads", g.intruder, nil, nil)
	},
	"templates": allowed("GET", "/api/v1/templates", nil),
	"template":  allowed("GET", "/api/v1/templates/progress", nil),
	"upload":    allowed("POST", "/api/v1/uploads", spec.UploadRequest{Files: []media.FileRef{{SHA256: sha("new"), Size: 3, Type: media.TypePNG, Name: "a.png"}}}),
	"pictures":  allowed("GET", "/api/v1/pictures", nil),
	"add-template": func(t *testing.T, g *guarded) {
		// The catalog holds templates, not artifacts; a bad definition is refused for its content.
		if code, _ := g.call(t, "POST", "/api/v1/templates", g.intruder, spec.MakeTemplateInput{}, nil); code != http.StatusBadRequest {
			t.Errorf("add-template: %d", code)
		}
	},
}

// Every endpoint an agent can call has a guard and a test that the guard
// holds: from another machine, at the default level, the intruder reaches no
// content of vm0's thread and can't tell the hidden one exists.
func TestEveryAgentEndpointIsGuarded(t *testing.T) {
	g := newGuarded(t)
	for _, e := range spec.AgentReachable() {
		c, ok := agentCases[e.Name]
		if !ok {
			t.Errorf("%s (guard %q) can be called by agents but has no guard test here", e.Name, e.Guard)
			continue
		}
		t.Run(e.Name, func(t *testing.T) { c(t, g) })
	}
}

// The author's own calls go through, so the cases above test the guard and
// not a broken setup.
func TestGuardsLetTheAuthorThrough(t *testing.T) {
	g := newGuarded(t)
	g.mustCall(t, "GET", "/api/v1/files/"+g.file, g.author, nil, nil)
	g.mustCall(t, "GET", "/api/v1/artifacts/"+g.thread, g.author, nil, nil)
	g.mustCall(t, "GET", "/api/v1/artifacts/"+g.hidden, g.author, nil, nil)
	g.mustCall(t, "GET", "/api/v1/questions/"+g.question+"/wait?timeout=0", g.author, nil, nil)
	g.mustCall(t, "GET", "/api/v1/replies/"+g.note+"/files", g.author, nil, nil)
	g.mustCall(t, "POST", "/api/v1/replies/"+g.note+"/agent-reply", g.author, spec.AgentReplyInput{Text: "done"}, nil)
	g.mustCall(t, "GET", "/api/v1/files/"+g.file, g.owner, nil, nil)
}

// Hidden looks exactly like missing: same status, same words.
func TestHiddenLooksMissing(t *testing.T) {
	g := newGuarded(t)
	missing := "t_" + strings.Repeat("a", 26)
	for _, suffix := range []string{"", "/request"} {
		method := "GET"
		var in any
		if suffix != "" {
			method, in = "POST", spec.OpenRequestInput{}
		}
		hc, he := g.call(t, method, "/api/v1/artifacts/"+g.hidden+suffix, g.intruder, in, nil)
		mc, me := g.call(t, method, "/api/v1/artifacts/"+missing+suffix, g.intruder, in, nil)
		he.Message = strings.ReplaceAll(he.Message, g.hidden, "ID")
		me.Message = strings.ReplaceAll(me.Message, missing, "ID")
		if hc != http.StatusNotFound || hc != mc || !reflect.DeepEqual(he, me) {
			t.Errorf("%q: hidden %d %+v, missing %d %+v", suffix, hc, he, mc, me)
		}
	}
}

// No owner call accepts an agent's key.
func TestOwnerEndpointsRefuseAgents(t *testing.T) {
	g := newGuarded(t)
	for _, e := range spec.Endpoints {
		if e.Auth != spec.AuthOwner {
			continue
		}
		path := strings.NewReplacer("{id}", g.thread, "{sha256}", g.file).Replace(e.Path)
		var in any
		if e.Method != "GET" {
			in = map[string]any{}
		}
		if code, _ := g.call(t, e.Method, path, g.author, in, nil); code != http.StatusForbidden {
			t.Errorf("%s with an agent's key: %d, want 403", e.Name, code)
		}
	}
}

func expectNoItems(t *testing.T, g *guarded) {
	var out spec.ResponsesOutput
	g.mustCall(t, "GET", "/api/v1/responses", g.intruder, nil, &out)
	if len(out.Items) != 0 {
		t.Errorf("the intruder received another session's replies: %+v", out.Items)
	}
}

func expectNoThreads(t *testing.T, g *guarded) {
	var out spec.ThreadList
	g.mustCall(t, "GET", "/api/v1/threads", g.intruder, nil, &out)
	if len(out.Threads) != 0 {
		t.Errorf("threads it can't continue were listed: %+v", out.Threads)
	}
}

func expectListedOnly(t *testing.T, g *guarded) {
	var out spec.ArtifactList
	g.mustCall(t, "GET", "/api/v1/artifacts", g.intruder, nil, &out)
	if len(out.Artifacts) != 1 || out.Artifacts[0].ID != g.thread || out.Artifacts[0].Access != spec.AccessAsk {
		t.Errorf("the list must show vm0's thread as ask and never the hidden one: %+v", out.Artifacts)
	}
}

func noBody(*guarded) any { return nil }

func postBody(g *guarded) any {
	return spec.ShowInput{ThreadID: g.thread, Title: "x", RetryID: "rx",
		Attachments: []spec.Attachment{{Template: "progress", Data: []byte(`{"summary":"x"}`)}}}
}

func askBody(g *guarded) any {
	return spec.AskInput{Why: "test reason", IfYes: "go on", IfNo: "stop", ThreadID: g.thread, Text: "x", RetryID: "qx"}
}

func ackBody(g *guarded) any { return spec.AckInput{ReplyIDs: []string{g.note}} }
