package mcptools

import (
	"bytes"
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/mutex-solutions/cadenza/internal/spec"
)

// slowWait holds a wait until the test lets it go.
type slowWait struct {
	fakeBackend
	started, release chan struct{}
}

func (s *slowWait) Wait(_ context.Context, id string, _ time.Duration) (any, error) {
	close(s.started)
	<-s.release
	return spec.WaitOutput{QuestionID: id, Status: "answered"}, nil
}

type nopWriteCloser struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (w *nopWriteCloser) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}
func (w *nopWriteCloser) Close() error { return nil }
func (w *nopWriteCloser) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

// A client that closes stdin right after a call still gets its answer
// (QA S-17).
func TestStdioAnswersRequestsReadBeforeTheEnd(t *testing.T) {
	b := &slowWait{started: make(chan struct{}), release: make(chan struct{})}
	s := mcp.NewServer(&mcp.Implementation{Name: "cadenza", Version: "test"}, nil)
	Register(s, b, false)
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"wait","arguments":{"question_id":"q_1"}}}`,
	}, "\n") + "\n"
	out := &nopWriteCloser{}
	done := make(chan error, 1)
	go func() { done <- s.Run(context.Background(), Stdio(io.NopCloser(strings.NewReader(in)), out)) }()
	<-b.started
	close(b.release)
	if err := <-done; err != nil {
		t.Logf("the session ended with %v", err)
	}
	if !strings.Contains(out.String(), `"id":2`) || !strings.Contains(out.String(), "answered") {
		t.Fatalf("the wait's answer was dropped: %s", out.String())
	}
}

// Lines split across reads and writes are still matched by id.
func TestPendingMatchesSplitLines(t *testing.T) {
	p := &pending{ids: map[string]bool{}}
	p.cond = sync.NewCond(&p.mu)
	var in, out lines
	in.each([]byte(`{"id":"a","meth`), func(l []byte) { p.note(l, true) })
	in.each([]byte("od\":\"x\"}\n{\"method\":\"n\"}\n"), func(l []byte) { p.note(l, true) })
	if !p.ids[`"a"`] || len(p.ids) != 1 {
		t.Fatalf("pending %v", p.ids)
	}
	out.each([]byte("{\"id\":\"a\",\"result\":{}}\n"), func(l []byte) { p.note(l, false) })
	if len(p.ids) != 0 {
		t.Fatalf("pending after the answer %v", p.ids)
	}
	p.drain(time.Second)
}
