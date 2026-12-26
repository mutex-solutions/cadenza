package adapters_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/adapters"
	"github.com/mutex-solutions/cadenza/internal/testkit"
)

// The HTTP API and the MCP endpoint count one agent session's writes
// together: using both doesn't double the limit.
func TestAPIAndMCPShareTheWriteLimit(t *testing.T) {
	e := testkit.New(t)
	e.Owner(t)
	key, _ := e.Session(t, e.Machine(t, "vm-1"), "s-1")
	set := adapters.Settings{Version: "test", AgentWritesPerMinute: 1}
	svc := adapters.Services{Access: e.Access, Signin: e.Signin, Accounts: e.Accounts, Library: e.Library, Permission: e.Permission,
		Files: e.Files, Catalog: e.Catalog, Notify: e.Notify, FileShare: e.FileShare, Links: e.Links, Sharing: e.Sharing, Legal: e.Legal,
		Events: e.Store.Events(), Bus: e.Bus, Clock: e.Clock}
	api := adapters.NewAPI(set, svc)
	mcp := adapters.NewMCP(set, svc, api)
	send := func(h http.Handler, path, body string) (int, string) {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		out, _ := io.ReadAll(w.Result().Body)
		return w.Code, string(out)
	}
	if code, out := send(api, "/api/v1/posts", `{"title":"One","retry_id":"r1","attachments":[{"template":"note","data":{"body":"First."}}]}`); code != http.StatusOK {
		t.Fatalf("the first post: %d %s", code, out)
	}
	_, out := send(mcp, "/api/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"post","arguments":{"title":"Two","template":"note","data":{"body":"Second."}}}}`)
	if !strings.Contains(out, "too many attempts") {
		t.Fatalf("a second write, over MCP: %s", out)
	}
}
