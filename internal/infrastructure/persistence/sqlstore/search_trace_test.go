// Search spans follow the write that triggered the batch.
package sqlstore

import (
	"context"
	"log/slog"
	"testing"
	"testing/synctest"

	sdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

func TestSearchWorkExcludesGatheringPause(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newWaitingWorld(t)
		rec := tracetest.NewSpanRecorder()
		tp := sdk.NewTracerProvider(sdk.WithSpanProcessor(rec))
		defer func() {
			if err := tp.Shutdown(t.Context()); err != nil {
				t.Error(err)
			}
		}()
		m := &tracework.Monitor{Tracer: tp.Tracer("test")}
		ctx, stop := context.WithCancel(m.Background(t.Context()))
		ended := make(chan struct{})
		go func() { defer close(ended); w.fill.Run(ctx, slog.New(slog.DiscardHandler)) }()
		defer func() { stop(); <-ended }()
		synctest.Wait()
		w.rename("t_old")
		writer := m.Request(t.Context(), "")
		w.fill.Soon(writer)
		tracework.Finish(writer, "rename")
		synctest.Wait()
		advance(waitingPause)
		if w.waits() != 0 {
			t.Fatal("rename not indexed")
		}
		for _, span := range rec.Ended() {
			if span.Name() == "job.search" && len(span.Links()) == 1 {
				if span.Links()[0].SpanContext.SpanID() != tracework.Capture(writer).SpanID() {
					t.Error("lost writer link")
				}
				if d := span.EndTime().Sub(span.StartTime()); d >= waitingPause {
					t.Errorf("job.search includes idle gathering pause: %v", d)
				}
				return
			}
		}
		t.Fatal("no linked search job")
	})
}
