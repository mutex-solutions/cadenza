package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// askWithPost posts one version with n questions as the agent.
func askWithPost(t *testing.T, h *harness, agent string, n int) spec.ShowOutput {
	t.Helper()
	page := media.FileRef{SHA256: sha("page"), Size: 4, Type: media.TypeHTML, Name: "page.html"}
	in := spec.ShowInput{Title: "Plan", NewThread: true, RetryID: fmt.Sprintf("plan-%d", n), Attachments: []spec.Attachment{{File: &page}}}
	for i := 0; i < n; i++ {
		q := spec.PostQuestion{Key: fmt.Sprintf("d%d", i+1), Text: fmt.Sprintf("Decision %d?", i+1), Choices: []string{"A", "B"}, Recommend: "A", Reason: "Tested", At: "file:1"}
		if i%2 == 1 {
			q = spec.PostQuestion{Key: q.Key, Text: q.Text, Proposal: "Rename it"}
		}
		in.Questions = append(in.Questions, q)
	}
	var out spec.ShowOutput
	h.mustCall(t, "POST", "/api/v1/posts", agent, in, &out)
	return out
}

// The whole round over HTTP: questions go with a post, the app reads their
// new fields, sends every answer in one call, and the agent reads them all.
func TestQuestionsWithAPostOverHTTP(t *testing.T) {
	h, owner, agent, _ := libraryHarness(t)
	var ver spec.Version
	h.mustCall(t, "GET", "/api/v1/version", "", nil, &ver)
	if !strings.Contains(strings.Join(ver.Features, " "), spec.FeatureQuestions) {
		t.Fatalf("the server does not name the feature: %v", ver.Features)
	}
	out := askWithPost(t, h, agent, 60)
	if len(out.QuestionIDs) != 60 {
		t.Fatalf("post: %+v", out)
	}
	var v spec.ThreadView
	h.mustCall(t, "GET", "/api/v1/threads/"+out.ThreadID, owner, nil, &v)
	if len(v.Questions) != 60 {
		t.Fatalf("%d questions in the app's view", len(v.Questions))
	}
	wantQuestionFields(t, v.Questions[0], v.Questions[1])
	sendAllAnswers(t, h, owner, agent, out)
	wantAnswersEverywhere(t, h, owner, agent, out)
}

func wantQuestionFields(t *testing.T, q1, q2 spec.QuestionView) {
	t.Helper()
	if q1.N != 1 || q1.Key != "d1" || q1.Recommend != "A" || q1.Reason != "Tested" || q1.At == nil || q1.At.Attachment != 0 || q1.AskHTML == "" {
		t.Fatalf("a choice question: %+v", q1)
	}
	// An app from before reads text_html alone and still sees everything.
	if q2.ProposalHTML == "" || !strings.Contains(q2.TextHTML, "Rename it") || !strings.Contains(q1.TextHTML, "Recommended: A") {
		t.Fatalf("a proposal: %+v", q2)
	}
}

// answerEach is one send with an answer to each question: a choice, a
// decision on every second one, and the last skipped.
func answerEach(ids []string) spec.SendAnswersInput {
	send := spec.SendAnswersInput{SendID: "send-0001"}
	for i, id := range ids {
		a := spec.QueuedAnswer{QuestionID: id, Choice: "A"}
		if i%2 == 1 {
			a = spec.QueuedAnswer{QuestionID: id, Decision: spec.DecisionApprove}
		}
		send.Answers = append(send.Answers, a)
	}
	last := len(ids) - 1
	send.Answers[last] = spec.QueuedAnswer{QuestionID: ids[last], Skip: true}
	return send
}

// wantSameReceipt: sending the same answers again returns the first receipt, replayed.
func wantSameReceipt(t *testing.T, receipt, again spec.SendAnswersOutput) {
	t.Helper()
	if len(receipt.Replies) != 60 || receipt.Open != 0 || receipt.Replayed || !again.Replayed || len(again.Replies) != 60 || again.Replies[0].ReplyID != receipt.Replies[0].ReplyID {
		t.Fatalf("receipt %+v, retry %+v", receipt, again)
	}
	// The receipt names who got each answer, the first time and again.
	if to, re := receipt.Replies[0].To, again.Replies[0].To; to == nil || re == nil || to.SessionID == "" || *to != *re {
		t.Fatalf("who got it: %+v, on the retry %+v", to, re)
	}
}

// sendAllAnswers sends an answer to each of the 60 questions in one call,
// twice, and then the same id with other answers.
func sendAllAnswers(t *testing.T, h *harness, owner, agent string, out spec.ShowOutput) {
	t.Helper()
	var st spec.PostAnswers
	h.mustCall(t, "GET", "/api/v1/posts/"+out.PostID+"/answers?timeout=0", agent, nil, &st)
	if st.Status != spec.AnswersOpen || st.Open != 60 {
		t.Fatalf("before answers: %+v", st)
	}
	send := answerEach(out.QuestionIDs)
	sendPath := "/api/v1/threads/" + out.ThreadID + "/answers"
	if code, _ := h.call(t, "POST", sendPath, agent, send, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
		t.Fatalf("an agent sent answers for the owner: %d", code)
	}
	var receipt, again spec.SendAnswersOutput
	h.mustCall(t, "POST", sendPath, owner, send, &receipt)
	h.mustCall(t, "POST", sendPath, owner, send, &again)
	wantSameReceipt(t, receipt, again)
	send.Answers = send.Answers[:1]
	if code, e := h.call(t, "POST", sendPath, owner, send, nil); code != http.StatusConflict {
		t.Fatalf("a send id reused for other answers: %d %+v", code, e)
	}
}

// wantAnswersEverywhere: the held call returns at once when nothing waits,
// and the inbox and the app show every answer.
func wantAnswersEverywhere(t *testing.T, h *harness, owner, agent string, out spec.ShowOutput) {
	t.Helper()
	var st spec.PostAnswers
	h.mustCall(t, "GET", "/api/v1/posts/"+out.PostID+"/answers?timeout=20", agent, nil, &st)
	if st.Status != spec.AnswersClosed || st.Items[1].Answer == nil || st.Items[1].Answer.Decision != spec.DecisionApprove || !st.Items[59].Answer.Skipped || st.Items[0].Key != "d1" {
		t.Fatalf("after answers: %+v", st)
	}
	var inbox spec.ResponsesOutput
	h.mustCall(t, "GET", "/api/v1/responses", agent, nil, &inbox)
	if len(inbox.Items) != 60 || inbox.Items[1].Decision != spec.DecisionApprove || inbox.Items[1].Key != "d2" {
		t.Fatalf("the agent's inbox has %d items", len(inbox.Items))
	}
	var v spec.ThreadView
	h.mustCall(t, "GET", "/api/v1/threads/"+out.ThreadID, owner, nil, &v)
	if len(v.Replies) != 60 || v.Replies[0].SendID != "send-0001" || !v.Replies[59].Skipped {
		t.Fatalf("the app's replies: %d", len(v.Replies))
	}
}

// The comment an app sends again with its id is stored once.
func TestCommentSentTwiceOverHTTP(t *testing.T) {
	h, owner, agent, _ := libraryHarness(t)
	out := askWithPost(t, h, agent, 1)
	in := spec.ReplyInput{PostID: out.PostID, Kind: "note", Text: "Too long", SendID: "comment-01"}
	var first, again spec.ReplyOutput
	h.mustCall(t, "POST", "/api/v1/replies", owner, in, &first)
	h.mustCall(t, "POST", "/api/v1/replies", owner, in, &again)
	var v spec.ThreadView
	h.mustCall(t, "GET", "/api/v1/threads/"+out.ThreadID, owner, nil, &v)
	if first.ReplyID == "" || first.ReplyID != again.ReplyID || len(v.Replies) != 1 {
		t.Fatalf("first %+v, again %+v, %d stored; want one comment", first, again, len(v.Replies))
	}
}

// Only the session that asked withdraws or reads a post's answers; the
// owner's key and other sessions get nothing.
func TestWithdrawOverHTTP(t *testing.T) {
	h, owner, agent, _ := libraryHarness(t)
	other, _ := h.Session(t, h.Machine(t, "vm-04"), "s2")
	out := askWithPost(t, h, agent, 3)
	in := spec.WithdrawInput{IDs: []string{out.QuestionIDs[0]}}
	if code, _ := h.call(t, "POST", "/api/v1/questions/withdraw", owner, in, nil); code != http.StatusForbidden && code != http.StatusUnauthorized {
		t.Fatalf("the owner's key withdrew an agent's question: %d", code)
	}
	for _, path := range []string{"/api/v1/questions/withdraw", "/api/v1/posts/" + out.PostID + "/answers?timeout=0"} {
		method, body := "POST", any(in)
		if strings.Contains(path, "answers") {
			method, body = "GET", nil
		}
		if code, _ := h.call(t, method, path, other, body, nil); code != http.StatusNotFound {
			t.Fatalf("another session on %s: %d", path, code)
		}
	}
	var got spec.WithdrawOutput
	h.mustCall(t, "POST", "/api/v1/questions/withdraw", agent, in, &got)
	if len(got.Withdrawn) != 1 {
		t.Fatalf("withdraw: %+v", got)
	}
	wait := func(version string) string {
		var st spec.WaitOutput
		getAs(t, h, "/api/v1/questions/"+out.QuestionIDs[0]+"/wait?timeout=0", agent, version, &st)
		return st.Status
	}
	if got := wait("0.3.5"); got != spec.QuestionWithdrawn {
		t.Errorf("a current CLI reads %q", got)
	}
	if got := wait("0.3.3"); got != spec.QuestionDismissed {
		t.Errorf("an older CLI reads %q, want dismissed so it stops waiting", got)
	}
	var v spec.ThreadView
	h.mustCall(t, "GET", "/api/v1/threads/"+out.ThreadID, owner, nil, &v)
	if v.Questions[0].Status != spec.QuestionWithdrawn || v.Thread.Open != 2 {
		t.Fatalf("the app's view: %+v", v.Questions[0])
	}
	if code, e := h.call(t, "POST", "/api/v1/questions/"+out.QuestionIDs[0]+"/answer", owner, spec.AnswerInput{Choice: "A"}, nil); code != http.StatusConflict {
		t.Fatalf("answering a withdrawn question: %d %+v", code, e)
	}
}

// A CLI from before skipping and proposals drops the fields that say so, so
// it reads them as words, in its inbox and waiting.
func TestOldCLIReadsDecisionsInWords(t *testing.T) {
	h, owner, agent, _ := libraryHarness(t)
	out := askWithPost(t, h, agent, 6)
	q := out.QuestionIDs
	send := spec.SendAnswersInput{SendID: "send-0001", Answers: []spec.QueuedAnswer{
		{QuestionID: q[0], Skip: true}, {QuestionID: q[1], Decision: spec.DecisionReject, Note: "Too long"},
		{QuestionID: q[3], Decision: spec.DecisionChange, Text: "Rename all"}, {QuestionID: q[5], Decision: spec.DecisionApprove}, {QuestionID: q[2], Choice: "A"}}}
	h.mustCall(t, "POST", "/api/v1/threads/"+out.ThreadID+"/answers", owner, send, nil)
	old := []string{"(skipped: no answer to this question)", "Rejected.\n\nNote: Too long", "Change it to: Rename all", "Approved.", ""}
	for version, want := range map[string][]string{"0.3.3": old, spec.WithdrawSince: {"", "", "Rename all", "", ""}} {
		var inbox spec.ResponsesOutput
		getAs(t, h, "/api/v1/responses", agent, version, &inbox)
		var wait spec.WaitOutput
		getAs(t, h, "/api/v1/questions/"+q[1]+"/wait?timeout=0", agent, version, &wait)
		if len(inbox.Items) != len(want) || wait.Answer == nil || wait.Answer.Text != want[1] {
			t.Fatalf("%s: %d items, wait %+v", version, len(inbox.Items), wait.Answer)
		}
		for i, it := range inbox.Items {
			if it.Text != want[i] {
				t.Errorf("%s, answer %d: %q, want %q", version, i+1, it.Text, want[i])
			}
		}
	}
}

// getAs reads path as the agent's CLI of that version.
func getAs(t *testing.T, h *harness, path, agent, version string, into any) {
	t.Helper()
	req, err := http.NewRequest("GET", h.srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+agent)
	req.Header.Set("User-Agent", spec.CLIUserAgent+version)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if err := json.NewDecoder(res.Body).Decode(into); err != nil || res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s as %s: %d %v", path, version, res.StatusCode, err)
	}
}
