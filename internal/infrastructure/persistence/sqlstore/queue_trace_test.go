package sqlstore

import (
	"context"
	"errors"
	"testing"

	"github.com/mutex-solutions/cadenza/internal/pkg/tracework"
)

func TestCancelledWriterCountsQueueTime(t *testing.T) {
	p := SerialWriter(nil, nil, 1)
	release, err := p.LockWrite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	m := new(tracework.Monitor)
	ctx, cancel := context.WithCancel(m.Request(t.Context(), ""))
	cancel()
	if _, err := p.LockWrite(ctx); err == nil {
		t.Fatal("writer passed")
	}
	if _, queued := tracework.Finish(ctx, "write"); queued == 0 {
		t.Fatal("missing writer queue time")
	}
}

func TestCancelledWriterLeavesFreeGateAvailable(t *testing.T) {
	p := SerialWriter(nil, nil, 1)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.LockWrite(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled writer acquired free gate: %v", err)
	}
	if len(p.gate) != 0 {
		t.Fatal("cancelled writer kept gate")
	}
}
