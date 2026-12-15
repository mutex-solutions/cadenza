package eventlog

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// fakeTx is a transaction runner whose commit fails when commitErr is set,
// after fn has run (the outcome is then unknown).
type fakeTx struct{ commitErr error }

func (f fakeTx) inTx(_ context.Context, fn func(number) error) error {
	if err := fn(number(1)); err != nil {
		return err
	}
	return f.commitErr
}

func runTx(b *Bus, tx fakeTx, fnErr error) error {
	t := b.Batch()
	return InTx(ctx, t, tx.inTx, func(n number) error {
		if _, err := t.Append(ctx, n, eventlogdomain.Event{}); err != nil {
			return err
		}
		return fnErr
	})
}

func TestInTxCommitsWhenTheCommitOutcomeIsUnknown(t *testing.T) {
	b := NewBus(0)
	s := b.Subscribe(10)
	defer s.Close()
	broken := errors.New("connection lost during COMMIT")
	if err := runTx(b, fakeTx{commitErr: broken}, nil); !errors.Is(err, broken) {
		t.Fatalf("want the commit error, got %v", err)
	}
	// The change may have committed; releasing it is harmless, skipping it is not.
	wantSeqs(t, s, 1)
	if b.OpenBatches() != 0 {
		t.Fatal("batch left open")
	}
}

func TestInTxAbortsWhenFnFails(t *testing.T) {
	b := NewBus(0)
	s := b.Subscribe(10)
	defer s.Close()
	if err := runTx(b, fakeTx{}, errors.New("invalid")); err == nil {
		t.Fatal("want fn's error")
	}
	wantSeqs(t, s)
	if b.OpenBatches() != 0 || b.Released() != 0 {
		t.Fatalf("open %d, released %d", b.OpenBatches(), b.Released())
	}
}

func TestInTxAbortsWhenFnPanics(t *testing.T) {
	b := NewBus(0)
	func() {
		defer func() { _ = recover() }()
		tx := b.Batch()
		_ = InTx(ctx, tx, fakeTx{}.inTx, func(n number) error {
			if _, err := tx.Append(ctx, n, eventlogdomain.Event{}); err != nil {
				return err
			}
			panic("boom")
		})
	}()
	if b.OpenBatches() != 0 {
		t.Fatal("a panic left the batch open; every later event would be held")
	}
}

func TestBusWarnsOnceAboutAStalledBatch(t *testing.T) {
	var logs bytes.Buffer
	clock := kernel.NewFakeClock(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC))
	b := NewBus(0, WithClock(clock), WithLog(slog.New(slog.NewTextHandler(&logs, nil))))
	stuck := appendN(t, b, 1)
	appendN(t, b, 2).Commit() // held behind 1
	if logs.Len() != 0 {
		t.Fatalf("warned too early: %s", logs.String())
	}
	clock.Advance(StallWarning)
	appendN(t, b, 3).Commit()
	appendN(t, b, 4).Commit()
	if n := strings.Count(logs.String(), "level=WARN"); n != 1 {
		t.Fatalf("want one warning, got %d: %s", n, logs.String())
	}
	if !strings.Contains(logs.String(), "held_events=2") {
		t.Fatalf("warning should say how much is held: %s", logs.String())
	}
	stuck.Commit()
	if b.Released() != 4 {
		t.Fatalf("Released = %d", b.Released())
	}
}

func TestBusDoesNotWarnWhenNothingIsHeld(t *testing.T) {
	var logs bytes.Buffer
	clock := kernel.NewFakeClock(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC))
	b := NewBus(0, WithClock(clock), WithLog(slog.New(slog.NewTextHandler(&logs, nil))))
	slow := appendN(t, b, 2)
	clock.Advance(time.Minute)
	appendN(t, b, 1).Commit() // the next number: delivered, nothing waits
	slow.Commit()
	if logs.Len() != 0 {
		t.Fatalf("no events waited, yet: %s", logs.String())
	}
}
