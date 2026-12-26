// Transport, session and tool discovery checks for the remote MCP endpoint.

package mcphttp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/adapters/mcphttp"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
)

func rawWith(t *testing.T, method, url, sk, body string, headers map[string]string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+sk)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func batchOf(n int, name, args string) string {
	calls := make([]string, n)
	for i := range calls {
		calls[i] = fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, i+1, name, args)
	}
	return "[" + strings.Join(calls, ",") + "]"
}

// One request must not run an unbounded number of tool calls.
func TestWantsABatchOfCallsRefusedOrCapped(t *testing.T) {
	_, srv, sk := setup(t)
	const n = 500
	start := time.Now()
	status, body := rawWith(t, "POST", srv.URL, sk, batchOf(n, "list", "{}"), nil)
	var answers []json.RawMessage
	_ = json.Unmarshal([]byte(body), &answers)
	t.Logf("a batch of %d list calls in one request: HTTP %d, %d answers, %d bytes, %v", n, status, len(answers), len(body), time.Since(start))
	if status == http.StatusOK && len(answers) == n {
		t.Errorf("one request ran %d tool calls: nothing caps the calls of a batch", n)
	}
}

func TestOversizedBatchRunsNoCalls(t *testing.T) {
	var writes atomic.Int64
	_, srv, sk := setupDeps(t, func(_ *testkit.Env, d *mcphttp.Deps) {
		d.AllowWrite = func(string) error { writes.Add(1); return nil }
	})
	body := " \n\t" + batchOf(21, "archive", `{"artifact":"t_none"}`)
	status, msg := rawWith(t, "POST", srv.URL, sk, body, map[string]string{"MCP-Protocol-Version": "2025-03-26"})
	if status != http.StatusBadRequest || !strings.Contains(msg, "one call per request") || writes.Load() != 0 {
		t.Errorf("large batch: HTTP %d, %d writes", status, writes.Load())
	}
}

// Replay the discovery and tool requests of two older test clients.
func TestLegacyClientRequests(t *testing.T) {
	_, srv, sk := setup(t)
	for _, req := range []struct{ body, want string }{
		{`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`, `"protocolVersion"`},
		{`{"jsonrpc":"2.0","method":"notifications/initialized"}`, ""},
		{`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, `"tools"`},
		{`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"play","version":"1"}}}`, `"protocolVersion"`},
		{`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"artifacts","arguments":{}}}`, `"content"`},
		{`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"inbox","arguments":{}}}`, `"content"`},
	} {
		status, body := rawWith(t, "POST", srv.URL, sk, req.body, nil)
		if status/100 != 2 || !strings.Contains(body, req.want) || strings.Contains(body, `"isError":true`) {
			t.Errorf("%s: HTTP %d %.100s", req.body, status, body)
		}
	}
}

// The waits of a batch run at once and are each counted as an open call, so
// the account's limit holds; the writes of a batch are each counted too.
func TestABatchIsCountedCallByCall(t *testing.T) {
	var open, peak, writes atomic.Int64
	_, srv, sk := setupDeps(t, func(_ *testkit.Env, d *mcphttp.Deps) {
		d.HoldOpen = func(kernel.OwnerID) (func(), error) {
			if n := open.Add(1); n > peak.Load() {
				peak.Store(n)
			}
			return func() { open.Add(-1) }, nil
		}
		d.AllowWrite = func(string) error { writes.Add(1); return nil }
	})
	cs := connect(t, srv.URL, sk)
	out, _ := call(t, cs, "ask", map[string]any{"why": "w", "if_yes": "y", "if_no": "n", "text": "Go?", "choices": []string{"yes", "no"}})
	var asked struct {
		Question string `json:"question"`
	}
	_ = json.Unmarshal([]byte(out), &asked)
	writes.Store(0)
	start := time.Now()
	status, _ := rawWith(t, "POST", srv.URL, sk, batchOf(20, "wait", fmt.Sprintf(`{"question_id":%q,"seconds":1}`, asked.Question)), nil)
	t.Logf("20 waits of 1 s in one batch: HTTP %d after %v, %d open at once", status, time.Since(start), peak.Load())
	if peak.Load() < 2 {
		t.Errorf("the waits of a batch did not run at once: peak %d", peak.Load())
	}
	status, _ = rawWith(t, "POST", srv.URL, sk, batchOf(7, "archive", `{"artifact":"t_none"}`), nil)
	if writes.Load() != 7 {
		t.Errorf("7 writes in a batch (HTTP %d) were counted as %d", status, writes.Load())
	}
}

// A key that no longer works should hear why and what to do, as it does on
// the HTTP API and in the middle of a wait.
func TestWantsAnEndedKeyToldWhatToDo(t *testing.T) {
	e, srv, sk := setup(t)
	p, err := e.Access.Authenticate(context.Background(), sk)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Access.RevokeSession(context.Background(), p.Owner, p.SessionID); err != nil {
		t.Fatal(err)
	}
	status, body := rawWith(t, "POST", srv.URL, sk, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list","arguments":{}}}`, nil)
	t.Logf("a revoked session's call: HTTP %d %q", status, strings.TrimSpace(body))
	if status != http.StatusUnauthorized {
		t.Fatalf("a revoked session's call: HTTP %d", status)
	}
	if !strings.Contains(body, "revoked") || !strings.Contains(body, "cadenza mcp --remote") {
		t.Errorf("a revoked session hears only %q: not that it was revoked, nor what to do", strings.TrimSpace(body))
	}
}

func TestARemovedMachinesSessionIsRefused(t *testing.T) {
	e, srv, sk := setup(t)
	p, err := e.Access.Authenticate(context.Background(), sk)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Access.RemoveMachine(context.Background(), p.Owner, p.MachineID); err != nil {
		t.Fatal(err)
	}
	status, body := rawWith(t, "POST", srv.URL, sk, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list","arguments":{}}}`, nil)
	t.Logf("a removed machine's session: HTTP %d %q", status, strings.TrimSpace(body))
	if status != http.StatusUnauthorized {
		t.Errorf("a removed machine's session still calls tools: HTTP %d", status)
	}
	if !strings.Contains(body, "machine was removed") || !strings.Contains(body, "cadenza mcp --remote") {
		t.Error("missing removal reason or remote instructions")
	}
}

func TestRemoteSessionKeyAdvice(t *testing.T) {
	e, srv, sk := setup(t)
	e.Clock.Advance(8 * 24 * time.Hour)
	for key, reason := range map[string]string{sk: "expired", "cz_sk_unknown": "unknown session key", "cz_mk_unknown": "Bearer token"} {
		status, body := rawWith(t, "POST", srv.URL, key, `{}`, nil)
		remote := strings.Contains(body, "cadenza mcp --remote")
		if status != http.StatusUnauthorized || !strings.Contains(body, reason) || strings.Contains(body, key) || remote != strings.HasPrefix(key, "cz_sk_") {
			t.Errorf("expected %q and advice for the right kind of key", reason)
		}
	}
}

// Clients decide by these hints whether to ask their person before a call.
func TestWantsHintsForReadOnlyAndDestructiveTools(t *testing.T) {
	_, srv, sk := setup(t)
	res, err := connect(t, srv.URL, sk).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var none []string
	for _, tool := range res.Tools {
		if tool.Annotations == nil {
			none = append(none, tool.Name)
		}
	}
	if len(none) > 0 {
		t.Errorf("%d of %d tools carry no read-only or destructive hint: %s", len(none), len(res.Tools), strings.Join(none, ", "))
	}
}

// What a client with a protocol version the server doesn't know gets.
func TestProtocolVersions(t *testing.T) {
	_, srv, sk := setup(t)
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	for _, v := range append(mcp.SupportedProtocolVersions(), "", "1999-01-01", "2099-01-01") {
		h := map[string]string{}
		if v != "" {
			h["MCP-Protocol-Version"] = v
		}
		status, body := rawWith(t, "POST", srv.URL, sk, list, h)
		t.Logf("tools/list with version header %q: HTTP %d %.120q", v, status, body)
		init := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":%q,"capabilities":{},"clientInfo":{"name":"probe","version":"1"}}}`, v)
		status, body = rawWith(t, "POST", srv.URL, sk, init, nil)
		var got struct {
			Result struct {
				ProtocolVersion string `json:"protocolVersion"`
			} `json:"result"`
		}
		_ = json.Unmarshal([]byte(body), &got)
		t.Logf("initialize asking for %q: HTTP %d, server answers version %q", v, status, got.Result.ProtocolVersion)
	}
	status, body := rawWith(t, "POST", srv.URL, sk, list, map[string]string{"MCP-Protocol-Version": "1999-01-01"})
	if status != http.StatusBadRequest || strings.Contains(body, "sk_") {
		t.Errorf("an unknown version header: HTTP %d %q", status, body)
	}
}

// Methods, origins, sizes and nesting as the endpoint answers them today.
func TestTransportEdges(t *testing.T) {
	_, srv, sk := setup(t)
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list","arguments":{}}}`
	for _, m := range []string{"GET", "DELETE", "PUT"} {
		status, body := rawWith(t, m, srv.URL, sk, "", nil)
		t.Logf("%s: HTTP %d %.80q", m, status, body)
		if status == http.StatusOK {
			t.Errorf("%s is answered", m)
		}
	}
	status, body := rawWith(t, "POST", srv.URL, sk, list, map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"})
	t.Logf("a call from another site's page with a valid key: HTTP %d %.80q", status, body)
	status, body = rawWith(t, "POST", srv.URL, sk, list, map[string]string{"Content-Type": "text/plain"})
	t.Logf("Content-Type text/plain: HTTP %d %.80q", status, body)

	big := strings.Repeat("a", 2<<20)
	status, body = rawWith(t, "POST", srv.URL, sk, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"post","arguments":{"title":"Big","template":"note","data":{"body":"x","more":"`+big+`"}}}}`, nil)
	t.Logf("a 2 MB call (the HTTP API reads 1 MB): HTTP %d %.200q", status, body)
	status, body = rawWith(t, "POST", srv.URL, sk, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ask","arguments":{"text":"`+big+`","why":"w","if_yes":"y","if_no":"n"}}}`, nil)
	t.Logf("a 2 MB question: HTTP %d %.200q", status, body)
	status, body = rawWith(t, "POST", srv.URL, sk, `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"x":"`+strings.Repeat("a", 5<<20)+`"}}`, nil)
	t.Logf("a 5 MB call: HTTP %d %.120q", status, body)
	if status != http.StatusRequestEntityTooLarge {
		t.Errorf("a call over 4 MB: HTTP %d", status)
	}

	for _, depth := range []int{100, 9000, 200000} {
		nested := strings.Repeat(`{"a":`, depth) + "1" + strings.Repeat("}", depth)
		start := time.Now()
		status, body = rawWith(t, "POST", srv.URL, sk, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"post","arguments":{"title":"Deep","template":"note","data":{"body":"x","deep":`+nested+`}}}}`, nil)
		t.Logf("data nested %d deep: HTTP %d after %v %.160q", depth, status, time.Since(start), body)
		if status >= 500 {
			t.Errorf("data nested %d deep: HTTP %d", depth, status)
		}
	}
}

// Many calls at once in one connection each get their own answer.
func TestManyCallsAtOnceKeepTheirAnswers(t *testing.T) {
	_, srv, sk := setup(t)
	cs := connect(t, srv.URL, sk)
	var wg sync.WaitGroup
	var wrong atomic.Int64
	for i := range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			name := fmt.Sprintf("no-such-template-%d", i)
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "templates", Arguments: map[string]any{"name": name}})
			if err != nil || len(res.Content) == 0 || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, name) {
				wrong.Add(1)
			}
		}()
	}
	wg.Wait()
	if wrong.Load() > 0 {
		t.Errorf("%d of 40 calls at once got an answer that is not theirs", wrong.Load())
	}
}
