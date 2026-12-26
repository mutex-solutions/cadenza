package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/mutex-solutions/cadenza/internal/domain/accessdomain"
	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
	"github.com/mutex-solutions/cadenza/internal/testkit"
	"github.com/mutex-solutions/cadenza/internal/usecase/eventlog"
)

type singleEvent struct{ eventlog.Appender }

func (singleEvent) AppendEvent(_ context.Context, e *eventlogdomain.Event) error {
	e.Seq = 1
	return nil
}

func prepareWaitEvent(t *testing.T, m *tracework.Monitor, b *eventlog.Bus, owner kernel.OwnerID) func() {
	t.Helper()
	writer := m.Request(t.Context(), "")
	batch := b.Batch()
	if _, err := batch.Append(writer, singleEvent{}, eventlogdomain.Event{Owner: owner}); err != nil {
		t.Fatal(err)
	}
	return func() {
		batch.Commit()
		tracework.Finish(writer, "writer")
	}
}

func TestDeliveriesLinkToWriter(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	tp := sdk.NewTracerProvider(sdk.WithSpanProcessor(rec))
	defer func() {
		if err := tp.Shutdown(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	m := &tracework.Monitor{Tracer: tp.Tracer("test")}
	b := eventlog.NewBus(0)
	listen, wait := b.Subscribe(1), b.Subscribe(1)
	defer listen.Close()
	defer wait.Close()
	publish := prepareWaitEvent(t, m, b, "private-owner")
	publish()
	a := &API{recheck: time.Hour}
	w := &streamWriter{failWrite: true}
	a.follow(m.Background(t.Context()), sse{w: w, rc: http.NewResponseController(w)}, &accessdomain.Principal{Owner: "private-owner"}, "", listen, 0)
	seq, _, _, err := a.waitForChange(m.Background(t.Context()), "private-owner", &wait, timers{}, func(eventlogdomain.Event) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	var work tracework.Wait
	read := work.Resume(m.Background(t.Context()), seq)
	if !tracework.Capture(read).IsValid() {
		t.Error("missing wait read span")
	}
	work.End()
	spans := rec.Ended()
	if len(spans) != 3 || m.Streams.Load() != 1 || m.Wakes.Load() != 1 || m.Waits.Load() != 0 {
		t.Fatalf("got %d spans, want writer, stream and wait", len(spans))
	}
	for _, s := range spans[1:] {
		if s.Parent().IsValid() || len(s.Links()) != 1 || s.Links()[0].SpanContext.SpanID() != spans[0].SpanContext().SpanID() {
			t.Errorf("missing producer link on %s", s.Name())
		}
	}
}

func TestHeldRecheckTracesReadAndAuthentication(t *testing.T) {
	for _, wake := range []string{"timer", "event"} {
		t.Run(wake, func(t *testing.T) { synctest.Test(t, func(t *testing.T) { checkHeldTrace(t, wake) }) })
	}
}

func checkHeldTrace(t *testing.T, wake string) {
	e := testkit.New(t)
	owner, _ := e.Owner(t)
	key, _ := e.Session(t, e.Machine(t, "vm"), "s1")
	a := &API{d: Deps{Access: e.Access, Bus: eventlog.NewBus(0)}, streamBase: t.Context()}
	rec := tracetest.NewSpanRecorder()
	tp := sdk.NewTracerProvider(sdk.WithSpanProcessor(rec))
	defer func() {
		if err := tp.Shutdown(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	m := &tracework.Monitor{Tracer: tp.Tracer("test")}
	opening := m.Request(t.Context(), "")
	r := httptest.NewRequestWithContext(opening, "GET", "/?timeout=3", nil)
	r.Header.Set("Authorization", "Bearer "+key)
	var publish func()
	if wake == "event" {
		publish = prepareWaitEvent(t, m, a.d.Bus, owner)
	}
	var checks int
	err := a.holdUntilDecided(httptest.NewRecorder(), r, owner, held{recheck: time.Second}, func(ctx context.Context) (any, bool, error) {
		checks++
		if !trace.SpanFromContext(ctx).IsRecording() {
			t.Error("reread has no live span")
		}
		if publish != nil {
			if checks > 1 {
				return nil, false, nil
			}
			publish()
		}
		return nil, true, nil
	})
	wantChecks, links := 3, 1
	var events uint64
	if wake == "event" {
		wantChecks, links, events = 2, 2, 1
	}
	if err != nil || checks < wantChecks || m.Wakes.Load() != events {
		t.Fatalf("rechecks %d, event wakes %d: %v", checks, m.Wakes.Load(), err)
	}
	assertRechecks(t, rec.Ended(), tracework.Capture(opening).SpanID(), links, checks-1)
}

func assertRechecks(t *testing.T, spans []sdk.ReadOnlySpan, opening trace.SpanID, links, rereads int) {
	t.Helper()
	var deliveries int
	var auth trace.SpanID
	for _, s := range spans {
		switch s.Name() {
		case "permission.authenticate":
			auth = s.Parent().SpanID()
		case "delivery.wait":
			deliveries++
			if len(s.Links()) != links || s.Links()[links-1].SpanContext.SpanID() != opening || s.EndTime().After(s.StartTime()) {
				t.Error("recheck lost listener link or included idle time")
			}
			if deliveries == rereads && auth != s.SpanContext().SpanID() {
				t.Error("final authentication outside delivery.wait")
			}
		}
	}
	if deliveries != rereads {
		t.Errorf("got %d delivery spans for %d rereads", deliveries, rereads)
	}
}
