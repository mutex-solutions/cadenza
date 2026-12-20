package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// openRequest finds the open access request for artifact id, as the app does.
func (s *system) openRequest(id string) string {
	s.t.Helper()
	var list spec.AccessRequestList
	s.api("GET", "/api/v1/access-requests", nil, &list)
	for _, r := range list.Requests {
		if r.ArtifactID == id {
			return r.ID
		}
	}
	s.t.Fatalf("no open request for %s in %+v", id, list.Requests)
	return ""
}

// Step 3 through the real server and CLI: an agent lists what exists, asks
// for what it can't read, reads it once allowed (files saved), and hears of
// new versions in its inbox (R8, R19, R24).
func TestOpenAskAllowReadEndToEnd(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	author := s.session(s.pair("macbook"), "mac-a")
	thread, _ := s.postFile(author, "Checkout copy rules", []byte("<p>Say promo code"))

	list := s.mustCadenza("list")
	arts, _ := list["artifacts"].([]any)
	if len(arts) != 1 || arts[0].(map[string]any)["access"] != spec.AccessAsk {
		t.Fatalf("list: %v", list)
	}
	out, code := s.cadenza("open", "Checkout copy rules", "--reason", "to match the wording")
	if code != spec.ExitWaiting || !strings.Contains(out, `"status":"waiting"`) {
		t.Fatalf("open by title: exit %d %s %s", code, out, s.stderr.String())
	}
	if _, again := s.cadenza("open", thread); again != spec.ExitWaiting || len(s.requestsFor(thread)) != 1 {
		t.Fatal("asking again merges into the one request")
	}
	s.api("POST", "/api/v1/access-requests/"+s.openRequest(thread)+"/decide", spec.DecideInput{Decision: spec.DecisionAllow}, nil)

	opened := s.mustCadenza("open", thread)
	if opened["status"] != spec.OpenReadable || opened["version"] != float64(1) {
		t.Fatalf("open once allowed: %v", opened)
	}
	saved := filepath.Join(s.dir, "work", ".cadenza", "artifacts", thread, "page.html")
	if b, err := os.ReadFile(saved); err != nil || string(b) != "<p>Say promo code" {
		t.Fatalf("file saved: %q %v", b, err)
	}

	ref := s.uploadAs(author, "page.html", []byte("<p>Say promo code, always"))
	in := spec.ShowInput{Title: "Round 2", ThreadID: thread, RetryID: "round-2", Attachments: []spec.Attachment{{File: &ref}}}
	if code := s.call(author, "POST", "/api/v1/posts", in, nil); code != http.StatusCreated {
		t.Fatalf("round 2: %d", code)
	}
	inbox, _ := s.cadenza("inbox")
	if !strings.Contains(inbox, "Checkout copy rules: version 2") {
		t.Fatalf("inbox reports the new version: %s", inbox)
	}
	if again, _ := s.cadenza("inbox"); strings.Contains(again, "version 2") {
		t.Fatal("once")
	}
}

// requestsFor lists the open requests for artifact id.
func (s *system) requestsFor(id string) []spec.AccessRequest {
	var list spec.AccessRequestList
	s.api("GET", "/api/v1/access-requests", nil, &list)
	var out []spec.AccessRequest
	for _, r := range list.Requests {
		if r.ArtifactID == id {
			out = append(out, r)
		}
	}
	return out
}

// The 6th open request in a session is refused with the fix (R70); a hidden
// artifact and a missing id both exit 3 with the same words (R9).
func TestRequestLimitAndHiddenEndToEnd(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	author := s.session(s.pair("macbook"), "mac-a")
	var threads []string
	for i := range 6 {
		th, _ := s.postFile(author, fmt.Sprintf("Doc %d", i), []byte(fmt.Sprintf("<p>%d", i)))
		threads = append(threads, th)
	}
	for _, th := range threads[:5] {
		if _, code := s.cadenza("open", th); code != spec.ExitWaiting {
			t.Fatalf("request: exit %d %s", code, s.stderr.String())
		}
	}
	before := len(s.stderr.String())
	if _, code := s.cadenza("open", threads[5]); code != spec.ExitNotAllowed {
		t.Fatalf("6th request: exit %d", code)
	}
	var refused map[string]string
	if err := json.Unmarshal([]byte(strings.TrimSpace(s.stderr.String()[before:])), &refused); err != nil ||
		!strings.Contains(refused["error"], "(the limit is 5)") || !strings.Contains(refused["fix"], "cadenza list") {
		t.Fatalf("the refusal says why and what to do: %v %v", refused, err)
	}

	s.api("POST", "/api/v1/artifacts/"+threads[0]+"/access", spec.ArtifactAccessInput{Rule: spec.RuleFollow, Hidden: true}, nil)
	missing := "t_" + strings.Repeat("z", 26)
	words := func(id string) string {
		start := len(s.stderr.String())
		if _, code := s.cadenza("open", id); code != spec.ExitNotAllowed {
			t.Fatalf("open %s: exit %d", id, code)
		}
		return strings.ReplaceAll(s.stderr.String()[start:], id, "ID")
	}
	if h, m := words(threads[0]), words(missing); h != m {
		t.Fatalf("hidden and missing read the same:\n%s\n%s", h, m)
	}
}

// The owner takes an answer back until the agent picks it up; after that,
// taking back is refused (ADR-0006).
func TestTakeBackEndToEnd(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	q := s.mustCadenza("ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "Use Postgres?", "--choice", "yes", "--choice", "no", "--title", "Storage")["question"].(string)
	var ans spec.ReplyOutput
	s.api("POST", "/api/v1/questions/"+q+"/answer", spec.AnswerInput{Choice: "yes"}, &ans)
	s.api("POST", "/api/v1/replies/"+ans.ReplyID+"/take-back", nil, nil)
	if _, code := s.cadenza("wait", q, "--timeout", "0"); code != spec.ExitStillOpen {
		t.Fatalf("taken back before pick-up: the question is open again, exit %d", code)
	}
	s.api("POST", "/api/v1/questions/"+q+"/answer", spec.AnswerInput{Choice: "no"}, &ans)
	got := s.mustCadenza("wait", q, "--timeout", "0")
	if got["answer"].(map[string]any)["choice"] != "no" {
		t.Fatalf("wait: %v", got)
	}
	if code := s.call(s.owner, "POST", "/api/v1/replies/"+ans.ReplyID+"/take-back", nil, nil); code != http.StatusConflict {
		t.Fatalf("take back after pick-up: %d, want 409", code)
	}
}

// post --review and ask --review reach the owner as reviews, answered with a
// verdict the agent's wait prints (R32).
func TestReviewEndToEnd(t *testing.T) {
	s := start(t)
	s.mustCadenza("login", s.url)
	q := s.mustCadenza("ask", "--why", "test reason", "--if-yes", "go on", "--if-no", "stop", "Ship the new backoff?", "--review", "--title", "Backoff")["question"].(string)
	var threads spec.ThreadList
	s.api("GET", "/api/v1/threads", nil, &threads)
	var view spec.ThreadView
	s.api("GET", "/api/v1/threads/"+threads.Threads[0].ID, nil, &view)
	if len(view.Questions) != 1 || !view.Questions[0].Review {
		t.Fatalf("the app gets a review card: %+v", view.Questions)
	}
	s.api("POST", "/api/v1/questions/"+q+"/answer", spec.AnswerInput{Verdict: spec.VerdictApprove}, nil)
	got := s.mustCadenza("wait", q, "--timeout", "0")
	if got["answer"].(map[string]any)["verdict"] != spec.VerdictApprove {
		t.Fatalf("wait: %v", got)
	}
}
