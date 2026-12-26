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
	if err != nil {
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
	if err != nil {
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
