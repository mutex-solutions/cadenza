// Question delivery across the owner and agent APIs, without a listening socket.
package httpapi_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/httpapi"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type questionDesk struct {
	*testkit.Env
	api          *httpapi.API
	id           kernel.OwnerID
	owner, agent string
	cliVersion   string
}

func newQuestionDesk(t *testing.T) questionDesk {
	t.Helper()
	e := testkit.New(t)
	agent, actor := e.Session(t, e.Machine(t, "laptop"), "design")
	owner, err := e.SignIn(actor.Owner)
	if err != nil {
		t.Fatal(err)
	}
	return questionDesk{Env: e, api: questionAPI(t, e, e.Library), id: actor.Owner, owner: owner, agent: agent}
}

func questionAPI(t *testing.T, e *testkit.Env, lib *library.Service) *httpapi.API {
	t.Helper()
	api := httpapi.New(httpapi.Deps{Access: e.Access, Signin: e.Signin, Accounts: e.Accounts,
		Library: lib, Sharing: e.Sharing, Permission: e.Permission, Files: e.Files, FileShare: e.FileShare, Notify: e.Notify,
		Events: e.Store.Events(), Bus: e.Bus, Clock: e.Clock, Log: slog.New(slog.DiscardHandler)})
	t.Cleanup(api.StopStreams)
	return api
}

func (d questionDesk) request(t *testing.T, token, path string, body any) *http.Request {
	t.Helper()
	method := "GET"
	var data bytes.Buffer
	if body != nil {
		method = "POST"
		if err := json.NewEncoder(&data).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	r := httptest.NewRequestWithContext(t.Context(), method, "/api/v1/"+path, &data)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+token)
	if token == d.agent && d.cliVersion != "" {
		r.Header.Set("User-Agent", spec.CLIUserAgent+d.cliVersion)
	}
	return r
}

func (d questionDesk) call(t *testing.T, token, path string, body, out any) int {
	t.Helper()
	r := d.request(t, token, path, body)
	w := httptest.NewRecorder()
	d.api.ServeHTTP(w, r)
	if w.Code >= 300 {
		t.Logf("%s %s: %d %s", r.Method, path, w.Code, w.Body)
	} else if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatalf("%s: %v (%s)", path, err, w.Body)
		}
	}
	return w.Code
}

func (d questionDesk) must(t *testing.T, token, path string, body, out any) {
	t.Helper()
	if code := d.call(t, token, path, body, out); code >= 300 {
		t.Fatalf("%s: got %d, want success", path, code)
	}
}

func (d questionDesk) inbox(t *testing.T) spec.ResponsesOutput {
	t.Helper()
	var got spec.ResponsesOutput
	d.must(t, d.agent, "responses", nil, &got)
	return got
}

func (d questionDesk) view(t *testing.T, thread string) spec.ThreadView {
	t.Helper()
	var got spec.ThreadView
	d.must(t, d.owner, "threads/"+thread, nil, &got)
	return got
}

func (d questionDesk) wait(t *testing.T, question string) spec.WaitOutput {
	t.Helper()
	var got spec.WaitOutput
	d.must(t, d.agent, "questions/"+question+"/wait?timeout=0", nil, &got)
	return got
}

func (d questionDesk) checkPickup(t *testing.T, question, reply string) {
	t.Helper()
	wait := d.wait(t, question)
	if wait.Status != "answered" || wait.Answer == nil || wait.Answer.ID != reply {
		t.Fatalf("wait disagrees with inbox: %+v", wait)
	}
}

func (d questionDesk) withoutAnswer(t *testing.T, id, status string) {
	t.Helper()
	if got := d.wait(t, id); got.Status != status || got.Answer != nil {
		t.Errorf("wait %s: %+v, want %s with no answer", id, got, status)
	}
}

func (d questionDesk) seq(t *testing.T) int64 {
	t.Helper()
	n, err := d.Store.Events().LatestSeq(t.Context(), d.id)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestQuestionDeliveryOldAppResendsAfterPickup(t *testing.T) {
	d := newQuestionDesk(t)
	var ask spec.AskOutput
	d.must(t, d.agent, "questions", spec.AskInput{Text: "Which layout?", Why: "Pick a design", Choices: []string{"Wide", "Narrow"}, RetryID: "layout"}, &ask)
	path := "questions/" + ask.QuestionID + "/answer"
	body := map[string]string{"choice": "Wide", "text": "Keep the margin"}
	d.must(t, d.owner, path, body, nil) // The app did not get the response.
	first := d.inbox(t)
	if len(first.Items) != 1 || first.Items[0].ID == "" || first.Items[0].Choice != "Wide" || first.Items[0].Text != body["text"] {
		t.Fatalf("first pickup: %+v", first)
	}
	reply := first.Items[0].ID
	d.checkPickup(t, ask.QuestionID, reply)
	d.must(t, d.agent, "responses/ack", spec.AckInput{ReplyIDs: []string{reply}}, nil)
	before := d.seq(t)
	if code := d.call(t, d.owner, path, body, nil); code != 409 {
		t.Errorf("second answer: got %d, want conflict", code)
	}
	v := d.view(t, ask.ThreadID)
	if len(v.Replies) != 1 || v.Replies[0].ID != reply || !v.Replies[0].Delivered || v.Thread.Open != 0 {
		t.Errorf("owner history: %+v", v)
	}
	if got := d.inbox(t); len(got.Items) != 0 || d.seq(t) != before {
		t.Errorf("second delivery after pickup: %+v", got)
	}
}
