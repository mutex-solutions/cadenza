// Whether a report from the public form is stored, only counted or refused.

package legal

import (
	"cmp"
	"context"
	"strings"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// keep stores r, or counts it on the newest of its page's open reports when
// there are maxOpen of them, and returns that one's id. A legal notice is
// stored or refused, never counted. missing says that r's address shows nothing.
func (s *Service) keep(ctx context.Context, r *Report, missing bool) (on string, err error) {
	s.keeping.Lock()
	defer s.keeping.Unlock()
	if IsNotice(r.Reason) {
		return "", s.keepNotice(ctx, r, missing)
	}
	open, err := s.d.Store.OpenReportsOf(ctx, r.Page(), maxOpen)
	if err != nil {
		return "", err
	}
	if len(open) == maxOpen {
		counted, err := s.d.Store.CountOnReport(ctx, open[0])
		if counted || err != nil {
			return open[0], err
		}
		// Decided a moment ago, so there is room for this one.
	}
	return "", s.store(ctx, r, missing)
}

// store stores r, after making room when its address shows nothing.
func (s *Service) store(ctx context.Context, r *Report, missing bool) error {
	if missing {
		if err := s.makeRoom(ctx); err != nil {
			return err
		}
	}
	return s.d.Store.CreateReport(ctx, r)
}

// What one report does at most for the limit of maxMissing: how many of the
// reports about addresses that showed nothing it looks at again, and how many
// it drops. More than one goes only while there are too many of them.
const (
	looksAgain = 5
	mostDrops  = 3
)

// lookedAt is a report's place among those about addresses that showed
// nothing, oldest first; zero is before all.
type lookedAt struct {
	at time.Time
	id string
}

// makeRoom keeps the reports about addresses that show nothing below
// maxMissing, so that one more fits. First it looks at a few of them again, in
// turn: one whose address shows something by now counts as any other report
// from then on. If there is still no room it drops the oldest, ordinary ones
// before legal notices. Each address is looked at again first: a report is
// never dropped once its address shows something. The answer to the reporter
// stays the same as for any other report, so it doesn't tell whether a private
// link exists.
func (s *Service) makeRoom(ctx context.Context) error {
	n, err := s.d.Store.CountMissingReports(ctx, maxMissing-1+mostDrops)
	tooMany := n - (maxMissing - 1)
	if err != nil || tooMany <= 0 {
		return err
	}
	again, err := s.d.Store.MissingReportsAfter(ctx, s.looked.at, s.looked.id, looksAgain)
	if err != nil {
		return err
	}
	for _, r := range again {
		shows, err := s.showsNow(ctx, r)
		if err != nil {
			return err
		}
		if shows {
			tooMany--
		}
	}
	s.looked = lookedAt{}
	if len(again) == looksAgain { // otherwise the next one starts again with the oldest
		s.looked = lookedAt{at: again[looksAgain-1].CreatedAt, id: again[looksAgain-1].ID}
	}
	if tooMany <= 0 {
		return nil
	}
	old, err := s.d.Store.MissingReports(ctx, tooMany)
	if err != nil {
		return err
	}
	for _, r := range old {
		if shows, err := s.showsNow(ctx, r); err != nil {
			return err
		} else if shows {
			continue
		}
		dropped, err := s.d.Store.DropMissingReport(ctx, r.ID)
		if err != nil {
			return err
		}
		if dropped {
			s.d.Log.WarnContext(ctx, "a report was dropped: its address shows nothing, and there are too many such reports",
				"report", r.ID, "reason", r.Reason, "page", r.pageKind(), "created_at", r.CreatedAt)
		}
	}
	return nil
}

// showsNow looks again at the address of r, a report about one that showed
// nothing. When it shows something, r is stored as about the page's lasting
// address and no longer counts against maxMissing. What was there when the
// report arrived stays unknown, so an admin sees no version of the page.
func (s *Service) showsNow(ctx context.Context, r Report) (bool, error) {
	shown, err := s.d.CheckTarget(ctx, r.Path)
	if kernel.Is(err, kernel.KindNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, s.d.Store.ReportShows(ctx, r.ID, cmp.Or(shown.Path, r.Path), s.d.Clock.Now())
}

// keepNotice stores a legal notice, unless its page has maxNotices open ones.
func (s *Service) keepNotice(ctx context.Context, r *Report, missing bool) error {
	open, err := s.d.Store.CountOpenNotices(ctx, r.Page())
	if err != nil {
		return err
	}
	if open < maxNotices {
		return s.store(ctx, r, missing)
	}
	s.d.Log.WarnContext(ctx, "a legal notice was not stored: its page has too many open ones; the sender was told to write to the operator",
		"reason", r.Reason, "page", r.pageKind(), "open", open)
	return kernel.Conflict("your report was not stored: this page already has %d legal notices waiting for a decision", open).
		WithFix("%s", s.writeInstead()).WithReason(kernel.ReasonTooMany)
}

// writeInstead says how a notice reaches the operator without the form.
func (s *Service) writeInstead() string {
	to := s.d.Contact
	if mail, ok := strings.CutPrefix(to, "mailto:"); ok {
		to, _, _ = strings.Cut(mail, "?") // without a subject
	}
	if to == "" {
		to = "the person who runs this server"
	}
	return "send your notice to " + to + " instead"
}
