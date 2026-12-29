// Whether a report from the public form is stored, only counted or refused.

package legal

import (
	"context"
	"strings"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// keep stores r, or counts it on the newest of its page's open reports when
// there are maxOpen of them, and returns that one's id. A legal notice is
// stored or refused, never counted.
func (s *Service) keep(ctx context.Context, r *Report) (on string, err error) {
	s.keeping.Lock()
	defer s.keeping.Unlock()
	if IsNotice(r.Reason) {
		return "", s.keepNotice(ctx, r)
	}
	open, err := s.d.Store.OpenReportsOf(ctx, r.page(), maxOpen)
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
	return "", s.d.Store.CreateReport(ctx, r)
}

// keepNotice stores a legal notice, unless its page has maxNotices open ones.
func (s *Service) keepNotice(ctx context.Context, r *Report) error {
	open, err := s.d.Store.CountOpenNotices(ctx, r.page())
	if err != nil {
		return err
	}
	if open < maxNotices {
		return s.d.Store.CreateReport(ctx, r)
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
