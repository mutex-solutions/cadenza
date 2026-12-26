// The tools are built once and serve every caller: these tests try to make
// two callers mix.

package mcphttp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
	"github.com/mutex-solutions/cadenza/internal/usecase/sharing"
)

type mixCaller struct {
	owner  kernel.OwnerID
	key    string
	actor  library.Actor
	secret string
	thread string
	writes atomic.Int64 // successful posts and acknowledgements of opened versions
}

func versioned(h http.Handler, key, version, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Authorization", "Bearer "+key)
	if version != "" {
		r.Header.Set("Mcp-Protocol-Version", version)
	}
	if version == "2026-07-28" {
		r.Header.Set("Mcp-Method", "tools/list")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const refusedCaller = 3

func (c *mixCaller) post(n int) string {
	return tool("post", fmt.Sprintf(`{"title":"Title of %s","template":"note","data":{"body":"%s round %d"}}`, c.secret, c.secret, n))
}

func mixedRound(t *testing.T, h http.Handler, callers []*mixCaller, i, n int) {
	c, other := callers[i], callers[(i+1)%len(callers)]
	calls := []string{
		tool("list", `{}`),
		tool("open", `{"artifact":"`+c.thread+`"}`),
		tool("open", `{"artifact":"`+other.thread+`"}`),
		tool("open", `{"artifact":"`+c.thread+`","decisions_before":"before-of-`+c.secret+`"}`),
		tool("artifacts", `{}`),
		tool("inbox", `{}`),
		c.post(n),
		`{"jsonrpc":"2.0","id":7,"method":"tools/list"}`,
	}
	for k, call := range calls {
		w := message(h, c.key, call)
		body := w.Body.String()
		if !onlyOwnAnswer(callers, i, body) {
			t.Errorf("caller %d, call %d, got another's: %s", i, k, body)
		}
		if w.Code == http.StatusUnauthorized {
			if i%2 == 0 {
				t.Errorf("caller %d was not revoked but got 401", i)
			}
			continue
		}
		checkMixedAnswer(t, c, i, k, body)
	}
}

func onlyOwnAnswer(callers []*mixCaller, i int, body string) bool {
	for j, c := range callers {
		if j != i && (strings.Contains(body, c.secret) || strings.Contains(body, fmt.Sprintf("refusal-of-%d", j))) {
			return false
		}
	}
	return true
}

func checkMixedAnswer(t *testing.T, c *mixCaller, i, k int, body string) {
	writes := k == 1 || k == 6 // open acknowledges the version; post creates one
	switch {
	case writes && i == refusedCaller:
		if !strings.Contains(body, fmt.Sprintf("refusal-of-%d", i)) || !strings.Contains(body, `"isError":true`) {
			t.Errorf("the refused caller wrote: %s", body)
		}
	case k == 1 && !strings.Contains(body, c.secret):
		t.Errorf("caller %d could not open its own: %s", i, body)
	case k == 2 && !strings.Contains(body, `"isError":true`):
		t.Errorf("caller %d opened another's: %s", i, body)
	case writes && strings.Contains(body, `"isError":true`):
		t.Errorf("caller %d was refused a write: %s", i, body)
	case writes:
		c.writes.Add(1)
	}
}

// Many accounts call at once, with every call under the same JSON-RPC id and
// half of the sessions revoked in the middle. Nobody reads another's work,
// hears another's refusal or pays for another's write.
func TestManyAccountsAtOnceGetOnlyTheirOwn(t *testing.T) {
	e := testkit.New(t)
	e.Public(t)
	const people, rounds = 12, 6
	var writes [people]atomic.Int64
	var refusing atomic.Bool
	bySession := map[string]int{}
	h := mcphttp.New(mcphttp.Deps{Sharing: e.Sharing, Access: e.Access, Library: e.Library, Catalog: e.Catalog, AllowWrite: func(id string) error {
		i, ok := bySession[id]
		if !ok {
			return kernel.Invalid("a write of an unknown session")
		}
		if i == refusedCaller && refusing.Load() {
			return kernel.Invalid("refusal-of-%d", i)
		}
		writes[i].Add(1)
		return nil
	}})
	callers := make([]*mixCaller, people)
	for i := range callers {
		id, _ := e.Person(t, fmt.Sprintf("person%d", i))
		c := &mixCaller{owner: id, secret: fmt.Sprintf("secret-%d-end", i)}
		c.key, c.actor = agentFor(t, e, id)
		bySession[c.actor.SessionID] = i
		callers[i] = c
	}
	for i, c := range callers {
		var out spec.ShowOutput
		if err := json.Unmarshal([]byte(textOf(t, h, c.key, c.post(0))), &out); err != nil || out.ThreadID == "" {
			t.Fatalf("post of %d: %v", i, err)
		}
		c.thread = out.ThreadID
	}
	refusing.Store(true)
	var half sync.WaitGroup // the first round of every caller
	half.Add(people)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range callers {
		wg.Go(func() {
			<-start
			for n := 1; n <= rounds; n++ {
				mixedRound(t, h, callers, i, n)
				if n == 1 {
					half.Done()
				}
			}
		})
	}
	wg.Go(func() {
		half.Wait()
		for i, c := range callers {
			if i%2 == 1 {
				if err := e.Access.RevokeSession(context.Background(), c.owner, c.actor.SessionID); err != nil {
					t.Error(err)
				}
			}
		}
	})
	close(start)
	wg.Wait()
	checkMixedWrites(t, h, callers, writes[:])
}

func checkMixedWrites(t *testing.T, h http.Handler, callers []*mixCaller, writes []atomic.Int64) {
	for i := range callers {
		if got := writes[i].Load(); got != 1+callers[i].writes.Load() {
			t.Errorf("caller %d was charged %d writes and made %d", i, got, 1+callers[i].writes.Load())
		}
		if i%2 == 1 {
			if w := message(h, callers[i].key, tool("list", `{}`)); w.Code != http.StatusUnauthorized {
				t.Errorf("revoked caller %d got %d", i, w.Code)
			}
		}
	}
}

// The owner's agent and an invited editor's agent wait for the same question
// of the same artifact at once: only the owner's agent gets the answer.
func TestTwoAgentsWaitingForOneQuestionGiveItToItsAsker(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	guest, _ := e.Person(t, "guest")
	mine, a := agentFor(t, e, owner)
	theirs, _ := agentFor(t, e, guest)
	var shown spec.ShowOutput
	plain := mcphttp.New(mcphttp.Deps{Sharing: e.Sharing, Access: e.Access, Library: e.Library})
	if err := json.Unmarshal([]byte(textOf(t, plain, mine, tool("post", `{"title":"Shared work","template":"note","data":{"body":"text"}}`))), &shown); err != nil || shown.ThreadID == "" {
		t.Fatalf("post: %v", err)
	}
	q, err := e.Library.Ask(t.Context(), a, library.AskInput{ThreadID: shown.ThreadID, Text: "Which one?", RetryID: "first"})
	if err != nil {
		t.Fatal(err)
	}
	e.Handle(t, owner, "author")
	share := sharing.SharePerson{Owner: owner, Person: guest, ArtifactID: shown.ThreadID, Role: spec.RoleEdit, State: librarydomain.ShareIn, CameBy: sharing.CameByHandle, CreatedAt: e.Clock.Now(), AcceptedAt: e.Clock.Now()}
	if err := e.Store.Sharing().SaveSharePerson(t.Context(), share); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Permission.SetLevel(t.Context(), guest, 4); err != nil {
		t.Fatal(err)
	}
	entered, resume := make(chan kernel.OwnerID, 2), make(chan struct{})
	h := mcphttp.New(mcphttp.Deps{Sharing: e.Sharing, Access: e.Access, Library: e.Library, Files: e.Files, Bus: e.Bus, HoldOpen: func(id kernel.OwnerID) (func(), error) {
		entered <- id
		<-resume
		return func() {}, nil
	}})
	wait := tool("wait", `{"question_id":"`+q.QuestionID+`","seconds":1}`)
	results := map[string]chan string{mine: make(chan string, 1), theirs: make(chan string, 1)}
	for key, got := range results {
		go func() { got <- message(h, key, wait).Body.String() }()
	}
	seen := map[kernel.OwnerID]bool{<-entered: true, <-entered: true}
	if !seen[owner] || !seen[guest] {
		t.Fatalf("each wait counts against its own account: %v", seen)
	}
	if _, err := e.Library.Answer(t.Context(), owner, q.QuestionID, library.AnswerInput{Text: "the-private-answer"}); err != nil {
		t.Fatal(err)
	}
	close(resume)
	if got := <-results[mine]; !strings.Contains(got, "the-private-answer") {
		t.Errorf("the asker got no answer: %s", got)
	}
	if got := <-results[theirs]; strings.Contains(got, "the-private-answer") {
		t.Errorf("the invited agent got the owner's answer: %s", got)
	}
	if got := message(h, theirs, tool("inbox", `{}`)).Body.String(); strings.Contains(got, "the-private-answer") {
		t.Errorf("the invited agent's inbox holds the owner's answer: %s", got)
	}
}

var oldVersions = []string{"", "2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25"}

func checkInitializeVersion(t *testing.T, h http.Handler, key, v string) {
	if v == "" || v == "2026-07-28" {
		return
	}
	init := `{"jsonrpc":"2.0","id":9,"method":"initialize","params":{"protocolVersion":"` + v + `","capabilities":{},"clientInfo":{"name":"client-` + v + `","version":"1"}}}`
	if got := versioned(h, key, "", init).Body.String(); !strings.Contains(got, `"protocolVersion":"`+v+`"`) {
		t.Errorf("initialize with %s: %s", v, got)
	}
}

func checkNewestFirst(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"name":"post"`) {
		t.Fatalf("newest first: %d %s", w.Code, w.Body)
	}
}

func listRequest(id int) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/list"}`, id)
}

// The tool list is encoded once, by whoever calls first. Whatever version that
// caller speaks, every later caller gets the same tools, its own request id
// and its own version from initialize.
func TestTheFirstCallersVersionIsNotGivenToOthers(t *testing.T) {
	e := testkit.New(t)
	key, _ := e.Session(t, e.Machine(t, "desk"), "agent")
	const newest = `{"jsonrpc":"2.0","id":%d,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"new","version":"1"},"io.modelcontextprotocol/clientCapabilities":{}}}}`
	answers := map[string]string{}
	for first := range len(oldVersions) + 1 {
		h := mcphttp.New(mcphttp.Deps{Sharing: e.Sharing, Access: e.Access, Library: e.Library})
		if first == len(oldVersions) {
			checkNewestFirst(t, versioned(h, key, "2026-07-28", fmt.Sprintf(newest, 1)))
		} else if w := versioned(h, key, oldVersions[first], listRequest(1)); w.Code != 200 {
			t.Fatalf("%q first: %d %s", oldVersions[first], w.Code, w.Body)
		}
		var wg sync.WaitGroup
		var mu sync.Mutex
		for i, v := range append(oldVersions, "2026-07-28") {
			for range 4 {
				wg.Go(func() {
					id, body := 100+i, listRequest(100+i)
					if v == "2026-07-28" {
						body = fmt.Sprintf(newest, id)
					}
					w := versioned(h, key, v, body)
					got := w.Body.String()
					if w.Code != 200 || !strings.Contains(got, fmt.Sprintf(`"id":%d`, id)) || !strings.Contains(got, `"name":"upload"`) {
						t.Errorf("version %q after %d: %d %s", v, first, w.Code, got)
						return
					}
					got = strings.Replace(got, fmt.Sprintf(`"id":%d`, id), `"id":0`, 1)
					mu.Lock()
					defer mu.Unlock()
					if was, ok := answers[v]; ok && was != got {
						t.Errorf("version %q: the answer depends on who called first:\n%s\n%s", v, was, got)
					}
					answers[v] = got
				})
				wg.Go(func() {
					checkInitializeVersion(t, h, key, v)
				})
			}
		}
		wg.Wait()
	}
	for _, v := range oldVersions[1:] {
		if answers[v] != answers[""] {
			t.Errorf("version %q lists other tools than no version", v)
		}
	}
}

// A tool that panics for one caller must not end the calls of the others. The
// server runs in a child process: without a guard the panic ends the process.
func TestAPanicInOneCallersToolLeavesTheOthers(t *testing.T) {
	if os.Getenv("CADENZA_MCP_PANIC_CHILD") == "1" {
		panicChild(t)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestAPanicInOneCallersToolLeavesTheOthers$", "-test.v") //nolint:gosec // the test's own binary
	cmd.Env = append(os.Environ(), "CADENZA_MCP_PANIC_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "the other caller was answered") {
		t.Fatalf("a panic in one caller's tool ended the server for all (%v):\n%s", err, firstLines(string(out), 12))
	}
	log := string(out)
	if !strings.Contains(log, "tool=post") || strings.Contains(log, "a bug met by one caller") || strings.Contains(log, "Draft") {
		t.Errorf("want the tool name without the panic or arguments: %s", log)
	}
}

func firstLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	return strings.Join(lines[:min(n, len(lines))], "\n")
}

func panicChild(t *testing.T) {
	e := testkit.New(t)
	owner, _ := e.Public(t)
	guest, _ := e.Person(t, "guest")
	mine, _ := agentFor(t, e, owner)
	theirs, b := agentFor(t, e, guest)
	h := mcphttp.New(mcphttp.Deps{Sharing: e.Sharing, Access: e.Access, Library: e.Library, AllowWrite: func(id string) error {
		if id == b.SessionID {
			panic("a bug met by one caller")
		}
		return nil
	}})
	w := message(h, theirs, tool("post", `{"title":"Draft","template":"note","data":{"body":"text"}}`))
	var reply struct {
		Result struct {
			IsError bool
			Content []struct{ Text string }
		}
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &reply) != nil || !reply.Result.IsError ||
		len(reply.Result.Content) != 1 || !strings.Contains(reply.Result.Content[0].Text, "the tool failed") {
		t.Errorf("want a tool error, got %d %s", w.Code, w.Body)
	}
	t.Logf("the caller whose tool panicked got %d %s", w.Code, w.Body)
	if strings.Contains(textOf(t, h, mine, tool("list", `{}`)), `"artifacts"`) {
		t.Log("the other caller was answered")
	}
}

// The tool list is fixed. Refuse a subscription without opening a wait.
func TestAListenStreamIsRefusedOrCounted(t *testing.T) {
	e := testkit.New(t)
	key, _ := e.Session(t, e.Machine(t, "desk"), "agent")
	var held atomic.Int64
	h := mcphttp.New(mcphttp.Deps{Sharing: e.Sharing, Access: e.Access, Library: e.Library, HoldOpen: func(kernel.OwnerID) (func(), error) {
		held.Add(1)
		return func() {}, nil
	}})
	body := `{"jsonrpc":"2.0","id":7,"method":"subscriptions/listen","params":{"notifications":{"toolsListChanged":true},"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"new","version":"1"},"io.modelcontextprotocol/clientCapabilities":{}}}}`
	r := httptest.NewRequest(http.MethodPost, "/api/mcp", strings.NewReader(body))
	ctx, hangUp := context.WithCancel(t.Context())
	defer hangUp()
	r = r.WithContext(ctx)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Authorization", "Bearer "+key)
	r.Header.Set("Mcp-Protocol-Version", "2026-07-28")
	r.Header.Set("Mcp-Method", "subscriptions/listen")
	w := &firstWrite{ResponseRecorder: httptest.NewRecorder(), wrote: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.ServeHTTP(w, r)
	}()
	select {
	case <-done:
	case <-w.wrote:
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			hangUp()
			<-done
			t.Fatalf("a listen call stays open; it had sent: %s", w.Body)
		}
	}
	body = w.Body.String()
	if held.Load() != 0 || strings.Contains(body, "subscriptions/acknowledged") ||
		!strings.Contains(body, `"code":-32601`) || !strings.Contains(body, `"id":7`) {
		t.Errorf("want method not found without a wait, got %d %s", w.Code, body)
	}
}

// firstWrite tells when the handler first writes or flushes.
type firstWrite struct {
	*httptest.ResponseRecorder
	once  sync.Once
	wrote chan struct{}
}

func (f *firstWrite) Write(b []byte) (int, error) {
	n, err := f.ResponseRecorder.Write(b)
	f.once.Do(func() { close(f.wrote) })
	return n, err
}

func (f *firstWrite) Flush() {
	f.ResponseRecorder.Flush()
	f.once.Do(func() { close(f.wrote) })
}
