package harness

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/bench/sqlcount"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Stop the live stream on its first flush rather than waiting for a heartbeat.
type streamRecorder struct {
	*httptest.ResponseRecorder
	stop context.CancelFunc
}

func (s streamRecorder) Flush() { s.ResponseRecorder.Flush(); s.stop() }

type tracedCall struct {
	sqlcount.Call
	mu  sync.Mutex
	log []sqlcount.Execution
}

func traceCall() *tracedCall {
	c := new(tracedCall)
	c.Trace = func(e sqlcount.Execution) {
		c.mu.Lock()
		c.log = append(c.log, e)
		c.mu.Unlock()
	}
	return c
}

func (c *tracedCall) executions() []sqlcount.Execution {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.log)
}

func statementName(sql string) string {
	fields := strings.Fields(sql)
	if len(fields) > 2 && fields[0] == "--" && fields[1] == "name:" {
		return fields[2]
	}
	return strings.Join(fields, " ")
}

func logSQL(t *testing.T, name string, call *tracedCall) int {
	repeats := 0
	var names []string
	for _, e := range call.executions() {
		q := statementName(e.SQL)
		if e.Repeated {
			repeats++
			q = "*" + q
		}
		if e.NoRowsAffected {
			q = "~" + q
		}
		names = append(names, q)
	}
	t.Logf("SQL %s %d %d %s", name, call.Statements(), repeats, strings.Join(names, " | "))
	return repeats
}

type routeKeys struct{ agent, machine, artifact, copyID, item, host string }

// Use distinct drafts and questions for calls that consume their targets.
func (p readProbe) probeRoutes(t *testing.T, people []sharingAccount, k routeKeys, postgres bool) {
	owner, member := people[0], people[1]
	p.t = t
	draft := func() string {
		var d spec.DraftOutput
		p.post(owner.token, "drafts", spec.DraftInput{Title: "A note", Body: canvasBody}, &d)
		return d.ID
	}
	show := spec.ShowInput{Title: "Round", NewThread: true, RetryID: "fixture-post", Attachments: []spec.Attachment{{Template: "progress", Data: []byte(`{"summary":"Ready"}`)}}}
	var post spec.ShowOutput
	p.post(k.agent, "posts", show, &post)
	show.RetryID = "probe-post"
	ask := spec.AskInput{ThreadID: post.ThreadID, Text: "Ready?", Why: "next step", IfYes: "continue", IfNo: "stop", RetryID: "probe-question"}
	question := func(key string) string {
		in := ask
		in.RetryID = key
		var q spec.AskOutput
		p.post(k.agent, "questions", in, &q)
		return q.QuestionID
	}
	var pair spec.PairStartOutput
	p.post("", "pair", spec.PairStartInput{Hostname: "desk"}, &pair)
	var session spec.SessionKeyOutput
	p.post(k.machine, "sessions", spec.SessionKeyInput{Agent: "codex", AgentSessionID: "temporary"}, &session)
	ids := map[string]string{
		"person": member.id, "shared-copy": k.item, "shared-title": k.item, "copy-readers": k.copyID, "share-host-can": k.host,
		"artifact-rename": k.artifact, "thread-read": k.artifact, "star": k.artifact, "unstar": k.artifact, "note-save": k.artifact,
		"draft": draft(), "draft-discard": draft(), "draft-publish": draft(), "pair-poll": pair.PairID,
		"wait": question("wait"), "answer": question("answer"), "dismiss": question("dismiss"), "post-answers": post.PostID,
		"draw": post.ThreadID, "thread-status": post.ThreadID, "artifact-export": k.artifact,
	}
	bodies := map[string]any{
		"artifact-rename": spec.RenameArtifactInput{Title: "Notes"}, "draft-save": spec.DraftInput{Title: "A note", Body: canvasBody},
		"access-level": spec.AccessLevelInput{Level: 4}, "pair-start": spec.PairStartInput{Hostname: "probe"},
		"note-save": spec.NoteSaveInput{BaseVersion: 2, Body: canvasBody + "new"}, "account-import": struct{}{},
		"pair-poll": spec.PairPollInput{Secret: pair.Secret}, "pair-approve": spec.PairApproveInput{Code: pair.Code, Name: "laptop"},
		"session-key": spec.SessionKeyInput{Agent: "codex", AgentSessionID: "probe"},
		"post":        show, "ask": ask, "answer": spec.AnswerInput{Text: "Ready"}, "withdraw": spec.WithdrawInput{IDs: []string{question("withdraw")}},
		"thread-status": spec.ThreadStatusInput{Status: "active"}, "add-reply": spec.ReplyInput{PostID: post.PostID, Kind: spec.ReplyNote, Text: "Nice"},
	}
	for _, e := range spec.Endpoints {
		t.Run(e.Name, func(t *testing.T) {
			token := owner.token
			switch e.Auth {
			case spec.AuthMachine:
				token = k.machine
			case spec.AuthNone, spec.AuthHostKey:
				token = ""
			case spec.AuthSession:
				token = k.agent
			}
			switch e.Name {
			case "shared-copy", "shared-title":
				token = member.token
			case "session-end":
				token = session.SessionKey
			case "logout", "account-delete":
				token = ""
			}
			target := ids[e.Name]
			if target == "" {
				target = "missing"
				if e.Method == "GET" {
					target = k.artifact
				}
			}
			path := strings.NewReplacer("{id}", target, "{sha256}", strings.Repeat("a", 64), "{person}", member.id, "{category}", "appearance", "{name}", "progress", "{kind}", "template", "{code}", "missing").Replace(e.Path)
			if strings.HasSuffix(path, "/wait") || e.Name == "post-answers" {
				path += "?timeout=0"
			}
			body := e.Input
			if v, ok := bodies[e.Name]; ok {
				body = v
			}
			checkRoute(t, p.h, e, Call{Method: e.Method, Path: path, Body: body, Token: token}, postgres)
			checkMemberRefused(t, p.h, e, Call{Method: e.Method, Path: path, Body: body, Token: member.token})
		})
	}
}

// checkMemberRefused: who is no admin is refused an admin route by the sign-in alone.
func checkMemberRefused(t *testing.T, h http.Handler, e spec.Endpoint, request Call) {
	if e.Guard != spec.GuardAdmin {
		return
	}
	call := traceCall()
	r, err := newRequest(sqlcount.WithCall(t.Context(), &call.Call), "", request)
	if err != nil {
		t.Fatal(err)
	}
	r.RemoteAddr = "127.0.0.1:40000"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusForbidden || call.Statements() > 2 {
		t.Errorf("a member: status %d, %d statements; want status 403, at most 2", rec.Code, call.Statements())
	}
}

func checkRoute(t *testing.T, h http.Handler, e spec.Endpoint, request Call, postgres bool) {
	name := e.Name
	limit, ok := routeLimits[name]
	if !ok {
		t.Fatal("missing SQL budget")
	}
	call := traceCall()
	ctx, stop := context.WithCancel(sqlcount.WithCall(t.Context(), &call.Call))
	defer stop()
	r, err := newRequest(ctx, "", request)
	if err != nil {
		t.Fatal(err)
	}
	r.RemoteAddr = "127.0.0.1:40000"
	rec := httptest.NewRecorder()
	var w http.ResponseWriter = rec
	if name == "events-stream" {
		w = streamRecorder{rec, stop}
	}
	h.ServeHTTP(w, r)
	repeats := logSQL(t, name, call)
	t.Logf("ROUTE %s %d %d %d", name, rec.Code, call.Statements(), repeats)

	maxSQL := limit.sqlite
	if postgres {
		maxSQL = limit.postgres
	}
	if lookedAtLast[name] {
		maxSQL++
	}
	if rec.Code != limit.status || call.Statements() > maxSQL {
		t.Errorf("%s: status %d, %d statements; want status %d, at most %d", name, rec.Code, call.Statements(), limit.status, maxSQL)
	}
	if repeats > 0 && !allowedRepeats(name, call, postgres) {
		t.Errorf("%s: %d repeated statements", name, repeats)
	}
	if e.Guard == spec.GuardAdmin && e.Method == http.MethodGet {
		if all := call.executions(); statementName(all[len(all)-1].SQL) != "GetAccount" {
			t.Errorf("%s: the account is not the last thing read before the answer", name)
		}
	}
}

// Exact exceptions, once each. Keep the checks under lock, the re-read
// after a write or remote call, and the retry after adopting an old owner.
func allowedRepeats(name string, call *tracedCall, postgres bool) bool {
	allowed := map[string]bool{"GetAccount": lookedAtLast[name]}
	switch name {
	case "done", "archive":
		allowed["CountLiveSessions"] = true
		if postgres {
			allowed["LockSessionRequests"] = true
			allowed["LockAndGetThread"] = true
		} else {
			allowed["GetThread"] = true
		}
	case "withdraw":
		allowed["GetQuestion"] = true
	case "answer":
		allowed["GetQuestion"] = true
		allowed["GetThread"] = true
	case "add-reply":
		allowed["GetThread"] = true
		allowed["GetPost"] = true
		allowed["ListAttachments"] = true
	case "star", "unstar", "thread-read":
		allowed["GetThread"] = true
	case "draft-publish":
		allowed["GetDraft"] = true
	case "copy-readers":
		allowed["GetSent"] = true
	case "people-set":
		allowed["GetProfile"] = true
	case "artifact-people": // Check access again before returning the roster.
		allowed["PolicyRows"] = true
		allowed["GetThreadRow"] = true
	case "invite-link-create", "passkey-add-start", "account-export", "account-suspend", "account-remove", "account-quota", "account-handle-remove", "invite-revoke", "invites-allow", "person-always", "person-block", "invite-claim",
		"invite-link-end", "report-decide", "reports", "report-view",
		"signin-settings-set", "signin-settings-change",
		"pair-approve":
		allowed["GetAccount"] = true
	}
	for _, e := range call.executions() {
		if e.Repeated {
			q := statementName(e.SQL)
			if !allowed[q] {
				return false
			}
			delete(allowed, q)
		}
	}
	return true
}
