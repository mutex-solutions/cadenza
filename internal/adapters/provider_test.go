package adapters_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/adapters"
	"github.com/mutex-solutions/cadenza/internal/domain/librarydomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

// Stopping the API's streams ends the waits of the MCP endpoint built with
// it, so an agent's wait doesn't hold up the server's shutdown.
func TestStoppingTheStreamsEndsMCPWaits(t *testing.T) {
	e := testkit.New(t)
	e.Owner(t)
	key, agent := e.Session(t, e.Machine(t, "vm-03"), "s-1")
	asked, err := e.Library.Ask(t.Context(), agent, library.AskInput{Text: "Which?", Why: "w", Choices: []string{"a", "b"}, RetryID: "q1"})
	if err != nil {
		t.Fatal(err)
	}
	svc := adapters.Services{Access: e.Access, Signin: e.Signin, Accounts: e.Accounts, Library: e.Library, Permission: e.Permission,
		Files: e.Files, Catalog: e.Catalog, Notify: e.Notify, FileShare: e.FileShare, Links: e.Links, Sharing: e.Sharing, Legal: e.Legal,
		Events: e.Store.Events(), Bus: e.Bus, Clock: kernel.SystemClock{}, Log: slog.New(slog.DiscardHandler)}
	api := adapters.NewAPI(adapters.Settings{Version: "test"}, svc)
	srv := httptest.NewServer(adapters.NewMCP(adapters.Settings{Version: "test"}, svc, api))
	defer srv.Close()

	api.StopStreams()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL, strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"wait","arguments":{"question_id":"`+asked.QuestionID+`","seconds":5}}}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	start := time.Now()
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || !strings.Contains(string(body), librarydomain.QuestionOpen) {
		t.Fatalf("the wait answered %s (%v), want the open question", body, err)
	}
	if took := time.Since(start); took > 4*time.Second {
		t.Fatalf("the wait lasted %v after the streams were stopped", took)
	}
}
