package sqlite

// This file is the source of postgres/events.go: `make gen` copies it with the
// package name and import path changed. Edit it here only.

import (
	"context"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/sqlite/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func (r *repo) AppendEvent(ctx context.Context, e *eventlogdomain.Event) error {
	seq, err := r.q.AppendEvent(ctx, db.AppendEventParams{OwnerID: string(e.Owner), Kind: e.Kind, ThreadID: e.ThreadID,
		RefID: e.RefID, SessionID: e.SessionID, At: ms(e.At)})
	if err != nil {
		return wrap(err, "append event")
	}
	e.Seq = seq
	return nil
}

func (r *repo) ListEvents(ctx context.Context, owner kernel.OwnerID, after int64, limit int) ([]eventlogdomain.Event, error) {
	rows, err := r.q.ListEvents(ctx, db.ListEventsParams{OwnerID: string(owner), AfterSeq: after, RowLimit: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list events")
	}
	out := make([]eventlogdomain.Event, 0, len(rows))
	for _, e := range rows {
		out = append(out, eventlogdomain.Event{Seq: e.Seq, Owner: kernel.OwnerID(e.OwnerID), Kind: e.Kind, ThreadID: e.ThreadID,
			RefID: e.RefID, SessionID: e.SessionID, At: tm(e.At)})
	}
	return out, nil
}

// ListEventsAfter lists every owner's events after a sequence number.
func (r *repo) ListEventsAfter(ctx context.Context, after int64, limit int) ([]eventlogdomain.Event, error) {
	rows, err := r.q.ListEventsAfter(ctx, db.ListEventsAfterParams{AfterSeq: after, RowLimit: int64(limit)})
	if err != nil {
		return nil, wrap(err, "list events")
	}
	out := make([]eventlogdomain.Event, 0, len(rows))
	for _, e := range rows {
		out = append(out, eventlogdomain.Event{Seq: e.Seq, Owner: kernel.OwnerID(e.OwnerID), Kind: e.Kind, ThreadID: e.ThreadID,
			RefID: e.RefID, SessionID: e.SessionID, At: tm(e.At)})
	}
	return out, nil
}

func (r *repo) OldestSeq(ctx context.Context, owner kernel.OwnerID) (int64, error) {
	v, err := r.q.OldestEventSeq(ctx, string(owner))
	return v, wrap(err, "oldest event")
}

func (r *repo) LatestSeq(ctx context.Context, owner kernel.OwnerID) (int64, error) {
	v, err := r.q.LatestEventSeq(ctx, string(owner))
	return v, wrap(err, "latest event")
}

func (r *repo) MaxSeq(ctx context.Context) (int64, error) {
	v, err := r.q.MaxEventSeq(ctx)
	return v, wrap(err, "max event")
}

func (r *repo) DeleteEventsBefore(ctx context.Context, before time.Time) (int64, error) {
	n, err := r.q.DeleteEventsBefore(ctx, ms(before))
	return n, wrap(err, "prune events")
}
