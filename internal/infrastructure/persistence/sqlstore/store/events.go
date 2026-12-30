package store

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/mutex-solutions/cadenza/internal/domain/eventlogdomain"
	"github.com/mutex-solutions/cadenza/internal/infrastructure/persistence/sqlstore/store/db"
	"github.com/mutex-solutions/cadenza/internal/kernel"
)

func (r *repo) AppendEvent(ctx context.Context, e *eventlogdomain.Event) error {
	seq, err := r.q.AppendEvent(ctx, db.AppendEventParams{OwnerID: string(e.Owner), Kind: e.Kind, ThreadID: e.ThreadID,
		RefID: e.RefID, SessionID: e.SessionID, At: ms(e.At)})
	r.returned(err, 1)
	if err := r.ended(err); err != nil {
		return wrap(err, "append event")
	}
	e.Seq = seq
	return nil
}

// AppendEventForAll stores e and, for each other person who can open its
// artifact now, member.
func (r *repo) AppendEventForAll(ctx context.Context, e, member eventlogdomain.Event) ([]eventlogdomain.Event, error) {
	rows, err := r.q.AppendEventForAll(ctx, db.AppendEventForAllParams{OwnerID: string(e.Owner), Kind: e.Kind, ThreadID: e.ThreadID,
		RefID: e.RefID, SessionID: e.SessionID, At: ms(e.At), MemberKind: member.Kind, MemberRefID: member.RefID})
	r.returned(err, len(rows))
	if err := r.ended(err); err != nil {
		return nil, wrap(err, "append event")
	}
	out := make([]eventlogdomain.Event, 1, max(len(rows), 1))
	for _, row := range rows {
		if row.OwnerID == string(e.Owner) {
			e.Seq = row.Seq
			continue
		}
		member.Seq, member.Owner = row.Seq, kernel.OwnerID(row.OwnerID)
		out = append(out, member)
	}
	out[0] = e
	slices.SortFunc(out[1:], func(a, b eventlogdomain.Event) int { return cmp.Compare(a.Seq, b.Seq) })
	return out, nil
}

type eventReader struct{ s *Store }

func (r eventReader) ListEvents(ctx context.Context, owner kernel.OwnerID, after int64, limit int) ([]eventlogdomain.Event, error) {
	rows, err := r.s.q.ListEvents(ctx, db.ListEventsParams{OwnerID: string(owner), AfterSeq: after, RowLimit: int64(limit)})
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
func (r eventReader) ListEventsAfter(ctx context.Context, after int64, limit int) ([]eventlogdomain.Event, error) {
	rows, err := r.s.q.ListEventsAfter(ctx, db.ListEventsAfterParams{AfterSeq: after, RowLimit: int64(limit)})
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

func (r eventReader) OldestSeq(ctx context.Context, owner kernel.OwnerID) (int64, error) {
	v, err := r.s.q.OldestEventSeq(ctx, string(owner))
	return v, wrap(err, "oldest event")
}

func (r eventReader) LatestSeq(ctx context.Context, owner kernel.OwnerID) (int64, error) {
	v, err := r.s.q.LatestEventSeq(ctx, string(owner))
	return v, wrap(err, "latest event")
}

func (r eventReader) MaxSeq(ctx context.Context) (int64, error) {
	v, err := r.s.q.MaxEventSeq(ctx)
	return v, wrap(err, "max event")
}

func (r eventReader) DeleteEventsBefore(ctx context.Context, before time.Time) (int64, error) {
	var n int64
	err := r.s.runTx(ctx, func(tx *repo) error {
		if err := tx.q.RememberExpiredEvents(ctx, ms(before)); err != nil {
			return wrap(err, "remember expired events")
		}
		var err error
		n, err = tx.q.DeleteEventsBefore(ctx, ms(before))
		return wrap(err, "prune events")
	})
	return n, err
}
