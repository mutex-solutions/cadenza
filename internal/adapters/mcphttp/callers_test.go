package mcphttp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/media"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/access"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

// All callers deliberately use the same JSON-RPC id.
func message(h http.Handler, key, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Authorization", "Bearer "+key)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func tool(name, args string) string {
	return `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
}

func textOf(t *testing.T, h http.Handler, key, body string) string {
	t.Helper()
	w := message(h, key, body)
	var reply struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.Result.IsError || len(reply.Result.Content) == 0 {
		t.Errorf("MCP: %d %s", w.Code, w.Body)
		return ""
	}
	return reply.Result.Content[0].Text
}

func TestListDoesNotRebuildTheTools(t *testing.T) {
	e := testkit.New(t)
	key, _ := e.Session(t, e.Machine(t, "desk"), "agent")
	h := mcphttp.New(mcphttp.Deps{Sharing: e.Sharing, Access: e.Access, Library: e.Library})
	n := testing.AllocsPerRun(5, func() {
		if !strings.Contains(textOf(t, h, key, tool("list", `{}`)), `"artifacts"`) {
			t.Fatal("missing list")
		}
	})
	t.Logf("%.0f allocations per list", n)
	// Allow plenty for authentication, SQL and the SDK, but not the 20,000
	// allocations of building the schemas again.
	if n > 5000 {
		t.Errorf("list allocated %.0f times; want at most 5000", n)
	}
}

func agentFor(t *testing.T, e *testkit.Env, id kernel.OwnerID) (string, library.Actor) {
	t.Helper()
	start, err := e.Access.PairStart(t.Context(), "desk", access.PairOrigin{Private: true, Addr: "192.168.1.20"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Access.PairApprove(t.Context(), id, start.Code, "desk"); err != nil {
		t.Fatal(err)
	}
	poll, err := e.Access.PairPoll(t.Context(), start.PairID, start.Secret)
	if err != nil {
		t.Fatal(err)
	}
	return e.Session(t, poll.MachineKey, "agent")
}

func TestCancellingTheSameIDInAnotherSessionLeavesTheAnswer(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	guest, _ := e.Person(t, "guest")
	mine, a := agentFor(t, e, owner)
	theirs, _ := agentFor(t, e, guest)
	q, err := e.Library.Ask(t.Context(), a, library.AskInput{Text: "How?", RetryID: "first"})
	if err != nil {
		t.Fatal(err)
	}
	picture := e.Upload("draft.png", media.TypePNG, drawn(t, 12, 14))
	reply, err := e.Library.Answer(t.Context(), owner, q.QuestionID, library.AnswerInput{Text: "my answer", Files: []media.FileRef{picture}})
	if err != nil {
		t.Fatal(err)
	}
	entered, resume := make(chan kernel.OwnerID), make(chan struct{})
	h := mcphttp.New(mcphttp.Deps{Sharing: e.Sharing, Access: e.Access, Library: e.Library, Files: e.Files, Bus: e.Bus, HoldOpen: func(id kernel.OwnerID) (func(), error) {
		entered <- id
		<-resume
		return func() {}, nil
	}})
	result := make(chan string, 1)
	go func() {
		result <- textOf(t, h, mine, tool("wait", `{"question_id":"`+q.QuestionID+`"}`))
	}()
	select {
	case id := <-entered:
		if id != owner {
			t.Error("wait charged to another account")
		}
	case got := <-result:
		t.Fatalf("wait not counted: %s", got)
	}
	w := message(h, theirs, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7}}`)
	close(resume)
	if got := <-result; w.Code != http.StatusAccepted || !strings.Contains(got, "my answer") {
		t.Fatalf("cancel: %d; wait: %s", w.Code, got)
	}
	checkAnswerDelivery(t, h, mine, theirs, reply.ReplyID, picture)
}

func checkAnswerDelivery(t *testing.T, h http.Handler, mine, theirs, reply string, picture media.FileRef) {
	t.Helper()
	files := tool("files", `{"reply_id":"`+reply+`"}`)
	if !strings.Contains(message(h, mine, files).Body.String(), `"type":"image"`) {
		t.Error("missing picture")
	}
	if other := message(h, theirs, files).Body.String(); !strings.Contains(other, `"isError":true`) || strings.Contains(other, picture.SHA256) || strings.Contains(other, `"type":"image"`) {
		t.Error("another session could retrieve the picture")
	}
	for _, key := range []string{theirs, mine} {
		if strings.Contains(textOf(t, h, key, tool("inbox", `{}`)), "my answer") {
			t.Error("answer delivered again")
		}
	}
}

func checkPrivateLists(t *testing.T, h http.Handler, byKey map[string]string) {
	t.Helper()
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 20 {
		for key, want := range byKey {
			wg.Go(func() {
				<-start
				got := textOf(t, h, key, tool("list", `{}`))
				for _, id := range byKey {
					if strings.Contains(got, id) != (id == want) {
						t.Errorf("wanted only %s: %s", want, got)
					}
				}
			})
		}
	}
	close(start)
	wg.Wait()
}

func postDraft(t *testing.T, h http.Handler, writes <-chan string, key string, actor library.Actor) string {
	t.Helper()
	post := tool("post", `{"title":"Draft","template":"note","data":{"body":"text"}}`)
	var out spec.ShowOutput
	if err := json.Unmarshal([]byte(textOf(t, h, key, post)), &out); err != nil || out.ThreadID == "" || len(writes) != 1 || <-writes != actor.SessionID {
		t.Fatal("post or write count belongs to the wrong session")
	}
	return out.ThreadID
}

func TestConcurrentAgentsKeepTheirOwnWork(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	guest, _ := e.Person(t, "guest")
	mine, a := agentFor(t, e, owner)
	theirs, b := agentFor(t, e, guest)
	writes := make(chan string, 2)
	h := mcphttp.New(mcphttp.Deps{Sharing: e.Sharing, Access: e.Access, Library: e.Library, AllowWrite: func(id string) error {
		writes <- id
		return nil
	}})
	first := postDraft(t, h, writes, mine, a)
	second := postDraft(t, h, writes, theirs, b)
	if first == second || postDraft(t, h, writes, mine, a) != first {
		t.Fatal("identical posts must retry within a session only")
	}
	checkPrivateLists(t, h, map[string]string{mine: first, theirs: second})
	e.Handle(t, owner, "author")
	share := sharing.SharePerson{Owner: owner, Person: guest, ArtifactID: first, Role: spec.RoleView, State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: e.Clock.Now(), AcceptedAt: e.Clock.Now()}
	if err := e.Store.Sharing().SaveSharePerson(t.Context(), share); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Permission.SetLevel(t.Context(), guest, 4); err != nil {
		t.Fatal(err)
	}
	open := tool("open", `{"artifact":"`+first+`"}`)
	if !strings.Contains(textOf(t, h, theirs, open), "not your human") || strings.Contains(textOf(t, h, mine, open), "not your human") {
		t.Error("a shared read must distinguish the invited agent from the owner's")
	}
	share.State = librarydomain.ShareRemoved
	if err := e.Store.Sharing().SaveSharePerson(t.Context(), share); err != nil {
		t.Fatal(err)
	}
	if got := message(h, theirs, open).Body.String(); !strings.Contains(got, `"isError":true`) {
		t.Error("the invited agent kept its earlier access")
	}
	if err := e.Access.RevokeSession(t.Context(), guest, b.SessionID); err != nil {
		t.Fatal(err)
	}
	if w := message(h, theirs, open); w.Code != http.StatusUnauthorized {
		t.Errorf("ended session got %d", w.Code)
	}
	if !strings.Contains(textOf(t, h, mine, open), "text") {
		t.Error("the owner's session should still work")
	}
}
