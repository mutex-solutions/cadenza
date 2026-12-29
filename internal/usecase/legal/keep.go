// Whether a report from the public form is stored, only counted or refused.

package legal

import (
	"context"
	"strings"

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

// makeRoom drops the oldest of the reports about addresses that show nothing
// when there are maxMissing of them, ordinary ones before legal notices. Each
// address is looked at again first: a report is never dropped once its address
// shows something. The answer to the reporter stays the same as for any other
// report, so it doesn't tell whether a private link exists.
func (s *Service) makeRoom(ctx context.Context) error {
	old, err := s.d.Store.MissingReports(ctx, maxMissing)
	if err != nil || len(old) < maxMissing {
		return err
	}
	for _, r := range old {
		if _, err := s.d.CheckTarget(ctx, r.Path); err == nil {
			continue
		} else if !kernel.Is(err, kernel.KindNotFound) {
			return err
		}
		dropped, err := s.d.Store.DropMissingReport(ctx, r.ID)
		if err != nil {
			return err
		}
		if dropped {
			s.d.Log.WarnContext(ctx, "a report was dropped: its address shows nothing, and there are too many such reports",
				"report", r.ID, "reason", r.Reason, "path", r.Path, "created_at", r.CreatedAt)
			return nil
		}
	}
	return nil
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
		"reason", r.Reason, "path", r.Path, "open", open)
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
