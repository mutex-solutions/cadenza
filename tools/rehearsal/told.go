package main

import (
	"context"
	"time"
)

// A server tells people about a new version a moment after it was made, so
// that a question about it can say more. What it has not told when it is
// stopped, the next one tells, each event once: right, but which events those
// are is chance, and every start on a copy of the data gives the notifications
// other ids and times. So the old server tells everything before anybody
// looks and before it is stopped, and any notification that is new or gone
// after that is a difference like all others.

// lull is longer than the moment a new version waits (library.PostGrace).
const lull = 3 * time.Second

// telling follows how much a server has told people.
type telling struct {
	told  int64
	since time.Time // when told was last another number
}

// over says that nothing was told for a lull, and that nothing happened in it
// that could still be told.
func (t *telling) over(told int64, lastEvent, now time.Time) bool {
	if told != t.told || t.since.IsZero() {
		t.told, t.since = told, now
	}
	return now.Sub(t.since) >= lull && now.Sub(lastEvent) >= lull
}

// allTold waits until the running server has nothing left to tell anybody.
func (r *run) allTold(ctx context.Context, s site) {
	db, err := s.open()
	if r.report.failed(err, "open the database") {
		return
	}
	defer db.Close()
	var t telling
	done := until(ctx, func() bool {
		var told, last int64
		err = db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM notified_events) + (SELECT count(*) FROM notifications),
(SELECT coalesce(max(at), 0) FROM events)`).Scan(&told, &last)
		return err == nil && t.over(told, time.UnixMilli(last), time.Now())
	})
	if !done {
		r.report.problem("the server goes on telling people about what happened before (%v)", err)
	}
}
