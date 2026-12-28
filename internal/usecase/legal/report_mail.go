// Emails about the public form's reports: the first at once, the ones that
// follow gathered into one email with their number.

package legal

import (
	"context"
	"sync"
	"time"
)

// gatherFor is the least time between two emails about new reports.
const gatherFor = 15 * time.Minute

// gathered counts the reports no email told about yet.
type gathered struct {
	mu      sync.Mutex
	last    time.Time // when the last email went out; zero before the first
	waiting int
}

// first reports whether a new report gets its own email now; if not it waits.
func (g *gathered) first(now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.waiting > 0 || now.Sub(g.last) < gatherFor {
		g.waiting++
		return false
	}
	g.last = now
	return true
}

// add counts a report that never gets its own email.
func (g *gathered) add() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.waiting++
}

// take is how many reports the next email tells about: none before it is due,
// unless the server stops.
func (g *gathered) take(now time.Time, stopping bool) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.waiting == 0 || !stopping && now.Sub(g.last) < gatherFor {
		return 0
	}
	n := g.waiting
	g.waiting, g.last = 0, now
	return n
}

// MailWaiting tells the admins how many reports came since the last email,
// once that email is long enough ago. The server calls it every minute.
func (s *Service) MailWaiting(ctx context.Context) { s.mailWaiting(ctx, false) }

// FinishMail tells about the reports still waiting for an email when the
// server stops: nothing else remembers them.
func (s *Service) FinishMail(ctx context.Context) { s.mailWaiting(ctx, true) }

func (s *Service) mailWaiting(ctx context.Context, stopping bool) {
	if s.d.Notify == nil {
		return
	}
	n := s.reports.take(s.d.Clock.Now(), stopping)
	if n == 0 {
		return
	}
	if err := s.d.Notify.MoreReports(ctx, n); err != nil {
		s.d.Log.ErrorContext(ctx, "emailing the admins about new reports failed", "reports", n, "err", err)
	}
}
