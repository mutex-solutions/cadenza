// Telling the admins about reports the account context stores (Block and
// report), the way they hear about the public form's.

package legal

import (
	"context"
	"sync"
	"time"

	"github.com/mutex-solutions/cadenza/internal/kernel"
)

// The public form takes this many reports a minute from one address; a
// signed-in reporter causes as many emails.
const (
	mailsPerWindow = 5
	mailWindow     = time.Minute
)

// AccountReported tells the admins that account by reported what another
// person sent them. The report is stored already, so nothing here fails it;
// past the limit it still counts as open, only its email is left out.
func (s *Service) AccountReported(ctx context.Context, id string, by kernel.OwnerID) {
	s.d.Log.WarnContext(ctx, "content reported; an admin must decide it", "report", id)
	if s.d.Notify == nil {
		return
	}
	if !s.mails.allow(by, s.d.Clock.Now()) {
		s.d.Log.WarnContext(ctx, "too many reports from one account; no email about this one", "report", id)
		return
	}
	s.logUnsent(ctx, id, s.d.Notify.AccountReported(context.WithoutCancel(ctx), id))
}

// mailLimit counts the emails each reporter caused in fixed windows. It
// keeps live windows only.
type mailLimit struct {
	mu   sync.Mutex
	seen map[kernel.OwnerID]mailCount
}

type mailCount struct {
	start time.Time
	n     int
}

func (l *mailLimit) allow(by kernel.OwnerID, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, c := range l.seen {
		if now.Sub(c.start) >= mailWindow {
			delete(l.seen, k)
		}
	}
	c, ok := l.seen[by]
	if !ok {
		c.start = now
	}
	if c.n >= mailsPerWindow {
		return false
	}
	c.n++
	if l.seen == nil {
		l.seen = map[kernel.OwnerID]mailCount{}
	}
	l.seen[by] = c
	return true
}
