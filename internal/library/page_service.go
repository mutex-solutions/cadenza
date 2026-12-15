package library

import (
	"context"

	"github.com/mutex-solutions/cadenza/internal/eventlog"
	"github.com/mutex-solutions/cadenza/internal/kernel"
	"github.com/mutex-solutions/cadenza/internal/spec"
)

// Library is one page of the owner's library (ADR-0010). The first page
// also counts the whole library, so "5 of 1,240" and every group heading are
// true before the rest is loaded; later pages are one read each.
func (s *Service) Library(ctx context.Context, owner kernel.OwnerID, in spec.LibraryQuery) (spec.LibraryPage, error) {
	f, err := ParseFilter(in)
	if err != nil {
		return spec.LibraryPage{}, err
	}
	f.Now = kernel.Millis(s.clock.Now())
	after, err := ParseCursor(in.Cursor)
	if err != nil {
		return spec.LibraryPage{}, err
	}
	limit, err := PageLimit(in.Limit)
	if err != nil {
		return spec.LibraryPage{}, err
	}
	if len(f.Words) > 0 {
		// One small read: names are matched in Go (see Places).
		places, err := s.store.LibraryPlaces(ctx, owner)
		if err != nil {
			return spec.LibraryPage{}, err
		}
		f.Places = places.Match(f.Words)
	}
	// Taken before reading: whatever commits later is in the events after
	// it, so a client following them misses nothing (it may see a change
	// twice, which it applies once).
	out := spec.LibraryPage{AsOf: s.pub.Released(), Items: make([]spec.LibraryItem, 0, limit)}
	rows, err := s.store.LibraryPage(ctx, owner, PageQuery{Filter: f, After: after, Limit: limit + 1})
	if err != nil {
		return spec.LibraryPage{}, err
	}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		out.Next = Cursor{UpdatedAt: kernel.Millis(last.UpdatedAt), ID: last.ID}.String()
	}
	for _, r := range rows {
		out.Items = append(out.Items, r.Item())
	}
	if after == nil {
		// A second statement, not one snapshot with the rows (see Pages).
		counts, err := s.store.LibraryCounts(ctx, owner, f)
		if err != nil {
			return spec.LibraryPage{}, err
		}
		c := FoldCounts(counts)
		out.Counts = &c
	}
	return out, nil
}

// Star stars an artifact (R83). Stars are the owner's own marks: starring
// leaves the artifact as it was, so it does not move in the library.
func (s *Service) Star(ctx context.Context, owner kernel.OwnerID, id string) error {
	return s.setStar(ctx, owner, id, true)
}

// Unstar removes the owner's star from an artifact.
func (s *Service) Unstar(ctx context.Context, owner kernel.OwnerID, id string) error {
	return s.setStar(ctx, owner, id, false)
}

func (s *Service) setStar(ctx context.Context, owner kernel.OwnerID, id string, on bool) error {
	now := s.clock.Now()
	return s.tx(ctx, func(r Repo, rec *recorder) error {
		t, err := r.GetThread(ctx, owner, id)
		if err != nil {
			return err
		}
		var changed bool
		if on {
			changed, err = r.AddStar(ctx, owner, t.ID, now)
		} else {
			changed, err = r.RemoveStar(ctx, owner, t.ID)
		}
		if err != nil || !changed {
			return err
		}
		// Other devices of the owner update their star from this event.
		_, err = rec.add(ctx, eventlog.Event{Owner: owner, Kind: spec.EventStarChanged, ThreadID: t.ID, RefID: t.ID, At: now})
		return err
	})
}

// NeedsYou counts the artifacts waiting for the owner, the number on app
// icons and in notifications (badge counts, ADR-0016).
func (s *Service) NeedsYou(ctx context.Context, owner kernel.OwnerID) (int, error) {
	rows, err := s.store.LibraryCounts(ctx, owner, Filter{})
	if err != nil {
		return 0, err
	}
	return FoldCounts(rows).NeedsYou, nil
}
