package httpapi_test

// Permission rules for links agents make and for accounts beside each other,
// over plain JSON so they don't depend on how a rule is built. A test is
// skipped on a server that doesn't have the feature yet.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

type jsonObj = map[string]any

// raw sends JSON as token and returns the status and the answer's object.
func (h *harness) raw(t *testing.T, method, path, token string, in any) (int, jsonObj) {
	t.Helper()
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, h.srv.URL+path, body)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	out := jsonObj{}
	_ = json.Unmarshal(data, &out)
	return res.StatusCode, out
}

// needs skips the test unless the server names the feature.
func (h *harness) needs(t *testing.T, feature string) {
	t.Helper()
	_, v := h.raw(t, "GET", "/api/v1/version", "", nil)
	if list, _ := v["features"].([]any); !slices.Contains(list, any(feature)) {
		t.Skipf("this server has no %s yet", feature)
	}
}

func wantStatus(t *testing.T, what string, code int, out jsonObj, want ...int) {
	t.Helper()
	if !slices.Contains(want, code) {
		t.Fatalf("%s: got %d %v, want %v", what, code, out, want)
	}
}

// share is the agent publishing an artifact to the world's host.
func (w *world) share(t *testing.T, key, id string, more jsonObj) (int, jsonObj) {
	t.Helper()
	in := jsonObj{"to": "Mutex"}
	for k, v := range more {
		in[k] = v
	}
	return w.home.raw(t, "POST", "/api/v1/artifacts/"+id+"/share", key, in)
}

// links are the public links on the artifact, as the owner's app lists them.
func (w *world) links(t *testing.T, id string) []any {
	t.Helper()
	_, out := w.home.raw(t, "GET", "/api/v1/artifacts/"+id+"/copies", w.owner, nil)
	copies, _ := out["copies"].([]any)
	return copies
}

// An agent makes a public link only to what it can open: seeing the title is
// not enough, a hidden artifact looks missing, and the owner's draft never
// goes out.
func TestAgentsPublishOnlyWhatTheyCanOpen(t *testing.T) {
	w := newWorld(t)
	w.home.needs(t, "agent-publishing")
	other, _ := w.home.Session(t, w.home.Machine(t, "macbook"), "other")
	code, out := w.share(t, other, w.thread, nil)
	wantStatus(t, "an agent that only sees the title", code, out, http.StatusForbidden)

	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/access", w.owner, spec.ArtifactAccessInput{Rule: spec.RuleFollow, Hidden: true}, nil)
	sibling, _ := w.home.Session(t, w.home.Machine(t, "vm0-b"), "sibling")
	code, out = w.share(t, sibling, w.thread, nil)
	wantStatus(t, "a hidden artifact", code, out, http.StatusNotFound)
	if n := len(w.links(t, w.thread)); n != 0 {
		t.Fatalf("%d links were made", n)
	}

	var d spec.DraftOutput
	w.home.mustCall(t, "POST", "/api/v1/drafts", w.owner, spec.DraftInput{Title: "Notes", Body: "public words"}, &d)
	var pub spec.PublishOutput
	w.home.mustCall(t, "POST", "/api/v1/drafts/"+d.ID+"/publish", w.owner, nil, &pub)
	w.home.mustCall(t, "POST", "/api/v1/drafts", w.owner, spec.DraftInput{ArtifactID: pub.ArtifactID, Title: "Notes", Body: "unfinished secret"}, nil)
	w.home.mustCall(t, "POST", "/api/v1/access/level", w.owner, spec.AccessLevelInput{Level: spec.LevelEverything}, nil)
	code, out = w.share(t, other, pub.ArtifactID, nil)
	wantStatus(t, "your canvas at the widest level", code, out, http.StatusOK, http.StatusCreated)
	link, _ := out["link"].(string)
	if _, page := w.page(t, link, ""); !strings.Contains(page, "public words") || strings.Contains(page, "unfinished secret") {
		t.Fatalf("the link must show the published version and never your draft: %s", page)
	}
}

// With the host's switch off an agent asks first; only the owner turns the
// switch; and a no you gave still stands when the switch is on again.
func TestTheSwitchAndYourNoHold(t *testing.T) {
	w := newWorld(t)
	w.home.needs(t, "agent-publishing")
	other, _ := w.home.Session(t, w.home.Machine(t, "macbook"), "other")
	w.home.mustCall(t, "POST", "/api/v1/access/level", w.owner, spec.AccessLevelInput{Level: spec.LevelAllAgents}, nil)
	off, on := false, true
	w.home.mustCall(t, "POST", "/api/v1/share-hosts/"+w.hostID, w.owner, spec.ShareHostSettings{AgentsMayPublish: &off}, nil)
	for _, key := range []string{w.agent, other} {
		code, out := w.home.raw(t, "POST", "/api/v1/share-hosts/"+w.hostID, key, jsonObj{"agents_may_publish": true})
		wantStatus(t, "an agent turning the switch on", code, out, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound)
	}
	code, out := w.share(t, other, w.thread, jsonObj{"reason": "for the team"})
	if code >= 300 || out["status"] != spec.ShareWaiting || len(w.links(t, w.thread)) != 0 {
		t.Fatalf("with the switch off it asks: %d %v", code, out)
	}
	request, _ := out["request_id"].(string)
	w.home.mustCall(t, "POST", "/api/v1/publish-requests/"+request+"/decide", w.owner, spec.DecideInput{Decision: spec.DecisionDeny}, nil)
	w.home.mustCall(t, "POST", "/api/v1/share-hosts/"+w.hostID, w.owner, spec.ShareHostSettings{AgentsMayPublish: &on}, nil)
	code, out = w.share(t, other, w.thread, nil)
	wantStatus(t, "after your no, with the switch on again", code, out, http.StatusForbidden)
	if n := len(w.links(t, w.thread)); n != 0 {
		t.Fatalf("%d links after your no", n)
	}
}

// A send to a person always waits for you, and an agent never changes a link
// you made: not its version and not Keep up to date.
func TestAgentsNeverSendOrChangeYourLinks(t *testing.T) {
	w := newWorld(t)
	w.home.needs(t, "agent-publishing")
	code, out := w.home.raw(t, "POST", "/api/v1/artifacts/"+w.thread+"/share", w.agent, jsonObj{"to_person": "@bao", "host": "Mutex"})
	if code >= 300 || out["status"] != spec.ShareWaiting || len(w.shared(t, w.bao)) != 0 {
		t.Fatalf("a send to a person waits: %d %v", code, out)
	}
	yours := w.publishChecked(t)
	w.post(t, "Checkout redesign v2", w.thread)
	code, out = w.share(t, w.agent, w.thread, jsonObj{"sync": true})
	wantStatus(t, "the agent's own link beside yours", code, out, http.StatusOK, http.StatusCreated)
	for _, c := range w.links(t, w.thread) {
		c := c.(jsonObj)
		if c["id"] == yours.ID && (c["sync"] != yours.Sync || c["version"] != float64(yours.Version)) {
			t.Fatalf("the agent changed your link: %v, was %+v", c, yours)
		}
	}
}

// linksPerHour is the most public links the agents of one computer make in
// an hour without asking.
const linksPerHour = 30

// Every link an agent makes is listed for you with the agent that made it,
// and the agents of one computer make at most 30 in an hour.
func TestAgentLinksAreListedAndLimited(t *testing.T) {
	w := newWorld(t)
	w.home.needs(t, "agent-publishing")
	made := 0
	for i := range linksPerHour + 1 {
		id := w.post(t, fmt.Sprintf("Work %d", i), "")
		code, out := w.share(t, w.agent, id, nil)
		if code < 300 {
			made++
			continue
		}
		wantStatus(t, fmt.Sprintf("link %d", i+1), code, out, http.StatusForbidden, http.StatusTooManyRequests)
	}
	if made != linksPerHour {
		t.Fatalf("%d links in an hour, want %d", made, linksPerHour)
	}
	_, out := w.home.raw(t, "GET", "/api/v1/agent-links", w.owner, nil)
	listed, _ := out["copies"].([]any)
	if len(listed) != made {
		t.Fatalf("%d links listed, want %d", len(listed), made)
	}
	for _, c := range listed {
		if c := c.(jsonObj); c["sent_by"] == "" || c["sent_by"] == nil || c["machine_id"] == "" || c["machine_id"] == nil {
			t.Fatalf("a link doesn't say which agent on which computer made it: %v", c)
		}
	}
	code, denied := w.home.raw(t, "GET", "/api/v1/agent-links", w.agent, nil)
	wantStatus(t, "an agent reading the list", code, denied, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound)
}

// two is one server with two accounts, each with an agent and an artifact.
type two struct {
	h                *harness
	ana, bao         string // the accounts' tokens
	anaKey, baoKey   string // their agents
	anaID, baoAgent  string // Ana's agent's session id, Bao's agent's
	thread, post     string // Ana's artifact
	question, theirs string // an open question in Ana's, and Bao's artifact
}

func (x *two) agent(t *testing.T, token, name string) (key, id string) {
	t.Helper()
	var start spec.PairStartOutput
	x.h.mustCall(t, "POST", "/api/v1/pair", "", spec.PairStartInput{Hostname: name}, &start)
	x.h.mustCall(t, "POST", "/api/v1/pair/approve", token, spec.PairApproveInput{Code: start.Code, Name: name}, nil)
	var poll spec.PairPollOutput
	x.h.mustCall(t, "POST", "/api/v1/pair/"+start.PairID+"/poll", "", spec.PairPollInput{Secret: start.Secret}, &poll)
	var s spec.SessionKeyOutput
	x.h.mustCall(t, "POST", "/api/v1/sessions", poll.MachineKey, spec.SessionKeyInput{Agent: "claude-code", AgentSessionID: name}, &s)
	return s.SessionKey, s.SessionID
}

func (x *two) work(t *testing.T, key, title string) (thread, post string) {
	t.Helper()
	var out spec.ShowOutput
	x.h.mustCall(t, "POST", "/api/v1/posts", key, jsonObj{"title": title, "new_thread": true, "retry_id": kernel.NewID("r"),
		"attachments": []jsonObj{{"template": "note", "data": jsonObj{"body": title}}}}, &out)
	return out.ThreadID, out.PostID
}

func newTwo(t *testing.T) *two {
	t.Helper()
	x := &two{h: newHarness(t)}
	_, x.ana = x.h.Public(t)
	_, x.bao = x.h.Member(t, "bao@example.com", "member")
	x.anaKey, x.anaID = x.agent(t, x.ana, "ana-vm")
	x.baoKey, x.baoAgent = x.agent(t, x.bao, "bao-vm")
	x.thread, x.post = x.work(t, x.anaKey, "Ana's plan")
	x.theirs, _ = x.work(t, x.baoKey, "Bao's plan")
	var q spec.AskOutput
	x.h.mustCall(t, "POST", "/api/v1/questions", x.anaKey, jsonObj{"thread_id": x.thread, "post_id": x.post, "text": "Ship?", "retry_id": "q1"}, &q)
	x.question = q.QuestionID
	return x
}

// missing checks that every call answers as for something that doesn't exist.
func (x *two) missing(t *testing.T, token string, calls [][3]any) {
	t.Helper()
	for _, c := range calls {
		method, path := c[0].(string), c[1].(string)
		code, out := x.h.raw(t, method, path, token, c[2])
		if code != http.StatusNotFound {
			t.Errorf("%s %s by another account: %d %v, want 404", method, path, code, out)
		}
	}
}

// One account never reaches another's artifacts through the calls 0.3.4
// adds: not its owner, and not its agents.
func TestAccountsStayApartInNewCalls(t *testing.T) {
	x := newTwo(t)
	// Bao, the person: nothing of Ana's exists for them.
	x.missing(t, x.bao, [][3]any{
		{"POST", "/api/v1/grants", jsonObj{"artifact_id": x.thread, "scope": "session", "subject_id": x.baoAgent, "can_edit": true}},
		{"POST", "/api/v1/threads/" + x.thread + "/answers", jsonObj{"send_id": "send-0001", "answers": []jsonObj{{"question_id": x.question, "text": "yes"}}}},
		{"POST", "/api/v1/questions/" + x.question + "/answer", jsonObj{"text": "yes", "session_id": x.baoAgent}},
		{"POST", "/api/v1/artifacts/" + x.thread + "/unsent", jsonObj{"unsent": true}},
	})
	// In a send from Bao's own artifact, Ana's question and Ana's post are
	// refused in the very words of ones that never existed.
	send := func(id string, item jsonObj) (int, string) {
		code, out := x.h.raw(t, "POST", "/api/v1/threads/"+x.theirs+"/answers", x.bao, jsonObj{"send_id": id, "answers": item["answers"], "comments": item["comments"]})
		e, _ := out["error"].(jsonObj)
		msg, _ := e["message"].(string)
		return code, msg
	}
	for i, pair := range [][2]jsonObj{
		{{"answers": []jsonObj{{"question_id": x.question, "text": "yes"}}}, {"answers": []jsonObj{{"question_id": "q_neverexisted", "text": "yes"}}}},
		{{"comments": []jsonObj{{"post_id": x.post, "kind": "note", "text": "hi"}}}, {"comments": []jsonObj{{"post_id": "p_neverexisted", "kind": "note", "text": "hi"}}}},
	} {
		code, msg := send(fmt.Sprintf("send-foreign-%d", i), pair[0])
		none, noneMsg := send(fmt.Sprintf("send-nothing-%d", i), pair[1])
		named := strings.NewReplacer(x.question, "ID", x.post, "ID", "q_neverexisted", "ID", "p_neverexisted", "ID")
		if code != none || code < 400 || code >= 500 || named.Replace(msg) != named.Replace(noneMsg) || !strings.Contains(msg, "not found") {
			t.Errorf("a send naming another account's item: %d %q; one naming nothing: %d %q", code, msg, none, noneMsg)
		}
	}
	// Bao's own artifact can't be opened for Ana's agent either.
	code, out := x.h.raw(t, "POST", "/api/v1/grants", x.bao, jsonObj{"artifact_id": x.theirs, "scope": "session", "subject_id": x.anaID, "can_edit": true})
	wantStatus(t, "a grant for another account's agent", code, out, http.StatusNotFound, http.StatusBadRequest)

	// Bao's agent: the same.
	x.missing(t, x.baoKey, [][3]any{
		{"POST", "/api/v1/artifacts/" + x.thread + "/request", jsonObj{"edit": true, "reason": "to help"}},
		{"POST", "/api/v1/posts", jsonObj{"title": "Mine now", "thread_id": x.thread, "retry_id": "x1", "base_version": 1,
			"attachments": []jsonObj{{"template": "note", "data": jsonObj{"body": "x"}}}}},
		{"POST", "/api/v1/questions/withdraw", jsonObj{"ids": []string{x.question}}},
		{"POST", "/api/v1/questions/withdraw", jsonObj{"ids": []string{x.post}}},
		{"GET", "/api/v1/posts/" + x.post + "/answers?timeout=0", nil},
		{"POST", "/api/v1/threads/" + x.thread + "/archive", nil},
		{"POST", "/api/v1/artifacts/" + x.thread + "/share", jsonObj{"to": "Mutex"}},
	})

	_, view := x.h.raw(t, "GET", "/api/v1/threads/"+x.thread, x.ana, nil)
	posts, _ := view["posts"].([]any)
	questions, _ := view["questions"].([]any)
	replies, _ := view["replies"].([]any)
	if len(posts) != 1 || len(replies) != 0 || questions[0].(jsonObj)["status"] != "open" {
		t.Fatalf("another account changed Ana's artifact: %v", view)
	}
	if sum, _ := view["thread"].(jsonObj); sum["status"] == "archived" {
		t.Fatal("another account archived Ana's artifact")
	}
}
