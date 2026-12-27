package harness

import (
	"fmt"
	"io"
	"log/slog"
	"os"

	"strings"
	"testing"

	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	oteltrace "go.opentelemetry.io/otel/trace"

	"github.com/mutex-solutions/cadenza/internal/app"
	"github.com/mutex-solutions/cadenza/internal/bench/dataset"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// TestJourneyTrees uses the real mux and SQLite, without a socket or collector.
func TestJourneyTrees(t *testing.T) {
	dir := t.TempDir()
	db, _, m, err := prepare(t.Context(), Engine{}, smallShape(), cacheDir, dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := app.LoadConfig(func(k string) string { return map[string]string{"CADENZA_DATA_DIR": dir, "CADENZA_DATABASE": db}[k] })
	if err != nil {
		t.Fatal(err)
	}
	exporter := tracetest.NewInMemoryExporter()
	s, err := app.New(t.Context(), cfg, "bench", slog.New(slog.NewTextHandler(io.Discard, nil)), app.WithSpanExporter(exporter))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	h := s.Handler()
	var login spec.LoginOutput
	sharingCall(t, h, Call{Method: "POST", Path: "/api/v1/auth/login", Body: spec.LoginInput{Password: dataset.Password}}, &login)
	th := m.Threads[0]
	session := m.Sessions[th.Session]
	var key spec.SessionKeyOutput
	sharingCall(t, h, Call{Method: "POST", Path: "/api/v1/sessions", Token: m.Machines[session.Machine].Key, Body: spec.SessionKeyInput{Agent: session.Agent, AgentSessionID: session.External}}, &key)
	var info spec.TemplateInfo
	sharingCall(t, h, Call{Method: "GET", Path: "/api/v1/templates/progress", Token: login.Token}, &info)
	w := &World{run: "journey", example: info.Example, m: m, owner: login.Token, probe: agent{key: key.SessionKey}, fixtures: []fixture{{id: th.ID}}}
	var root *os.Root
	if out := os.Getenv("CADENZA_BENCH_TREES"); out != "" {
		root, err = os.OpenRoot(out)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
	}
	for _, name := range []string{"library", "thread-view", "thread-read", "file-url", "events", "artifacts", "artifact", "post-new", "ask", "answer"} {
		exporter.Reset()
		action, _ := byName(name)
		call := action.Call(w, 0)
		switch name {
		case "post-new":
			var out spec.ShowOutput
			sharingCall(t, h, call, &out)
			w.fixtures = []fixture{{id: out.ThreadID, posts: []string{out.PostID}}}
		case "ask":
			var out spec.AskOutput
			sharingCall(t, h, call, &out)
			w.queue = []string{out.QuestionID}
		default:
			sharingCall(t, h, call, nil)
		}
		tree := callTree(exporter.GetSpans())
		for _, want := range []string{"usecase.", "permission.authenticate", "sql."} {
			if !strings.Contains(tree, want) {
				t.Errorf("no %s in %s", want, name)
			}
		}
		for _, secret := range []string{"New task", "Which **option**", th.ID, login.Token, key.SessionKey} {
			if strings.Contains(tree, secret) {
				t.Fatal("private value in trace")
			}
		}
		if root != nil {
			if err := root.WriteFile(name+".txt", []byte(tree), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Parent ids preserve nesting even for concurrent siblings and repeated calls.
func callTree(spans tracetest.SpanStubs) string {
	children := map[oteltrace.SpanID]tracetest.SpanStubs{}
	for _, s := range spans {
		id := s.Parent.SpanID()
		children[id] = append(children[id], s)
	}
	var b strings.Builder
	var visit func(oteltrace.SpanID, string)
	visit = func(parent oteltrace.SpanID, indent string) {
		counts := map[string]int{}
		for _, s := range children[parent] {
			counts[s.Name]++
			fmt.Fprintf(&b, "%s%s #%d %s\n", indent, s.Name, counts[s.Name], s.EndTime.Sub(s.StartTime))
			visit(s.SpanContext.SpanID(), indent+"  ")
		}
	}
	visit(oteltrace.SpanID{}, "")
	return b.String()
}
