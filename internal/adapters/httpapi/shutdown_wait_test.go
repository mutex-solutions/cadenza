package httpapi_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// A server that is stopping never ends a held wait with an empty 200: the
// agent would read that as an answer.
func TestStoppingServerAnswersHeldWaitsUnavailable(t *testing.T) {
	w := newWorld(t)
	ask := spec.AskInput{Text: "Continue?", Why: "QA", IfYes: "go", IfNo: "wait", RetryID: "q1"}
	var q spec.AskOutput
	w.home.mustCall(t, "POST", "/api/v1/questions", w.agent, ask, &q)
	var share spec.AgentShareOutput
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+w.thread+"/share", w.agent, spec.AgentShareInput{ToPerson: "@bao", Host: "Mutex"}, &share)
	_, author := w.home.Session(t, w.home.Machine(t, "macbook"), "author")
	theirs, err := w.home.Library.Show(context.Background(), author, library.ShowInput{Title: "Theirs", RetryID: "r1",
		Attachments: []library.AttachmentInput{{Template: "note", Data: []byte(`{"body":"x"}`)}}})
	if err != nil {
		t.Fatal(err)
	}
	var open spec.OpenRequestOutput
	w.home.mustCall(t, "POST", "/api/v1/artifacts/"+theirs.ThreadID+"/request", w.agent, spec.OpenRequestInput{Reason: "style"}, &open)

	w.home.API.StopStreams()
	for _, path := range []string{
		"/api/v1/questions/" + q.QuestionID,
		"/api/v1/publish-requests/" + share.RequestID,
		"/api/v1/access-requests/" + open.RequestID,
	} {
		code, e := w.home.call(t, "GET", path+"/wait?timeout=10", w.agent, nil, nil)
		if code != http.StatusServiceUnavailable || e.Kind != string(kernel.KindUnavailable) {
			t.Errorf("%s: %d %+v, want unavailable", path, code, e)
		}
		if !strings.Contains(e.Message, "a wait goes on once it is back") || e.Fix != "" {
			t.Errorf("%s: %q, fix %q: the CLI waits on by itself, so nobody is told to do it", path, e.Message, e.Fix)
		}
	}
}
