// A held call times its checks and pickup, not the time between them.
package mcphttp

import (
	"context"
	"testing"
	"time"

	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/library"
)

type tracedQuestionStore struct{ library.Store }

func (s tracedQuestionStore) GetQuestion(ctx context.Context, owner kernel.OwnerID, id string) (*library.Question, error) {
	ctx, end := tracework.Start(ctx, "probe.read")
	defer end()
	return s.Store.GetQuestion(ctx, owner, id)
}

func (s tracedQuestionStore) ListPostQuestions(ctx context.Context, owner kernel.OwnerID, id string) ([]library.Question, error) {
	ctx, end := tracework.Start(ctx, "probe.read")
	defer end()
	return s.Store.ListPostQuestions(ctx, owner, id)
}

func (s tracedQuestionStore) InTx(ctx context.Context, fn func(library.Repo) error) error {
	ctx, end := tracework.Start(ctx, "probe.pickup")
	defer end()
	return s.Store.InTx(ctx, fn)
}

func TestMCPImmediateRequestErrorKeepsOpeningSpan(t *testing.T) {
	w := newAskedWait(t)
	tp := sdk.NewTracerProvider()
	defer func() { must(t, tp.Shutdown(t.Context())) }()
	m := &tracework.Monitor{Tracer: tp.Tracer("test")}
	w.b.client = m.Request(t.Context(), "")
	defer tracework.Finish(w.b.client, "/api/mcp")
	ctx, end := tracework.Start(w.b.client, "usecase.open")
	defer end()
	if _, err := (&opener{b: w.b}).RequestState(ctx, "missing", time.Minute); err == nil {
		t.Fatal("missing request was found")
	}
	if !trace.SpanFromContext(ctx).IsRecording() {
		t.Error("opening span ended without a nap")
	}
}

func TestMCPImmediateAnswerKeepsOpeningSpan(t *testing.T) {
	onBoth(t, func(t *testing.T, w *askedWait, id, _ string) {
		w.answer(t, library.AnswerInput{Text: "yes"})
		tp := sdk.NewTracerProvider()
		defer func() { must(t, tp.Shutdown(t.Context())) }()
		m := &tracework.Monitor{Tracer: tp.Tracer("test")}
		w.b.client = m.Request(t.Context(), "")
		defer tracework.Finish(w.b.client, "/api/mcp")
		ctx, end := tracework.Start(w.b.client, "usecase.wait")
		defer end()
		_, err := w.b.Wait(ctx, id, time.Minute, noPictures)
		must(t, err)
		if !trace.SpanFromContext(ctx).IsRecording() || !trace.SpanFromContext(w.b.client).IsRecording() {
			t.Error("opening span ended without a nap")
		}
	})
}

func TestMCPDeliveryIncludesAwakenedRead(t *testing.T) {
	for _, wake := range []string{"event", "timer"} {
		t.Run(wake, func(t *testing.T) {
			onBoth(t, func(t *testing.T, w *askedWait, id, _ string) {
				if wake == "timer" {
					w.b.d.Bus = nil
				}
				checkMCPDelivery(t, w, id)
			})
		})
	}
}

func checkMCPDelivery(t *testing.T, w *askedWait, id string) {
	rec := tracetest.NewSpanRecorder()
	tp := sdk.NewTracerProvider(sdk.WithSpanProcessor(rec))
	defer func() { must(t, tp.Shutdown(t.Context())) }()
	m := &tracework.Monitor{Tracer: tp.Tracer("test")}
	w.b.client = m.Request(t.Context(), "")
	w.b.d.Library = library.NewService(library.Deps{Store: tracedQuestionStore{w.Store.Library()}, Files: w.Files, Templates: w.Catalog, Renderer: testkit.Markdown{},
		Clock: w.Clock, Publisher: w.Bus, Permissions: w.Permission, Sessions: w.Access, Quota: w.Accounts, BaseURL: w.BaseURL})
	h := w.wait(id, func() {
		if trace.SpanFromContext(w.b.client).IsRecording() {
			t.Error("opening span includes idle wait")
		}
		ctx := m.Request(t.Context(), "")
		_, err := w.Library.Answer(ctx, w.owner, w.post.QuestionIDs[0], library.AnswerInput{Text: "yes"})
		must(t, err)
		tracework.Finish(ctx, "answer")
	})
	if h.err != nil || h.answer != "yes" {
		t.Fatalf("wait: %+v", h)
	}

	last := map[string]sdk.ReadOnlySpan{}
	for _, s := range rec.Ended() {
		last[s.Name()] = s
	}
	delivery := last["delivery.wait"]
	links, events := 1, uint64(0)
	if w.b.d.Bus != nil {
		links, events = 2, 1
	}
	if delivery == nil || len(delivery.Links()) != links || m.Wakes.Load() != events {
		t.Fatal("missing linked wake")
	}
	for _, name := range []string{"probe.read", "permission.authenticate", "probe.pickup"} {
		child := last[name]
		if child == nil || child.Parent().SpanID() != delivery.SpanContext().SpanID() || child.EndTime().After(delivery.EndTime()) {
			t.Errorf("MCP %s outside delivery.wait", name)
		}
	}
}
